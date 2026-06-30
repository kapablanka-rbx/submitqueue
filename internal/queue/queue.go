package queue

import (
	"container/heap"
	"sync"
)

type ChangeQueue struct {
	mu    sync.RWMutex
	pq    PriorityQueue
	index map[string]*Change
}

func NewChangeQueue() *ChangeQueue {
	cq := &ChangeQueue{
		pq:    make(PriorityQueue, 0),
		index: make(map[string]*Change),
	}
	heap.Init(&cq.pq)
	return cq
}

func (cq *ChangeQueue) Enqueue(change *Change) {
	cq.mu.Lock()
	defer cq.mu.Unlock()

	if _, exists := cq.index[change.ID]; exists {
		return
	}

	heap.Push(&cq.pq, change)
	cq.index[change.ID] = change
}

func (cq *ChangeQueue) Dequeue(id string) *Change {
	cq.mu.Lock()
	defer cq.mu.Unlock()

	change, exists := cq.index[id]
	if !exists {
		return nil
	}

	heap.Remove(&cq.pq, change.index)
	delete(cq.index, id)
	return change
}

func (cq *ChangeQueue) Peek() *Change {
	cq.mu.RLock()
	defer cq.mu.RUnlock()

	if len(cq.pq) == 0 {
		return nil
	}
	return cq.pq[0]
}

func (cq *ChangeQueue) List() []*Change {
	cq.mu.RLock()
	defer cq.mu.RUnlock()

	result := make([]*Change, len(cq.pq))
	copy(result, cq.pq)
	return result
}

func (cq *ChangeQueue) Len() int {
	cq.mu.RLock()
	defer cq.mu.RUnlock()
	return len(cq.pq)
}

func (cq *ChangeQueue) UpdatePriority(id string, priority int) {
	cq.mu.Lock()
	defer cq.mu.Unlock()

	change, exists := cq.index[id]
	if !exists {
		return
	}

	change.Priority = priority
	heap.Fix(&cq.pq, change.index)
}
