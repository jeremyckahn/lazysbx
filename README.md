# lazysbx

A [lazygit](https://github.com/jesseduffield/lazygit)/[lazydocker](https://github.com/jesseduffield/lazydocker)-style terminal UI for [Docker Sandboxes](https://docs.docker.com/sandboxes-cli/) (`sbx`).

List, start, stop, attach to, shell into, create and remove sandboxes, manage published ports, and watch network policy logs without remembering any `sbx` flags.

![lazysbx showing the sandbox list and the details of the selected sandbox](docs/screenshot.png)

## Install

Requires Go 1.24+ and the [`sbx` CLI](https://docs.docker.com/sandboxes-cli/) on your `PATH`.

```bash
go install github.com/jeremyckahn/lazysbx@latest
```

Or from a checkout:

```bash
go build -o lazysbx . && ./lazysbx
```

Want to look around first? Demo mode runs against fake sandboxes and needs no `sbx` install:

```bash
lazysbx --demo
```

## Layout

| Panel | Contents |
| --- | --- |
| **Status** | `sbx` version, local/cloud mode, running/stopped counts |
| **Sandboxes** | Every sandbox from `sbx ls`, refreshed every 3s |
| **Info** | Summary plus `sbx inspect <name>` |
| **Ports** | `sbx port ls <name>` |
| **Network** | `sbx policy log <name>` |
| **Disk** | `sbx df` |

## Keybindings

Press `?` inside lazysbx for the full list.

| Key | Action | Runs |
| --- | --- | --- |
| `j`/`k`, `↑`/`↓` | Move selection (or scroll the detail panel when it has focus) | |
| `g`/`G` | Top / bottom | |
| `h`/`l`, `tab` | Focus list / detail panel | |
| `[` `]`, `1`–`4` | Switch detail tab | |
| `ctrl+d`/`ctrl+u` | Scroll detail panel | |
| `/` | Filter by name, agent, status or workspace (`esc` clears) | |
| `enter`, `a` | Attach to the sandbox's agent | `sbx run --name <name>` (`sbx --cloud attach <name>` in cloud mode) |
| `x`, `e` | Open a shell | `sbx exec -it <name> bash` |
| `s` | Start / stop | `sbx run --detach --name <name>` / `sbx stop <name>` |
| `d` | Remove (asks first) | `sbx rm --force <name>` |
| `D` | Remove all stopped sandboxes (asks first) | `sbx rm --force <names…>` |
| `n` | Create a sandbox (agent, name, workspace paths) | `sbx create [--name N] AGENT [PATH…]` |
| `p` / `P` | Publish / unpublish a port | `sbx port publish\|unpublish <name> <spec>` |
| `C` | Toggle local / cloud sandboxes | adds `--cloud` |
| `r` | Refresh now | |
| `q`, `ctrl+c` | Quit | |

The mouse works too: click to select, scroll wheel to move or scroll.

Attaching and shells hand the terminal over to `sbx`; when you detach or exit, lazysbx comes back.

## Flags

| Flag | Env | Default | Description |
| --- | --- | --- | --- |
| `--sbx` | `LAZYSBX_SBX` | `sbx` | Path to the `sbx` binary |
| `--shell` | `LAZYSBX_SHELL` | `bash` | Shell opened by `x` |
| `--cloud` | | `false` | Start in cloud mode |
| `--refresh` | | `3s` | Auto-refresh interval |
| `--demo` | `LAZYSBX_DEMO` | `false` | Use fake sandboxes instead of `sbx` |
| `--no-mouse` | | `false` | Disable mouse support |

## How it talks to sbx

lazysbx only shells out to the `sbx` CLI. The sandbox list comes from `sbx ls --format json`. The JSON schema isn't documented, so the parser accepts several shapes and field spellings, and falls back to parsing the `sbx ls` table if the JSON can't be read. If your `sbx` version prints something lazysbx misreads, please open an issue with the output of `sbx ls --format json`.

## Development

```bash
go test ./...
go run . --demo
```

- `internal/sbx`: the `Client` interface, the `sbx` CLI implementation, output parsers and an in-memory fake
- `internal/ui`: the [Bubble Tea](https://github.com/charmbracelet/bubbletea) model, views and key handling
