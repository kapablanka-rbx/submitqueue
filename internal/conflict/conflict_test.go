package conflict

import (
	"sort"
	"testing"
)

func TestFileOverlapAnalyzer(t *testing.T) {
	tests := []struct {
		name     string
		depth    int
		aFiles   []string
		bFiles   []string
		wantConf bool
	}{
		{
			name:     "same file conflicts",
			depth:    2,
			aFiles:   []string{"src/engine/render.cpp"},
			bFiles:   []string{"src/engine/render.cpp", "src/engine/physics.cpp"},
			wantConf: true,
		},
		{
			name:     "same directory prefix at depth 2 conflicts",
			depth:    2,
			aFiles:   []string{"src/engine/render.cpp"},
			bFiles:   []string{"src/engine/physics.cpp"},
			wantConf: true,
		},
		{
			name:     "completely different paths no conflict",
			depth:    2,
			aFiles:   []string{"src/engine/render.cpp"},
			bFiles:   []string{"lib/network/tcp.go"},
			wantConf: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			analyzer := NewFileOverlapAnalyzer(tt.depth)
			got := analyzer.Conflicts(tt.aFiles, tt.bFiles)
			if got != tt.wantConf {
				t.Errorf("Conflicts() = %v, want %v", got, tt.wantConf)
			}
		})
	}
}

func TestIndependentGroups(t *testing.T) {
	tests := []struct {
		name       string
		changes    map[string][]string
		changeIDs  []string
		wantGroups int
	}{
		{
			name: "two independent pairs",
			changes: map[string][]string{
				"A": {"src/engine/render.cpp"},
				"B": {"src/engine/physics.cpp"},
				"C": {"lib/network/tcp.go"},
				"D": {"lib/network/udp.go"},
			},
			changeIDs:  []string{"A", "B", "C", "D"},
			wantGroups: 2,
		},
		{
			name: "connected chain all in one group",
			changes: map[string][]string{
				"A": {"src/engine/render.cpp"},
				"B": {"src/engine/physics.cpp", "lib/core/math.cpp"},
				"C": {"lib/core/vec3.cpp"},
			},
			changeIDs:  []string{"A", "B", "C"},
			wantGroups: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			analyzer := NewFileOverlapAnalyzer(2)
			graph := NewConflictGraph()
			graph.Build(tt.changes, analyzer)

			groups := graph.IndependentGroups(tt.changeIDs)
			if len(groups) != tt.wantGroups {
				t.Errorf("IndependentGroups() returned %d groups, want %d", len(groups), tt.wantGroups)
			}

			allIDs := make(map[string]bool)
			for _, group := range groups {
				for _, id := range group {
					if allIDs[id] {
						t.Errorf("change %s appears in multiple groups", id)
					}
					allIDs[id] = true
				}
			}
			for _, id := range tt.changeIDs {
				if !allIDs[id] {
					t.Errorf("change %s missing from groups", id)
				}
			}
		})
	}
}

func TestConflictsWith(t *testing.T) {
	analyzer := NewFileOverlapAnalyzer(2)
	graph := NewConflictGraph()
	changes := map[string][]string{
		"A": {"src/engine/render.cpp"},
		"B": {"src/engine/physics.cpp"},
		"C": {"lib/network/tcp.go"},
	}
	graph.Build(changes, analyzer)

	conflicts := graph.ConflictsWith("A")
	sort.Strings(conflicts)

	if len(conflicts) != 1 || conflicts[0] != "B" {
		t.Errorf("ConflictsWith(A) = %v, want [B]", conflicts)
	}

	conflicts = graph.ConflictsWith("C")
	if len(conflicts) != 0 {
		t.Errorf("ConflictsWith(C) = %v, want []", conflicts)
	}
}
