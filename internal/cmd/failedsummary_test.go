package cmd

import (
	"errors"
	"testing"

	"github.com/nao1215/gup/internal/goutil"
)

func Test_failedSummary(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	ok := func(name string) updateResult { return updateResult{pkg: goutil.Package{Name: name}} }
	bad := func(name string) updateResult { return updateResult{pkg: goutil.Package{Name: name}, err: boom} }

	tests := []struct {
		name    string
		results []updateResult
		want    string
	}{
		{name: "empty", results: nil, want: ""},
		{name: "single failure", results: []updateResult{bad("a")}, want: ""},
		{name: "no failure", results: []updateResult{ok("a"), ok("b")}, want: ""},
		{name: "input order", results: []updateResult{bad("c"), ok("a"), bad("b")}, want: "2 of 3 failed: c, b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := failedSummary(tt.results); got != tt.want {
				t.Errorf("failedSummary() = %q, want %q", got, tt.want)
			}
		})
	}
}
