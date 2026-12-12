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

func TestCheckDeleteLinks(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skip(err)
	}
	entry := workspace.Repo{Name: "app", Path: "link"}
	ws := &workspace.Workspace{Root: root, Repos: &workspace.ReposFile{Repos: []workspace.Repo{entry}}}
	if err := checkDeletePath(ws, entry); err == nil {
		t.Fatal("allowed out-of-workspace link")
	}
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(sub, "link")); err != nil {
		t.Fatal(err)
	}
	entry.Path = "sub"
	ws.Repos.Repos = []workspace.Repo{entry, {Name: "nested", Path: "sub/link"}}
	if err := checkDeletePath(ws, entry); err == nil {
		t.Fatal("allowed removal of nested link")
	}
}
