package planner

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/roblox/submitqueue/internal/conflict"
	"github.com/roblox/submitqueue/internal/github"
	"github.com/roblox/submitqueue/internal/model"
	"github.com/roblox/submitqueue/internal/speculation"
	"github.com/roblox/submitqueue/internal/store"
	"github.com/roblox/submitqueue/internal/teamcity"
)

type PlannerConfig struct {
	Store              store.Store
	TeamCity           teamcity.Client
	GitHub             github.Client
	Predictor          model.Predictor
	ConflictAnalyzer   conflict.Analyzer
	EpochInterval      time.Duration
	MaxWorkers         int
	StalenessThreshold time.Duration
	BuildTypeID        string
	MergeMethod        github.MergeMethod
	Logger             *slog.Logger
}

type PlannerEngine struct {
	store              store.Store
	tc                 teamcity.Client
	gh                 github.Client
	predictor          model.Predictor
	conflictAnalyzer   conflict.Analyzer
	specGraph          *speculation.SpeculationGraph
	conflictGraph      *conflict.ConflictGraph
	epochInterval      time.Duration
	maxWorkers         int
	stalenessThreshold time.Duration
	buildTypeID        string
	mergeMethod        github.MergeMethod
	logger             *slog.Logger
}

func NewPlannerEngine(cfg PlannerConfig) *PlannerEngine {
	interval := cfg.EpochInterval
	if interval == 0 {
		interval = 30 * time.Second
	}

	staleness := cfg.StalenessThreshold
	if staleness == 0 {
		staleness = 36 * time.Hour
	}

	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}

	cg := conflict.NewConflictGraph()
	sg := speculation.NewGraph(cg, cfg.Predictor)

	return &PlannerEngine{
		store:              cfg.Store,
		tc:                 cfg.TeamCity,
		gh:                 cfg.GitHub,
		predictor:          cfg.Predictor,
		conflictAnalyzer:   cfg.ConflictAnalyzer,
		specGraph:          sg,
		conflictGraph:      cg,
		epochInterval:      interval,
		maxWorkers:         cfg.MaxWorkers,
		stalenessThreshold: staleness,
		buildTypeID:        cfg.BuildTypeID,
		mergeMethod:        cfg.MergeMethod,
		logger:             logger,
	}
}

func (e *PlannerEngine) Run(ctx context.Context) error {
	e.logger.Info("planner engine starting", "interval", e.epochInterval, "max_workers", e.maxWorkers)

	ticker := time.NewTicker(e.epochInterval)
	defer ticker.Stop()

	if err := e.runEpoch(ctx); err != nil {
		e.logger.Error("initial epoch failed", "error", err)
	}

	for {
		select {
		case <-ctx.Done():
			e.logger.Info("planner engine shutting down")
			return ctx.Err()
		case <-ticker.C:
			if err := e.runEpoch(ctx); err != nil {
				e.logger.Error("epoch failed", "error", err)
			}
		}
	}
}

func (e *PlannerEngine) runEpoch(ctx context.Context) error {
	epochStart := time.Now()
	e.logger.Info("epoch starting")

	pendingChanges, err := e.store.ListPendingChanges(ctx)
	if err != nil {
		return fmt.Errorf("loading pending changes: %w", err)
	}

	if len(pendingChanges) == 0 {
		e.logger.Debug("no pending changes")
		return nil
	}

	pendingChanges = e.evictStaleChanges(ctx, pendingChanges)
	if len(pendingChanges) == 0 {
		return nil
	}

	e.rebuildConflictGraph(pendingChanges)
	e.updatePredictions(pendingChanges)

	activeBuilds, err := e.store.ListActiveBuilds(ctx)
	if err != nil {
		return fmt.Errorf("listing active builds: %w", err)
	}

	outcomes := e.buildOutcomeMap(activeBuilds)
	changeIDs := extractChangeIDs(pendingChanges)
	baseSHA := e.resolveBaseSHA(pendingChanges)

	e.specGraph.Rebuild(changeIDs, baseSHA, outcomes)

	if err := e.processCompletedBuilds(ctx); err != nil {
		e.logger.Error("processing completed builds", "error", err)
	}

	runningCount := countRunningBuilds(activeBuilds)
	available := e.maxWorkers - runningCount
	if available < 0 {
		available = 0
	}

	desired := e.specGraph.SelectBuilds(available)
	if err := e.reconcileBuilds(ctx, desired); err != nil {
		e.logger.Error("reconciling builds", "error", err)
	}

	if err := e.commitSafeChanges(ctx); err != nil {
		e.logger.Error("committing safe changes", "error", err)
	}

	if err := e.saveEpochState(ctx, baseSHA); err != nil {
		e.logger.Error("saving epoch state", "error", err)
	}

	e.logger.Info("epoch complete",
		"duration", time.Since(epochStart),
		"pending", len(pendingChanges),
		"active_builds", len(activeBuilds),
		"desired_builds", len(desired),
	)
	return nil
}

