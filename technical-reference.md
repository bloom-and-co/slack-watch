# Technical Reference: slack-watch

Based on https://github.com/masuidrive/pdh/blob/4d27c41/templates/technical-reference.md

## Architecture overview

Current implementation is a Go CLI with live Socket Mode streaming only. SQLite catch-up and write commands are not implemented yet.

- `cmd/slack-watch/main.go`: CLI entrypoint. Creates an interrupt-aware context and delegates to `internal/app`.
- `internal/app`: command parsing, exit-code mapping, environment token checks, `doctor`, `tail --no-state`, optional channel ID/name preflight, profile lock wiring.
- `internal/slackapi`: minimal Slack Web API boundary for `auth.test`, `apps.connections.open`, `conversations.history` channel access checks, and `conversations.list` channel name resolution.
- `internal/socketmode`: Socket Mode WebSocket runner. Opens a Socket Mode URL, ACKs envelopes, filters/dedupes live events, writes NDJSON, and reconnects after read failure.
- `internal/slackevents`: Slack message event normalization into `slack-watch.event.v1` NDJSON.
- `internal/profilelock`: profile-level non-blocking `flock` used by `tail`.
- `install.sh`: authenticated private-repository installer. Resolves the current platform, downloads fixed-name release assets with `gh`, verifies SHA-256, and atomically replaces the installed binary.
- `scripts/build-release.sh`: cross-builds and packages the three supported Go targets with a checksum manifest.
- `.github/workflows/ci.yml`: runs the full suite and cross-build matrix for pull requests and `main`.
- `.github/workflows/release.yml`: runs tests and publishes tag-matched release assets with the GitHub-hosted runner's `gh` CLI.

## CLI surface

Implemented commands:

```text
slack-watch tail --no-state [--include-self] [--channel ID_OR_NAME] [--once|--max-events N] [--profile NAME]
slack-watch doctor
```

`tail` requires `--no-state` in the current implementation. Stateful SQLite catch-up is intentionally not active in this ticket.

When `--channel ID_OR_NAME` is provided, `tail` verifies the channel before opening Socket Mode. ID-like values are checked directly with `conversations.history`; if that fails, or if the value does not look like a Slack channel ID, `conversations.list` resolves the name and then `conversations.history` verifies read access. Inaccessible channels exit with code 77 instead of waiting silently.

Environment variables:

```text
SLACK_APP_TOKEN
SLACK_BOT_TOKEN
```

Exit codes currently used:

```text
0   success
2   CLI usage error
70  internal error
73  tail already running
77  authentication or permission error
78  configuration error
```

## NDJSON event contract

Live message events are written as compact UTF-8 NDJSON, one JSON object per line, schema `slack-watch.event.v1`.

Top-level messages use `root_ts = ts`. Thread replies include `thread_ts` and use `root_ts = thread_ts`.

Optional empty fields are omitted. `url_private`, token values, and file bodies are not emitted by `internal/slackevents`.

## Distribution

Supported release targets:

```text
darwin/arm64
linux/arm64
linux/amd64
```

Release asset names do not include the version because every GitHub Release has its own asset namespace:

```text
slack-watch_darwin_arm64.tar.gz
slack-watch_linux_arm64.tar.gz
slack-watch_linux_amd64.tar.gz
checksums.txt
```

The public distribution entrypoint uses unauthenticated `curl`. If `SLACK_WATCH_VERSION` is unset, it follows the repository's `/releases/latest` redirect, accepts only a matching `/releases/tag/<version>` URL, and applies the same version validation used by the installer. It downloads `install.sh` from that Git tag to a temporary file and executes it only after the fetch succeeds. The installer receives the resolved `SLACK_WATCH_VERSION` and downloads the matching public release archive and `checksums.txt` with `curl`; `SLACK_WATCH_INSTALL_DIR` overrides the default `$HOME/.local/bin`.

The installer validates the selected archive against `checksums.txt` before extracting it. The final binary is copied to a staging file created inside the destination directory, made executable, and renamed to `slack-watch`, so an existing installation is preserved on download or checksum failure.

## Design decisions

- Go is the implementation language because the target deliverable is a macOS / Linux single binary CLI. 2026-07-30 / initial setup.
- The first implementation ticket covers live `tail --no-state` and `doctor` only; SQLite catch-up is a later ticket. 2026-07-30 / 260730-081428-stream-live-slack-messages.
- Slack timestamps remain strings throughout event conversion. 2026-07-30 / 260730-081428-stream-live-slack-messages.
- The CLI uses `SLACK_APP_TOKEN` for `apps.connections.open` and `SLACK_BOT_TOKEN` for `auth.test`. Token values must not be printed. 2026-07-30 / 260730-081428-stream-live-slack-messages.
- Same-profile `tail` concurrency is prevented with a local non-blocking file lock. 2026-07-30 / 260730-081428-stream-live-slack-messages.
- `tail --channel` uses a minimal history read as a preflight check so missing channel visibility fails before the long-running Socket Mode wait. Channel names require Slack scopes that allow `conversations.list` over the desired conversation types. 2026-07-30 / 260730-081428-stream-live-slack-messages.
- Distribution uses fixed-name archives for `darwin/arm64`, `linux/arm64`, and `linux/amd64`, plus SHA-256 checksums. Public installation uses unauthenticated `curl`, with the bootstrap source and release assets pinned to the same validated tag. The executable distribution contract check covers latest resolution, fetch failure, partial-response non-execution, and version/ref propagation. 2026-08-03 / 260803-033833-add-readme.

## 実装の注意・地雷

- Do not commit Slack token values, webhook URLs, sample real workspace IDs, or captured private Slack message bodies.
- `go build ./cmd/slack-watch` writes a `slack-watch` binary in the repository root; use `go build -o <tmp-path> ./cmd/slack-watch` or rely on `scripts/test-all.sh`.
- Real Slack verification requires `SLACK_APP_TOKEN` and `SLACK_BOT_TOKEN`; absent credentials are recorded as deferred evidence, not as a pass.
- A `v*` tag push publishes a release. Do not push a release tag until the intended commit and generated asset checksums have been reviewed.
