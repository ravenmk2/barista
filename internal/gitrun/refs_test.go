package gitrun

import (
	"testing"

	"barista/internal/output"
)

const (
	oidA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	oidB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	oidC = "cccccccccccccccccccccccccccccccccccccccc"
	oidD = "dddddddddddddddddddddddddddddddddddddddd"
)

func TestDiffRemoteRefsNoChange(t *testing.T) {
	refs := map[string]string{"refs/remotes/origin/main": oidA}
	if got := diffRemoteRefs(refs, refs); len(got) != 0 {
		t.Errorf("no change: got %v, want empty", got)
	}
}

func TestDiffRemoteRefs(t *testing.T) {
	before := map[string]string{
		"refs/remotes/origin/main":     oidA,
		"refs/remotes/origin/stale":    oidB,
		"refs/remotes/origin/HEAD":     oidA,
		"refs/remotes/upstream/legacy": oidC,
	}
	after := map[string]string{
		"refs/remotes/origin/main":     oidD,
		"refs/remotes/origin/HEAD":     oidA,
		"refs/remotes/origin/feature":  oidB,
		"refs/remotes/upstream/legacy": oidC,
	}
	got := diffRemoteRefs(before, after)
	want := []output.RefUpdate{
		{Ref: "origin/feature", Kind: output.RefNew, New: oidB},
		{Ref: "origin/main", Kind: output.RefUpdated, Old: oidA, New: oidD},
		{Ref: "origin/stale", Kind: output.RefDeleted, Old: oidB},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d updates, want %d: %v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i] != w {
			t.Errorf("updates[%d] = %+v, want %+v", i, got[i], w)
		}
	}
}
