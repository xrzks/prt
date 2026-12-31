// Package cli defines the portowner command-line interface.
package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/urfave/cli/v3"

	"github.com/xrzks/portowner/internal/config"
	"github.com/xrzks/portowner/internal/idle"
	"github.com/xrzks/portowner/internal/ports"
	"github.com/xrzks/portowner/internal/table"
	"github.com/xrzks/portowner/internal/tui"
)

const (
	listFlag = "list"
	jsonFlag = "json"
)

// New builds the portowner command. version is reported by --version.
func New(version string) *cli.Command {
	return &cli.Command{
		Name:    "portowner",
		Usage:   "show what is listening on each port, who started it and how long it has been idle",
		Version: version,
		// Adds the `completion` command; see completion.go.
		EnableShellCompletion:           true,
		ConfigureShellCompletionCommand: configureCompletionCommand,
		// Having a command makes urfave add a help command, which exits the
		// process (status 3) for an unknown topic; --help covers it.
		HideHelpCommand: true,
		// Return usage errors instead of printing them with the full help; main
		// prints the returned error, so this keeps it to a single line.
		OnUsageError: func(_ context.Context, _ *cli.Command, err error, _ bool) error {
			return fmt.Errorf("%w (see portowner --help)", err)
		},
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: listFlag, Aliases: []string{"l"}, Usage: "print the list instead of opening the live view", HideDefault: true},
			&cli.BoolFlag{Name: jsonFlag, Aliases: []string{"j"}, Usage: "print the list as JSON", HideDefault: true},
		},
		Action: runRoot,
	}
}

func runRoot(ctx context.Context, cmd *cli.Command) error {
	if cmd.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q (see %s --help)", cmd.Args().First(), cmd.FullName())
	}
	if runtime.GOOS != "darwin" {
		return errors.New("portowner only works on macOS")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("failed to find home directory: %w", err)
	}
	dir, err := config.StateDir()
	if err != nil {
		return err
	}
	tracker, err := idle.Load(filepath.Join(dir, "state.json"))
	if err != nil {
		return err
	}
	scan := func(ctx context.Context) ([]table.Row, error) {
		listeners, err := ports.Scan(ctx, ports.Exec, home)
		if err != nil {
			return nil, err
		}
		times := tracker.Update(time.Now(), listeners)
		rows := make([]table.Row, len(listeners))
		for i, l := range listeners {
			rows[i] = table.Row{Listener: l, Idle: times[l.Key()]}
		}
		return rows, tracker.Save()
	}

	root := cmd.Root()
	if !cmd.Bool(jsonFlag) && !cmd.Bool(listFlag) && isTerminal(root.Reader) && isTerminal(root.Writer) {
		return tui.Run(ctx, tui.Options{
			Scan: scan,
			Kill: func(ctx context.Context, l ports.Listener, force bool) error {
				return ports.Kill(ctx, ports.Exec, l, force)
			},
			Home: home, In: root.Reader, Out: root.Writer,
		})
	}
	rows, err := scan(ctx)
	if err != nil {
		return err
	}
	if cmd.Bool(jsonFlag) {
		return table.WriteJSON(root.Writer, rows)
	}
	_, err = fmt.Fprintln(root.Writer, strings.Join(table.Format(rows, home), "\n"))
	return err
}

func isTerminal(stream any) bool {
	f, ok := stream.(*os.File)
	return ok && term.IsTerminal(f.Fd())
}
