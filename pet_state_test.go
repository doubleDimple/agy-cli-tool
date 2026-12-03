package main

import (
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func petCount(n int64) *int64 { return &n }

func TestPetRoundLifecycle(t *testing.T) {
	dir := t.TempDir()
	observe := func(step int, s hudState) hudState {
		t.Helper()
		now := snapshotTime.Add(time.Duration(step) * time.Second)
		if err := trackPetIn(dir, "terminal-a", &s, now); err != nil {
			t.Fatal(err)
		}
		return s
	}
	observe(0, hudState{State: "idle", Input: petCount(300), Output: petCount(150)})
	s := hudState{ConversationID: "test-id", State: "working", Input: petCount(340), Output: petCount(175)}
	observe(1, s)
	s.State, s.Confirm = "idle", true
	if observe(2, s).DoneUntil != 0 {
		t.Fatal("tool approval completed a turn")
	}
	s.State, s.Confirm = "tool_use", false
	observe(3, s)
	s.State, s.Input, s.Output = "idle", petCount(396), petCount(194)
	done := observe(4, s)
	if done.DoneUntil != snapshotTime.Unix()+10 || done.TurnInput == nil || *done.TurnInput != 96 ||
		done.TurnOutput == nil || *done.TurnOutput != 44 {
		t.Fatalf("first completion did not use pre-turn baseline: %+v", done)
	}
	s.Output = petCount(200)
	later := observe(5, s)
	if later.DoneUntil != done.DoneUntil || later.TurnOutput == nil || *later.TurnOutput != 50 {
		t.Fatalf("late final counters changed expiry or were dropped: %+v", later)
	}
	if atEnd := observe(10, s); atEnd.DoneUntil != 0 || atEnd.TurnInput == nil || *atEnd.TurnInput != 96 ||
		atEnd.TurnOutput == nil || *atEnd.TurnOutput != 50 {
		t.Fatalf("expired popup should keep the last turn in details: %+v", atEnd)
	}
	s.State = "thinking"
	if active := observe(11, s); active.TurnInput != nil || active.TurnOutput != nil || active.DoneUntil != 0 {
		t.Fatalf("previous turn carried into a new one: %+v", active)
	}
	s.State, s.Output = "idle", petCount(203)
	next := observe(12, s)
	if next.TurnOutput == nil || *next.TurnOutput != 3 || next.TurnInput == nil || *next.TurnInput != 0 {
		t.Fatalf("next turn included its predecessor: %+v", next)
	}
}

func TestPetFailureAndCounterDiscontinuity(t *testing.T) {
	var r petRecord
	tick := func(step int, state string, input, output *int64) {
		r.advance(hudState{State: state, Input: input, Output: output}, snapshotTime.Add(time.Duration(step)*time.Second))
	}
	tick(0, "idle", petCount(100), nil)
	tick(1, "working", petCount(130), petCount(12))
	tick(2, "tool_use", petCount(90), petCount(14))
	tick(3, "idle", petCount(140), petCount(16))
	if r.DoneUntil == 0 || r.Delta.Input != nil || r.Delta.Output != nil {
		t.Fatalf("invented usage after a rollback or missing baseline: %+v", r)
	}
	tick(4, "working", petCount(140), petCount(16))
	if r.DoneUntil != 0 {
		t.Fatal("old receipt survived next turn")
	}
	tick(5, "error", petCount(141), petCount(17))
	tick(6, "idle", petCount(142), petCount(17))
	if r.DoneUntil != 0 {
		t.Fatal("marked failed turn successful")
	}
}

func TestPetConcurrentSessionsIsolatedAndPrivate(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	for i, session := range []struct{ tty, conversation string }{
		{"pane-A", "sensitive-id"}, {"pane-B", "sensitive-id"}, {"pane-A", "another-id"},
	} {
		wg.Add(1)
		go func(tty, id string, n int64) {
			defer wg.Done()
			s := hudState{State: "idle", ConversationID: id, Input: petCount(n * 1000), Project: "private-project"}
			for step, phase := range []string{"idle", "working", "idle"} {
				s.State = phase
				if step == 2 {
					s.Input = petCount(n*1000 + n)
				}
				if err := trackPetIn(dir, tty, &s, snapshotTime.Add(time.Duration(step)*time.Second)); err != nil {
					t.Errorf("track: %v", err)
					return
				}
			}
			if s.TurnInput == nil || *s.TurnInput != n {
				t.Errorf("cross-session token count for %s/%s: %+v", tty, id, s)
			}
			path := petFile(dir, tty, id)
			b, err := os.ReadFile(path)
			if err != nil || strings.Contains(string(b)+path, id) || strings.Contains(string(b), "private-project") {
				t.Errorf("invalid cache privacy: %q, %v", b, err)
			}
			if info, err := os.Stat(path); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0600) {
				t.Errorf("record permissions: %v, %v", info, err)
			}
		}(session.tty, session.conversation, int64(i+1))
	}
	wg.Wait()
}

func TestPetPayloadIdentityAndPlanning(t *testing.T) {
	for _, test := range []struct {
		input, id string
		planning  bool
	}{
		{`{"conversation_id":"current","session_id":"legacy","cycle_mode":"plan","agent_state":"working"}`, "current", true},
		{`{"session_id":"legacy","cycle_mode":"plan","agent_state":"idle"}`, "legacy", false},
		{`{"cycle_mode":"plan","agent_state":"idle","tool_confirmation_pending":true}`, "", true},
		{`{"cycle_mode":"plan","agent_state":"idle","task_count":2}`, "", true},
		{`{"cycle_mode":"plan","agent_state":"idle","subagents":[{"status":"running"}]}`, "", true},
	} {
		s, err := readState(strings.NewReader(test.input), snapshotTime)
		if err != nil || s.ConversationID != test.id || s.CycleMode != "plan" || s.Planning != test.planning {
			t.Fatalf("identity and plan state: %+v, %v", s, err)
		}
	}
}

func TestPetFinishesAfterLastBackgroundTask(t *testing.T) {
	dir := t.TempDir()
	steps := []struct {
		payload, activity string
		complete          bool
	}{
		{`{"agent_state":"idle","context_window":{"total_input_tokens":10}}`, "idle", false},
		{`{"agent_state":"working"}`, "working", false},
		{`{"agent_state":"idle","task_count":2,"subagents":[{"status":"running"}]}`, "working", false},
		{`{"agent_state":"idle","subagents":[{"status":"running"}]}`, "working", false},
		{`{"agent_state":"idle","task_count":1}`, "working", false},
		{`{"agent_state":"idle","context_window":{"total_input_tokens":27}}`, "idle", true},
		{`{"agent_state":"idle","context_window":{"total_input_tokens":27}}`, "idle", true},
	}
	var until int64
	for i, step := range steps {
		now := snapshotTime.Add(time.Duration(i) * time.Second)
		s, err := readState(strings.NewReader(step.payload), now)
		if err != nil || petActivity(s) != step.activity {
			t.Fatalf("step %d: wrong activity %q, %v", i, petActivity(s), err)
		}
		if err := trackPetIn(dir, "tab", &s, now); err != nil {
			t.Fatal(err)
		}
		if (s.DoneUntil != 0) != step.complete {
			t.Fatalf("step %d: premature or missing completion: %+v", i, s)
		}
		if step.complete {
			if (until != 0 && until != s.DoneUntil) || s.TurnInput == nil || *s.TurnInput != 17 {
				t.Fatalf("step %d: duplicate completion or invalid turn count: %+v", i, s)
			}
			until = s.DoneUntil
		}
	}
}
