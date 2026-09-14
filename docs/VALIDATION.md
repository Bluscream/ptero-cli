---
title: Validation record
nav_order: 3
---

# Validation record

Validated on **2026-09-14**, Linux amd64, against a live Pterodactyl panel.

## Automated

- `go vet ./...` and `gofmt -l` clean; `go test -race ./...` passes.
- Coverage: `httpx` 83.8%, `config` 72.4%, `cli` 39.0%, `ptero` 35.7%; 43.3% overall.
- Covered: secret detection and redaction including the false-positive suffixes;
  path escaping against traversal in a server identifier; each API using its own
  token and never the other's; the panel's structured error text being surfaced;
  per-status hints; rejection of unknown power signals and task actions;
  `UpdateBuild` preserving limits the caller did not name; confirmation gating on
  every destructive command, asserting no write request is sent when declined;
  `--yes` bypassing it; server resolution precedence and the ambiguity error;
  output-format validation; and the legacy configuration being read without its
  tokens leaking into `config show`.

## Live, against a real panel

| Check | Result |
| --- | --- |
| `doctor` | Passed; authenticated, administrator, 1 visible server |
| `list`, `status`, `inspect` | Passed; live CPU, memory, disk, network, uptime |
| `backup list`, `schedule list`, `subuser list` | Passed; empty sets render correctly |
| `net list` | Passed; 7 allocations, primary flagged |
| `startup list` | Passed; credential-like values redacted |
| `account info` | Passed |
| `admin` (application key) | Passed; key accepted |
| **Write path**: `net note` set, verified, then cleared | Passed |
| `db list` | Panel returns HTTP 500; surfaced with the likely cause |

The write path was exercised with an allocation note, chosen because it is
trivially reversible and was reverted immediately.

## Not exercised

- **No destructive operation was run against the live panel**: no `kill`,
  `reinstall`, `backup restore`, `files rm`, `db delete` or `admin suspend`. Their
  request construction and confirmation gating are covered against a fake panel.
- Backup create/restore/download, database create/rotate, schedule create/run and
  subuser invite were not run live: the panel had no backups, no database host and
  no subusers, and creating them would have left real state behind.
- Only one server on one panel was available, so multi-server resolution was
  exercised against a fake panel rather than a real one.
- `db list` returning 500 is a panel-side condition, most likely no configured
  database host; it was not reproduced against a second panel.
