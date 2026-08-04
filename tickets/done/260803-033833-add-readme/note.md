# Work Notes: 260803-033833-add-readme

## Status: PDH-human-review

## Scope change: release and installation

- 2026-08-03 user requested GitHub Actions builds for macOS arm64, Linux arm64, and Linux amd64, plus a one-command installer and README instructions.
- This materially expands the original docs-only ticket and invalidates the previous implementation review evidence for the final ticket state.
- `gh repo view` confirmed `bloom-and-co/slack-watch` is private. Unauthenticated `raw.githubusercontent.com` and release downloads therefore cannot be the primary installer path without changing repository visibility.
- Proposed default: keep the repository private, use an authenticated `gh api ... | sh` entrypoint, build checksummed release archives, and publish initial `v0.1.0` after approval.
- 2026-08-03 user explicitly approved the revised AC with private visibility and initial version `v0.1.0`.
- Superseded initial decision: public conversion was rejected while the original history still contained workspace-specific verification evidence. The later user-authorized clean-history migration resolved this blocker.
- 2026-08-03 user explicitly authorized deleting reachable history and force-overwriting refs. Ticket scope reopened to sanitize all public refs/history, replace personal commit email with a GitHub no-reply address, switch the installer to an unauthenticated public `curl` path, reissue `v0.1.0`, independently re-audit, and then make the repository public.
- Before destructive work, all local heads, remote-tracking refs, and `v0.1.0` were saved to a mode-0600 bundle outside the repository at `../backups/slack-watch-pre-public-20260803.bundle`; `git bundle verify` passed.

## Scope change: fixed installer URL on Hangar Sites

- 2026-08-04 user requested `curl slack-watch.aboutme.style | sh`, asked that the install path remain independent of `gh`, and approved the proposed AC by instructing implementation to proceed.
- The hosted file is a thin POSIX shell bootstrap only. It resolves the latest stable GitHub Release tag once, downloads that tag's `install.sh` completely, and delegates platform mapping, checksum verification, staging, and atomic replacement to the existing installer.
- The approved production surface is Hangar Sites subdomain `slack-watch`, access mode `public`, with custom expiry `2099-12-31`.
- This scope reopens `PDH-implement` and invalidates the previous final review/verify evidence only where the hosted bootstrap, README, tests, deployment, and public install journey are affected. AC 1-12 evidence remains unchanged unless the new diff modifies it.

## Scope change: automatic local configuration

- 2026-08-04 user requested automatic `.env` loading and proposed `.slack-watch.yaml`, then required permission `0600` and a Git ignore guard for secret files inside a worktree.
- The user approved the concrete split: OS user config and `.env` may contain credentials; project `.slack-watch.yaml` is commit-safe and rejects credentials; process environment wins; file values are not exported; CLI flags win over YAML defaults.
- Secret-bearing files must be regular files with exact mode `0600`. Inside Git, they must be untracked and matched by a rule from a tracked repository `.gitignore`; unverifiable safety fails closed before Slack API use.
- This reopens `PDH-implement` and invalidates the prior final review/verify/human-review evidence for configuration startup, README setup, tests, and the local `doctor`/`tail` journey. Installer/public migration evidence is unaffected.
- YAML parsing will use the maintained official YAML organization module `go.yaml.in/yaml/v3` with known-field validation. Version `v3.0.5` is stable; v4 remains release-candidate as of implementation.

## Scope change: self-contained agent-readable help

- 2026-08-04 user requested that an agent can read `--help` and understand every current feature.
- AC 23 makes the observable boundary explicit: all three help entrypoints are config/API-free and identical; the text covers commands/options, config precedence and safety, channel preflight, NDJSON/filtering, locking, exit codes, examples, and unimplemented scope.
- This reopens `PDH-implement` only for help text, its tests, and synchronized docs. AC 1-22 evidence remains applicable unless the help diff regresses it.

## Scope change: self-update command

- 2026-08-04 user requested `slack-watch update` to execute the previously documented guarded installer journey and explicitly approved AC 24.
- The command downloads `https://slack-watch.aboutme.style` with HTTPS-only `curl` arguments to a temporary file, then invokes `sh` only after a complete successful fetch. It does not construct or execute a shell pipeline.
- Unless `SLACK_WATCH_INSTALL_DIR` is already set, the current executable's symlink-resolved directory becomes the install target. `SLACK_WATCH_VERSION` remains an optional caller override.
- The update path bypasses local Slack configuration and all Slack API setup. Child stdout/stderr remain visible; download or installer failure maps to exit `70`; temporary files are removed.
- This reopens `PDH-implement` for the CLI surface, updater boundary, permanent tests, help, README, and technical reference. AC 1-23 evidence remains applicable unless this diff regresses it. The public `v0.1.0` still cannot initiate an update because it predates the command.

## PDH-ticket-review. Ticket contract check
<!-- 実装前に ticket の契約を確認する。
     Why が product-brief.md に接続しているか、AC が観察可能か、
     Design Decisions / Out-of-scope / Dependencies が実装 agent に十分か、
     Architectural Invariants と矛盾しないか、ユーザ承認が必要な未確定判断が残っていないかを記録する。 -->

