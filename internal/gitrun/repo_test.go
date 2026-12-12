package gitrun

import (
	"slices"
	"testing"
)

func TestGitBoolArgs(t *testing.T) {
	for _, name := range []string{"rebase", "prune"} {
		for _, tc := range []struct {
			value *bool
			want  []string
		}{
			{nil, []string{"cmd"}}, {new(true), []string{"cmd", "--" + name}}, {new(false), []string{"cmd", "--no-" + name}},
		} {
			if got := gitBoolArgs("cmd", name, tc.value); !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		}
	}
}
func TestUpstreamCounts(t *testing.T) {
	for _, tc := range []struct {
		counts string
		known  bool
		ahead  int
	}{
		{"", false, 0}, {"# branch.ab +? -?", false, 0}, {"# branch.ab +0 -1", true, 0}, {"# branch.ab +4 -0", true, 4},
	} {
		s := parsePorcelain("# branch.upstream origin/main\n" + tc.counts)
		if !s.HasUpstream || s.AheadKnown != tc.known || s.Ahead != tc.ahead {
			t.Errorf("status: %+v", s)
		}
	}
}
func TestInitialCommitRange(t *testing.T) {
	if commitRange("", "a") != "a" || commitRange("a", "b") != "a..b" {
		t.Fatal("unexpected revision range")
	}
}
