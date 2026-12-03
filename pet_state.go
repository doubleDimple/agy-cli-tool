package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	petDoneTime = 6 * time.Second
	petKeepTime = 7 * 24 * time.Hour
)

type turnUsage struct {
	Input, Output *int64
}

// Only numerical readings, a phase and timestamps are written to disk.
type petRecord struct {
	Seen      int64
	Phase     string
	Last      turnUsage
	Base      turnUsage
	Delta     turnUsage
	DoneUntil int64
}

func petActivity(s hudState) string {
	if s.State == "idle" && (s.BackgroundTasks > 0 || s.RunningAgents > 0) {
		return "working"
	}
	return s.State
}

func petBusy(s hudState) bool {
	switch petActivity(s) {
	case "working", "thinking", "tool_use", "reviewing", "planning":
		return true
	}
	return s.Confirm
}

func tokenDifference(base, end *int64) *int64 {
	if base == nil || end == nil || *base < 0 || *end < *base {
		return nil
	}
	n := *end - *base
	return &n
}

// A counter reset mid-turn invalidates that direction even if the total
// subsequently grows past the old baseline. A missing intermediate sample
// does not discard a measured baseline.
func observeCounter(base, previous **int64, current *int64) {
	if current == nil {
		return
	}
	if *previous != nil && *current < **previous {
		*base = nil
	}
	*previous = current
}

func (r *petRecord) advance(s hudState, now time.Time) {
	if now.UnixNano() < r.Seen {
		return
	}
	r.Seen = now.UnixNano()
	current := turnUsage{s.Input, s.Output}
	switch {
	case s.State == "error" || s.State == "cancelled" || s.State == "canceled" || s.State == "stopped":
		*r = petRecord{Seen: r.Seen, Phase: "failed", Last: current}
	case petBusy(s):
		if r.Phase == "failed" {
			// Wait for idle after a failure before arming another completion.
			return
		}
		if r.Phase != "busy" {
			r.Base = r.Last
			r.Delta, r.DoneUntil = turnUsage{}, 0
			r.Phase = "busy"
		}
		observeCounter(&r.Base.Input, &r.Last.Input, s.Input)
		observeCounter(&r.Base.Output, &r.Last.Output, s.Output)
	case petActivity(s) == "idle":
		completed := r.Phase == "busy"
		if completed {
			r.DoneUntil = now.Add(petDoneTime).Unix()
		}
		if r.DoneUntil != 0 {
			// Some hosts deliver final counters just after the first idle
			// callback. Keep the last measured receipt for the detail panel
			// without extending its popup or replacing a count with a gap.
			observeCounter(&r.Base.Input, &r.Last.Input, s.Input)
			observeCounter(&r.Base.Output, &r.Last.Output, s.Output)
			if s.Input != nil {
				r.Delta.Input = tokenDifference(r.Base.Input, s.Input)
			}
			if s.Output != nil {
				r.Delta.Output = tokenDifference(r.Base.Output, s.Output)
			}
		}
		if completed || r.DoneUntil == 0 {
			r.Last = current
		}
		r.Phase = "idle"
	case s.State == "initializing" || s.State == "authenticating":
		*r = petRecord{Seen: r.Seen, Last: current}
	}
}

func petTerminal() string {
	// Native hooks are connected to pipes on stdin and stdout.
	var fields []string
	for _, key := range []string{"SSH_TTY", "TMUX_PANE", "STY", "WINDOW", "TERM_SESSION_ID", "ITERM_SESSION_ID", "KITTY_WINDOW_ID", "WEZTERM_PANE"} {
		if value := os.Getenv(key); value != "" {
			fields = append(fields, key+"="+value)
		}
	}
	if len(fields) > 0 {
		return strings.Join(fields, "\x00")
	}
	// Local terminals normally give each login shell its own POSIX session.
	// Unlike the direct parent PID this survives intermediate sh -c wrappers.
	sid, _, errno := syscall.Syscall(syscall.SYS_GETSID, 0, 0, 0)
	if errno == 0 {
		return fmt.Sprintf("sid:%d", sid)
	}
	return "pid:" + strconv.Itoa(os.Getppid())
}

func petFile(dir, terminal, conversation string) string {
	key := sha256.Sum256([]byte(terminal + "\x00" + conversation))
	return filepath.Join(dir, hex.EncodeToString(key[:])+".json")
}

func readPetRecord(path string, now time.Time, ttl time.Duration) (petRecord, error) {
	var r petRecord
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	if json.Unmarshal(data, &r) != nil || r.Seen < now.Add(-ttl).UnixNano() {
		return petRecord{}, nil
	}
	return r, nil
}

// Run under the directory lock at most once a day. Atomic writers and the
// sweeper share this lock so a live session cannot be removed while updating.
func sweepPetRecords(dir string, now time.Time) {
	marker := filepath.Join(dir, ".swept")
	if info, err := os.Stat(marker); err == nil && now.Sub(info.ModTime()) < 24*time.Hour {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		if info, err := entry.Info(); err == nil && now.Sub(info.ModTime()) > petKeepTime {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
	if os.WriteFile(marker, nil, 0600) == nil {
		_ = os.Chtimes(marker, now, now)
	}
}

func trackPet(s *hudState, now time.Time) error {
	if dir := os.Getenv(liveDirEnv); dir != "" {
		return trackPetIn(filepath.Join(dir, "turns"), dir, s, now)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	return trackPetIn(filepath.Join(cache, "agy-orbit-hud", "turns"), petTerminal(), s, now)
}

func trackPetIn(dir, terminal string, s *hudState, now time.Time) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	lock, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	// A crashed writer releases its kernel lock automatically. Keep the UI
	// responsive if the cache filesystem has a slow writer.
	deadline := time.Now().Add(120 * time.Millisecond)
	for {
		err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) || !time.Now().Before(deadline) {
			return err
		}
		time.Sleep(3 * time.Millisecond)
	}
	sweepPetRecords(dir, now)
	path := petFile(dir, terminal, s.ConversationID)
	record, err := readPetRecord(path, now, petKeepTime)
	if err != nil {
		return err
	}
	// Before the first conversation starts, the CLI may send an idle baseline
	// without either ID. Consume it once in this terminal, never in another tab.
	var pending string
	if s.ConversationID != "" {
		pending = petFile(dir, terminal, "")
		if record.Seen == 0 {
			record, err = readPetRecord(pending, now, 10*time.Minute)
			if err != nil {
				return err
			}
		}
	}
	record.advance(*s, now)
	s.TurnInput, s.TurnOutput = record.Delta.Input, record.Delta.Output
	if petActivity(*s) == "idle" && !s.Confirm && now.Unix() < record.DoneUntil {
		s.DoneUntil = record.DoneUntil
	} else {
		s.DoneUntil = 0
	}
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if err := writeAtomic(path, data, 0600); err != nil {
		return err
	}
	if pending != "" {
		_ = os.Remove(pending)
	}
	return nil
}