- Why は product-brief.md の local `slack-watch tail` NDJSON workflow と接続している。
- AC は `README.md` の記載内容として観察可能。
- Design Decisions / Out-of-scope / Architectural Invariants check は docs-only 実装に十分。
- User request 「readmeも書いて」により README 追加は承認済み。クローズは明示承認待ち。
- Public scope review: AC 9 is observable through an unauthenticated README bootstrap and actual public release install. AC 12 is observable through current-tree/full-history scans, sanitized author/tagger metadata, remote ref enumeration, independent audit, and GitHub visibility metadata.
- Destructive boundary: user explicitly approved force overwrite. A verified local bundle is the rollback artifact; remote branch/tag deletion or force-update is limited to `bloom-and-co/slack-watch` refs discovered before rewrite.
- Secrets boundary: ignored local `.env` and token values are not read, copied, committed, bundled into release assets, or included in audit reports.

## PDH-implement. 実装ログ
<!-- 1 agent が investigate + implement + tests を 1 session で完遂する。
     実コードを読みながら直接実装し、設計判断 / scope 拡張・縮小の判断 / 実コードで発見した事実をここに append する。
     論理単位ごとの commit hash 一覧も記録する (mega-commit 禁止。commit 数は gate ではない)。 -->

- Added repo-root `README.md` in Japanese.
- README covers current scope, unimplemented scope, Slack App/token setup, channel invite assumptions, build/test/doctor/tail commands, NDJSON examples, field meanings, filtering, exit codes, and PDH development notes.
- Real token values were not copied into README; examples use shortened placeholders.
- `go run ./cmd/slack-watch --help` was attempted during README drafting but did not return promptly and was interrupted. README command/behavior descriptions were based on existing implementation files and `technical-reference.md`.
- `bash scripts/fast-checks.sh` passed: 3 checks passed.
- Commits:
  - `33541dc` docs(ticket): define README scope
  - `8c7aed6` docs(ticket): add README work note
  - `64f7b7e` [260803-033833-add-readme] docs: add project README

### Release distribution implementation (expanded approved scope)

- TDD RED was observed before implementation:
  - installer test exited 127 because `install.sh` did not exist.
  - release build test exited 1 because `scripts/build-release.sh` did not exist.
- Added a POSIX installer for the private repository. It maps Darwin/arm64, Linux/arm64 or aarch64, and Linux/amd64 or x86_64 to fixed release asset names, downloads with authenticated `gh`, verifies SHA-256, and renames a same-directory staging file into place.
- Added a release builder for `darwin/arm64`, `linux/arm64`, and `linux/amd64`. Archives contain one executable named `slack-watch`; `checksums.txt` contains three entries.
- Added permanent installer tests for all supported platform mappings, default and custom install directories, successful install, version override, unsupported platform, checksum mismatch, download failure, and same-directory final rename.
- Added permanent release tests for the three archives, executable mode, real Mach-O/ELF target formats, and checksum verification. Both suites run from `scripts/test-all.sh`.
- Added PR/`main` CI and `v*` release workflows. `actions/checkout` is pinned to `3d3c42e5aac5ba805825da76410c181273ba90b1` (v7.0.1) and `actions/setup-go` to `b7ad1dad31e06c5925ef5d2fc7ad053ef454303e` (v7.0.0). CI has `contents: read`; only the release job has `contents: write`.
- GitHub workflow decisions were checked against:
  - https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax#permissions
  - https://cli.github.com/manual/gh_release_create
- Updated README with private authenticated install, default/custom destination, version selection, source build, release procedure, supported targets, and generic Slack channel examples. Updated `technical-reference.md` with the current distribution architecture; the earlier README-only technical-reference note is superseded by this expanded implementation.
- Final implementation commits:
  - `e1408e9` feat(distribution): add checksummed release installation
  - `d590f4f` ci(actions): test build and publish releases
  - `6ac18a6` test(distribution): run installer and release checks
  - `eae2bc6` docs(distribution): document private release installation
  - `bd051d5` test(ticket): verify distribution contract
  - `2b733d9` test(installer): verify default install directory
- Final verification output:
  - `sh -n` / `bash -n`: pass, no output.
  - installer tests: `6 passed`.
  - release build tests: `3 archives passed`; all three archive checksums reported `OK`.
  - direct cross-build: Darwin arm64 Mach-O, Linux arm64 ELF aarch64, Linux amd64 ELF x86-64.
  - `scripts/test-all.sh`: `Passed: 5 / 5` (fast-checks, installer, release build, Go test, Go build).
  - uncached `go test -count=1 -timeout=60s ./...`: six package paths passed; package times ranged from 0.346s to 1.487s.
  - ticket-local distribution contract: `12 passed`.
  - locally cross-built Darwin arm64 binary started, printed CLI usage to stdout, emitted no stderr, and exited 0.
- Read-only GitHub verification: repository visibility is `PRIVATE`; release `v0.1.0` is not present. Per the execution boundary, no push, tag, release, or visibility change was performed.
- Structural duplicate scan skipped: `similarity-generic` is unavailable, and the documented supported language map does not include shell.

### Adopted PDH-review finding fixes

- Rewind RED was confirmed in the executable ticket-local distribution check before the README change: direct API output piping, missing installer ref pin, release examples using `./slack-watch`, and missing executable bootstrap markers all failed; exit status was 1.
- Replaced the direct `gh api ... | sh` entrypoint with a POSIX `sh -c` block that pins `SLACK_WATCH_VERSION=v0.1.0`, fetches `install.sh?ref=$SLACK_WATCH_VERSION` into a `mktemp` file, and invokes it only after `gh api` succeeds. The same entrypoint accepts `SLACK_WATCH_INSTALL_DIR`.
- Updated release-installed `doctor` and `tail` examples to invoke `slack-watch` through `PATH`; only the Source build section retains `./slack-watch`.
- Added executable regression coverage for fetch failure, partial-response non-execution, version/ref pinning, and custom install-directory propagation. Synchronized the distribution contract in `technical-reference.md`.
- Implementation commit: `706cb78` `[260803-033833-add-readme] fix(distribution): guard and pin installer bootstrap`.
- Verification: ticket-local distribution contract `16 passed`; `scripts/test-all.sh` `Passed: 5 / 5`, including installer `6 passed`, three release archives with all checksums `OK`, Go test, and Go build.

