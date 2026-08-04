# Technical Reference: slack-watch

Based on https://github.com/masuidrive/pdh/blob/4d27c41/templates/technical-reference.md

## Architecture overview

Current implementation is a Go CLI with Socket Mode streaming, SQLite-backed stopped-period recovery, explicit thread snapshot retrieval, and explicit Bot-authored message/image/reaction writes.

- `cmd/slack-watch/main.go`: CLI entrypoint. Creates an interrupt-aware context and delegates to `internal/app`.
- `internal/app`: command parsing, exit-code mapping, environment token checks, `doctor`, stateful/stateless `tail`, `thread`, `post`, `reply`, `reaction`, local text/image validation, channel ID/name preflight, profile lock and state wiring.
- `internal/settings`: strict local configuration loading, credential precedence, project tail defaults, permission checks, and fail-closed Git ignore validation.
- `internal/slackapi`: Slack Web API boundary for auth/socket setup, paginated channel/history/thread reads, channel ID/name resolution, `chat.postMessage`, reactions, and the external file upload sequence.
- `internal/socketmode`: Socket Mode WebSocket runner. Opens a Socket Mode URL, ACKs envelopes, filters/dedupes live events, exposes a ready/event boundary for catch-up coordination, writes NDJSON, and reconnects after read failure.
- `internal/slackevents`: Slack message event normalization into `slack-watch.event.v1` NDJSON.
- `internal/watchstate`: mode-`0600` SQLite storage for channel/thread synchronization metadata and delivered message identifiers. Message bodies and credentials are not stored.
- `internal/catchup`: first-run baseline and later top-level/recent-thread reply recovery with chronological output and stdout-before-state ordering.
- `internal/eventbuffer`: holds live events received while history catch-up is running, then drains them through persistent deduplication.
- `internal/profilelock`: profile-level non-blocking `flock` used by `tail`.
- `internal/updater`: config/API-free self-update boundary. Resolves the current executable, downloads the fixed hosted bootstrap to a validated mode-`0600` temporary file, and runs it with inherited installer overrides.
- `site/index.html`: Hangar Sitesで `slack-watch.aboutme.style` のrootへ配信するPOSIX shell bootstrap。最新release tagを1回だけ解決し、そのtagのinstallerを完全取得してから実行する。
- `install.sh`: public release installer. Resolves the current platform, downloads fixed-name release assets with `curl`, verifies SHA-256, and atomically replaces the installed binary.
- `scripts/build-release.sh`: cross-builds and packages the three supported Go targets with a checksum manifest.
- `.github/workflows/ci.yml`: runs the full suite and cross-build matrix for pull requests and `main`.
- `.github/workflows/release.yml`: runs tests and publishes tag-matched release assets with the GitHub-hosted runner's `gh` CLI.

## CLI surface

Implemented commands:

```text
slack-watch tail [--no-state] [--include-self] [--channel ID_OR_NAME] [--once|--max-events N] [--profile NAME]
slack-watch thread --channel ID_OR_NAME --thread-ts TS
slack-watch post --channel ID_OR_NAME (--text TEXT|--text-file PATH|-) [--image PATH]
slack-watch reply --channel ID_OR_NAME --thread-ts TS (--text TEXT|--text-file PATH|-) [--image PATH]
slack-watch reaction {add|remove} --channel ID_OR_NAME --ts TS --name REACTION
slack-watch doctor
slack-watch update
```

全commandの `--help` は同一の自己完結したreferenceをstdoutへ返し、exit `0`となる。help pathはconfiguration loaderとSlack client生成より前にreturnする。本文はcurrent CLIのcommand/option、Slack App要件、configuration precedence/safety、channel preflight、NDJSON/JSON contract、profile lock、exit codes、examples、unimplemented scopeを列挙する。`internal/app`のpermanent contract testが全sectionと主要用語、および各entrypointの同一性を検証する。

`update`もconfiguration loaderとSlack client生成より前にdispatchされる。引数は受け付けず、`https://slack-watch.aboutme.style`を`curl --proto =https --tlsv1.2`で一時fileへ完全取得する。一時fileは作成時とdownload後で同一のmode-`0600`通常fileであり、非空の場合だけ`sh`へ渡す。既定の`SLACK_WATCH_INSTALL_DIR`はsymlink解決後のcurrent executable directoryで、caller指定済みのinstall directoryと`SLACK_WATCH_VERSION`は保持する。child environmentはruntime/network variablesとinstaller overridesのallowlistで再構成し、Slack tokenと無関係なsecret variablesを渡さない。child stdout/stderrはCLIへ接続し、失敗はexit `70`、一時fileは全経路で削除する。

