# SubmitQueue vs GitHub Merge Queues

A comparison between Uber's SubmitQueue (EuroSys '19: "Keeping Master Green at Scale") and GitHub's native Merge Queues feature, evaluated for large monorepo environments with long build times and hundreds of concurrent developers.

## Executive Summary

GitHub Merge Queues implements an **optimistic batching with bisection** strategy — the same architectural pattern as Chromium's Commit Queue, which the SubmitQueue paper explicitly identifies as non-scalable for fast-paced monorepos. SubmitQueue uses **probabilistic speculation with build-target conflict analysis** to achieve 1.2–3x of theoretically optimal turnaround, while GitHub MQ's approach yields 7–18x overhead and does not improve with additional CI hardware.

---

## Architecture Comparison

| Dimension | GitHub Merge Queues | SubmitQueue |
|-----------|-------------------|-------------|
| **Core strategy** | Optimistic batch + bisect on failure | Probabilistic speculation graph + greedy best-first selection |
| **Conflict detection** | Git textual merge only | Build-target hash transitive closure (semantic conflicts) |
| **Failure handling** | Binary search the failed batch, re-test subgroups | Speculation graph already has alternate builds running; switch path |
| **Parallelism model** | Fixed batch size, single linear queue | Conflict graph identifies independent changes; parallel commit |
| **Intelligence** | None — all PRs treated equally | Logistic regression (97% accuracy) predicts P(success) and P(conflict) |
| **Adaptiveness** | Static configuration (batch size, timeout) | Dynamic — reacts to build successes/failures, adjusts speculation path each epoch |
| **Scaling with hardware** | Does not improve past a ceiling | Linear improvement with additional workers |
| **Independence detection** | None — queue is ordered | Build-target dependency graph identifies non-conflicting changes |

---

## How Each System Handles Failure

### GitHub Merge Queues

```
Queue: [PR1, PR2, PR3, PR4, PR5]  →  Batch together  →  Test batch
                                                              │
                                                         Batch fails
                                                              │
                                              ┌───────────────┴───────────────┐
                                         Test [PR1,PR2]                  Test [PR3,PR4,PR5]
                                              │                               │
                                         Passes                          Fails
                                                                              │
                                                              ┌───────────────┴──────────┐
                                                         Test [PR3]              Test [PR4,PR5]
                                                              │
                                                         FAILS → culprit found
                                                         PR4, PR5 must restart from scratch
```

**Cost**: Each bisection step is a full build cycle. With 30-minute builds and a batch of 10, innocent PRs can be delayed 60–90+ minutes. Under high contention, this cascades.

### SubmitQueue

```
Pending: [C1, C2, C3]

Speculation graph (built proactively):
    B1 (H⊕C1)          ← always needed
    B1.2 (H⊕C1⊕C2)    ← needed if B1 succeeds (prob: P_succ_C1)
    B2 (H⊕C2)          ← needed if B1 fails (prob: 1 - P_succ_C1)
    B1.2.3, B2.3, ...  ← deeper speculation

Planner selects highest-value builds → executes in parallel
    B1 succeeds  → B1.2 result already available → commit C1, evaluate C2 immediately
    B1 fails     → B2 result already available → evaluate C2 against clean HEAD
```

**Cost**: No wasted re-testing. Whichever path reality takes, a precomputed result is ready. Turnaround ≈ single build duration for high-probability changes.

---

## Semantic Conflicts: The Critical Gap

GitHub MQ only detects **textual** merge conflicts (overlapping lines in the same file). It cannot detect **semantic** conflicts — changes that individually pass all tests but break when combined.

### Example

| Change | What it does | Tests alone |
|--------|-------------|-------------|
| PR A | Adds a call to `UserService.getProfile(userId)` | ✅ passes |
| PR B | Changes `getProfile(userId)` signature to `getProfile(userId, includeAvatar)` | ✅ passes |
| PR A + PR B | Compilation error — call site doesn't match new signature | ❌ breaks |

- **GitHub MQ**: No textual conflict detected. Batches them. Build fails. Bisects. Wastes 1–2 build cycles.
- **SubmitQueue**: Target-hash conflict analyzer sees that both changes affect the `UserService` build target's dependency graph. Marks them as conflicting. Tests them sequentially, not together. No surprise failure.

### Real-world conflict probability (from the paper)

| Concurrent conflicting changes | Probability of a semantic conflict |
|-------------------------------|-----------------------------------|
| 2 | 5% |
| 4 | 15% |
| 8 | 25% |
| 16 | 40% |

At monorepo scale with hundreds of daily merges, semantic conflicts are a **daily occurrence**, not an edge case.

---

## Performance: Quantitative Comparison

Data from the paper's evaluation using real Uber iOS monorepo workloads (30–60 min builds, 100–500 changes/hour):

### Turnaround Time (normalized against a perfect Oracle)

| Approach | P50 | P95 | P99 |
|----------|-----|-----|-----|
| **SubmitQueue** | 1.2–3x | 1.2–4x | 1.2–4x |
| **Optimistic (≈ GitHub MQ)** | 7–10x | 8–18x | 8–19x |
| **Speculate-all** | 9–15x | 11–24x | 11–24x |
| **Single-Queue (≈ Bors)** | 80x | 129x | 132x |

### Throughput (normalized against Oracle)