### GitHub Actions release test regression

- GitHub Actions release run `30785479719`, job `91598106060`, built all three release assets, verified all three checksums, and passed Go test/build. Only `scripts/tests/test-release-build.sh` failed because Ubuntu `file(1)` reports the Darwin binary facts in a different order than the test's macOS-derived ordered regex.
- TDD RED: an Ubuntu-order `Mach-O 64-bit arm64 executable` fixture failed the previous `Mach-O 64-bit executable arm64` assertion with exit status 1.
- The release test now requires binary format and architecture as independent facts: `Mach-O 64-bit` plus `arm64`, `ELF 64-bit` plus `ARM aarch64`, and `ELF 64-bit` plus `x86-64`. Executable mode, archive contents, and checksums remain separately required.
- Verification: affected release-build test `3 archives passed` with all three checksums `OK`; `scripts/test-all.sh` `Passed: 5 / 5` (fast-checks, installer, release build, Go test, Go build).

### Final verify fixes

- Renamed the executable distribution contract from `tests/test-distribution-contract.sh` to the PDH runner contract `tests/test-ticket-local.sh`; its existing distribution checks remain intact.
- TDD RED through `./scripts/test-ticket-local.sh 260803-033833-add-readme` failed on the missing concrete `message.channels` README setting with exit status 1.
- Updated the Slack App setup from generic descriptions to the implementation's exact public/private configuration: app-level `connections:write`; Bot Events `message.channels` and `message.groups`; Bot Token Scopes `channels:history`, `channels:read`, `groups:history`, and `groups:read`; `conversations.list` types `public_channel,private_channel`; and Bot membership with mandatory private-channel invite.
- Official Slack references checked: Socket Mode and `connections:write`, `message.channels`, `message.groups`, `conversations.list`, `conversations.history`, and the four channel scopes under `https://docs.slack.dev/`.
- Verification: ticket-local `distribution contract checks: 26 passed`; `scripts/test-all.sh` `Passed: 5 / 5` with installer `6 passed` and release build `3 archives passed`.

### Public installer and history migration

- TDD RED: the curl-based installer tests failed while `install.sh` still required authenticated `gh`; the ticket-local public bootstrap contract also failed against the private bootstrap.
- `e687006` replaces the installer download path with public `curl` requests, validates a fixed or latest release tag, and preserves checksum, archive-content, same-directory staging, and atomic rename behavior.
- `70772c7` replaces the README bootstrap with an unauthenticated guarded `curl` fetch that executes only a completely downloaded, tag-pinned installer. README, technical reference, and the executable ticket-local contract no longer require GitHub CLI authentication.
- Installer tests: `9 passed`, covering all three platforms, custom/default destination, fixed/latest version, partial download failure, checksum mismatch, invalid archive, invalid latest tag, and atomic replacement.
- Ticket-local verification: `fast-checks: 3 checks passed`; `distribution contract checks: 30 passed`.
- Fresh local full suite outside iCloud-backed storage: installer `9 passed`, release build `3 archives passed`, and `Passed: 5 / 5` overall.
- Fresh uncached Go test: five packages `ok`, one package with no test files, zero failures.
- Environment discovery: iCloud had evicted the repo and workspace Go SDK as dataless files, causing unkillable kernel I/O waits. The repo was hydrated, copied to `/tmp` without `.env`, and the Go SDK was freshly extracted there before the green verification. This was an environment failure, not an application test failure.
- Pre-rewrite independent audit: `NOT-PUBLIC-SAFE` because normal refs and GitHub's closed PR ref reach workspace-specific values and personal commit/tag email metadata. No live token, tracked `.env`, or private key was found.
- Migration decision: preserve the existing GitHub repository under a private archive name, create a clean public `bloom-and-co/slack-watch`, and publish only sanitized history so the old GitHub-managed PR ref is never exposed.
- Local rewrite completed with `git-filter-repo`: 48 original reachable commits were rewritten and repacked; no original commit SHA overlaps the rewritten reachable set.
- Full rewritten-history scan found zero matches for the blocked workspace-specific categories and the former personal email. All reachable author/committer metadata and the annotated tagger metadata use the GitHub no-reply address.
- `git fsck --full --no-reflogs --unreachable` reported no unreachable object after rewrite. No `refs/original` or remote-tracking ref survived the rewrite.

### Self-update implementation and verification