func (e *PlannerEngine) processCompletedBuilds(ctx context.Context) error {
	activeBuilds, err := e.store.ListActiveBuilds(ctx)
	if err != nil {
		return fmt.Errorf("listing active builds: %w", err)
	}

	for _, build := range activeBuilds {
		if build.TCBuildID == "" {
			continue
		}

		tcStatus, err := e.tc.GetBuildStatus(ctx, build.TCBuildID)
		if err != nil {
			e.logger.Warn("polling build status failed",
				"spec_id", build.SpecID,
				"tc_build_id", build.TCBuildID,
				"error", err,
			)
			continue
		}

		storeStatus := mapTCStatusToStore(tcStatus)
		if storeStatus == build.Status {
			continue
		}

		if err := e.store.UpdateBuildStatus(ctx, build.SpecID, storeStatus); err != nil {
			e.logger.Error("updating build status in store",
				"spec_id", build.SpecID,
				"status", storeStatus,
				"error", err,
			)
			continue
		}

		e.logger.Info("build status updated",
			"spec_id", build.SpecID,
			"tc_build_id", build.TCBuildID,
			"old_status", build.Status,
			"new_status", storeStatus,
		)

		if storeStatus == store.BuildSuccess || storeStatus == store.BuildFailure {
			success := storeStatus == store.BuildSuccess
			for _, changeID := range build.ChangeIDs {
				e.predictor.UpdateOutcome(changeID, success)
			}
		}
	}

	return nil
}

func (e *PlannerEngine) reconcileBuilds(ctx context.Context, desired []*speculation.BuildSpec) error {
	activeBuilds, err := e.store.ListActiveBuilds(ctx)
	if err != nil {
		return fmt.Errorf("listing active builds for reconcile: %w", err)
	}

	desiredIDs := make(map[string]bool, len(desired))
	for _, spec := range desired {
		desiredIDs[spec.ID] = true
	}

	for _, build := range activeBuilds {
		if !isTerminal(build.Status) && !desiredIDs[build.SpecID] {
			e.logger.Info("aborting stale build", "spec_id", build.SpecID, "tc_build_id", build.TCBuildID)
			if build.TCBuildID != "" {
				if err := e.tc.CancelBuild(ctx, build.TCBuildID, "superseded by new speculation"); err != nil {
					e.logger.Warn("cancelling TC build failed", "tc_build_id", build.TCBuildID, "error", err)
				}
			}
			if err := e.store.UpdateBuildStatus(ctx, build.SpecID, store.BuildCancelled); err != nil {
				e.logger.Error("marking build cancelled", "spec_id", build.SpecID, "error", err)
			}
		}
	}

	existingSpecs := make(map[string]bool, len(activeBuilds))
	for _, build := range activeBuilds {
		existingSpecs[build.SpecID] = true
	}

	for _, spec := range desired {
		if existingSpecs[spec.ID] {
			continue
		}

		if err := e.triggerBuild(ctx, spec); err != nil {
			e.logger.Error("triggering build", "spec_id", spec.ID, "error", err)
		}
	}

	return nil
}