Stateful `tail` is the default. It connects Socket Mode first, buffers live events, records a silent 30-day baseline on first use, and on later runs emits missed top-level messages plus new replies whose roots are within the 30-day window. The buffer is then drained through the same SQLite delivered-key check. `--no-state` or `tail.no_state: true` disables all stopped-period recovery. State is profile-specific under the OS user cache directory and contains metadata only.

`thread` uses `conversations.replies` with cursor pagination and needs only `SLACK_BOT_TOKEN`. It resolves and verifies the channel with the same rules as `tail`, then emits the current available snapshot in Slack timestamp order with `source = thread`.

`post` and `reply` require exactly one of `--text` and `--text-file`; only `--text-file -` reads stdin. Text is nonempty UTF-8 and limited to 40000 runes. Slack timestamps must match `seconds.fraction` before any API call. `--image` accepts one opened regular PNG/JPEG/GIF after `Lstat`, same-file, size, and detected-content checks, snapshots it to a mode-`0600` temporary file, and fully decodes that snapshot before preflight. The Slack client creates a private file through `files.getUploadURLExternal`, the token-free external upload URL, and `files.completeUploadExternal`, then references the returned `slack_file.id` from a text-plus-image `chat.postMessage` request. `reply` supplies the root `thread_ts`.

`reaction add/remove` call `reactions.add` and `reactions.remove` with the Bot token. Slack's reaction methods operate on the authenticated actor's reaction, so remove does not select another user.

Write commands reuse channel preflight and do not call write APIs after usage, configuration, local image, or preflight failure. Success is one JSON object on stdout. Failure is one JSON object on stderr with a nonzero exit; typed Slack API errors preserve the provider code. Confirmed residual files, provider outcomes that can have partially succeeded, and result-stdout failures use `partial=true` plus every known operation/channel/message/thread/reaction/file identifier. Token, text, image body, and local image path are not reflected into write result/error JSON.

When `--channel ID_OR_NAME` is provided, `tail` verifies the channel before opening Socket Mode. ID-like values are checked directly with `conversations.history`; if that fails, or if the value does not look like a Slack channel ID, `conversations.list` resolves the name and then `conversations.history` verifies read access. Inaccessible channels exit with code 77 instead of waiting silently.

Credential sources, highest priority first:

```text
process environment: SLACK_APP_TOKEN / SLACK_BOT_TOKEN
OS user config:      slack-watch/config.yaml
current directory:   .env
```

The user config path is resolved with `os.UserConfigDir`: `$HOME/Library/Application Support/slack-watch/config.yaml` on macOS and `${XDG_CONFIG_HOME:-$HOME/.config}/slack-watch/config.yaml` on Linux. File values are kept in memory and are not exported with `os.Setenv`.

Current-directory `.slack-watch.yaml` provides `tail.channel`, `tail.profile`, `tail.no_state`, and `tail.include_self` defaults. CLI flags override these values. The project file uses strict known-field decoding and rejects credentials. Secret-bearing `.env` and user `config.yaml` files must be regular mode-`0600` files. Inside a Git worktree they must also be untracked and matched by a rule from a tracked repository `.gitignore`; global excludes and `.git/info/exclude` do not satisfy this contract. Git validation runs before Slack client creation and fails closed with exit code `78`.

Exit codes currently used:

```text
0   success
2   CLI usage error
70  internal error
73  tail already running
77  authentication, permission, channel access, or Slack write error
78  configuration error
```

## NDJSON event contract

Live, catch-up, and thread snapshot message events are written as compact UTF-8 NDJSON, one JSON object per line, schema `slack-watch.event.v1`. Their `source` values are `live`, `catch_up`, and `thread` respectively.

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