- TDD RED: focused app/updater tests failed before `update` dispatch, guarded download, install-target resolution, and failure mapping existed.
- `0637492` added the config/API-free `update` command. It downloads the fixed HTTPS bootstrap to a mode-`0600` temporary regular file, verifies the downloaded descriptor, then runs `sh`; failures retain child stderr, map to exit `70`, and clean up.
- The default install directory is derived from the symlink-resolved running executable. Explicit `SLACK_WATCH_INSTALL_DIR` and `SLACK_WATCH_VERSION` values remain authoritative.
- `fdf20d0` synchronized README, complete agent-readable help, technical reference, and permanent tests. Help now exposes `update` through every accepted help entrypoint without reading an unsafe local config or contacting Slack.
- Independent review found one Major security issue: the updater inherited the complete parent environment, including Slack tokens and unrelated secrets, into `curl` and the hosted installer. `a4a0950` replaced inheritance with an allowlist for execution, locale, proxy, certificate, and the two documented installer variables. Dummy token/unrelated-secret regression tests confirm they are absent from both child processes.
- `99d6bec` made the existing blocking connection test fake race-safe after full `-race` verification exposed a test-only unsynchronized close flag. No production behavior changed.
- Real hosted update passed three journeys: explicit isolated destination, default self-replacement beside a symlink-resolved executable, and a parent environment containing dummy Slack tokens/unrelated secret. Each installed public `v0.1.0` as a mode-`0755` Mach-O arm64 binary without exposing the parent secrets.
- Latest verification at implementation SHA `99d6bec`: focused update tests pass; complete help has 13 byte-identical forms, 235 lines / 9,822 bytes, SHA-256 `4d569785ada82ba6fb681d27518cacf0d7f03bb6fba78a375c4ba9839e433880`; `scripts/test-all.sh` reports `Passed: 6 / 6`; ticket-local checks report fast `3`, hosted `9`, distribution contract `52`; `go test -race -count=1 ./...` and `go vet ./...` pass.
- The Product Brief already contained catch-up/thread/write intent, but concrete backlog tickets were missing. `e7d61ed` adds priority-1 `260804-071731-recover-new-slack-history` for both stopped-period top-level messages and recent-thread replies, plus `260804-071731-add-slack-write-commands` for post/reply/image/reaction operations.

## PDH-review. 品質検証結果
<!-- PDH-review-1 / PDH-review-2 のように attempt ごとに記録する。
     独立 reviewer（1 人以上。構成と model は CLAUDE.md「チーム構成・モデル設定」）の
     実装後 review 結果を統合。
     2 attempt 同種 Critical 再発で root cause 診断 → escalation。
     実装後 review 特有 gate: Ticket 不可侵 / logical commit cadence / E2E real API / テスト全件 PASS -->

### Findings (PDH-review-1, superseded docs-only scope)
<!-- 記録・分類・提示の運用は pdh-dev `_review.md`
     「スコープ外問題と過剰実装の扱い」が正。 -->

| # | 観点 | Sev | 要旨 | 判定 | 理由 |
|---|---|---|---|---|---|
| 1 | Scope | - | README addition only | OK | Code, Slack scopes, release packaging, and CI were not changed. |
| 2 | Secrets | - | Token leakage check | OK | Diff grep found no real-looking `xoxb-` / `xapp-` token values. |
| 3 | Test gate | Major | `scripts/test-all.sh` did not complete because `go test ./...` hung after fast-checks passed | Deferred | This ticket is docs-only. The hang also reproduced with `go test -run '^$' -count=0 ./internal/app`; record as residual verification risk before close. |

This attempt predates the approved release/install scope expansion and is not evidence for the current diff.

### Findings (PDH-review-2, SHA `f669fb1`)

| # | 観点 | Sev | 要旨 | 判定 | 理由 |
|---|---|---|---|---|---|
| 1 | Bootstrap failure | Major | READMEの `gh api ... \| sh` はAPI/network失敗をpipelineで隠し、error bodyをshellへ渡し得る | Fixed | `706cb78`でfetch-then-executeへ変更し、失敗/partial body非実行checkを追加。 |
| 2 | End-to-end path | Critical | default install後のREADME実行例が `./slack-watch` のため、repo rootにbinaryがない利用者はdoctor/tailを実行できない | Fixed | `706cb78`でrelease利用例をPATH上の `slack-watch` に統一。 |
| 3 | Reproducibility | Major | version指定時もmutableなdefault branchのinstallerを実行する | Fixed | `706cb78`でinstaller sourceとrelease assetを同じ明示tagへ固定。 |
| 4 | Release evidence | Major | `v0.1.0`が未作成でREADMEのrelease-backed installを実動確認できない | Fixed | GitHub Actions run `30785750200`がreleaseを公開。実assetからmacOS arm64へinstallし起動確認済み。 |
| 5 | Evidence freshness | Major | docs-only時点のreview/technical-reference記録がexpanded scopeと矛盾する | Fixed | expanded scopeのreview、technical reference、release evidenceを最新化。旧記録はsupersededと明記。 |

- Cross-model review: implementation workerとは別モデルのCode ReviewerとWhy end-to-end reviewerを使用。
- Director direct read: checksum/archive validation、same-directory staging、workflow permission、tag triggerを確認。上記以外のCritical/Majorはなし。

### Finding-limited confirmation (SHA `8d68736`)

- Code Reviewer: bootstrap failure finding is resolved; no directly introduced Critical/Major regression.
- Why end-to-end reviewer: installed command path and immutable installer-ref findings are resolved; no directly introduced Critical/Major regression.
- Review scope was limited to the original findings, reproduction conditions, and `706cb78` fix diff as required.

### GitHub Actions and release evidence

- First release run `30785479719` failed only because the release test assumed macOS `file(1)` word order; no release was published.
- `f4048b6` changed the test to verify format and architecture as independent facts. Local full suite: `Passed: 5 / 5`.
- Release run `30785750200` at source SHA `f4048b6` passed: test job `1m40s`; build-and-release job `19s`; all steps green.
- Published private release: `https://github.com/bloom-and-co/slack-watch/releases/tag/v0.1.0` with `checksums.txt` and three archives for darwin/arm64, linux/arm64, linux/amd64.
- Actual release install on macOS arm64 used the README-equivalent authenticated, tag-pinned bootstrap with a ticket-local install directory. Installer output: `installed slack-watch v0.1.0 to .../actual-release-bin/slack-watch`.
- Installed binary inspection: `Mach-O 64-bit executable arm64`. Running it with no arguments printed the CLI usage and exited `0`.
- The Codex environment exported unsupported `C.UTF-8` locale variables, so macOS `perl`/`tar` emitted locale fallback warnings during the successful install. This did not affect checksum verification, extraction, installation, or startup.

