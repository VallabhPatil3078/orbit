package runner

import (
	"testing"

	"github.com/VallabhPatil3078/orbit/pkg/graph"
)

func TestSkips_SkipLogic(t *testing.T) {
	nodeA := &graph.Node{
		Name:         "A",
		Command:      "echo A",
		TriggerPaths: []string{"src/**"},
	}

	nodeB := &graph.Node{
		Name:      "B",
		Command:   "echo B",
		DependsOn: []string{"A"},
	}

	nodeC := &graph.Node{
		Name:         "C",
		Command:      "echo C",
		DependsOn:    []string{"A"},
		TriggerPaths: []string{"test/**"},
	}

	tiers := [][]*graph.Node{{nodeA}, {nodeB, nodeC}}

	tests := []struct {
		name         string
		changedFiles []string
		expectedSkip map[string]bool
	}{
		{
			name:         "Change in src (A runs, B runs due to dependency, C skips due to own filter)",
			changedFiles: []string{"src/main.go"},
			expectedSkip: map[string]bool{"A": false, "B": false, "C": true},
		},
		{
			name:         "Change in test (A skips, B skips due to cascade, C runs due to own filter)",
			changedFiles: []string{"test/main_test.go"},
			expectedSkip: map[string]bool{"A": true, "B": true, "C": false},
		},
		{
			name:         "Change in unmonitored path (All skip)",
			changedFiles: []string{"docs/readme.md"},
			expectedSkip: map[string]bool{"A": true, "B": true, "C": true},
		},
		{
			name:         "Change in both src and test (All run)",
			changedFiles: []string{"src/main.go", "test/main_test.go"},
			expectedSkip: map[string]bool{"A": false, "B": false, "C": false},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			skips, err := Skips(tiers, tc.changedFiles)
			if err != nil {
				t.Fatal(err)
			}
			for task, want := range tc.expectedSkip {
				if skips[task] != want {
					t.Errorf("skip[%s] = %v, want %v", task, skips[task], want)
				}
			}
		})
	}
}

func TestSkips_MultiParentSkip(t *testing.T) {
	nodeX := &graph.Node{Name: "X", Command: "echo X", TriggerPaths: []string{"**/*.go"}}
	nodeY := &graph.Node{Name: "Y", Command: "echo Y", TriggerPaths: []string{"**/*.md"}}
	nodeChild := &graph.Node{Name: "Child", Command: "echo Child", DependsOn: []string{"X", "Y"}}

	tiers := [][]*graph.Node{{nodeX, nodeY}, {nodeChild}}

	t.Run("Only X runs", func(t *testing.T) {
		skips, _ := Skips(tiers, []string{"main.go"})

		if skips["Child"] {
			t.Errorf("Child should not skip when one parent (X) runs")
		}
	})

	t.Run("Both X and Y skip", func(t *testing.T) {
		skips, _ := Skips(tiers, []string{"unrelated.txt"})

		if !skips["Child"] {
			t.Errorf("Child should skip when all parents skip")
		}
	})
}

func TestSkips_BothFilters(t *testing.T) {
	nodeA := &graph.Node{Name: "A", Command: "echo A", TriggerPaths: []string{"**/*.go"}, IgnorePaths: []string{"vendor/**"}}
	tiers := [][]*graph.Node{{nodeA}}

	t.Run("Trigger but ignored", func(t *testing.T) {
		skips, _ := Skips(tiers, []string{"vendor/main.go"})

		if !skips["A"] {
			t.Errorf("Task should skip if file is ignored")
		}
	})

	t.Run("Trigger not ignored", func(t *testing.T) {
		skips, _ := Skips(tiers, []string{"src/main.go"})

		if skips["A"] {
			t.Errorf("Task should run if file is triggered and not ignored")
		}
	})
}

func TestSkips_InvalidPattern(t *testing.T) {
	n := &graph.Node{Name: "A", Command: "echo A", TriggerPaths: []string{"src/["}}
	if _, err := Skips([][]*graph.Node{{n}}, []string{"src/a"}); err == nil {
		t.Error("expected an error for an invalid pattern")
	}
}
