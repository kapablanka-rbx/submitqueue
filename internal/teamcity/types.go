package teamcity

import "time"

type BuildStatus int

const (
	BuildQueued BuildStatus = iota
	BuildRunning
	BuildSuccess
	BuildFailure
	BuildCancelled
)

type TriggerRequest struct {
	BuildTypeID string
	BranchName  string
	Properties  map[string]string
	Comment     string
}

type Build struct {
	ID          string
	BuildTypeID string
	Status      BuildStatus
	Number      string
	StartDate   *time.Time
	FinishDate  *time.Time
	BranchName  string
	WebURL      string
}

type QueuedBuild struct {
	ID          string
	BuildTypeID string
	WebURL      string
}
