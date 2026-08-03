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

## PDH-verify. プロセスチェックリスト
PDH-verify 完了検証時にチェックする。
- [x] PDH-ticket-review: Why が product-brief.md に接続し、AC が観察可能で、ユーザ承認済み
- [x] PDH-ticket-review: Design Decisions / Out-of-scope / Dependencies / Architectural Invariants check が確認済み
- [x] PDH-review: Directorが採用したCritical/Majorが解消し、非採用findingの分類根拠を記録
- [x] PDH-implement: implementor が論理単位ごとに commit し、mega-commit にしていない
- [x] PDH-implement: `scripts/test-all.sh` 全スイートパス確認済み
- [x] PDH-implement: 外部 provider 経由 path は実 API 200 確認済み (deferred の場合は明示記録)
- [x] PDH-implement: ticket の AC / Architectural Invariants / out-of-scope が implementor によって書き換えられていない
- [x] PDH-verify: AC 裏取り Agent が各 AC の実質達成を verify 済み
- [x] PDH-verify: Surface Observer 観察済み (純 backend ticket では skip 可、判断を 1 行記録)
- [x] PDH-verify: ドキュメント更新の要否を確認済み（必要なら `.agents/skills/pdh-update/SKILL.md` or `.claude/skills/pdh-update/SKILL.md`）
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

## PDH-human-review. 人間レビュー
<!-- agent は PDH-verify まで自動で進め、この stage で人間レビューを依頼する。
     ユーザの明示承認なしに PDH-close へ進まない。
     途中で疑問・判断不能・blocker・完了見込みなしが出た場合は、この stage まで待たずユーザに確認する。 -->

- Human review requested after AC `12/12`, final QA `PASS`, independent `PUBLIC-SAFE` audit, public `v0.1.0` publication, real `main` CI, and actual unauthenticated macOS arm64 release install confirmation.
- User check: open the public README, run its guarded curl-based one-command install without GitHub login, then run `slack-watch`. Run `slack-watch doctor` after setting the two Slack token environment variables.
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

## Open Questions
<!-- 実装中の可逆な迷いと採用した default 値を検出時点で append する
     （運用は pdh-coding「Open Questions protocol」が正）。 -->

## Resume Point
<!-- 中断時の最終 commit・理由・再開手順を記録する（pdh-coding「中断手順」が正）。 -->

- Resume at PDH-human-review. Public repository, release, CI, QA, and public-safety audit are green. Confirm the final documentation-only record is pushed and wait for explicit user close approval.
