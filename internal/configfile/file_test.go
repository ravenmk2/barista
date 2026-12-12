package configfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFailedReplacementPreservesTarget(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "original")
	if err := os.Mkdir(p, 0700); err != nil {
		t.Fatal(err)
	}
	if err := Write(p, []byte("new")); err == nil {
		t.Fatal("replaced a directory")
	}
	if fi, err := os.Stat(p); err != nil || !fi.IsDir() {
		t.Fatal("lost original")
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatal("leaked temp file")
	}
}
