package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestConcurrentUpdates(t *testing.T) {
	root := t.TempDir()
	writeReposFile(t, root, "{}")
	path := filepath.Join(root, ".barista", "properties.json")
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() {
			name := fmt.Sprint(i)
			if _, _, err := AddRepo(root, name, "https://example.org/"+name, "", nil); err != nil {
				t.Error(err)
			}
			if err := SetProperty(path, name, name); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	ws, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(ws.Repos.Repos) != 16 || len(ws.Props) != 16 {
		t.Fatalf("lost updates: %d repos, %d properties", len(ws.Repos.Repos), len(ws.Props))
	}
}

func TestRejectNull(t *testing.T) {
	root := t.TempDir()
	writeReposFile(t, root, "null")
	if _, err := Load(root); err == nil {
		t.Fatal("accepted null repos")
	}
	if _, _, err := AddRepo(root, "a", "https://example.org/a", "", nil); err == nil {
		t.Fatal("mutated null repos")
	}
	p := filepath.Join(root, ".barista", "properties.json")
	if err := os.WriteFile(p, []byte("null"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadProperties(p); err == nil {
		t.Fatal("accepted null properties")
	}
	if err := SetProperty(p, "a", "b"); err == nil {
		t.Fatal("mutated null properties")
	}
}
