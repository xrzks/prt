# portowner

`portowner` shows what is listening on each TCP port, which project folder
started it and how long it has been idle. One key kills it. macOS only.

## Install

```sh
go install github.com/xrzks/portowner@latest
```

Requires Go 1.27 or newer.

For tab completion, install the completion script:

```sh
# fish
portowner completion fish > ~/.config/fish/completions/portowner.fish
# bash, in ~/.bashrc
source <(portowner completion bash)
# zsh, in ~/.zshrc, after compinit
source <(portowner completion zsh)
```

## Usage

```text
portowner [options]
```

In a terminal, `portowner` opens a live view that refreshes every two seconds.
Piped, it prints the list once.

| Key               | Action                                                    |
| ----------------- | --------------------------------------------------------- |
| `x`               | kill the selected process, without asking                 |
| `j` `k`           | move                                                      |
| `g` `G`           | first / last                                              |
| `tab`             | next section                                              |
| `1` `2`           | jump to projects or other                                 |
| `enter` `esc`     | show the details / back to the table                      |
| `J` `K`           | scroll the details                                        |
| `ctrl+d` `ctrl+u` | scroll the details half a page                            |
| `/`               | filter by port, process, command or project; `esc` clears |
| `?`               | show the keys                                             |
| `q`               | quit                                                      |

Processes with a known folder come first, under projects. One of them that has
certainly been idle for an hour is amber; green is in use now.

`x` asks the process to stop (SIGTERM). If it is still there a second later, `x`
again force-kills it (SIGKILL). The whole process goes, with every port it has.
After a process is gone nothing is selected, so another `x` can't hit its
neighbor. Killing other users' processes needs `sudo`.

### Project

The project is the closest folder with a `.git`, `package.json`, `go.mod` or
similar around the process's working directory, or else that directory. For a
process running in `/`, your home or a Library folder, it is the project of the
closest parent process that has one. `-` means unknown.

### Idle time

macOS doesn't record when a port was last used, so `portowner` compares each
look with the one before, saved in `~/.local/state/portowner/state.json`.
Traffic, new connections, CPU use or a burst of system calls count as activity.

| Idle     | Meaning                                                      |
| -------- | ------------------------------------------------------------ |
| `now`    | active in the last 10 seconds                                |
| `12m`    | last active 12 minutes ago                                   |
| `<3h`    | was active at some point in the last 3 hours, or first seen  |
| `20m-3h` | last active between 20 minutes and 3 hours ago               |

- The more often it runs, the narrower the ranges. The live view is exact to
  about two seconds.
- Activity is per process, except traffic: a process with two ports can look
  active on both.
- For a process that is never quiet, a single short request can go unnoticed.
  The same goes for other users' processes, whose system calls are hidden
  without `sudo`.

## Options

| Flag        | Alias | Description                                       |
| ----------- | ----- | ------------------------------------------------- |
| `--list`    | `-l`  | print the list instead of opening the live view   |
| `--json`    | `-j`  | print the list as JSON                            |
| `--help`    | `-h`  | show help                                         |
| `--version` | `-v`  | print the version                                 |

## Examples

```sh
# see what is running and kill some of it
portowner
# who has port 3000
portowner --json | jq '.[] | select(.port == 3000)'
# certainly idle for more than an hour
portowner --json | jq '.[] | select(.idle_min_seconds > 3600) | {port, project}'
```

## Development

```sh
just fmt      # gofmt via golangci-lint, rumdl for Markdown
just check    # golangci-lint (with gofmt and go vet), rumdl check, go test -race
just build    # bin/portowner, stamped with git describe
```

## License

MIT. See [LICENSE](LICENSE).
