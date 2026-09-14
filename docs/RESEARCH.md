---
title: Research and decisions
nav_order: 2
---

# Research and implementation decisions

## Why replace the Python script

The predecessor was a single 756-line Python file living only in `~/.local/bin`,
with no repository and no history. It worked, and its command shape informed this
one, but it had no tests, hardcoded one panel's hostname as a fallback, printed
credential-bearing startup variables in clear, and exited the process from inside
helper functions, which makes any of it impossible to reuse or test.

## Two APIs, two keys

Pterodactyl exposes a Client API keyed by `ptlc_…` and an Application API keyed by
`ptla_…`. The first acts as the user who created the key; the second is
administrator-scoped and reaches every server, user and node on the panel.

They are modelled as one client with an explicit API selector, and every
administrator-scoped command lives under `pterocli admin`. The credential boundary
is therefore visible in the command tree rather than hidden inside individual
subcommands, and no call can silently escalate from one key to the other. When a
key is missing, the error names which of the two it was and where that kind is
created, because the panel puts them on different pages.

## Endpoint coverage

Paths were taken from the Pterodactyl API documentation and cross-checked against
[pydactyl](https://github.com/iamkubi/pydactyl), whose module layout maps the
surface exhaustively. Relative to the Python tool, this adds backups, databases,
schedules and their tasks, subusers, account and API-key listings, archive
compress/decompress, signed upload and download URLs, and the Application API's
users, nodes, locations, nests, eggs, build limits and suspension.

## Secrets in startup variables

Startup variables are free-form and the panel has no notion of a secret field, yet
in practice they hold RCON passwords, admin passphrases and API tokens. Listing
them is one of the most common things anyone does with a panel CLI, and the output
routinely gets pasted into issues and chat logs.

Values are therefore redacted when the variable *name* suggests a credential, and
the resolved startup command is filtered for the same values, since it interpolates
them. The heuristic excludes `_PORT`, `_HOST`, `_USER` and similar suffixes so a
port named after RCON is not hidden. This is deliberately conservative in the
revealing direction: `--show-secrets` is one flag away, and a false redaction costs
a flag while a false disclosure cannot be undone.

## Error reporting

The panel explains refusals in a structured `errors` array, which is far more
useful than the status code. The shared HTTP layer discards response bodies on
failure so that APIs carrying credentials in the query string cannot echo them
back; Pterodactyl authenticates with a header, so that risk does not apply and body
capture is enabled for this client specifically. Status codes additionally carry a
hint about the usual cause — a 500 from the database endpoints, for instance, most
often means no database host is configured on the panel.

## Destructive operations

`kill`, `reinstall`, `files rm`, `backup delete`, `backup restore`, `db delete` and
`admin suspend` prompt before acting and accept `--yes` for automation. `backup
restore --truncate` states that it deletes every existing file first, because that
flag's name does not convey it.

## Deliberate scope

Not implemented: creating or deleting servers, users and nodes through the
Application API; editing panel settings; the WebSocket console. The first group is
destructive panel administration better done deliberately in the web UI, and all of
it remains reachable through `pterocli api`. A live console needs a WebSocket
dependency and a terminal UI; `logs` reads the log file instead, which shows what
the server wrote rather than only what has streamed since connecting.