| Approach | 300 changes/hr | 500 changes/hr | Scales with workers? |
|----------|---------------|----------------|---------------------|
| **SubmitQueue** | 60–100% | 80–100% | ✅ Yes |
| **Optimistic (≈ GitHub MQ)** | ~30% | ~30% | ❌ No — ceiling is longest success streak |
| **Speculate-all** | ~40% | ~40% | ❌ No — graph too deep |
| **Single-Queue** | ~5% | ~5% | ❌ No |

### Key finding on hardware scaling

> *"The Optimistic approach remains unchanged as we increase the number of workers. Its throughput is limited by the number of contiguous changes that succeed."*

Adding more CI machines to GitHub MQ **does not improve throughput** past a fixed ceiling. SubmitQueue scales linearly.

---

## Conflict Analyzer Impact

The paper isolates the conflict analyzer's contribution to turnaround time improvement:

| Approach | Turnaround improvement from conflict analysis |
|----------|-----------------------------------------------|
| Oracle | Up to 60% |
| SubmitQueue | 40–55% |
| Speculate-all | 40–55% |
| Optimistic (≈ GitHub MQ) | Only 20%, and constant regardless of worker count |

The conflict analyzer primarily enables **parallel commit of independent changes**. GitHub MQ cannot exploit this because it has no build-dependency awareness — everything flows through a single ordered queue.

---

## Where GitHub Merge Queues Is Sufficient

GitHub MQ is a reasonable choice when:

- Repository has **< 50 merges/day**
- Build times are **< 5 minutes**
- Conflict probability is low (few overlapping changes across the team)
- Occasional mainline breakage + fast rollback is acceptable
- Team size is small enough that queue contention is rare
- No complex build-target dependency graph (simple application, not a monorepo)

---

## Where GitHub Merge Queues Breaks Down

GitHub MQ becomes a bottleneck when:

- **Long build times** (30–120 min for mobile/native builds): each bisection step costs a full cycle
- **High change volume** (hundreds/day): batch failure probability increases exponentially
- **Deep dependency graphs** (monorepo with shared libraries): semantic conflicts are frequent and invisible to textual merge
- **Multiple platforms** (iOS + Android + backend in one repo): independent changes block each other in a linear queue
- **Need for always-green guarantee**: GitHub MQ can still merge conflicting batches between check and merge (race window)

---

## SubmitQueue's Competitive Advantages

### 1. Probabilistic build selection

Uses ~100 features (change size, developer history, affected targets, prior speculation outcomes) to predict with 97% accuracy which builds will succeed. Schedules highest-value builds first, minimizing wasted compute.

### 2. Build-target conflict graph

Computes a DAG of affected targets per change using content-hash comparison. Detects conflicts that git cannot see. Enables independent changes to commit in parallel without testing together.

### 3. Speculation graph with greedy traversal

Instead of binary success/failure, models all possible outcome paths. O(n) space complexity. Selects optimal builds via greedy best-first, adapting each epoch as results arrive.

### 4. Minimal build steps

For a speculative build B1.2.3, only runs build steps for targets *newly affected* by C3 (delta over what B1.2 already tested). Avoids redundant test execution.

### 5. Dynamic adaptation

As builds complete, the speculation graph updates. If early signals suggest a change is failing, resources shift to alternate speculation paths — no waiting for full failure before reacting.

---

## What It Would Take to Implement SubmitQueue

| Component | Complexity | Dependencies |
|-----------|-----------|--------------|
| Speculation graph + greedy selection | Medium | Prediction model output |
| Conflict analyzer (target-hash) | Medium–High | Build system (Buck2/Bazel) target graph API |
| Logistic regression model | Medium | Historical change outcome data |
| Planner engine (epoch loop) | Medium | Speculation engine + build controller |
| Build controller (minimal steps, load balance) | High | CI worker fleet integration |
| API service + state persistence | Medium | Standard backend (DB + queue) |
| Training pipeline | Medium | Feature extraction from VCS + build history |

The core algorithmic components (speculation graph, conflict detection, probabilistic selection) are well-defined and implementable. The integration layer (build system hooks, worker orchestration, VCS atomic commit) depends on existing infrastructure.

---

## Conclusion

GitHub Merge Queues is a commodity solution for small-to-medium repositories. For a large monorepo with long builds, high commit volume, and complex dependency graphs, it implements the wrong architecture — one the SubmitQueue paper proved non-scalable through both theoretical analysis and production evaluation.

The fundamental architectural difference: GitHub MQ reacts to failures (bisect after the fact), while SubmitQueue anticipates outcomes (speculate probabilistically before the fact). At scale, the cost of reaction compounds while the benefit of anticipation multiplies.

| | GitHub MQ | SubmitQueue |
|---|-----------|-------------|
| Philosophy | Hope for the best, bisect on failure | Predict outcomes, hedge with parallel speculation |
| Throughput ceiling | Fixed by success rate | Scales with hardware |
| Conflict awareness | Textual only | Build-target semantic |
| Turnaround (vs optimal) | 7–18x | 1.2–4x |
| Always-green guarantee | No (race windows exist) | Yes (serializable commits) |

---

## References

- Ananthanarayanan et al. "Keeping Master Green at Scale." EuroSys '19. ACM. https://doi.org/10.1145/3302424.3303970
- GitHub Docs. "Managing a merge queue." https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue
