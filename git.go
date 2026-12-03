package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type gitSnapshot struct {
	Branch string
	Dirty  bool
}

func completeGitState(s *hudState) {
	if s.Workspace == "" || (s.VCSType != "" && s.VCSType != "git") ||
		(s.Branch != "" && s.GitDirtyKnown) {
		return
	}
	info := workspaceGit(s.Workspace)
	if s.Branch == "" {
		s.Branch = info.Branch
	}
	if !s.GitDirtyKnown && info.Branch != "" {
		s.Dirty = info.Dirty
	}
}

func workspaceGit(dir string) gitSnapshot {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return gitSnapshot{}
	}
	// The host starts a new process on every update. A short per-worktree
	// cache avoids walking the working tree for every frame.
	cache, err := os.UserCacheDir()
	path := ""
	if err == nil {
		key := fmt.Sprintf("%x.json", sha256.Sum256([]byte(dir)))
		path = filepath.Join(cache, "agy-hud", "git", key)
		if st, err := os.Stat(path); err == nil && time.Since(st.ModTime()) >= 0 &&
			time.Since(st.ModTime()) < 2*time.Second && st.Size() < 16384 {
			var info gitSnapshot
			b, err := os.ReadFile(path)
			if err == nil && json.Unmarshal(b, &info) == nil {
				return info
			}
		}
	}
	info := queryGit(dir)
	if path != "" {
		writeGitCache(path, info)
	}
	return info
}

func writeGitCache(path string, info gitSnapshot) {
	dir := filepath.Dir(path)
	if os.MkdirAll(dir, 0700) != nil {
		return
	}
	f, err := os.CreateTemp(dir, ".git-*")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(info)
	if closeErr := f.Close(); err == nil && closeErr == nil {
		_ = os.Rename(f.Name(), path)
	}
}

// Git may report many thousands of filenames. The header and first changed
// entry suffice; drain and discard the rest without retaining paths.
type gitHeader struct{ buf bytes.Buffer }

func (b *gitHeader) Write(p []byte) (int, error) {
	const maxHeader = 16384
	n := len(p)
	if remaining := maxHeader - b.buf.Len(); len(p) > remaining {
		p = p[:remaining]
	}
	_, err := b.buf.Write(p)
	return n, err
}

func queryGit(dir string) gitSnapshot {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "--no-optional-locks", "-C", dir, "-c", "core.fsmonitor=false",
		"status", "--porcelain=v2", "--branch", "--no-ahead-behind", "--untracked-files=normal", "-z")
	var buf gitHeader
	cmd.Stdout = &buf
	if err := cmd.Run(); err != nil {
		return gitSnapshot{}
	}
	var info gitSnapshot
	var oid string
	for _, record := range strings.Split(buf.buf.String(), "\x00") {
		switch {
		case strings.HasPrefix(record, "# branch.oid "):
			oid = strings.TrimPrefix(record, "# branch.oid ")
		case strings.HasPrefix(record, "# branch.head "):
			info.Branch = strings.TrimPrefix(record, "# branch.head ")
		case len(record) > 0 && record[0] != '#':
			info.Dirty = true
		}
	}
	if info.Branch == "(detached)" && len(oid) >= 7 {
		info.Branch = oid[:7]
	}
	return info
}
