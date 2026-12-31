// Package idle works out how long listeners have been unused. macOS doesn't
// record that, so it compares each sample with the one before.
package idle

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"time"

	"github.com/xrzks/portowner/internal/ports"
)

const (
	// CPU use below either of these is only ticking over.
	minCPU      = 30 * time.Millisecond
	minCPUShare = 0.01

	// Serving even one small request takes at least this many system calls.
	minSyscalls = 10
	// Timers make some processes call the system all the time. What a process
	// does at its quietest doesn't count as activity, up to this many calls
	// per second, and with some margin.
	maxQuietRate = 5.0
	quietMargin  = 1.5
)

// Idle is how long a listener has been idle: between Min and Max, as its last
// activity fell somewhere between two samples.
type Idle struct{ Min, Max time.Duration }

// String is "now", "5m", "<2h" or "10m-3h".
func (i Idle) String() string {
	const recent = 10 * time.Second
	switch {
	case i.Max < recent:
		return "now"
	case i.Min < recent:
		return "<" + short(i.Max)
	case i.Max-i.Min <= max(recent, i.Max/10), short(i.Min) == short(i.Max):
		return short(i.Min)
	}
	return short(i.Min) + "-" + short(i.Max)
}

func short(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", d/time.Second)
	case d < time.Hour:
		return fmt.Sprintf("%dm", d/time.Minute)
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", d/time.Hour)
	}
	return fmt.Sprintf("%dd", d/(24*time.Hour))
}

// entry is a listener's last sample. Its last activity was between After and
// Before.
type entry struct {
	Sampled time.Time         `json:"sampled"`
	CPU     time.Duration     `json:"cpu"`
	Sockets map[string]uint64 `json:"sockets"`
	// Syscalls and QuietRate, the lowest rate per second so far, are nil until
	// known.
	Syscalls  *uint32  `json:"syscalls,omitempty"`
	QuietRate *float64 `json:"quiet_rate,omitempty"`

	After  time.Time `json:"active_after"`
	Before time.Time `json:"active_before"`
}

// Tracker holds the previous sample of every listener.
type Tracker struct {
	path    string
	entries map[string]entry
}

// Load reads the samples saved in path. A missing or damaged file starts over.
func Load(path string) (*Tracker, error) {
	t := &Tracker{path: path, entries: map[string]entry{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return t, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read idle times: %w", err)
	}
	if json.Unmarshal(data, &t.entries) != nil || t.entries == nil {
		t.entries = map[string]entry{}
	}
	return t, nil
}

// Update records a sample and returns each listener's idle time by its key.
// Listeners that are gone are forgotten.
func (t *Tracker) Update(now time.Time, listeners []ports.Listener) map[string]Idle {
	next := map[string]entry{}
	idle := map[string]Idle{}
	for _, l := range listeners {
		e, known := t.entries[l.Key()]
		switch {
		case !known:
			// Any time since the start is possible.
			e.After, e.Before = l.Started, now
		case active(e, l, now):
			e.After, e.Before = e.Sampled, now
		}
		if known {
			e.QuietRate = quietRate(e, l, now)
		}
		e.Syscalls = l.Syscalls
		e.Sampled, e.CPU, e.Sockets = now, l.CPU, maps.Clone(l.Sockets)
		next[l.Key()] = e
		idle[l.Key()] = Idle{Min: max(0, now.Sub(e.Before)), Max: max(0, now.Sub(e.After))}
	}
	t.entries = next
	return idle
}

func active(e entry, l ports.Listener, now time.Time) bool {
	for id, bytes := range l.Sockets {
		if before, ok := e.Sockets[id]; !ok || bytes != before {
			return true
		}
	}
	elapsed := now.Sub(e.Sampled)
	if e.Syscalls != nil && l.Syscalls != nil {
		quiet := 0.0
		if e.QuietRate != nil {
			quiet = *e.QuietRate
		}
		made := float64(*l.Syscalls - *e.Syscalls)
		if made >= minSyscalls+quietMargin*quiet*elapsed.Seconds() {
			return true
		}
	}
	share := time.Duration(float64(elapsed) * minCPUShare)
	return l.CPU-e.CPU >= max(minCPU, share)
}

func quietRate(e entry, l ports.Listener, now time.Time) *float64 {
	elapsed := now.Sub(e.Sampled).Seconds()
	if e.Syscalls == nil || l.Syscalls == nil || elapsed < 1 {
		return e.QuietRate
	}
	rate := min(maxQuietRate, float64(*l.Syscalls-*e.Syscalls)/elapsed)
	if e.QuietRate != nil {
		rate = min(rate, *e.QuietRate)
	}
	return &rate
}

// Save writes the samples for the next run.
func (t *Tracker) Save() error {
	if err := t.save(); err != nil {
		return fmt.Errorf("failed to save idle times: %w", err)
	}
	return nil
}

func (t *Tracker) save() error {
	data, err := json.Marshal(t.entries)
	if err != nil {
		return err
	}
	dir := filepath.Dir(t.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".state-*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if err = errors.Join(err, tmp.Close()); err == nil {
		err = os.Rename(tmp.Name(), t.path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(tmp.Name()))
	}
	return nil
}
