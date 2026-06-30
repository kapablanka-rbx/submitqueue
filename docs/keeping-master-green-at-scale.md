# Keeping Master Green at Scale

> Sundaram Ananthanarayanan, Masoud Saeida Ardekani, Denis Haenikel, Balaji Varadarajan, Simon Soriano, Dhaval Patel, Ali-Reza Adl-Tabatabai — Uber Technologies
>
> EuroSys '19, March 25–28, 2019, Dresden, Germany
> https://doi.org/10.1145/3302424.3303970

## Abstract

Giant monolithic source-code repositories are one of the fundamental pillars of the back end infrastructure in large and fast-paced software companies. The sheer volume of everyday code changes demands a reliable and efficient change management system with three uncompromisable key requirements — always green master, high throughput, and low commit turnaround time. Green refers to a master branch that always successfully compiles and passes all build steps, the opposite being red. A broken master (red) leads to delayed feature rollouts because a faulty code commit needs to be detected and rolled back. Additionally, a red master has a cascading effect that hampers developer productivity — developers might face local test/build failures, or might end up working on a codebase that will eventually be rolled back.

This paper presents the design and implementation of SubmitQueue. It guarantees an always green master branch at scale: all build steps (e.g., compilation, unit tests, UI tests) successfully execute for every commit point. SubmitQueue has been in production for over a year, and can scale to thousands of daily commits to giant monolithic repositories.

---

## 1. Introduction

Giant monolithic source-code repositories (monorepos hereafter) form one of the fundamental pillars of backend infrastructure in many large, fast-paced software companies. Recent studies have shown that the monolithic model of source code management results in simplified dependency management, unified versioning, ease of collaboration, improved code visibility, and development velocity.

As shown by Perry et al., concurrently committing code changes by thousands of engineers to a big repository, with millions of lines of code, may lead to a master breakage (e.g., compilation error, unit test failure, integration test failure, and unsignable artifact). Tracking down and rolling back the faulty change is a tedious and error-prone task, which very often needs human intervention. Since developers may potentially develop over a faulty master (mainline hereafter), their productivity may get hampered substantially. Additionally, a breakage in the mainline can cause delays in rolling out new features.

For example, prior to the launch of a new version of our mobile application for riders, hundreds of changes were committed in a matter of minutes after passing tests individually. Collectively though, they resulted in substantial performance regression, which considerably delayed shipping the application. Engineers had to spend several hours bisecting the mainline in order to identify a small list of changes that caused performance regressions. New changes further aggravated the problem such that the mainline required blocking while the investigation continued.

To prevent the above issues, the monorepo mainline needs to remain green at all times. A mainline is called green if all build steps (e.g., compilation, unit tests, UI tests) can successfully execute for every commit point in the history. Keeping the mainline green allows developers to:

1. Instantly release new features from any commit point in the mainline
2. Roll back to any previously committed change, and not necessarily to the last working version
3. Always develop against the most recent and healthy version of the monorepo

To guarantee an always green mainline, we need to guarantee serializability among developers' requests called **changes**. Conceptually, a change comprises of a developer's code patch padded with some build steps that need to succeed before the patch can be merged into the mainline. Therefore, committing a change means applying its patch to the mainline HEAD only if all of its build steps succeed.

Ensuring the above two properties at scale is challenging. The system needs to scale to thousands of commits per day while it may take hours to perform all build steps. For example, performing UI tests of an iOS application requires compiling millions of lines of code on Mac Minis, uploading artifacts to different iPhones, and running UI tests on them.

This paper introduces a change management system called **SubmitQueue** that is responsible for continuous integration of changes into the mainline at scale while always keeping the mainline green. Based on all possible outcomes of pending changes, SubmitQueue constructs, and continuously updates a **speculation graph** that uses a probabilistic model, powered by logistic regression. The speculation graph allows SubmitQueue to select builds that are most likely to succeed, and speculatively execute them in parallel. Our system also uses a scalable **conflict analyzer** that constructs a conflict graph among pending changes. The conflict graph is then used to:

1. Trim the speculation space to further improve the likelihood of using remaining speculations
2. Determine independent changes that can commit in parallel

---

## 2. Background

### 2.1 Intermittently Green Mainline

The trunk-based development approach typically commits a code patch into the mainline as soon as it gets approved, and passes pre-submission tests. A change management system then launches an exhaustive set of tests to make sure that no breakage exists, and all artifacts can be generated. In case an error is detected (e.g., due to a conflict or a failing test case), the system needs to roll back the committed change.