func (e *PlannerEngine) triggerBuild(ctx context.Context, spec *speculation.BuildSpec) error {
	if len(spec.ChangeIDs) == 0 {
		return fmt.Errorf("build spec %s has no change IDs", spec.ID)
	}

	primaryChangeID := spec.ChangeIDs[len(spec.ChangeIDs)-1]
	change, err := e.store.GetChange(ctx, primaryChangeID)
	if err != nil {
		return fmt.Errorf("loading change %s: %w", primaryChangeID, err)
	}

	if err := e.rebaseChange(ctx, change); err != nil {
		e.logger.Warn("rebase failed, rejecting change",
			"change_id", change.ID,
			"pr_number", change.PRNumber,
			"error", err,
		)
		_ = e.store.UpdateChangeStatus(ctx, change.ID, store.StatusRejected, fmt.Sprintf("rebase failed: %s", err.Error()))
		_ = e.gh.PostComment(ctx, change.RepoOwner, change.RepoName, change.PRNumber,
			fmt.Sprintf("SubmitQueue: cannot rebase onto %s — likely has merge conflicts. Please resolve and resubmit.", change.BaseBranch))
		_ = e.gh.SetCommitStatus(ctx, change.RepoOwner, change.RepoName, change.HeadSHA, github.CommitStatus{
			State:       github.StatusFailure,
			Context:     "submitqueue",
			Description: "rebase failed: merge conflicts",
		})
		return fmt.Errorf("rebase failed for change %s: %w", change.ID, err)
	}

	branchName := fmt.Sprintf("refs/pull/%d/head", change.PRNumber)

	rec := &store.BuildRecord{
		ID:        spec.ID,
		SpecID:    spec.ID,
		ChangeIDs: spec.ChangeIDs,
		BaseSHA:   spec.BaseSHA,
		Status:    store.BuildQueued,
		Value:     spec.Value,
		PNeeded:   spec.PNeeded,
		CreatedAt: time.Now(),
	}

	if err := e.store.UpsertBuild(ctx, rec); err != nil {
		return fmt.Errorf("upserting build record: %w", err)
	}

	triggerReq := teamcity.TriggerRequest{
		BuildTypeID: e.buildTypeID,
		BranchName:  branchName,
		Properties: map[string]string{
			"sq.change_id": primaryChangeID,
			"sq.spec_id":   spec.ID,
			"sq.pr_number": strconv.Itoa(change.PRNumber),
		},
		Comment: fmt.Sprintf("SubmitQueue spec %s", spec.ID),
	}

	queued, err := e.tc.TriggerBuild(ctx, triggerReq)
	if err != nil {
		_ = e.store.UpdateBuildStatus(ctx, spec.ID, store.BuildFailure)
		return fmt.Errorf("triggering TC build: %w", err)
	}

	now := time.Now()
	rec.TCBuildID = queued.ID
	rec.TriggeredAt = &now
	if err := e.store.UpdateBuildTCID(ctx, spec.ID, queued.ID); err != nil {
		return fmt.Errorf("recording TC build ID: %w", err)
	}

	e.logger.Info("build triggered",
		"spec_id", spec.ID,
		"tc_build_id", queued.ID,
		"pr_number", change.PRNumber,
		"change_ids", spec.ChangeIDs,
	)

	for _, changeID := range spec.ChangeIDs {
		_ = e.store.UpdateChangeStatus(ctx, changeID, store.StatusBuilding, "build triggered: "+queued.ID)
	}

	return nil
}

func (e *PlannerEngine) commitSafeChanges(ctx context.Context) error {
	pendingChanges, err := e.store.ListPendingChanges(ctx)
	if err != nil {
		return fmt.Errorf("loading pending changes for commit: %w", err)
	}

	for _, change := range pendingChanges {
		if !e.isSafeToCommit(change, pendingChanges) {
			continue
		}

		e.logger.Info("committing change", "change_id", change.ID, "pr_number", change.PRNumber)

		if err := e.store.UpdateChangeStatus(ctx, change.ID, store.StatusCommitting, "merging"); err != nil {
			e.logger.Error("updating status to committing", "change_id", change.ID, "error", err)
			continue
		}

		mergeErr := e.gh.MergePR(ctx, change.RepoOwner, change.RepoName, change.PRNumber, change.HeadSHA, e.mergeMethod)
		if mergeErr != nil {
			e.logger.Error("merge failed", "change_id", change.ID, "pr_number", change.PRNumber, "error", mergeErr)
			_ = e.store.UpdateChangeStatus(ctx, change.ID, store.StatusRejected, mergeErr.Error())
			_ = e.gh.PostComment(ctx, change.RepoOwner, change.RepoName, change.PRNumber,
				fmt.Sprintf("SubmitQueue: merge failed: %s", mergeErr.Error()))
			_ = e.gh.SetCommitStatus(ctx, change.RepoOwner, change.RepoName, change.HeadSHA, github.CommitStatus{
				State:       github.StatusFailure,
				Context:     "submitqueue",
				Description: "merge failed",
			})
			continue
		}

		_ = e.store.UpdateChangeStatus(ctx, change.ID, store.StatusCommitted, "merged successfully")
		_ = e.store.RecordMergeOutcome(ctx, change.ID, true, time.Since(change.SubmittedAt))
		_ = e.gh.SetCommitStatus(ctx, change.RepoOwner, change.RepoName, change.HeadSHA, github.CommitStatus{
			State:       github.StatusSuccess,
			Context:     "submitqueue",
			Description: "merged",
		})

		e.predictor.UpdateOutcome(change.ID, true)

		e.logger.Info("change merged", "change_id", change.ID, "pr_number", change.PRNumber)
	}

	return nil
}

