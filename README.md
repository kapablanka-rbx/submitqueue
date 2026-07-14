# SubmitQueue

Probabilistic speculation engine for keeping master green at scale. Inspired by [Uber's EuroSys '19 paper](https://doi.org/10.1145/3302424.3303970).

## What It Does

SubmitQueue guarantees an always-green mainline by modeling all possible outcomes of pending changes as a **speculation graph**, selecting the highest-value builds to run in parallel, and committing changes only when safety is proven. Unlike optimistic approaches (GitHub Merge Queues, Zuul) that react to failures with bisection, SubmitQueue anticipates outcomes and hedges with parallel speculation.

**Key results from the paper:**
- Mainline green: 52% → 100%
- Turnaround: 1.2x of theoretically optimal (vs 7–18x for optimistic approaches)
- Throughput: scales linearly with CI hardware (optimistic approaches hit a fixed ceiling)
- Prediction accuracy: 97% via logistic regression on ~100 features

## Architecture

```
┌─────────────┐     ┌──────────────────────────────────────────┐
│  GitHub     │────▶│              Core Service                 │
│  Webhooks   │     │                                          │
└─────────────┘     │  ┌────────────┐    ┌──────────────────┐  │
                    │  │  Planner   │───▶│  Speculation      │  │
┌─────────────┐     │  │  Engine    │    │  Graph            │  │
│  TeamCity   │◀───▶│  └────────────┘    └──────────────────┘  │
│  Builds     │     │         │                                │
└─────────────┘     │  ┌──────┴──────┐   ┌──────────────────┐  │
                    │  │  Conflict   │   │  Prediction       │  │
┌─────────────┐     │  │  Analyzer   │   │  Model            │  │
│  Postgres   │◀───▶│  └─────────────┘   └──────────────────┘  │
└─────────────┘     └──────────────────────────────────────────┘
```

**Epoch loop (every 30s):**
1. Load pending changes from store
2. Evict stale changes that exceed the staleness threshold
3. Rebuild conflict graph (which changes touch overlapping targets)
4. Update success predictions per change
5. Rebuild speculation graph with all possible outcome paths
6. Select top-k builds by expected value; rebase each PR onto base branch before triggering on TeamCity
7. Abort builds no longer in the optimal set
8. Commit changes proven safe (all predecessors in conflict group passed)

## Components

| Package | Role |
|---------|------|
| `cmd/submitqueue` | HTTP server + planner engine |
| `cmd/sqctl` | Admin CLI (queue inspection, manual dequeue) |
| `internal/planner` | Epoch-based orchestrator |
| `internal/speculation` | Speculation graph with greedy best-first selection |
| `internal/conflict` | File-overlap conflict analyzer |
| `internal/model` | Success predictor (bootstrap; ML model planned) |
| `internal/teamcity` | Build trigger/poll/cancel |
| `internal/github` | PR merge, commit status, webhook ingestion |
| `internal/store` | Postgres persistence + migrations |
| `internal/observability` | Structured logging + Prometheus metrics |

## Quick Start

```bash
# Start Postgres + Redis, run migrations, launch server
make dev

# Or manually:
docker compose -f docker/docker-compose.yml up -d
make migrate
make run
```

## API

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/webhooks/github` | POST | GitHub webhook receiver |
| `/api/v1/health` | GET | Health check (DB connectivity) |
| `/api/v1/queue` | GET | List pending changes |
| `/api/v1/stats` | GET | Queue depth + active build count |
| `/api/v1/queue/{id}` | DELETE | Remove a change from queue |

## Configuration

Environment variables:

| Variable | Default | Description |
|----------|---------|-------------|
| `SQ_DATABASE_URL` | — | Postgres connection string |
| `SQ_GITHUB_TOKEN` | — | GitHub API token (repo scope) |
| `SQ_GITHUB_WEBHOOK_SECRET` | — | Webhook HMAC secret |
| `SQ_TEAMCITY_URL` | — | TeamCity server URL |
| `SQ_TEAMCITY_TOKEN` | — | TeamCity API token |
| `SQ_EPOCH_INTERVAL` | `30s` | Planner epoch tick interval |
| `SQ_STALENESS_THRESHOLD` | `36h` | Max time a change can remain in queue before eviction (tune based on conflict rate) |
| `SQ_MAX_WORKERS` | `10` | Max concurrent speculation builds |
| `SQ_LOG_LEVEL` | `info` | Log level (debug/info/warn/error) |
| `SQ_SERVER_PORT` | `8080` | HTTP server port |

## How It Works

### Speculation Graph

For n pending changes, there are 2^n possible outcome paths. SubmitQueue uses a **greedy best-first** algorithm that visits nodes with highest expected value:

```
V(build) = benefit(build) × P_needed(build)
```

Where `P_needed` cascades through the tree — a build is needed only if all predecessor builds on its path succeed (or fail, for alternate paths). The algorithm runs in O(n) space.

### The Blackjack Intuition

*— Armando Martinez, in layman terms*

The build selection algorithm is the same **expected value (EV)** calculation used in blackjack, poker, and any decision under uncertainty:

```
EV(action) = payout × P(winning)
```

Think of each speculation build as a bet. You're spending CI compute (your chips) hoping the result will actually be needed when it finishes (the payout). A build that tests changes 1+2+3 together has a high payout (three changes land at once if it passes), but a lower probability of being needed (all three predecessors must succeed for this path to be the one reality takes).

The system ranks every possible build by EV and picks the top-k — exactly like a card counter sizing bets proportional to their edge. You don't bet big on a hand where the deck is against you; SubmitQueue doesn't spend a CI worker on a speculation path that's unlikely to materialize.

The deeper parallel: just like in blackjack you don't only consider the single best hand but also the **opportunity cost** of your bankroll, SubmitQueue has a fixed worker budget (`maxWorkers`) and must allocate across competing speculation paths. It's closer to Kelly criterion portfolio allocation — sizing each bet to maximize long-term throughput given limited resources.

With 97% model accuracy, the house edge is heavily in SubmitQueue's favor. It's counting cards with near-perfect information about which changes will pass and which will conflict.

### Conflict Detection

Two changes conflict if they affect overlapping build targets. The current implementation uses file-overlap as an approximation. The paper's approach uses target-hash transitive closure:

```
thash(target) = hash(sources ⊕ thash(dep₁) ⊕ thash(dep₂) ⊕ ...)
```

Changes whose affected-target sets intersect are placed in the same conflict group and tested sequentially. Independent changes commit in parallel.

### Safe Commit

A change is safe to commit when:
1. Its speculation build passed
2. All predecessors in its conflict group have either committed or passed their builds

## Roadmap

- [ ] Replace file-overlap conflict analyzer with Buck2 target-graph analysis (Starlark parsing via `starlark-rust`)
- [ ] Trained ML model (logistic regression / gradient boosting) replacing bootstrap predictor
- [ ] Minimal build steps — only test delta targets beyond what predecessor build covered
- [ ] Change reordering for fairness under high contention
- [ ] Build preemption threshold (don't abort builds near completion)
- [ ] SQS-based event ingestion for horizontal scaling

## Docs

- [Keeping Master Green at Scale](docs/keeping-master-green-at-scale.md) — full paper summary
- [SubmitQueue vs GitHub Merge Queues](docs/submit-queue-vs-github-merge-queues.md) — architectural comparison

## License

Private. Internal use only.
