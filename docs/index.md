---
title: ptero-cli
nav_order: 1
---

# ptero-cli

Manage a [Pterodactyl](https://pterodactyl.io/) panel from the command line. One
static Go binary — no telemetry, no runtime dependencies, and credentials read from
the environment rather than written to disk.

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/Bluscream/ptero-cli/main/scripts/install.sh | sh
```

Verifies the download against the release `SHA256SUMS`. Also available as an
AppImage, an Arch `PKGBUILD`, or a plain binary for six platforms.

## What it does

- **Servers** — list, inspect, live resource usage, power control with `--wait`
- **Console** — send commands, tail the latest log file
- **Files** — ls, cat, write, rm, mv, cp, mkdir, compress, decompress, signed URLs
- **Backups** — create, restore, download, lock, delete
- **Databases** — create, rotate passwords, delete
- **Schedules** — cron schedules and their command/power/backup tasks
- **Network** — allocations, primary port, notes
- **Startup** — variables and the resolved command, with secrets redacted
- **Subusers** — who else can reach a server, and with what permissions
- **Admin** — panel-wide servers, users, nodes, locations, nests, eggs, limits, suspension
- **`api`** — call any endpoint directly

## Two keys, kept apart

Pterodactyl has a Client API (`ptlc_…`, from `<panel>/account/api`) and an
administrator-scoped Application API (`ptla_…`, from `<panel>/admin/api`). Every
command needing the second lives under `pterocli admin`, so the credential boundary
is visible rather than implicit, and a missing key is reported by name with the page
that issues it.

## Safety

Destructive commands prompt and take `--yes`. `startup list` redacts values whose
variable name suggests a credential — including inside the resolved startup command
— because those listings get pasted into issues and chat logs.

## Documentation

- [Research and decisions](RESEARCH.md)
- [Validation record](VALIDATION.md) — tested live, and what was not
- [Third-party provenance](THIRD_PARTY.md)

Public domain under [the Unlicense](https://github.com/Bluscream/ptero-cli/blob/main/LICENSE).
Not affiliated with the Pterodactyl project.