func (e *PlannerEngine) isSafeToCommit(change *store.ChangeRecord, pendingChanges []*store.ChangeRecord) bool {
	if change.Status != store.StatusBuilding {
		return false
	}

	if !e.hasPassedBuild(change.ID) {
		return false
	}

	predecessors := e.findPredecessorsInConflictGroup(change.ID, pendingChanges)
	for _, predID := range predecessors {
		pred := findChangeByID(pendingChanges, predID)
		if pred == nil {
			continue
		}
		if pred.Status != store.StatusCommitted && !e.hasPassedBuild(predID) {
			return false
		}
	}

	return true
}

func (e *PlannerEngine) hasPassedBuild(changeID string) bool {
	builds, err := e.store.ListActiveBuilds(context.Background())
	if err != nil {
		return false
	}
	for _, b := range builds {
		if b.Status != store.BuildSuccess {
			continue
		}
		for _, cid := range b.ChangeIDs {
			if cid == changeID {
				return true
			}
		}
	}
	return false
}

func (e *PlannerEngine) findPredecessorsInConflictGroup(changeID string, pendingChanges []*store.ChangeRecord) []string {
	changeIDs := extractChangeIDs(pendingChanges)
	groups := e.conflictGraph.IndependentGroups(changeIDs)

	for _, group := range groups {
		for i, id := range group {
			if id == changeID {
				return group[:i]
			}
		}
	}

	return nil
}

func (e *PlannerEngine) evictStaleChanges(ctx context.Context, changes []*store.ChangeRecord) []*store.ChangeRecord {
	now := time.Now()
	var remaining []*store.ChangeRecord

	for _, change := range changes {
		age := now.Sub(change.SubmittedAt)
		if age <= e.stalenessThreshold {
			remaining = append(remaining, change)
			continue
		}

		e.logger.Info("evicting stale change",
			"change_id", change.ID,
			"pr_number", change.PRNumber,
			"age", age,
			"threshold", e.stalenessThreshold,
		)

		_ = e.store.UpdateChangeStatus(ctx, change.ID, store.StatusRejected, fmt.Sprintf("stale: in queue for %s (threshold: %s)", age.Truncate(time.Minute), e.stalenessThreshold))
		_ = e.gh.PostComment(ctx, change.RepoOwner, change.RepoName, change.PRNumber,
			fmt.Sprintf("SubmitQueue: change evicted — in queue for %s which exceeds the staleness threshold of %s. Please rebase and resubmit.",
				age.Truncate(time.Minute), e.stalenessThreshold))
		_ = e.gh.SetCommitStatus(ctx, change.RepoOwner, change.RepoName, change.HeadSHA, github.CommitStatus{
			State:       github.StatusFailure,
			Context:     "submitqueue",
			Description: "evicted: exceeded staleness threshold",
		})
	}

	return remaining
}

