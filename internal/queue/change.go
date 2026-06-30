package queue

import (
	"container/heap"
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

type Change struct {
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
	Priority        int
	PSuccess        float64
	Features        map[string]float64
	Status          ChangeStatus
	StatusReason    string

	index int
}

type PriorityQueue []*Change

func (pq PriorityQueue) Len() int { return len(pq) }

func (pq PriorityQueue) Less(i, j int) bool {
	if pq[i].Priority != pq[j].Priority {
		return pq[i].Priority < pq[j].Priority
	}
	return pq[i].SubmittedAt.Before(pq[j].SubmittedAt)
}

func (pq PriorityQueue) Swap(i, j int) {
	pq[i], pq[j] = pq[j], pq[i]
	pq[i].index = i
	pq[j].index = j
}

func (pq *PriorityQueue) Push(x any) {
	n := len(*pq)
	item := x.(*Change)
	item.index = n
	*pq = append(*pq, item)
}

func (pq *PriorityQueue) Pop() any {
	old := *pq
	n := len(old)
	item := old[n-1]
	old[n-1] = nil
	item.index = -1
	*pq = old[:n-1]
	return item
}

var _ heap.Interface = (*PriorityQueue)(nil)
