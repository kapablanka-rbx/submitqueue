package store

import (
	"context"
	"time"
)

type ChangeStatus string

const (
	StatusPending    ChangeStatus = "pending"
	StatusBuilding   ChangeStatus = "building"
	StatusCommitting ChangeStatus = "committing"
	StatusCommitted  ChangeStatus = "committed"
	StatusRejected   ChangeStatus = "rejected"
)

type BuildStatus string

const (
	BuildPlanned   BuildStatus = "planned"
	BuildQueued    BuildStatus = "queued"
	BuildRunning   BuildStatus = "running"
	BuildSuccess   BuildStatus = "success"
	BuildFailure   BuildStatus = "failure"
	BuildCancelled BuildStatus = "cancelled"
)

type ChangeRecord struct {
	ID              string
	PRNumber        int
	RepoOwner       string
	RepoName        string
	HeadSHA         string
	BaseBranch      string
	Author          string
	AffectedFiles   []string
	AffectedTargets []string
	SubmittedAt     time.Time
	LastRebasedAt   *time.Time
	Priority        int
	PSuccess        float64
	Features        map[string]float64
	Status          ChangeStatus
	StatusReason    string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type BuildRecord struct {
	ID          string
	SpecID      string
	ChangeIDs   []string
	BaseSHA     string
	TCBuildID   string
	Status      BuildStatus
	Value       float64
	PNeeded     float64
	TriggeredAt *time.Time
	CompletedAt *time.Time
	CreatedAt   time.Time
}

type EpochState struct {
	LastEpochAt   time.Time
	HeadSHA       string
	ActiveSpecIDs []string
	UpdatedAt     time.Time
}

type HistoricalOutcome struct {
	ChangeID  string
	Author    string
	Success   bool
	Duration  time.Duration
	MergedAt  time.Time
	Features  map[string]float64
}

type Store interface {
	EnqueueChange(ctx context.Context, rec *ChangeRecord) error
	DequeueChange(ctx context.Context, id string, reason string) error
	GetChange(ctx context.Context, id string) (*ChangeRecord, error)
	ListPendingChanges(ctx context.Context) ([]*ChangeRecord, error)
	UpdateChangeStatus(ctx context.Context, id string, status ChangeStatus, reason string) error
	UpdateChangeRebasedAt(ctx context.Context, id string, rebasedAt time.Time) error
	UpdateChangeHeadSHA(ctx context.Context, id string, sha string) error

	UpsertBuild(ctx context.Context, rec *BuildRecord) error
	GetBuild(ctx context.Context, specID string) (*BuildRecord, error)
	GetBuildByTCID(ctx context.Context, tcBuildID string) (*BuildRecord, error)
	ListActiveBuilds(ctx context.Context) ([]*BuildRecord, error)
	UpdateBuildStatus(ctx context.Context, specID string, status BuildStatus) error
	UpdateBuildTCID(ctx context.Context, specID, tcBuildID string) error

	RecordMergeOutcome(ctx context.Context, changeID string, success bool, duration time.Duration) error
	GetHistoricalOutcomes(ctx context.Context, limit int) ([]*HistoricalOutcome, error)
	GetAuthorSuccessRate(ctx context.Context, author string) (float64, int, error)

	SaveEpochState(ctx context.Context, state *EpochState) error
	LoadEpochState(ctx context.Context) (*EpochState, error)

	SaveWebhookEvent(ctx context.Context, eventType, deliveryID string, payload []byte) error
	MarkWebhookProcessed(ctx context.Context, deliveryID string) error

	RunMigrations(ctx context.Context) error
	Close() error
}
