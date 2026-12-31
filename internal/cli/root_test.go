package cli

import (
	"bytes"
	"context"
	"net"
	"runtime"
	"strings"
	"testing"
)

func run(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	var out, diagnostics bytes.Buffer
	cmd := New("test")
	cmd.Writer, cmd.ErrWriter = &out, &diagnostics
	err = cmd.Run(context.Background(), append([]string{"portowner"}, args...))
	return out.String(), diagnostics.String(), err
}

func TestHelp(t *testing.T) {
	for _, flag := range []string{"--help", "-h"} {
		t.Run(flag, func(t *testing.T) {
			out, diagnostics, err := run(t, flag)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"portowner", "show what is listening on each port, who started it and how long it has been idle", "--help", "--version"} {
				if !strings.Contains(out, want) {
					t.Errorf("help missing %q: %s", want, out)
				}
			}
			if diagnostics != "" {
				t.Fatalf("unexpected diagnostics: %s", diagnostics)
			}
		})
	}
}

func TestVersion(t *testing.T) {
	out, diagnostics, err := run(t, "--version")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "test") {
		t.Fatalf("version output %q does not contain the version", out)
	}
	if diagnostics != "" {
		t.Fatalf("unexpected diagnostics: %s", diagnostics)
	}
}

func TestInvalidArguments(t *testing.T) {
	for _, args := range [][]string{{"--unknown"}, {"stray"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			out, diagnostics, err := run(t, args...)
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), "see portowner --help") {
				t.Fatalf("error does not point at --help: %v", err)
			}
			if out != "" || diagnostics != "" {
				t.Fatalf("returned error should be reported only by main: stdout=%q stderr=%q", out, diagnostics)
			}
		})
	}
}

func TestListAndJSON(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only")
	}
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	_, port, _ := net.SplitHostPort(listener.Addr().String())

	for _, args := range [][]string{{}, {"--list"}, {"--json"}} {
		out, _, err := run(t, args...)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, port) || !strings.Contains(out, "portowner") {
			t.Errorf("%v: port %s or its project is missing:\n%s", args, port, out)
		}
	}
}
