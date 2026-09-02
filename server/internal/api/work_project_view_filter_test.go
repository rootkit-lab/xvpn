package api

import "testing"

func TestWorkItemMatchesFilter(t *testing.T) {
	labels := []string{"area/suite", "phase/active", "type/epic"}

	tests := []struct {
		filter string
		want   bool
	}{
		{"", true},
		{"label:phase/active", true},
		{"label:phase/shipped", false},
		{"label:phase/active OR label:phase/in-review", true},
		{"label:phase/shipped OR label:phase/in-review", false},
		{"label:area", true},
		{"label:area/suite", true},
		{"-label:phase/shipped", true},
		{"-label:phase/active", false},
	}
	for _, tc := range tests {
		if got := workItemMatchesFilter(labels, tc.filter); got != tc.want {
			t.Errorf("filter %q: got %v want %v", tc.filter, got, tc.want)
		}
	}
}
