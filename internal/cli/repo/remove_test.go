package repocli

import (
	"os"
	"path/filepath"
	"testing"

	"barista/internal/workspace"
)

func TestCheckDeletePath(t *testing.T) {
	base := t.TempDir()
	for _, p := range []string{"repo", "sibling", "repo/inner"} {
		if err := os.MkdirAll(filepath.Join(base, p), 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		target, other string
		safe          bool
	}{
		{".", "sibling", false}, {"repo", "repo", false}, {"repo", "repo/inner", false}, {"repo", "repo/missing", false}, {"repo", "sibling", true}, {"repo/inner", "repo", true},
	} {
		entry := workspace.Repo{Name: "target", Path: tc.target}
		ws := &workspace.Workspace{Root: base, Repos: &workspace.ReposFile{Repos: []workspace.Repo{entry, {Name: "other", Path: tc.other}}}}
		if err := checkDeletePath(ws, entry); (err == nil) != tc.safe {
			t.Errorf("%+v: %v", tc, err)
		}
	}
}
