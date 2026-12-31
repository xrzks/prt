package table

import (
	"bytes"
	"strings"
	"testing"

	"github.com/xrzks/portowner/internal/ports"
)

func TestFormat(t *testing.T) {
	rows := []Row{
		{Listener: ports.Listener{Port: 80, PID: 7, Process: "bad\x1b[2J", Project: "/Users/me/dev/müsli", Addresses: []string{"*"}}},
		{Listener: ports.Listener{Port: 50000, PID: 12345, Process: "a-very-long-process-name-indeed"}},
	}
	got := Format(rows, "/Users/me")
	if !strings.Contains(got[1], "~/dev/müsli") || strings.Contains(got[1], "\x1b") {
		t.Errorf("wrong row %q", got[1])
	}
	if !strings.Contains(got[2], "a-very-long-process-nam…") {
		t.Errorf("name not cut: %q", got[2])
	}
	if a, b := strings.Index(got[1], "7 "), strings.Index(got[0], "PID"); a != b {
		t.Errorf("columns not aligned:\n%s", strings.Join(got, "\n"))
	}
}

func TestWriteJSONEmpty(t *testing.T) {
	var out bytes.Buffer
	if err := WriteJSON(&out, nil); err != nil {
		t.Fatal(err)
	}
	if out.String() != "[]\n" {
		t.Fatalf("got %q", out.String())
	}
}