### Final independent verification (SHA `51f3e8b`)

- AC verifier: `11 VERIFIED / 0 NOT VERIFIED`; Why end-to-end `VERIFIED`. The previous AC 2 gap is resolved by the concrete Slack Event Subscription and Bot Token Scope names.
- QA: overall `PASS`; mandatory command groups `3 PASS / 3`.
- Ticket-local runner: `fast-checks: 3 checks passed`; `distribution contract checks: 26 passed`.
- Full suite: installer `6 passed`; release build `3 archives passed`; `Passed: 5 / 5`.
- Uncached Go test: five packages `ok`, one package with no test files, zero failures.
- GitHub Actions run `30785750200`: `completed` / `success`; private `v0.1.0` has all four expected assets uploaded and its annotated tag targets `f4048b6`.
- Surface Observer evidence remains applicable because `f4048b6..51f3e8b` changes only README, ticket note, and the ticket-local test.
- Evidence caveat only: no PR/`main`-event CI run exists yet; workflow trigger configuration is direct evidence and the same build/test path passed in the Release workflow. This is non-blocking for AC 6.

### Public migration final evidence (source SHA `1ff387e`)

- The original GitHub repository was renamed to `bloom-and-co/slack-watch-private-history-20260803` and remains `PRIVATE`; unauthenticated API access returns `404`.
- A new `bloom-and-co/slack-watch` was created as `PUBLIC` with only sanitized `main`, the current feature branch, and annotated `v0.1.0`. No `refs/pull/*` is advertised.
- Main CI run `30789686846`: `success`; test job and all three cross-build jobs passed. This supersedes the prior AC 6 evidence caveat with a real `main` push execution.
- Release run `30789704178`: `success`; full suite `Passed: 5 / 5`, installer `9 passed`, release build `3 archives passed`, and publication succeeded.
- Public `v0.1.0` contains `checksums.txt` and three uploaded archives. The annotated tag and release source dereference to the sanitized source SHA.
- Unauthenticated README bootstrap ran under `env -i`, installed the actual public macOS arm64 asset, and started the Mach-O arm64 binary with exit `0`. Sanitized `doctor` exited `78`, kept stdout empty, and printed no token value.
- Independent QA: `PASS`; ticket-local `30 passed`, full suite `5 / 5`, uncached Go test five packages `ok`, three public asset checksums `OK`, and public bootstrap/install/startup all passed.
- Independent final public audit: `PUBLIC-SAFE`, blocker `0`. A fresh clone scanned 33 commits and 108 unique blobs; old object prefixes, old pull refs, workspace-specific values, personal email, credential/key material, and tracked `.env` each had zero matches.
- Non-blocking audit recommendation: retain automated secret scanning and repeat reachable-history auditing before future visibility or release migrations.

### Hosted installer implementation

- TDD RED: the new permanent hosted-bootstrap suite failed because `site/index.html` did not exist. After the first implementation it passed `6` cases.
- `5c05e71` added the tracked Hangar Sites payload, permanent hosted-bootstrap tests, and the full-suite entry. The bootstrap resolves latest once, pins the installer to that tag, and never invokes `gh`.
- Ticket-local RED then failed on the missing fixed URL. `84779ae` replaced the duplicated README bootstrap with the fixed Hangar Sites URL, documented version/install-directory propagation, and synchronized the technical reference.
- Independent security review found that the scheme-less shortcut uses plaintext HTTP and that piping the first fetch directly to `sh` cannot reliably propagate a fetch failure. It also requested empty-installer, child-exit, cleanup, and truncated-bootstrap coverage.
- `5448759` made the documented primary path HTTPS-only and fetch-then-execute, wrapped the hosted payload in one compound command so a truncated response cannot execute, rejects an empty installer, and expanded the permanent suite to `9` cases. The scheme-less shortcut remains functional only because AC 13 explicitly requires it; README marks it non-recommended.
- Focused verification: `hosted bootstrap: 9 passed`; ticket-local `fast-checks: 3 checks passed`, `distribution contract checks: 35 passed`.
- Full suite with the workspace Go SDK on `PATH`: installer `9 passed`, hosted bootstrap `9 passed`, release build `3 archives passed`, all Go packages passed, and `Passed: 6 / 6`. An initial run without Go on `PATH` correctly failed the release-build and toolchain-presence gates; rerunning with the available SDK resolved that environment setup failure.

### Hangar Sites production evidence

- The existing site list had no `slack-watch` subdomain. A new site was created as `internal`, then renamed to `slack-watch`, loaded with exactly one `index.html`, verified, and only then changed to `public`.
- Production metadata: `https://slack-watch.aboutme.style/`, access mode `public`, expiry `2099-12-31T14:59:59.000Z`, one file, `1389` bytes.
- Local, Hangar MCP, anonymous HTTPS, and anonymous HTTP content all matched SHA-256 `06255a5b99d53e00363a0eb78d3aaf6ed5ff0549e8eb9091c7b8b908745fa9d0`. HTTPS returned `200`, `Content-Type: text/plain; charset=utf-8`, and `Cache-Control: private, no-store`.
- Under an empty environment, three production journeys installed the public `v0.1.0` macOS arm64 release: the guarded HTTPS README path, the AC 13 scheme-less shortcut, and the guarded path with `SLACK_WATCH_VERSION=v0.1.0`. All installed binaries were mode `0755`, identified as Mach-O 64-bit arm64, printed usage, emitted no startup stderr, and exited `0`.
- Review follow-up: GitHub reports the current release as mutable. Enabling immutable releases would harden tag/assets against maintainer replacement, but changes a shared repository setting and is outside the approved AC; it is retained as an explicit follow-up for human review.

