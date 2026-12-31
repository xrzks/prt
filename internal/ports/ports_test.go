package ports

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const nettop = `,state,bytes_in,bytes_out,
launchd.1,,0,0,
tcp6 ::1.8021<->*.*,Listen,,,
tcp4 127.0.0.1:8021<->*:*,Listen,,,
My App, (Beta) 2.0.50,,10,20,
tcp4 *:3000<->*:*,Listen,,,
tcp6 *.3000<->*.*,Listen,,,
tcp4 127.0.0.1:3000<->127.0.0.1:50001,Established,10,20,
curl.60,,20,10,
tcp4 127.0.0.1:50001<->127.0.0.1:3000,Established,20,10,
tcp4 10.0.0.2:50002<->1.2.3.4:3000,Established,5,5,
`

const ps = `    1     0  66:22.71 Wed Dec 23 15:17:23 2026     root             /sbin/launchd
   40     1   0:00.10 Thu Dec 31 09:00:00 2026     me               -zsh
   50    40   1:02.50 Thu Dec  3 10:00:00 2026     me               /Applications/My App/My App (Beta)
   60    40   0:00.01 Thu Dec 31 10:00:00 2026     me               curl
`

func TestScan(t *testing.T) {
	home := t.TempDir()
	shop := filepath.Join(home, "dev", "shop")
	if err := os.MkdirAll(filepath.Join(shop, "api"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shop, "package.json"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(_ context.Context, name string, args ...string) ([]byte, error) {
		switch {
		case strings.HasSuffix(name, "nettop"):
			return []byte(nettop), nil
		case strings.HasSuffix(name, "lsof"):
			return []byte("p40\nfcwd\nn" + shop + "/api\np50\nfcwd\nn/\n"), &exec.ExitError{}
		case slices.Contains(args, "pid=,args="):
			return []byte("   50 /Applications/My App/My App (Beta) --port 3000\n"), nil
		}
		return []byte(ps), nil
	}
	got, err := Scan(t.Context(), run, home)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Port != 3000 || got[1].Port != 8021 {
		t.Fatalf("want ports 3000 and 8021, got %+v", got)
	}
	app := got[0]
	if app.PID != 50 || app.Process != "My App (Beta)" || app.User != "me" || app.CPU != 62500*time.Millisecond {
		t.Errorf("wrong process: %+v", app)
	}
	if want := time.Date(2026, 12, 3, 10, 0, 0, 0, time.Local); !app.Started.Equal(want) {
		t.Errorf("started %v, want %v", app.Started, want)
	}
	if app.Command != "/Applications/My App/My App (Beta) --port 3000" {
		t.Errorf("wrong command %q", app.Command)
	}
	// It runs in /, so the shell that started it tells the project.
	if app.Project != shop {
		t.Errorf("project %q, want %q", app.Project, shop)
	}
	if app.Connections != 1 || len(app.Sockets) != 2 {
		t.Errorf("want one connection seen from both ends, got %d, %v", app.Connections, app.Sockets)
	}
	if !slices.Equal(app.Addresses, []string{"*"}) || !slices.Equal(got[1].Addresses, []string{"127.0.0.1", "::1"}) {
		t.Errorf("wrong addresses: %v, %v", app.Addresses, got[1].Addresses)
	}
	if got[1].Project != "" {
		t.Errorf("launchd has no project, got %q", got[1].Project)
	}
}

func TestUnknownNettopFormat(t *testing.T) {
	for _, out := range []string{"", "something else\n"} {
		if _, err := parseNettop(out); err == nil {
			t.Errorf("no error for %q", out)
		}
	}
}

func TestProject(t *testing.T) {
	home := t.TempDir()
	for _, dir := range []string{"mono/.git", "mono/web/src", "plain/sub", "Library/x"} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{"package.json", "mono/web/package.json"} {
		if err := os.WriteFile(filepath.Join(home, file), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for dir, want := range map[string]string{
		"mono":         "mono",
		"mono/web/src": "mono/web",
		"plain/sub":    "plain/sub", // the package.json in home doesn't count
		"Library/x":    "",
		"":             "",
	} {
		if want != "" {
			want = filepath.Join(home, want)
		}
		dirs := map[int]string{5: filepath.Join(home, dir)}
		if got := project(5, nil, dirs, home); got != want {
			t.Errorf("project of %q = %q, want %q", dir, got, want)
		}
	}
}

func TestKill(t *testing.T) {
	cmd := exec.Command("/bin/sleep", "60")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	t.Cleanup(func() { _ = cmd.Process.Kill() })

	pid := cmd.Process.Pid
	out, err := Exec(t.Context(), "/bin/ps", "-axo", "pid=,ppid=,time=,lstart=,user=,comm=")
	if err != nil {
		t.Fatal(err)
	}
	l := Listener{PID: pid, Process: "sleep", Started: parsePS(string(out))[pid].started}

	reused := l
	reused.Started = l.Started.Add(-time.Hour)
	if err := Kill(t.Context(), Exec, reused, true); err == nil || !strings.Contains(err.Error(), "already gone") {
		t.Fatalf("killed a process that only shares the PID: %v", err)
	}
	if err := Kill(t.Context(), Exec, l, false); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("still running")
	}
	if err := Kill(t.Context(), Exec, Listener{PID: 1}, true); err == nil {
		t.Fatal("agreed to kill launchd")
	}
}

func TestSyscalls(t *testing.T) {
	before := syscalls(os.Getpid())
	for range 100 {
		_, _ = os.Stat("/")
	}
	after := syscalls(os.Getpid())
	if before == nil || after == nil || *after-*before < 100 {
		t.Fatalf("calls not counted: %v, %v", before, after)
	}
	if syscalls(1) != nil && os.Getuid() != 0 {
		t.Error("launchd's count should be hidden")
	}
}
