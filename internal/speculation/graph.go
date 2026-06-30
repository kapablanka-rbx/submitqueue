package speculation

import (
	"container/heap"
)

type ConflictChecker interface {
	Conflicts(aID, bID string) bool
	IndependentGroups(changeIDs []string) [][]string
}

type SuccessPredictor interface {
	PredictSuccess(changeID string) float64
}

type SpeculationGraph struct {
	root      *Node
	nodes     map[string]*Node
	conflicts ConflictChecker
	predictor SuccessPredictor
}

func NewGraph(conflicts ConflictChecker, predictor SuccessPredictor) *SpeculationGraph {
	return &SpeculationGraph{
		nodes:     make(map[string]*Node),
		conflicts: conflicts,
		predictor: predictor,
	}
}

func (g *SpeculationGraph) Rebuild(changeIDs []string, baseSHA string, outcomes map[string]BuildOutcome) {
	g.nodes = make(map[string]*Node)
	g.root = nil

	groups := g.conflicts.IndependentGroups(changeIDs)

	for _, group := range groups {
		g.buildChain(group, baseSHA, outcomes, 1.0)
	}
}

func (g *SpeculationGraph) buildChain(changes []string, baseSHA string, outcomes map[string]BuildOutcome, pNeeded float64) *Node {
	if len(changes) == 0 {
		return nil
	}

	return g.buildTree(changes, 0, baseSHA, outcomes, pNeeded)
}

func (g *SpeculationGraph) buildTree(changes []string, depth int, baseSHA string, outcomes map[string]BuildOutcome, pNeeded float64) *Node {
	if depth >= len(changes) {
		return nil
	}

	included := changes[:depth+1]
	specID := ComputeSpecID(included, baseSHA)

	if outcome, known := outcomes[specID]; known {
		if outcome == OutcomeSuccess {
			return g.buildTree(changes, depth+1, baseSHA, outcomes, pNeeded)
		}
		if outcome == OutcomeFailure {
			remaining := changes[depth+1:]
			if len(remaining) == 0 {
				return nil
			}
			shifted := append([]string{}, changes[depth+1:]...)
			return g.buildTree(shifted, 0, baseSHA, outcomes, pNeeded)
		}
	}

	spec := &BuildSpec{
		ID:        specID,
		ChangeIDs: make([]string, len(included)),
		BaseSHA:   baseSHA,
		PNeeded:   pNeeded,
		Value:     float64(len(included)) * pNeeded,
		Outcome:   OutcomePending,
	}
	copy(spec.ChangeIDs, included)

	lastChange := changes[depth]
	pSuccess := g.predictor.PredictSuccess(lastChange)

	node := &Node{
		Spec:  spec,
		PPass: pSuccess,
		PFail: 1.0 - pSuccess,
	}

	g.nodes[specID] = node
	if g.root == nil {
		g.root = node
	}

	passNeeded := pNeeded * pSuccess
	node.PassEdge = g.buildTree(changes, depth+1, baseSHA, outcomes, passNeeded)

	failNeeded := pNeeded * (1.0 - pSuccess)
	if depth+1 < len(changes) {
		remaining := append([]string{}, changes[depth+1:]...)
		node.FailEdge = g.buildTree(remaining, 0, baseSHA, outcomes, failNeeded)
	}

	return node
}

func (g *SpeculationGraph) SelectBuilds(k int) []*BuildSpec {
	h := &specHeap{}
	heap.Init(h)

	for _, node := range g.nodes {
		if node.Spec.Outcome == OutcomePending {
			heap.Push(h, node.Spec)
		}
	}

	var result []*BuildSpec
	for h.Len() > 0 && len(result) < k {
		result = append(result, heap.Pop(h).(*BuildSpec))
	}
	return result
}

func (g *SpeculationGraph) Root() *Node {
	return g.root
}

func (g *SpeculationGraph) NodeByID(specID string) *Node {
	return g.nodes[specID]
}

type specHeap []*BuildSpec

func (h specHeap) Len() int            { return len(h) }
func (h specHeap) Less(i, j int) bool   { return h[i].Value > h[j].Value }
func (h specHeap) Swap(i, j int)        { h[i], h[j] = h[j], h[i] }
func (h *specHeap) Push(x any)  { *h = append(*h, x.(*BuildSpec)) }
func (h *specHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	*h = old[:n-1]
	return item
}
