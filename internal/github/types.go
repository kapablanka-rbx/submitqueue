package github

import "encoding/json"

type MergeMethod string

const (
	MergeMethodMerge  MergeMethod = "merge"
	MergeMethodSquash MergeMethod = "squash"
	MergeMethodRebase MergeMethod = "rebase"
)

type StatusState string

const (
	StatusPending StatusState = "pending"
	StatusSuccess StatusState = "success"
	StatusFailure StatusState = "failure"
	StatusError   StatusState = "error"
)

type PullRequest struct {
	Number     int
	Owner      string
	Repo       string
	HeadSHA    string
	BaseBranch string
	Author     string
	Title      string
	Labels     []string
	Mergeable  bool
}

type WebhookEvent struct {
	Type       string
	Action     string
	DeliveryID string
	PR         *PullRequest
	Raw        json.RawMessage
}

type CommitStatus struct {
	State       StatusState
	Context     string
	Description string
	TargetURL   string
}