However, since several patches could have been committed in the meantime, detecting and reverting the faulty patch is tedious and error-prone. In many cases, build sheriffs and engineers need to get involved in order to cherry-pick a set of patches for roll backs. Besides, a red mainline has the following substantial drawbacks:

- **Cost of delayed rollout**: for many companies, the cost of delaying rollouts of new features or security patches, even for a day, can result in substantial monetary loss.
- **Cost of rollbacks**: in case an issue arises with a release, engineers can only roll back to the last working version, and not any arbitrary version.
- **Cost of hampered productivity**: a red mainline can significantly affect productivity of engineers. At the very least, engineers might face local test and build failures. Even worse, they can end up working on a codebase that will eventually be rolled back.

To alleviate the above issues, software companies try to minimize post-submit failures by building pre-submit infrastructures (e.g., Google's presubmit infrastructure), which tests patches before committing them to the mainline. Pre-submit testing approach solely focuses on individual changes, and does not consider concurrent changes. Therefore, testing infrastructures still need to:

1. Perform tests (e.g., integration tests) on all affected dependencies upon every commit
2. Quickly identify patches introducing regressions
3. Ultimately roll back the faulty patch in case of a breakage

**Conflict Probability**: With even two concurrent and potentially conflicting changes, there is a 5% chance of a real conflict. This number grows to 40% with only 16 concurrent and potentially conflicting changes.

**Staleness Impact**: Even changes with one to ten hour staleness have between 10% to 20% chance of making the mainline red.

### 2.2 Always Green Mainline

The simplest solution to keep the mainline green is to enqueue every change that gets submitted to the system. A change at the head of the queue gets committed into the mainline if its build steps succeed. This approach does not scale — with a thousand changes per day, where each change takes 30 minutes to pass all build steps, the turnaround time of the last enqueued change will be over 20 days.

**Batching approach** (e.g., Chromium Commit Queue): All pending changes go through two steps before getting merged. Changes are batched every few hours for a large suite of tests (~4 hours). If the build breaks, the entire batch gets rejected and build sheriffs attribute failures to particular faulty changes. This approach does not scale for fast-paced developments as batches often fail, and developers have to keep resubmitting their changes.

**Optimistic execution** (e.g., Zuul): Assumes every pending change in the system can succeed. A pending change starts performing its build steps assuming that all pending changes submitted before it will succeed. If a change fails, then the builds that speculated on the success of the failed change need to be aborted and start again. This approach does not scale and results in high turnaround time since failure of a change can abort many optimistically executing builds.

---

## 3. Development Life Cycle & System Overview

### 3.1 Development Life Cycle

1. Developer creates a feature branch from mainline HEAD
2. Submits code for reviews, creating a **revision** along with a **change**
3. Code reviews and amendments until approved
4. Developer submits (lands) the change to SubmitQueue
5. SubmitQueue guarantees merge if all build steps succeed
6. Change's patch gets committed into mainline HEAD

### 3.2 SubmitQueue Architecture

```
                    Determine Conflicts
                    ┌──────────────┐
                    │  Conflict    │
                    │  Analyzer    │
                    └──────┬───────┘
                           │ Conflict Graph
    ┌──────────┐    ┌──────┴───────────────────────────────┐
    │ Monorepo │    │            Core Service               │
    └──────────┘    │                                       │
                    │  ┌────────────────┐                   │
    ┌──────────┐    │  │ Planner Engine │                   │
    │   API    │───▶│  └────────┬───────┘                   │
    │ Service  │    │           │                           │
    └──────────┘    │  ┌────────┴────┐  ┌───────────────┐  │
                    │  │ Speculation  │  │    Build      │  │
                    │  │   Engine     │  │  Controller   │  │
                    │  └─────────────┘  └───────────────┘  │
                    └──────────────────────────────────────┘
```

Upon submitting a change through the API service, SubmitQueue enqueues the change. The core service uses a **planner engine** to orchestrate executions:

- Periodically contacts the **speculation engine** to select speculation builds most likely to succeed
- Uses a **probabilistic model** (logistic regression) to compute likelihoods
- Contains a **conflict analyzer** that constructs a conflict graph among pending changes

The planner engine performs three actions:
1. Schedules executions of selected builds
2. Aborts builds that don't exist in the latest selected set
3. Commits a change's patch when it is safe

---

## 4. Probabilistic Speculation

Every change submitted to SubmitQueue has two possible outcomes:
1. All build steps succeed → committed (patch merged into mainline)
2. Some build step fails → rejected

### 4.1 Speculation Tree

Let H denote the current HEAD, and C1, C2 represent pending changes.

- **B1** = build steps for H⊕C1
- **B1.2** = build steps for H⊕C1⊕C2

By assuming B1 has a high probability to succeed, we can proactively start executing B1.2 in parallel with B1.

For n pending changes, speculating all possibilities requires 2^n - 1 builds. However, only **n** out of 2^n - 1 builds will ever be needed. The key challenge is determining which set of builds to run in parallel.

### 4.2 Probabilistic Modeling

#### Value of Build

```
V(B_C) = B(B_C) · P_needed(B_C)
```

Where P_needed is the probability that the result of build B_C will be used.

#### P_needed Computation

```
P_needed(B1) = 1  (root is always needed)
P_needed(B1.2) = P_succ(C1)
P_needed(B2) = 1 - P_succ(C1)
P_needed(B1.2.3) = P_succ(C1) · P_succ(B1.2|B1)
```

Where:
```
P_succ(B1.2|B1) = P_succ(C2) - P_conf(C1, C2)
```

P_conf(C1, C2) = probability that C2 conflicts with C1 (succeeds individually but fails when combined).

#### Speculating Independent Changes

If two changes are completely independent (P_conf = 0):
```
P_succ(B1.2) = P_succ(C1) · P_succ(C2)
```

Building them individually and committing in parallel has higher probability of success than building them together.

---

## 5. Conflict Analyzer

### 5.1 Build Systems & Targets

A build system (e.g., Bazel, Buck) partitions code into **targets**. A target is a list of source files, their dependencies, and a specification on how to translate into output files.

### 5.2 Conflict Detection

Every change modifies a set of build targets (transitive closure of targets whose source files are modified + dependents). Two changes conflict if they both affect a common set of build targets.

#### Target Hash Algorithm

```
function thash(target):
    md ← ∅
    deps ← dependentTargetsOf(target)
    for dep ∈ deps:
        md ← md ⊕ thash(dep)
    srcs ← sourceFilesOf(target)
    for src ∈ srcs:
        md ← md ⊕ contentsOf(src)
    return hash(md)
```

#### Formal Conflict Detection

Let δ(H⊕Ci) denote the set of targets affected by Ci against HEAD.

**Simple case** (no build graph changes):
- Ci conflicts with Cj if δ(H⊕Ci) ∩_name δ(H⊕Cj) ≠ ∅

**General case** (build graph may change):
- Ci conflicts with Cj if δ(H⊕Ci) ∪ δ(H⊕Cj) ≠ δ(H⊕Ci⊕Cj)

#### Scalable Approach (Union Graph)

1. Build union graph among G_H, G(H⊕Ci), G(H⊕Cj)
2. Tag nodes as affected by Ci or Cj based on hash differences
3. Traverse in topological order, propagating affected tags to dependents
4. Ci and Cj conflict if any node is affected by both

Only 7.9% of changes actually cause a change to the build graph (iOS monorepo, 5 months). For the other 92.1%, simple target intersection suffices.

---

## 6. Planner Engine & Build Controller

### Planner Engine

On every epoch:
1. Contacts speculation engine for prioritized build list
2. Terminates builds not in the list
3. Schedules new builds by priority

### Build Controller Techniques

- **Minimal Set of Build Steps**: B1.2.3 only runs targets affected by C3 beyond what B1.2 already tested (δ(H⊕C1⊕C2⊕C3) - δ(H⊕C1⊕C2))
- **Load Balancing**: Distributes work uniformly across workers based on historical build durations
- **Caching Artifacts**: Leverages build system caching to reuse generated artifacts

---

## 7. Implementation

### 7.1 API & Core Services

- API Service: 5k lines of Java (Dropwizard), stateless, RESTful
- Core Service: 40k lines of Java
- Build System: Buck
- Storage: MySQL
- Sharding: Apache Helix
- Events: RxJava

### Graph Navigation

For n pending changes, the speculation engine needs to consider 2^n builds in the worst case. SubmitQueue uses a **greedy best-first algorithm** that visits nodes with highest probability first. Since edge probabilities decrease with path length, this approach navigates optimally with **O(n) space complexity**.

### 7.2 Model Training

Supervised logistic regression trained on historical changes with ~100 handpicked features.

**Feature categories:**
- **Change**: affected targets, git commits, binaries added/removed, files/lines/hunks changed, initial test status
- **Revision**: number of prior submissions, revert/test plan presence
- **Developer**: names, proficiencies, experience
- **Speculation**: number of succeeded/failed speculations (dynamic feature)

**Training**: 70/30 split, scikit-learn, **97% accuracy**. Recursive feature elimination (RFE) reduces to bare minimum features.

**Top positive correlations:**
1. Number of succeeded speculations
2. Revision revert and test plans
3. Number of initial tests that succeeded pre-submit

**Top negative correlations:**
1. Number of failed speculations
2. Number of times changes submitted to a revision

---

## 8. Evaluation

### Compared Approaches

- **Speculate-all**: 50% probability assumption, tries all combinations
- **Single-Queue**: Non-independent changes queued one-by-one (à la Bors)
- **Optimistic** (à la Zuul): Assumes all changes succeed
- **Oracle**: Perfect prediction (optimal baseline)

### 8.1 Setup

- iOS builds: Mac Minis (2 cores i7 3.3GHz, 16GB RAM, 512GB SSD)
- Core services: Linux (32 cores i7 3GHz, 128GB RAM, 2TB SSD)
- Evaluation rates: 100, 200, 300, 400, 500 changes per hour

### 8.2 Turnaround Time (Normalized vs Oracle)

| Approach | P50 | P95 | P99 |
|----------|-----|-----|-----|
| SubmitQueue | 1.2–3x | 1.2–4x | 1.2–4x |
| Speculate-all | 9–15x | 11–24x | 11–24x |
| Optimistic (Zuul) | 7–10x | 8–18x | 8–19x |
| Single-Queue | 80x | 129x | 132x |

With proper provisioning (500 workers for 500 changes/hour), SubmitQueue achieves **1.2x of Oracle** at all percentiles.

### 8.3 Throughput (Normalized vs Oracle)

| Approach | Performance | Scales with workers? |
|----------|-------------|---------------------|
| SubmitQueue | 80–100% | ✅ Yes |
| Optimistic | ~30% | ❌ No (fixed ceiling) |
| Speculate-all | ~40% | ❌ No |
| Single-Queue | ~5% | ❌ No |

**Critical finding**: The Optimistic approach remains unchanged as workers increase. Its throughput is limited by the number of contiguous changes that succeed.

### 8.4 Benefits of Conflict Analyzer

- Oracle: up to 60% turnaround improvement
- SubmitQueue: 40–55% improvement
- Optimistic: only 20% improvement (constant regardless of workers)

### 8.5 Mainline State Prior to SubmitQueue

Over one week, the iOS mainline was green only **52% of the time**. Since SubmitQueue's launch, mainlines have remained green at all times.

### 8.6 Survey Results

- 93% said always-green positively impacts personal productivity
- 86% said it positively impacts deploying to production
- 95% rated SubmitQueue performance on par or better than prior experiences

---

## 9. Related Work

- **Proactive Conflict Detection**: File-level, method-level, repository-level awareness tools. Don't prevent breakages, only notify. Don't scale to large monorepos.
- **Transactional Systems**: 2PL (Spanner, Calvin), OCC (Percolator, CLOCC), conflict reordering (Rococo). Tailored for short transactions; penalty for long-running (hours) is too high.
- **Bug & Regression Detection**: Pre-submit (ML-based risk prediction), post-submit (bisection tools), post-deployment (statistical debugging). Complementary to SubmitQueue — can be added as build steps.
- **Test Selection**: Static, dynamic, and ML-based approaches for reducing test scope. Future work for SubmitQueue's build controller.
- **Speculative Execution**: Applied across processors, OS, PL, distributed systems. SubmitQueue applies similar technique to keep mainline green at scale.

---

## 10. Discussion & Future Work

- **Change Reordering**: Reorder non-independent changes for better throughput/fairness balance
- **Other ML Techniques**: Gradient Boosting for prediction model
- **Build Preemption**: Don't abort builds near completion even if likelihood drops
- **Batching Independent Changes**: Batch independent changes expected to succeed for better hardware utilization (trade-off with turnaround time on false prediction)

---

## 11. Conclusion

SubmitQueue ensures serializability among changes to guarantee an always-green mainline. It constructs and continuously updates a speculation graph using logistic regression to select and speculatively execute the highest-value builds in parallel. Combined with a conflict analyzer that identifies independent changes for parallel commit and trims the speculation space, SubmitQueue scales to thousands of daily commits while maintaining near-optimal turnaround time.

---

## Key Metrics Summary

| Metric | Value |
|--------|-------|
| Production duration | > 1 year |
| Model accuracy | 97% |
| Mainline green (before) | 52% |
| Mainline green (after) | 100% |
| Best turnaround vs Oracle | 1.2x |
| Worst turnaround vs Oracle | 4x (high contention, under-provisioned) |
| Throughput vs Oracle | 80–100% (properly provisioned) |
| Core service LOC | 40k Java |
| Features in model | ~100 (reduced via RFE) |