### Hosted installer final review and verification (implementation SHA `ff6eef3`)

- Cross-model security review found no remaining Critical or Major finding in the hosted bootstrap, README path, or permanent tests. It confirmed that the earlier fetch-status, partial-response, empty-installer, cleanup, child-status, and truncation findings are resolved.
- Two independent QA attempts did not complete their requested command set and are not counted as verification evidence. The second attempt confirmed only a clean fresh clone at exact SHA `ff6eef3` before it was interrupted (`0/3` requested command groups run).
- Per the PDH fallback for an unavailable review wing, the final gate uses the completed cross-model review plus Director direct read and execution. Director verification covered all AC 13-17 paths, the unchanged AC 1-12 surface, production metadata/content hash, anonymous latest/fixed-version installs, binary startup, and the permanent test suites.
- No Critical or Major finding remains. Follow-up only: the exact scheme-less AC 13 shortcut is weaker than the README's recommended guarded HTTPS path; it remains available because the user explicitly requested that spelling. GitHub release immutability is also a separate repository-hardening follow-up.
- Verification limitation: `shellcheck` is unavailable in this environment. POSIX syntax, focused failure-path tests, the full suite, and real production installs passed.

### Automatic configuration implementation and verification

- TDD RED: focused Go tests failed because `internal/settings` and `LoadSettings` did not exist. Later review regressions were also reproduced before fixes: subcommand help invoked the loader, symlink-ancestor/pathspec tests failed, descriptor identity validation was absent, and pre-open metadata validation was absent.
- `ada97e1` added strict `.env`, OS user YAML, and project YAML loading; process-environment precedence; internal-only credential values; mode/Git safety checks; and app integration.
- `33407c7` documented credential paths, precedence, mode `0600`, tracked `.gitignore` requirements, remediation, project YAML defaults, and the lack of encrypted secret storage. It synchronized CLI help, technical reference, and the ticket-local contract.
- `47e2d4e` resolved all adopted review findings: subcommand help bypasses config/API use; symlinked ancestors are canonicalized; secret reads stay on the validated descriptor; Git probes use literal pathspecs; user config accepts credentials only; non-regular files are rejected before open.
- YAML parsing uses the official YAML organization module `go.yaml.in/yaml/v3` at stable version `v3.0.5`, with known-field validation.
- Final full suite: fast-checks `3`, installer `9`, hosted bootstrap `9`, release build `3 archives`, Go test and Go build all passed; summary `Passed: 6 / 6`.
- `go test -race -count=1 ./...`: every Go package passed. `go vet ./...`: pass with no output. Ticket-local: fast-checks `3`, hosted bootstrap `9`, distribution contract `43`.
- Independent AC verifier: AC 18-22 all `VERIFIED`; focused app/settings tests had `25` leaf cases passed, `0` failed, `0` skipped. No regression to AC 1-17 was observed.
- Real CLI verification: mode `0644` `.env` failed before Slack with exit `78`; the existing ignored/untracked `.env` was changed to mode `0600`; with both token variables removed from the process environment, `slack-watch doctor` loaded the file automatically, returned valid success JSON, emitted no stderr/token value, and confirmed Socket Mode. `doctor --help` and `tail --help` also succeeded without loading an intentionally unsafe file.

### Findings (PDH-review config scope)

| # | Sev | Finding | Decision | Result |
|---|---|---|---|---|
| 1 | Major | `doctor --help` / `tail --help` could load config or call Slack | Adopted | Fixed in `47e2d4e`; exit `0`, loader/API calls `0`. |
| 2 | Major | Symlinked ancestor could hide a Git worktree | Adopted | Fixed in `47e2d4e`; canonical-path regression test passes. |
| 3 | Major | Validation/read pathname reopen allowed file replacement race | Adopted | Fixed in `47e2d4e`; pre/post metadata and `os.SameFile`, then same-descriptor read. |
| 4 | Major | Git `.gitignore` source probe treated legal filename characters as pathspec | Adopted | Fixed in `47e2d4e`; literal pathspec and `star*dir` regression test pass. |
| 5 | Minor | User config accepted an undocumented tail-default layer | Adopted | Fixed in `47e2d4e`; user config now accepts credentials only. |
| 6 | Major | Symlink to FIFO could block because type rejection happened after open | Adopted | Fixed in `47e2d4e`; pre-open regular-file/mode validation confirmed by re-review. |

- Finding-limited independent re-review: original findings `5 RESOLVED / 0 UNRESOLVED`; fix regression `1 RESOLVED`; no directly caused regression remains. Unfixed configuration finding count: follow-up `0`, rejected `0`.

### Complete CLI help implementation and verification (SHA `200774a`)

