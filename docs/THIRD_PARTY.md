---
title: Third-party provenance
nav_order: 4
---

# Third-party provenance

The application code in `cmd/` and `internal/` is released into the public domain
under [the Unlicense](../LICENSE). Endpoint paths and payload shapes were researched
against the sources in [RESEARCH.md](RESEARCH.md); no third-party source was copied
into those directories.

`internal/httpx` is shared verbatim with
[steam-cli](https://github.com/Bluscream/steam-cli), which is the same author's work
and likewise public domain.

Runtime-linked Go modules are pinned by `go.mod` / `go.sum` and copied by `go mod vendor`:

| Module | Role | Licence location |
| --- | --- | --- |
| github.com/spf13/cobra | Commands, help, shell completion | `vendor/github.com/spf13/cobra/LICENSE.txt` |
| github.com/spf13/pflag | Flag parsing (Cobra dependency) | `vendor/github.com/spf13/pflag/LICENSE` |
| github.com/inconshreveable/mousetrap | Windows console behaviour (Cobra dependency) | `vendor/github.com/inconshreveable/mousetrap/LICENSE` |

No data files are embedded in the binary.

Reference-only repositories used while researching the API remain under ignored
`.references/` and are not compiled in or redistributed.

Pterodactyl is separately licensed software operated by whoever runs the panel; this
is a third-party client and is not affiliated with or endorsed by the Pterodactyl
project.