The fixed public distribution entrypoint is `https://slack-watch.aboutme.style/`, hosted by Hangar Sites from `site/index.html`. The documented entry command requires HTTPS and downloads the hosted bootstrap completely before executing it. The bootstrap uses unauthenticated `curl` and has no user-side `gh` dependency. If `SLACK_WATCH_VERSION` is unset, it follows the repository's `/releases/latest` redirect exactly once, accepts only a matching `/releases/tag/<version>` URL, and applies the same version validation used by the installer. It downloads `install.sh` from that Git tag to a temporary file, rejects an empty response, and executes it only after the fetch succeeds. The entire hosted script is one shell compound command, so a truncated response is a parse error before any network or install action runs. The installer receives the resolved `SLACK_WATCH_VERSION` and downloads the matching public release archive and `checksums.txt` with `curl`; `SLACK_WATCH_INSTALL_DIR` overrides the default `$HOME/.local/bin`.

The installer validates the selected archive against `checksums.txt` before extracting it. The final binary is copied to a staging file created inside the destination directory, made executable, and renamed to `slack-watch`, so an existing installation is preserved on download or checksum failure.

## Design decisions

- Go is the implementation language because the target deliverable is a macOS / Linux single binary CLI. 2026-07-30 / initial setup.
- The first implementation ticket covers live `tail --no-state` and `doctor` only; SQLite catch-up is a later ticket. 2026-07-30 / 260730-081428-stream-live-slack-messages.
- Stateful recovery stores only channel latest timestamps, thread `reply_count`/`latest_reply`, and delivered `(channel_id, message_ts)` identifiers. Socket Mode is connected before history reads; buffered events and catch-up share the persistent dedupe path. Roots older than 30 days, stopped reactions, and unavailable Slack history remain intentionally unrecovered. 2026-08-04 / 260804-071731-recover-new-slack-history.
- Slack timestamps remain strings throughout event conversion. 2026-07-30 / 260730-081428-stream-live-slack-messages.
- The CLI uses `SLACK_APP_TOKEN` for `apps.connections.open` and `SLACK_BOT_TOKEN` for `auth.test`. Token values must not be printed. 2026-07-30 / 260730-081428-stream-live-slack-messages.
- Credential discovery supports process environment, a private OS user config, and current-directory `.env`, while project defaults live in a credential-free `.slack-watch.yaml`. Secret files require mode `0600` and tracked repository `.gitignore` protection when located in Git. YAML uses strict known-field parsing via `go.yaml.in/yaml/v3`; file values are never exported to child processes. 2026-08-04 / 260803-033833-add-readme.
- Same-profile `tail` concurrency is prevented with a local non-blocking file lock. 2026-07-30 / 260730-081428-stream-live-slack-messages.
- `tail --channel` uses a minimal history read as a preflight check so missing channel visibility fails before the long-running Socket Mode wait. Channel names require Slack scopes that allow `conversations.list` over the desired conversation types. 2026-07-30 / 260730-081428-stream-live-slack-messages.
- Distribution uses fixed-name archives for `darwin/arm64`, `linux/arm64`, and `linux/amd64`, plus SHA-256 checksums. Public installation uses unauthenticated `curl`; a fixed Hangar Sites bootstrap resolves one validated tag, then the bootstrap source and release assets remain pinned to it. The permanent hosted-bootstrap test covers one-time latest resolution, fixed version, fetch failure, partial-response non-execution, `gh` non-use, and version/install-directory propagation. 2026-08-04 / 260803-033833-add-readme.
- Self-update reuses the guarded hosted bootstrap without a shell pipeline. It defaults to replacing the symlink-resolved running installation, while explicit installer destination/version environment variables win. 2026-08-04 / 260803-033833-add-readme.
- Slack writes are explicit subcommands using the Bot token. Successful writes emit identifiers as stdout JSON; failures emit structured stderr JSON. Images use the current external upload sequence and are referenced by `slack_file.id` in `chat.postMessage`, allowing a message timestamp to be returned. 2026-08-04 / 260804-071731-add-slack-write-commands.

## 実装の注意・地雷

- Do not commit Slack token values, webhook URLs, sample real workspace IDs, or captured private Slack message bodies.
- `.slack-watch.yaml` is commit-safe only because credential fields are rejected. Never put Slack tokens in that file; use the OS user config or an ignored mode-`0600` `.env`.
- `go build ./cmd/slack-watch` writes a `slack-watch` binary in the repository root; use `go build -o <tmp-path> ./cmd/slack-watch` or rely on `scripts/test-all.sh`.
- Real Slack verification requires `SLACK_APP_TOKEN` and `SLACK_BOT_TOKEN`; absent credentials are recorded as deferred evidence, not as a pass.
- A `v*` tag push publishes a release. Do not push a release tag until the intended commit and generated asset checksums have been reviewed.