func (e *PlannerEngine) rebaseChange(ctx context.Context, change *store.ChangeRecord) error {
	err := e.gh.UpdateBranch(ctx, change.RepoOwner, change.RepoName, change.PRNumber)
	if err != nil {
		return fmt.Errorf("rebase PR #%d: %w", change.PRNumber, err)
	}

	now := time.Now()
	_ = e.store.UpdateChangeRebasedAt(ctx, change.ID, now)

	pr, err := e.gh.GetPR(ctx, change.RepoOwner, change.RepoName, change.PRNumber)
	if err != nil {
		return fmt.Errorf("fetching updated PR #%d after rebase: %w", change.PRNumber, err)
	}

	_ = e.store.UpdateChangeHeadSHA(ctx, change.ID, pr.HeadSHA)
	change.HeadSHA = pr.HeadSHA
	change.LastRebasedAt = &now

	e.logger.Info("rebased change onto base branch",
		"change_id", change.ID,
		"pr_number", change.PRNumber,
		"new_head_sha", pr.HeadSHA,
	)

	return nil
}

func (e *PlannerEngine) rebuildConflictGraph(changes []*store.ChangeRecord) {
	filesByChange := make(map[string][]string, len(changes))
	for _, c := range changes {
		filesByChange[c.ID] = c.AffectedFiles
	}
	e.conflictGraph = conflict.NewConflictGraph()
	e.conflictGraph.Build(filesByChange, e.conflictAnalyzer)

	e.specGraph = speculation.NewGraph(e.conflictGraph, e.predictor)
}

func (e *PlannerEngine) updatePredictions(changes []*store.ChangeRecord) {
	for _, c := range changes {
		c.PSuccess = e.predictor.PredictSuccess(c.ID)
	}
}

func (e *PlannerEngine) buildOutcomeMap(builds []*store.BuildRecord) map[string]speculation.BuildOutcome {
	outcomes := make(map[string]speculation.BuildOutcome, len(builds))
	for _, b := range builds {
		switch b.Status {
		case store.BuildSuccess:
			outcomes[b.SpecID] = speculation.OutcomeSuccess
		case store.BuildFailure:
			outcomes[b.SpecID] = speculation.OutcomeFailure
		default:
			outcomes[b.SpecID] = speculation.OutcomePending
		}
	}
	return outcomes
}

func (e *PlannerEngine) resolveBaseSHA(changes []*store.ChangeRecord) string {
	state, err := e.store.LoadEpochState(context.Background())
	if err == nil && state.HeadSHA != "" {
		return state.HeadSHA
	}
	if len(changes) > 0 {
		return changes[0].HeadSHA
	}
	return ""
}

func (e *PlannerEngine) saveEpochState(ctx context.Context, baseSHA string) error {
	activeBuilds, err := e.store.ListActiveBuilds(ctx)
	if err != nil {
		return err
	}

	specIDs := make([]string, 0, len(activeBuilds))
	for _, b := range activeBuilds {
		specIDs = append(specIDs, b.SpecID)
	}

	return e.store.SaveEpochState(ctx, &store.EpochState{
		LastEpochAt:   time.Now(),
		HeadSHA:       baseSHA,
		ActiveSpecIDs: specIDs,
		UpdatedAt:     time.Now(),
	})
}

func extractChangeIDs(changes []*store.ChangeRecord) []string {
	ids := make([]string, len(changes))
	for i, c := range changes {
		ids[i] = c.ID
	}
	return ids
}

func countRunningBuilds(builds []*store.BuildRecord) int {
	count := 0
	for _, b := range builds {
		if b.Status == store.BuildQueued || b.Status == store.BuildRunning {
			count++
		}
	}
	return count
}

func findChangeByID(changes []*store.ChangeRecord, id string) *store.ChangeRecord {
	for _, c := range changes {
		if c.ID == id {
			return c
		}
	}
	return nil
}

func isTerminal(status store.BuildStatus) bool {
	return status == store.BuildSuccess || status == store.BuildFailure || status == store.BuildCancelled
}

func mapTCStatusToStore(tcStatus teamcity.BuildStatus) store.BuildStatus {
	switch tcStatus {
	case teamcity.BuildQueued:
		return store.BuildQueued
	case teamcity.BuildRunning:
		return store.BuildRunning
	case teamcity.BuildSuccess:
		return store.BuildSuccess
	case teamcity.BuildFailure:
		return store.BuildFailure
	case teamcity.BuildCancelled:
		return store.BuildCancelled
	default:
		return store.BuildQueued
	}
}
