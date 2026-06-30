package speculation

import (
	"testing"
)

type mockConflictChecker struct {
	conflictPairs map[[2]string]bool
	groups        [][]string
}

func (m *mockConflictChecker) Conflicts(aID, bID string) bool {
	if m.conflictPairs[[2]string{aID, bID}] {
		return true
	}
	return m.conflictPairs[[2]string{bID, aID}]
}

func (m *mockConflictChecker) IndependentGroups(changeIDs []string) [][]string {
	if m.groups != nil {
		return m.groups
	}
	return [][]string{changeIDs}
}

type mockPredictor struct {
	predictions map[string]float64
}

func (m *mockPredictor) PredictSuccess(changeID string) float64 {
	if p, ok := m.predictions[changeID]; ok {
		return p
	}
	return 0.8
}

func TestThreeConflictingChanges(t *testing.T) {
	conflicts := &mockConflictChecker{
		conflictPairs: map[[2]string]bool{
			{"C1", "C2"}: true,
			{"C1", "C3"}: true,
			{"C2", "C3"}: true,
		},
	}
	predictor := &mockPredictor{
		predictions: map[string]float64{
			"C1": 0.8,
			"C2": 0.8,
			"C3": 0.8,
		},
	}

	graph := NewGraph(conflicts, predictor)
	graph.Rebuild([]string{"C1", "C2", "C3"}, "abc123", nil)

	subtests := []struct {
		name       string
		changeIDs  []string
		wantPNeed  float64
		tolerance  float64
	}{
		{
			name:      "root is B1 (just C1)",
			changeIDs: []string{"C1"},
			wantPNeed: 1.0,
			tolerance: 0.001,
		},
		{
			name:      "B1.2 includes C1+C2 with P_needed=0.8",
			changeIDs: []string{"C1", "C2"},
			wantPNeed: 0.8,
			tolerance: 0.001,
		},
		{
			name:      "B2 is C2 alone with P_needed=0.2",
			changeIDs: []string{"C2"},
			wantPNeed: 0.2,
			tolerance: 0.001,
		},
		{
			name:      "B1.2.3 includes C1+C2+C3 with P_needed=0.64",
			changeIDs: []string{"C1", "C2", "C3"},
			wantPNeed: 0.64,
			tolerance: 0.001,
		},
	}

	for _, tc := range subtests {
		t.Run(tc.name, func(t *testing.T) {
			specID := ComputeSpecID(tc.changeIDs, "abc123")
			node := graph.NodeByID(specID)
			if node == nil {
				t.Fatalf("expected node with changes %v to exist", tc.changeIDs)
			}
			if diff := node.Spec.PNeeded - tc.wantPNeed; diff > tc.tolerance || diff < -tc.tolerance {
				t.Errorf("P_needed = %f, want %f (diff %f)", node.Spec.PNeeded, tc.wantPNeed, diff)
			}
		})
	}

	t.Run("SelectBuilds returns sorted by value desc", func(t *testing.T) {
		builds := graph.SelectBuilds(3)
		if len(builds) < 3 {
			t.Fatalf("expected at least 3 builds, got %d", len(builds))
		}
		for i := 1; i < len(builds); i++ {
			if builds[i].Value > builds[i-1].Value {
				t.Errorf("builds not sorted: builds[%d].Value=%f > builds[%d].Value=%f",
					i, builds[i].Value, i-1, builds[i-1].Value)
			}
		}
	})
}

func TestIndependentGroups(t *testing.T) {
	conflicts := &mockConflictChecker{
		conflictPairs: map[[2]string]bool{
			{"C1", "C3"}: true,
			{"C2", "C3"}: true,
		},
		groups: [][]string{{"C1"}, {"C2"}, {"C3"}},
	}
	predictor := &mockPredictor{
		predictions: map[string]float64{
			"C1": 0.9,
			"C2": 0.9,
			"C3": 0.9,
		},
	}

	graph := NewGraph(conflicts, predictor)
	graph.Rebuild([]string{"C1", "C2", "C3"}, "base1", nil)

	t.Run("C1 and C2 are in separate groups", func(t *testing.T) {
		c1ID := ComputeSpecID([]string{"C1"}, "base1")
		c2ID := ComputeSpecID([]string{"C2"}, "base1")

		c1Node := graph.NodeByID(c1ID)
		c2Node := graph.NodeByID(c2ID)

		if c1Node == nil {
			t.Fatal("expected C1 node to exist")
		}
		if c2Node == nil {
			t.Fatal("expected C2 node to exist")
		}
	})

	t.Run("C1 and C2 can commit in parallel as separate subtrees", func(t *testing.T) {
		c1ID := ComputeSpecID([]string{"C1"}, "base1")
		c2ID := ComputeSpecID([]string{"C2"}, "base1")

		c1Node := graph.NodeByID(c1ID)
		c2Node := graph.NodeByID(c2ID)

		if c1Node.PassEdge == c2Node || c1Node.FailEdge == c2Node {
			t.Error("C1 and C2 should not be in the same chain")
		}
	})

	t.Run("C3 has its own speculation node", func(t *testing.T) {
		c3ID := ComputeSpecID([]string{"C3"}, "base1")
		c3Node := graph.NodeByID(c3ID)
		if c3Node == nil {
			t.Fatal("expected C3 node to exist in its own group")
		}
	})
}

func TestKnownOutcomePruning(t *testing.T) {
	conflicts := &mockConflictChecker{
		conflictPairs: map[[2]string]bool{
			{"C1", "C2"}: true,
			{"C1", "C3"}: true,
			{"C2", "C3"}: true,
		},
	}
	predictor := &mockPredictor{
		predictions: map[string]float64{
			"C1": 0.8,
			"C2": 0.8,
			"C3": 0.8,
		},
	}

	c1SpecID := ComputeSpecID([]string{"C1"}, "abc123")
	outcomes := map[string]BuildOutcome{
		c1SpecID: OutcomeSuccess,
	}

	graph := NewGraph(conflicts, predictor)
	graph.Rebuild([]string{"C1", "C2", "C3"}, "abc123", outcomes)

	t.Run("C1 alone is pruned since outcome is known", func(t *testing.T) {
		node := graph.NodeByID(c1SpecID)
		if node != nil {
			t.Error("expected C1-alone node to be pruned (outcome already known)")
		}
	})

	t.Run("pass-path builds exist after C1 success", func(t *testing.T) {
		passID := ComputeSpecID([]string{"C1", "C2"}, "abc123")
		passNode := graph.NodeByID(passID)
		if passNode == nil {
			t.Fatal("expected C1+C2 build to exist on pass path")
		}
	})

	t.Run("fail-path build for C2 alone does not exist", func(t *testing.T) {
		failID := ComputeSpecID([]string{"C2"}, "abc123")
		failNode := graph.NodeByID(failID)
		if failNode != nil {
			t.Error("expected C2-alone (fail path) to be pruned since C1 already passed")
		}
	})
}
