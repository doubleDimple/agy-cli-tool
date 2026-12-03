package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestGitWorktreeAndDetachedHead(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	dir := t.TempDir()
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, out)
		}
	}
	git("init", "-q")
	git("symbolic-ref", "HEAD", "refs/heads/fixture")
	if info := queryGit(dir); info.Branch != "fixture" || info.Dirty {
		t.Fatalf("empty branch: %+v", info)
	}
	if err := os.WriteFile(filepath.Join(dir, "new file.txt"), []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	if info := queryGit(dir); info.Branch != "fixture" || !info.Dirty {
		t.Fatalf("untracked file: %+v", info)
	}
	git("add", ".")
	git("-c", "commit.gpgSign=false", "-c", "user.name=Test", "-c", "user.email=fixture@example.invalid",
		"-c", "core.hooksPath="+t.TempDir(), "commit", "-qm", "fixture")
	linked := filepath.Join(t.TempDir(), "linked")
	git("worktree", "add", "--detach", linked, "HEAD")
	if info := queryGit(linked); len(info.Branch) != 7 || info.Dirty {
		t.Fatalf("detached linked worktree: %+v", info)
	}
}
