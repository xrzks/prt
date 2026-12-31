// Package ports finds the processes listening on TCP ports, using macOS's
// nettop, ps and lsof.
package ports

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Listener is one process listening on one port.
type Listener struct {
	Port        int
	Addresses   []string
	PID         int
	Process     string
	Command     string
	User        string
	Started     time.Time
	CPU         time.Duration
	Syscalls    *uint32 // made so far, wrapping around; nil when unknown
	Project     string  // empty when unknown
	Connections int     // established
	// Sockets has the bytes moved by each connection to the port, by its
	// two addresses.
	Sockets map[string]uint64
}

// ProcessKey identifies the process, even when its PID is reused.
func (l Listener) ProcessKey() string {
	return fmt.Sprintf("%d@%d", l.PID, l.Started.Unix())
}

// Key identifies the process and port.
func (l Listener) Key() string {
	return fmt.Sprintf("%s:%d", l.ProcessKey(), l.Port)
}

// Runner runs a command and returns its stdout.
type Runner func(ctx context.Context, name string, args ...string) ([]byte, error)

// Exec is the Runner for the real system.
func Exec(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	// Dates in the C format, but paths in UTF-8 instead of escaped.
	cmd.Env = append(slices.DeleteFunc(os.Environ(), func(v string) bool {
		return strings.HasPrefix(v, "LC_") || strings.HasPrefix(v, "LANG=")
	}), "LC_TIME=C", "LC_CTYPE=en_US.UTF-8")
	return cmd.Output()
}

// Scan lists the listeners by port. home is the user's home directory.
func Scan(ctx context.Context, run Runner, home string) ([]Listener, error) {
	// netstat prints no TCP sockets when started by an ad-hoc signed binary,
	// which is what go install makes, and lsof hides other users' processes.
	out, err := run(ctx, "/usr/bin/nettop", "-L", "1", "-x", "-n", "-m", "tcp", "-J", "state,bytes_in,bytes_out")
	if err != nil {
		return nil, fmt.Errorf("failed to list ports: %w", err)
	}
	sockets, err := parseNettop(string(out))
	if err != nil {
		return nil, err
	}
	out, err = run(ctx, "/bin/ps", "-axo", "pid=,ppid=,time=,lstart=,user=,comm=")
	if err != nil {
		return nil, fmt.Errorf("failed to list processes: %w", err)
	}
	procs := parsePS(string(out))

	listeners := group(sockets, procs)
	if len(listeners) == 0 {
		return nil, nil
	}
	pids := map[int]bool{}
	for _, l := range listeners {
		for pid := l.PID; pid > 1 && !pids[pid]; pid = procs[pid].parent {
			pids[pid] = true
		}
	}
	// Both fail when any process is gone or, for lsof, someone else's. What
	// they did print still counts.
	args, err := run(ctx, "/bin/ps", "-axo", "pid=,args=")
	if err = ignoreExit(err); err != nil {
		return nil, fmt.Errorf("failed to read commands: %w", err)
	}
	out, err = run(ctx, "/usr/sbin/lsof", "-a", "-d", "cwd", "-p", joinPIDs(pids), "-Fpn")
	if err = ignoreExit(err); err != nil {
		return nil, fmt.Errorf("failed to read working directories: %w", err)
	}
	commands, dirs := parseArgs(string(args)), parseLsof(string(out))
	for i := range listeners {
		l := &listeners[i]
		l.Command = commands[l.PID]
		l.Syscalls = syscalls(l.PID)
		l.Project = project(l.PID, procs, dirs, home)
	}
	return listeners, nil
}

func ignoreExit(err error) error {
	if _, ok := errors.AsType[*exec.ExitError](err); ok {
		return nil
	}
	return err
}

func joinPIDs(pids map[int]bool) string {
	var s []string
	for pid := range pids {
		s = append(s, strconv.Itoa(pid))
	}
	slices.Sort(s)
	return strings.Join(s, ",")
}

// group merges the listening sockets into one Listener per process and port,
// and adds the connections to each.
func group(sockets []socket, procs map[int]process) []Listener {
	type key struct{ port, pid int }
	byKey := map[key]*Listener{}
	byPort := map[int][]*Listener{}
	for _, s := range sockets {
		p, ok := procs[s.pid]
		if s.state != "Listen" || !ok {
			continue
		}
		k := key{s.localPort, s.pid}
		l := byKey[k]
		if l == nil {
			l = &Listener{
				Port: s.localPort, PID: s.pid, Process: filepath.Base(p.path), User: p.user,
				Started: p.started, CPU: p.cpu, Sockets: map[string]uint64{},
			}
			byKey[k] = l
			byPort[s.localPort] = append(byPort[s.localPort], l)
		}
		if !slices.Contains(l.Addresses, s.localHost) {
			l.Addresses = append(l.Addresses, s.localHost)
		}
	}
	for _, s := range sockets {
		if s.state == "Listen" {
			continue
		}
		if l := byKey[key{s.localPort, s.pid}]; l != nil {
			l.Sockets[s.id] = s.bytes
			if s.state == "Established" {
				l.Connections++
			}
			continue
		}
		// A worker process's connection, one whose process let go of it, or
		// the client's end, which can outlive the server's.
		targets := byPort[s.localPort]
		if len(targets) == 0 && s.remoteLoopback() {
			targets = byPort[s.remotePort]
		} else if s.state == "Established" && len(targets) == 1 {
			targets[0].Connections++
		}
		for _, l := range targets {
			l.Sockets[s.id] = s.bytes
		}
	}
	var out []Listener
	for _, l := range byKey {
		slices.Sort(l.Addresses)
		out = append(out, *l)
	}
	slices.SortFunc(out, func(a, b Listener) int {
		return cmp.Or(cmp.Compare(a.Port, b.Port), cmp.Compare(a.PID, b.PID))
	})
	return out
}

// Kill asks the listener's process to stop, or with force stops it. It fails
// if the PID belongs to another process by now.
func Kill(ctx context.Context, run Runner, l Listener, force bool) error {
	if l.PID <= 1 {
		return fmt.Errorf("refusing to kill PID %d", l.PID)
	}
	out, err := run(ctx, "/bin/ps", "-p", strconv.Itoa(l.PID), "-o", "pid=,ppid=,time=,lstart=,user=,comm=")
	if err = ignoreExit(err); err != nil {
		return fmt.Errorf("failed to check %s: %w", l.Process, err)
	}
	if p, ok := parsePS(string(out))[l.PID]; !ok || !p.started.Equal(l.Started) {
		return fmt.Errorf("%s (%d) is already gone", l.Process, l.PID)
	}
	signal := syscall.SIGTERM
	if force {
		signal = syscall.SIGKILL
	}
	err = syscall.Kill(l.PID, signal)
	if errors.Is(err, syscall.EPERM) {
		return fmt.Errorf("%s (%d) belongs to %s; run portowner with sudo to kill it", l.Process, l.PID, l.User)
	}
	if err != nil {
		return fmt.Errorf("failed to kill %s (%d): %w", l.Process, l.PID, err)
	}
	return nil
}
