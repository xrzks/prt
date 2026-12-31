# portowner

Go CLI on urfave/cli v3.

- `just check` (golangci-lint, rumdl, `go test -race`) must pass before every
  commit.
- `main.go` only runs `internal/cli`. Commands live in `internal/cli`, one file
  per subcommand, registered in `root.go`; logic beyond flag handling goes in
  its own package under `internal/`.
- Return errors instead of printing them: `main` prints one `error:` line. Usage
  errors end with a pointer to `--help`.
- Config and state paths come from `internal/config` (XDG) when it exists; never
  hardcode `~/.config`.
- Command tests go through the `run` helper in `internal/cli/root_test.go`.
- Update the README's Usage, Options and Commands with every flag or command
  change.
- Take ports from nettop. netstat silently prints no TCP sockets when an ad-hoc
  signed binary starts it, though it works from a shell.
- Idle times must err towards "recently active": people kill what looks idle.
- The TUI follows dash (`~/dev/personal/dash/internal/tui`): same palette,
  layout and keys. `draw.go` is a copy of the helpers there.
