package conflict

type Analyzer interface {
	Conflicts(aFiles, bFiles []string) bool
}

type ConflictGraph struct {
	adjacency map[string]map[string]bool
}

func NewConflictGraph() *ConflictGraph {
	return &ConflictGraph{
		adjacency: make(map[string]map[string]bool),
	}
}

func (g *ConflictGraph) Build(changes map[string][]string, analyzer Analyzer) {
	ids := make([]string, 0, len(changes))
	for id := range changes {
		ids = append(ids, id)
	}

	for i := 0; i < len(ids); i++ {
		for j := i + 1; j < len(ids); j++ {
			aID, bID := ids[i], ids[j]
			if analyzer.Conflicts(changes[aID], changes[bID]) {
				g.addEdge(aID, bID)
			}
		}
	}
}

func (g *ConflictGraph) addEdge(aID, bID string) {
	if g.adjacency[aID] == nil {
		g.adjacency[aID] = make(map[string]bool)
	}
	if g.adjacency[bID] == nil {
		g.adjacency[bID] = make(map[string]bool)
	}
	g.adjacency[aID][bID] = true
	g.adjacency[bID][aID] = true
}

func (g *ConflictGraph) Conflicts(aID, bID string) bool {
	neighbors, exists := g.adjacency[aID]
	if !exists {
		return false
	}
	return neighbors[bID]
}

func (g *ConflictGraph) IndependentGroups(changeIDs []string) [][]string {
	visited := make(map[string]bool)
	var groups [][]string

	for _, id := range changeIDs {
		if visited[id] {
			continue
		}
		group := g.bfsComponent(id, visited)
		groups = append(groups, group)
	}

	return groups
}

func (g *ConflictGraph) bfsComponent(start string, visited map[string]bool) []string {
	queue := []string{start}
	visited[start] = true
	var component []string

	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		component = append(component, current)

		for neighbor := range g.adjacency[current] {
			if !visited[neighbor] {
				visited[neighbor] = true
				queue = append(queue, neighbor)
			}
		}
	}

	return component
}

func (g *ConflictGraph) ConflictsWith(changeID string) []string {
	neighbors, exists := g.adjacency[changeID]
	if !exists {
		return nil
	}

	result := make([]string, 0, len(neighbors))
	for id := range neighbors {
		result = append(result, id)
	}
	return result
}
