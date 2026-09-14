# ptero-cli

[![test](https://github.com/Bluscream/ptero-cli/actions/workflows/ci.yml/badge.svg)](https://github.com/Bluscream/ptero-cli/actions/workflows/ci.yml)
[![release](https://img.shields.io/github/v/release/Bluscream/ptero-cli?sort=semver)](https://github.com/Bluscream/ptero-cli/releases)
[![license](https://img.shields.io/badge/license-Unlicense-blue)](LICENSE)

Manage a [Pterodactyl](https://pterodactyl.io/) panel from the command line. One
static Go binary, no telemetry, no runtime dependencies, and credentials are read
from the environment rather than written to disk.

```text
pterocli list / status / inspect      servers and live resource usage
pterocli start / stop / restart / kill  power control, optionally waiting
pterocli cmd / logs                   console commands and log tails
pterocli files                        ls, cat, write, rm, mv, cp, mkdir, compress
pterocli backup                       create, restore, download, lock, delete
pterocli db                           databases: create, rotate password, delete
pterocli schedule                     cron schedules and their tasks
pterocli net                          allocations and primary port
pterocli startup                      startup variables (secrets redacted)
pterocli subuser                      who else can access a server
pterocli account                      the authenticated user and its keys
pterocli admin                        panel-wide: servers, users, nodes, eggs, limits
pterocli api                          call any endpoint directly
pterocli config / doctor              profiles and diagnostics
```

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/Bluscream/ptero-cli/main/scripts/install.sh | sh
```

Detects your platform, verifies the download against the release `SHA256SUMS`, and
installs to `~/.local/bin`. Set `PTEROCLI_PREFIX` to install elsewhere, or
`PTEROCLI_VERSION=v0.1.0` to pin. Read the script before piping it to a shell.

| Method | How |
| --- | --- |
| AppImage | download `pterocli-*-x86_64.AppImage` from [releases](https://github.com/Bluscream/ptero-cli/releases), `chmod +x`, run |
| Arch Linux | `cd packaging && makepkg -si` |
| Prebuilt binary | `pterocli-{linux,darwin,windows}-{amd64,arm64}` from [releases](https://github.com/Bluscream/ptero-cli/releases) |
| From source | `go build -o bin/pterocli ./cmd/pterocli` (Go 1.26+) |

## Credentials

Pterodactyl has **two separate APIs with two separate keys**, and this tool keeps
them distinct rather than silently escalating:

| Key | Created at | Scope | Used by |
| --- | --- | --- | --- |
| Client (`ptlc_…`) | `<panel>/account/api` | the servers your account can see | everything except `admin` |
| Application (`ptla_…`) | `<panel>/admin/api` | **every** server, user and node on the panel | `pterocli admin` |

| Variable | Purpose |
| --- | --- |
| `PTERO_SERVER` | Panel base URL |
| `PTERO_TOKEN` | Client API key |
| `PTERO_API_KEY` | Application API key |
| `PTERO_DEFAULT_SERVER` | Server used when a command names none |
| `PTEROCLI_CACHE_DIR` | Cache directory |

A profile stores only the *names* of variables and files, never their values:

```sh
pterocli config init
pterocli config show
pterocli doctor          # what is configured, and whether the panel accepts it
```

Existing `~/.config/ptero/config.json` files from the earlier Python tool are read
automatically, so nothing needs migrating by hand. `doctor` says when it is using them.

## Everyday use

```sh
pterocli list
pterocli status
pterocli restart --wait
pterocli cmd "say server restarting in 60s"
pterocli logs -n 200
pterocli backup create --name pre-update
pterocli files ls /config
pterocli files cat /config/server.properties
```

Commands act on the server from `--server`, else the configured default, else the
only server the key can see. When several are visible and none is chosen, the error
lists them rather than guessing.

Output is a table by default and `-o json` everywhere, so it composes with `jq`:

```sh
pterocli -o json backup list | jq -r '.[] | select(.is_locked) | .uuid'
```

## Safety

Destructive operations prompt before acting and take `--yes` for scripts: `kill`,
`reinstall`, `files rm`, `backup delete`, `backup restore`, `db delete`, `admin suspend`.

`startup list` **redacts values whose variable name suggests a credential**
(`PASSWORD`, `TOKEN`, `RCON`, `SECRET`, and similar), including inside the resolved
startup command, because these listings routinely end up in issues and chat logs.
`--show-secrets` prints them. Names like `RCON_PORT` or `AUTH_HOST` are not treated
as secrets.

The panel's own error text is surfaced rather than a bare status code, with a hint
about the likely cause for 401, 403, 404, 409, 429 and 500.

## Raw API access

Anything not wrapped is still reachable:

```sh
pterocli api servers/abc123/resources
pterocli api --api application nodes
pterocli api -X POST servers/abc123/power -d '{"signal":"restart"}'
```

## Documentation

- [Research and decisions](docs/RESEARCH.md)
- [Validation record](docs/VALIDATION.md) — what was tested against a real panel, and what was not
- [Third-party provenance](docs/THIRD_PARTY.md)

## Licence

Public domain, under [the Unlicense](LICENSE). Not affiliated with the Pterodactyl project.
