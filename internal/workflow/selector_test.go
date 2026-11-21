package workflow

import (
	"slices"
	"testing"
)

func TestSelectScopeAndRiskIndependently(t *testing.T) {
	for _, tc := range []struct {
		prompt, path, posture string
		phases                []Phase
	}{
		{"Add a feature", "", "standard", []Phase{Align, Spec, Tickets, Implement, Review, QA}},
		{"Investigate unclear behavior", "", "standard", []Phase{Investigation, Align, Implement, Review}},
		{"Fix typo", "db/migrations/01.sql", "controlled", []Phase{Implement}},
	} {
		t.Run(tc.prompt, func(t *testing.T) {
			d := Select(tc.prompt, "", tc.path, "auto", nil)
			var phases []Phase
			for _, p := range d.Phases {
				phases = append(phases, p.Phase)
			}
			if d.Posture != tc.posture || !slices.Equal(phases, tc.phases) {
				t.Fatalf("unexpected selection: %+v", d)
			}
		})
	}
}
