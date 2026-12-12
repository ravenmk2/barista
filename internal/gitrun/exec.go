package gitrun

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"
)

func run(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.WaitDelay = 2 * time.Second
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(strings.ReplaceAll(stderr.String(), "\r", ""))
		if len(msg) > 1500 {
			msg = "..." + msg[len(msg)-1500:]
		}
		if msg == "" {
			msg = err.Error()
		}
		return stdout.String(), errors.New(msg)
	}
	return stdout.String(), nil
}

func refExists(ctx context.Context, dir, ref string) bool {
	_, err := run(ctx, dir, "show-ref", "--verify", "--quiet", ref)
	return err == nil
}

func isGitRepo(ctx context.Context, dir string) bool {
	out, err := run(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return false
	}
	root, err := os.Stat(strings.TrimRight(out, "\r\n"))
	if err != nil {
		return false
	}
	target, err := os.Stat(dir)
	return err == nil && os.SameFile(root, target)
}

// IsGitRepo reports whether dir is the root of a git work tree.
func IsGitRepo(ctx context.Context, dir string) bool {
	return isGitRepo(ctx, dir)
}

// OriginURL returns the fetch URL of the origin remote.
func OriginURL(ctx context.Context, dir string) (string, error) {
	out, err := run(ctx, dir, "remote", "get-url", "origin")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func currentBranch(ctx context.Context, dir string) string {
	out, err := run(ctx, dir, "branch", "--show-current")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}