- TDD RED: the expanded `TestHelpMentionsCommands` failed on the old short help because the required `SYNOPSIS` and contract sections were absent. The profile-validation regression test later failed because invalid `--profile` names and their exit path were not documented.
- `1122917` replaced the short usage text with a self-contained 202-line CLI reference and permanent tests for section content, all accepted help forms, byte-identical output, and configuration/API bypass.
- `200774a` fixed the adopted review finding by documenting invalid profile names and lock/profile exit `70` behavior.
- Runtime verification used a real binary in a directory containing an intentionally unsafe mode-`0644` dummy `.env`: no arguments plus `-h`, `--help`, `help`, and all doctor/tail variants produced 10 byte-identical outputs, 10 empty stderr files, and exit `0`. Output was 202 lines / 8,182 bytes with SHA-256 `3c82e02e558b83b34c3c3aa8f081e3221c384f07e6631cf23067a438a9009a6b`.
- Latest full suite: fast-checks `3`, installer `9`, hosted bootstrap `9`, release build `3 archives`, all Go packages, and Go build passed; summary `Passed: 6 / 6`. `go test -race -count=1 ./...` passed all Go packages, `go vet ./...` passed, and ticket-local reported distribution contract `45`.
- Two initial independent reviewer attempts did not return a result and are not counted as evidence. A different-model independent reviewer then reviewed SHA `1122917`, found the profile documentation omission, and marked AC23 not verified. After `200774a`, the same reviewer returned `RESOLVED` and found no Critical/Major regression in the fix delta.

### Findings (PDH-review help scope)

| # | 観点 | Sev | 要旨 | 判定 | 理由 |
|---|---|---|---|---|---|
| 1 | doc sweep / error boundary | Minor | `--profile`の無効値制約と、そのlock/profile errorがexit `70`になることがhelpにない | 採用 | AC23の全option・exit code自己完結性に直結するため`200774a`で修正し、同reviewerが`RESOLVED`を確認。 |

- Unfixed help-scope finding count: follow-up `0`, rejected `0`.

### Findings (PDH-review self-update scope)

| # | 観点 | Sev | 要旨 | 判定 | 理由 |
|---|---|---|---|---|---|
| 1 | secret boundary | Major | updater childが親processの全環境を継承し、Slack tokenや無関係なsecretを`curl`/bootstrapへ渡す | 採用・解消 | `a4a0950`で必要変数だけのallowlistへ変更。finding限定の同reviewerが`RESOLVED`、AC reviewerもAC24 `VERIFIED`を確認。 |

- Two independent reviewers examined the implementation at `fdf20d0`: the AC reviewer verified AC 24, and the end-to-end reviewer reported the environment-forwarding Major above.
- After `a4a0950`, the finding-limited end-to-end review reported `RESOLVED` with no directly introduced Critical/Major regression. The AC reviewer rechecked the fix delta and retained `VERIFIED` with no Critical/Major finding.
- Unfixed self-update finding count: follow-up `0`, rejected `0`.

## PDH-verify. プロセスチェックリスト
PDH-verify 完了検証時にチェックする。
- [x] PDH-ticket-review: Why が product-brief.md に接続し、AC が観察可能で、ユーザ承認済み
- [x] PDH-ticket-review: Design Decisions / Out-of-scope / Dependencies / Architectural Invariants check が確認済み
- [x] PDH-review: Directorが採用したCritical/Majorが解消し、非採用findingの分類根拠を記録
- [x] PDH-implement: implementor が論理単位ごとに commit し、mega-commit にしていない
- [x] PDH-implement: `scripts/test-all.sh` 全スイートパス確認済み
- [x] PDH-implement: 外部 provider 経由 path は実 API 200確認済み（Hangar bootstrap、public GitHub release、実Slack doctor）
- [x] PDH-implement: ticket の AC / Architectural Invariants / out-of-scope が implementor によって書き換えられていない
- [x] PDH-verify: AC 1-12 は独立 Agent、AC 13-17 は cross-model review と Director direct verification、AC 18-22 は独立 AC verifier と実CLI、AC 23はdifferent-model reviewと実binary、AC 24は独立reviewと実update journeyで実質達成を確認済み
- [x] PDH-verify: Surface ObserverはCLI/backend ticketのためskip。実binaryのhelp/config/update journeyでobservable surfaceを確認済み
- [x] PDH-verify: README、complete help、technical-reference、ticket-local contractをself-updateに合わせて更新済み
- [x] PDH-verify: technical-reference.md 突合済み（下の「Technical reference 更新」欄に記録）
- [x] PDH-human-review: ユーザに差分・検証結果・確認手順を提示し、人間レビューを依頼済み
- [ ] PDH-human-review: ユーザが確認手順を実施し、クローズを明示承認した

## Technical reference 更新
<!-- この ticket の差分に因果がある追記・上書きの内容、または「該当なし」＋理由を 1 行以上必ず書く。
     他 ticket 由来の記述を消したくなったら、消さずにここへ削除候補として記録する。 -->

- Superseded docs-only decision: README追加だけの時点では更新不要だった。
- Expanded scopeでは`technical-reference.md`を更新し、installer、release builder、CI/release workflows、supported assets、authenticated tag-pinned bootstrap、checksum/atomic replace contractを現在形として記録した。
- Final verify fixはREADMEの既存Slack App設定を具体化したdocs/test変更であり、distribution architectureは変わらないためtechnical referenceの追加変更は不要。
- Public migrationで`technical-reference.md`を再更新し、installer/bootstrapの取得経路を認証済み`gh`からpublic `curl`へ同期した。checksum/atomic replace contractは不変。
- Hosted installer追加に合わせて`technical-reference.md`を再更新し、Hangar Sitesの固定URL、latestの1回解決、tag固定installer取得、`gh`非依存、および推奨HTTPS fetch-then-execute経路を同期した。
- Automatic configuration追加に合わせて`technical-reference.md`を再更新し、`internal/settings`、credential source/precedence、project defaults、strict YAML、mode `0600`、tracked `.gitignore`、pre-Slack exit `78`を同期した。
- Complete CLI help追加に合わせて`technical-reference.md`を再更新し、config/API-freeなhelp path、同一help entrypoint、およびagent向け自己完結contractのpermanent testを同期した。
- Self-update追加に合わせて`technical-reference.md`を再更新し、固定HTTPS bootstrap、complete-download-before-execute、symlink-resolved default install先、明示override、child環境allowlist、exit `70`、cleanup契約を同期した。

