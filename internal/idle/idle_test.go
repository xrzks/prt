package idle

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/xrzks/portowner/internal/ports"
)

var start = time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC)

func TestUpdate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "state.json")
	calls := uint32(1<<32 - 5) // about to wrap around
	l := ports.Listener{Port: 3000, PID: 5, Started: start, Syscalls: &calls, Sockets: map[string]uint64{"a": 1}}

	now := start.Add(2 * time.Hour)
	for _, step := range []struct {
		name  string
		after time.Duration
		calls uint32
		do    func()
		want  string
	}{
		{"first seen", 0, 0, nil, "<2h"},
		{"quiet", time.Hour, 0, nil, "1h-3h"},
		{"one request", time.Minute, 60, nil, "<1m"},
		{"quiet again", time.Hour, 5, nil, "1h"},
		{"bytes moved", 30 * time.Minute, 0, func() { l.Sockets = map[string]uint64{"a": 2} }, "<30m"},
		{"connection closed", 2 * time.Second, 0, func() { l.Sockets = nil }, "<30m"},
		{"new connection", 2 * time.Second, 0, func() { l.Sockets = map[string]uint64{"b": 0} }, "now"},
		{"CPU", time.Second, 0, func() { l.CPU += time.Second }, "now"},
	} {
		// Every step goes through the file, like separate runs.
		tracker, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		now = now.Add(step.after)
		next := *l.Syscalls + step.calls
		l.Syscalls = &next
		if step.do != nil {
			step.do()
		}
		if got := tracker.Update(now, []ports.Listener{l})[l.Key()].String(); got != step.want {
			t.Errorf("%s: got %s, want %s", step.name, got, step.want)
		}
		if err := tracker.Save(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTimersAreNotActivity(t *testing.T) {
	tracker := &Tracker{}
	calls := uint32(0)
	l := ports.Listener{Started: start, Syscalls: &calls}
	now := start
	var got Idle
	for range 100 {
		now = now.Add(10 * time.Second)
		calls += 20
		sample := calls
		l.Syscalls = &sample
		got = tracker.Update(now, []ports.Listener{l})[l.Key()]
	}
	if got.Min < 900*time.Second {
		t.Fatalf("a process that only polls counts as active: %v", got)
	}
}

func TestDamagedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	for _, data := range []string{"{", "null"} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		tracker, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		tracker.Update(start, []ports.Listener{{Started: start}})
	}
}
