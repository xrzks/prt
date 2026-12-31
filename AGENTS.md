# prt

- `just check` must pass before every commit.
- Commands live in `internal/cli`, one file per subcommand; other logic goes in
  its own package under `internal/`.
- Return errors; only `main` prints them. Usage errors point to `--help`.
- Config and state paths come from `internal/config` (XDG) when it exists; never
  hardcode `~/.config`.
- Update the README with every flag or command change.
- Take ports from nettop. netstat silently prints no TCP sockets when an ad-hoc
  signed binary starts it, though it works from a shell.
- Idle times must err towards "recently active": people kill what looks idle.
- The TUI follows dash (`~/dev/personal/dash/internal/tui`): same palette,
  layout and keys. `draw.go` is a copy of the helpers there.