## PDH-human-review. 人間レビュー
<!-- agent は PDH-verify まで自動で進め、この stage で人間レビューを依頼する。
     ユーザの明示承認なしに PDH-close へ進まない。
     途中で疑問・判断不能・blocker・完了見込みなしが出た場合は、この stage まで待たずユーザに確認する。 -->

- Human review requested after AC `24/24`, completed independent AC/security/help/update review, Director direct production/config/help/update verification, independent `PUBLIC-SAFE` audit, public `v0.1.0` publication, and real Slack `doctor` via automatic `.env` loading.
- User check for this scope: ensure `.env` is ignored/untracked and mode `0600`, remove the two token variables from the shell environment, then run `slack-watch doctor`. Add a credential-free `.slack-watch.yaml` and run `slack-watch tail` to observe YAML defaults.
- Help check for this scope: run `slack-watch --help`, `slack-watch doctor --help`, and `slack-watch tail --help`; each should print the same complete reference without requiring credentials. The currently published `v0.1.0` predates this help, so this check applies to a source build until the approved next release is published.
- Update check for this scope: build the current source once, place the binary in an isolated directory, and run `slack-watch update`. It should invoke the hosted installer without reading Slack config, install beside that binary by default, preserve installer output, and show `v0.1.0` until a newer release is published.
- Roadmap check: TODO `260804-071731-recover-new-slack-history` owns stopped-period top-level messages plus recent-thread replies and explicit thread retrieval. TODO `260804-071731-add-slack-write-commands` owns post/reply/image/reaction operations. TODO `260804-073943-download-slack-files` owns explicit file-ID-based image/file download. None has been started or AC-approved yet.
- Remaining close gate: explicit user approval. Do not run `ticket.sh close` before approval.

## Discoveries
<!-- 実装中に発見した想定外の事実を記録する。
     例: API の未文書化の挙動、ライブラリの制約、既存コードの隠れた依存関係。
     Implementation で対応した場合は実装ログに合わせて、ticket に書き戻しが必要な場合は PM に flag する。 -->

- `go test ./...` hung with no package output after `scripts/test-all.sh` completed fast-checks.
- `go test -run '^$' -count=0 ./internal/app` also hung and was interrupted, while `go list ./...` completed. This appears unrelated to the README change but blocks full automated test confirmation.
- The previous Go "hang" did not reproduce after the release builder completed its first cold cross-compiles. The first uncached build advanced slowly through all three targets and completed; subsequent `scripts/test-all.sh` runs completed in about 10-15 seconds. An uncached test run with a 60-second Go timeout also passed, so no causal link to this ticket's shell/workflow/docs changes was found.
- Superseded: before tag publication, GitHub Actions and AC 10 were externally unverified. Release run `30785750200` and the actual macOS arm64 release install now provide that evidence.
- GitHub Actions run `30785479719`, job `91598106060`, exposed a platform-dependent `file(1)` output order: Ubuntu reports the Darwin binary as `Mach-O 64-bit` and `arm64` in a different order from macOS. Binary format and architecture remain independent required facts.
- During final local verification, iCloud evicted the repo and workspace Go SDK into dataless placeholders, producing kernel I/O waits. Hydrating/copying the repo outside iCloud and freshly extracting the Go SDK resolved the environment issue; both local and GitHub-hosted suites passed afterward.
- Full race verification exposed an unsynchronized `closed` flag only in the app test's blocking connection fake. `99d6bec` replaced it with atomic/once synchronization; repeated focused race runs and the full race suite pass, with no production code change.
- The discussion of stopped-period history and Slack write commands had reached Product Brief and README but had not been converted into TODO ticket directories. `e7d61ed` corrects that process omission with two concrete backlog tickets; the later explicit file-download request is tracked by `260804-073943-download-slack-files`.
- After the backlog/PDH-only edits, ticket-local verification passed again: fast `3`, hosted bootstrap `9`, distribution contract `52`. A fresh full-suite attempt passed all three shell groups but first found no Go on PATH; the discovered temporary SDK lacked its standard library, while the workspace SDK blocked in an iCloud hydration wait even on `go version` and was terminated after more than five minutes. The latest code-bearing SHA `99d6bec` already has green full-suite, race, and vet evidence above; no source or test code changed after it.

## Open Questions
<!-- 実装中の可逆な迷いと採用した default 値を検出時点で append する
     （運用は pdh-coding「Open Questions protocol」が正）。 -->

- Current public latest release `v0.1.0` predates AC 18-24. Publishing the implemented behavior through the fixed installer requires a new `v0.1.1` tag/release after close; explicit user approval is pending. Because `v0.1.0` has no `update` command, the first transition to `v0.1.1` must still use the documented external installer.

## Resume Point
<!-- 中断時の最終 commit・理由・再開手順を記録する（pdh-coding「中断手順」が正）。 -->

- Resume at PDH-human-review on implementation SHA `99d6bec` plus subsequent backlog planning commits. AC is `24/24`, all adopted Critical/Major findings are resolved, and local/real-provider verification is green. Await explicit user approval before close; publishing AC 18-24 requires a separately approved `v0.1.1` release after close.
