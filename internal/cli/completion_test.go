package cli

import (
	"strings"
	"testing"
)

func TestCompletionScripts(t *testing.T) {
	for shell, want := range map[string]string{
		"fish": "command portowner $args --generate-shell-completion",
		"bash": "complete ",
		"zsh":  "compdef ",
	} {
		t.Run(shell, func(t *testing.T) {
			out, _, err := run(t, "completion", shell)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out, want) {
				t.Errorf("%s script lacks %q:\n%s", shell, want, out)
			}
		})
	}
}

func TestCompletionUnknownShell(t *testing.T) {
	out, diagnostics, err := run(t, "completion", "pwsh")
	if err == nil || !strings.Contains(err.Error(), "unsupported shell") {
		t.Fatalf("want an unsupported shell error, got %v", err)
	}
	if out != "" || diagnostics != "" {
		t.Fatalf("returned error should be reported only by main: stdout=%q stderr=%q", out, diagnostics)
	}
}

func TestShellCompletion(t *testing.T) {
	out, _, err := run(t, "completion", "--generate-shell-completion")
	if err != nil {
		t.Fatal(err)
	}
	want := "bash:print the bash completion script\nzsh:print the zsh completion script\nfish:print the fish completion script\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}
