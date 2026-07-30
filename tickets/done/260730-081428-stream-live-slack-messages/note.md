# Work Notes: 260730-081428-stream-live-slack-messages

## Status: PDH-implement (2026-07-30T09:25:00Z)

## PDH-ticket-review. Ticket contract check

- Why: Product Brief の「SlackイベントをMCPやdaemonなしでUnix streamとして受信する」に接続している。
- Consumer surface: CLI (`slack-watch tail --no-state`, `slack-watch doctor`), environment variables (`SLACK_APP_TOKEN`, `SLACK_BOT_TOKEN`), stdout NDJSON, stderr logs, exit code, profile lock, SIGINT handling, Slack Socket Mode live message path。
- AC: すべて観察可能な CLI / Slack event / stdout / stderr / exit code behavior として記述した。
- Ticket review change: 共有仕様本文の再整理版を受け、以前の広い MVP AC を `Ticket 1: Stream live Slack messages` に置き換えた。SQLite catch-up と write command は後続 ticket へ分離した。
- Architectural Invariants: AI-1, AI-2, AI-3, AI-8, AI-10, AI-12 と整合。
- Dependencies: なし。検証には Go toolchain と Slack Custom App credential が必要。
- User approval: 2026-07-30 の「まとめ直してもらったらこれ参照して進めて。」を、Product Brief 更新と Ticket 1 AC の実装開始承認として記録する。
- Gate Remaining: なし。`ticket.sh start` で feature branch を開始済み。

## PDH-implement. 実装ログ

- 2026-07-30T09:25:00Z: User approval「まとめ直してもらったらこれ参照して進めて。」に基づき、Ticket 1 の実装へ進む。
- 2026-07-30T09:25:00Z: Agent 環境には system `go` が無かったため、repo 外の `../tools/go` に Go 1.26.5 darwin/arm64 を展開して検証に使用する。
- 2026-07-30T09:28:00Z: RED `../tools/go/bin/go test ./...` failed because `internal/slackevents` types/functions did not exist.
- 2026-07-30T09:29:00Z: Added `internal/slackevents` conversion and NDJSON writer.
- 2026-07-30T09:29:00Z: GREEN `../tools/go/bin/go test ./...` -> `ok github.com/bloom-and-co/slack-watch/internal/slackevents 0.197s`.
- 2026-07-30T09:31:00Z: RED `../tools/go/bin/go test ./...` failed because `internal/slackapi` client did not exist.
- 2026-07-30T09:32:00Z: Added Slack Web API client for `auth.test` and `apps.connections.open`; errors omit token values.
- 2026-07-30T09:32:00Z: GREEN `../tools/go/bin/go test ./...` -> `ok github.com/bloom-and-co/slack-watch/internal/slackapi 0.247s`; `ok github.com/bloom-and-co/slack-watch/internal/slackevents (cached)`.
- 2026-07-30T09:34:00Z: RED `../tools/go/bin/go test ./...` failed because `internal/profilelock` did not exist.
- 2026-07-30T09:35:00Z: Added Darwin/Linux profile lock using non-blocking `flock`.
- 2026-07-30T09:35:00Z: GREEN `../tools/go/bin/go test ./...` -> profilelock/slackapi/slackevents all ok.
- 2026-07-30T09:38:00Z: RED `../tools/go/bin/go test ./...` failed because `internal/socketmode` runner did not exist.
- 2026-07-30T09:39:00Z: Added Socket Mode runner with envelope ACK, event_id dedupe, NDJSON output, and reconnect loop.
- 2026-07-30T09:39:00Z: GREEN `../tools/go/bin/go test ./...` -> profilelock/slackapi/slackevents/socketmode all ok.
- 2026-07-30T09:42:00Z: RED `../tools/go/bin/go test ./...` failed because `internal/app` CLI layer did not exist.
- 2026-07-30T09:44:00Z: Added `slack-watch tail --no-state`, `slack-watch doctor`, help text, env token checks, SIGINT context, and app-level test seams.
- 2026-07-30T09:45:00Z: `PATH="../tools/go/bin:$PATH" scripts/test-all.sh` PASS: fast-checks, go test, go build.
- 2026-07-30T10:03:37Z: Review fix: Socket Mode `ReadJSON` can block during SIGINT/context cancellation, so Runner now closes the active connection on context cancel and returns cleanly.
- 2026-07-30T10:03:37Z: Review fix: `tail` now acquires the profile lock before Slack auth, so a duplicate process exits nonzero without making unnecessary Web API calls.
- 2026-07-30T10:03:37Z: Review fix: profile names now reject path separators to keep lock files inside the configured lock directory.
- 2026-07-30T10:03:37Z: Review fix: Slack Web API client reports non-2xx responses with sanitized HTTP status/error text.
- 2026-07-30T10:03:37Z: GREEN `../tools/go/bin/go test ./internal/slackapi ./internal/app ./internal/socketmode`.
- 2026-07-30T10:03:37Z: GREEN `PATH="../tools/go/bin:$PATH" scripts/test-all.sh` PASS: fast-checks, go test, go build.
- 2026-07-30T10:03:37Z: GREEN `PATH="../tools/go/bin:$PATH" go test -race ./...`.
- 2026-07-30T10:03:37Z: Environment check found `SLACK_APP_TOKEN` and `SLACK_BOT_TOKEN` missing in the current shell, without printing token values. Real Slack provider verification is deferred until credentials are provided.
- 2026-07-30T10:08:19Z: Pushed feature branch to GitHub and opened draft PR: https://github.com/bloom-and-co/slack-watch/pull/1.
- 2026-07-30T10:08:19Z: Parallel sub-agent review was unavailable; agent did not complete before shutdown. Local PDH-review findings are recorded above.
- 2026-07-30T15:56:11Z: User provided `.env` outside the repo working tree. Confirmed `SLACK_APP_TOKEN` and `SLACK_BOT_TOKEN` are set without printing values.
- 2026-07-30T15:56:11Z: Real Slack `doctor` provider check passed for team `T1234567890`, bot user `U1234567890`, bot ID `B1234567890`, and Socket Mode URL acquisition.
- 2026-07-30T15:56:11Z: Real Slack `example-channel` live check is blocked because bot `example-bot` cannot see/post to channel `C0123456789`: `conversations.info` returned `missing_scope`; `chat.postMessage` returned `channel_not_found`; `conversations.join` returned missing `channels:join`.
- 2026-07-30T15:56:11Z: Review fix after real Slack auth: parse `bot_id` from `auth.test`, use it for self-message filtering, and filter non-normal message subtypes except `bot_message`.
- 2026-07-30T15:56:11Z: GREEN `PATH="../tools/go/bin:$PATH" scripts/test-all.sh` PASS: fast-checks, go test, go build.
- 2026-07-30T15:56:11Z: GREEN `PATH="../tools/go/bin:$PATH" go test -race ./...`.
- 2026-07-30T16:02:06Z: Real Slack history check confirmed the user's `[redacted Slack message]` message is visible in `example-channel` (`C0123456789`), and bot join history is visible.
- 2026-07-30T16:02:06Z: Added `tail --channel CHANNEL_ID` preflight. When provided, tail checks `conversations.history` before Socket Mode streaming and exits 77 if the bot cannot see/read the channel.
- 2026-07-30T16:02:06Z: Real Slack positive check: `tail --no-state --once --channel C0123456789` passed channel preflight and entered Socket Mode wait.
- 2026-07-30T16:02:06Z: Real Slack negative check: `tail --no-state --once --channel C_DOES_NOT_EXIST` exited 77 with sanitized `channel_not_found` error before Socket Mode wait.
- 2026-07-30T16:02:06Z: GREEN `PATH="../tools/go/bin:$PATH" scripts/test-all.sh` PASS: fast-checks, go test, go build.
- 2026-07-30T16:02:06Z: GREEN `PATH="../tools/go/bin:$PATH" go test -race ./...`.
- 2026-07-30T16:10:00Z: User explicitly requested `--channel` name support: ID-like values should be tried as IDs first, then fall back to `conversations.list` name lookup on failure. Ticket contract updated before implementation: added AC 13 and narrowed out-of-scope from all name resolution to output JSON name enrichment.
- 2026-07-30T16:12:22Z: Added `--channel ID_OR_NAME` implementation. Unit tests cover direct ID preflight, name lookup, ID-like fallback to name lookup, paginated `conversations.list`, not-found errors, and token non-disclosure.
- 2026-07-30T16:12:22Z: GREEN `PATH="../tools/go/bin:$PATH" scripts/test-all.sh` PASS: fast-checks, go test, go build.
- 2026-07-30T16:12:22Z: GREEN `PATH="../tools/go/bin:$PATH" go test -race ./...`.
- 2026-07-30T16:12:22Z: Real Slack ID check still passes: `tail --no-state --once --channel C0123456789` enters Socket Mode wait.
- 2026-07-30T16:12:22Z: Real Slack name check currently exits 77 before Socket Mode wait because `conversations.list` returns `missing_scope`; Slack reported required scopes `channels:read,groups:read,mpim:read,im:read`. Token values were not printed.
- 2026-07-30T16:12:22Z: PDH flow self-check: PR is not required by PDH; `ticket.sh` start/close is the canonical branch/merge flow. Previous draft PR is only an auxiliary diff view. Scope expansion required ticket contract update before implementation; this was corrected for AC 13. Remaining deviation: earlier PR/push happened before `ticket.sh close`; do not use PR as PDH close gate.
- 2026-07-30T16:12:22Z: Independent review (Plato) found no blocking issues. Test gap noted: real Slack `--channel example-channel` success path is unverified until Slack App gets `conversations.list` scopes. Added unit coverage for `missing_scope` without token disclosure.
- 2026-07-30T16:24:29Z: Real Slack loop verification in `example-channel` (`C0123456789`) passed. Using Slack Web API `chat.postMessage`, the bot posted a top-level message and a thread reply while `slack-watch tail` was running; `tail --include-self` emitted expected NDJSON for both, and a single `tail --max-events 2 --include-self` process emitted both top-level and reply events in sequence.
- 2026-07-30T16:24:29Z: Real Slack self-filter check passed. With `--include-self` omitted, a bot-authored message posted to `C0123456789` produced no stdout for 7 seconds, then SIGINT exited normally.

## PDH-review. 品質検証結果

### Findings (PDH-review-1)

| # | 観点 | Sev | 要旨 | 判定 | 理由 |
|---|---|---|---|---|---|
| 1 | Correctness | Major | SIGINT/context cancel during a blocking WebSocket read could hang instead of exiting normally. | Adopted/fixed | Added context-cancel connection close in Runner and regression test. |
| 2 | Correctness | Minor | Duplicate `tail` acquired lock after `auth.test`, so an already-running profile still made a Slack API call before failing. | Adopted/fixed | Moved lock acquisition before auth and added regression test. |
| 3 | Security | Major | `--profile` accepted path separators, allowing lock path escape from the configured lock directory. | Adopted/fixed | Reject `/` and `\` in profile names and added regression test. |
| 4 | Observability | Minor | Slack Web API non-2xx responses were decoded without reporting HTTP status. | Adopted/fixed | Added sanitized HTTP status in API errors and token-leak regression test. |
| 5 | Correctness | Major | Slack bot self messages may identify the sender with `bot_id`, and non-normal subtypes like `channel_join` could be emitted as normal messages. | Adopted/fixed | Parse `bot_id`, filter self by user ID or bot ID, and only allow empty subtype or `bot_message`. |
| 6 | Correctness | Major | `tail` could wait silently even when the intended channel was not visible to the bot. | Adopted/fixed | Added optional `--channel` preflight using `conversations.history`; inaccessible channels exit 77 before Socket Mode wait. |
| 7 | Correctness | Major | `--channel` originally only accepted IDs, while the desired operator flow accepts names such as `example-channel`. | Adopted/fixed | Added ID/name resolution with direct-ID-first behavior and `conversations.list` fallback. |

### Findings (PDH-review-2)

| # | 観点 | Sev | 要旨 | 判定 | 理由 |
|---|---|---|---|---|---|
| 1 | Verification | Follow-up | Real Slack success path for `--channel example-channel` is unverified because the current app lacks `conversations.list` scopes. | Deferred | Runtime fails closed with exit 77; success path requires Slack App scope change outside code. |
| 2 | Test | Minor | `conversations.list` `missing_scope` did not have a dedicated unit test. | Adopted/fixed | Added `TestResolveChannelNameMissingScopeDoesNotExposeToken`. |

## PDH-verify. プロセスチェックリスト

PDH-verify 完了検証時にチェックする。
- [ ] PDH-ticket-review: Why が product-brief.md に接続し、AC が観察可能で、ユーザ承認済み
- [ ] PDH-ticket-review: Design Decisions / Out-of-scope / Dependencies / Architectural Invariants check が確認済み
- [ ] PDH-review: Directorが採用したCritical/Majorが解消し、非採用findingの分類根拠を記録
- [ ] PDH-implement: implementor が論理単位ごとに commit し、mega-commit にしていない
- [x] PDH-implement: `scripts/test-all.sh` 全スイートパス確認済み
- [ ] PDH-implement: 外部 provider 経由 path は実 API 200 確認済み (deferred の場合は明示記録)
- [ ] PDH-implement: ticket の AC / Architectural Invariants / out-of-scope が implementor によって書き換えられていない
- [ ] PDH-verify: AC 裏取り Agent が各 AC の実質達成を verify 済み
- [ ] PDH-verify: Surface Observer 観察済み (純 backend ticket では skip 可、判断を 1 行記録)
- [ ] PDH-verify: ドキュメント更新の要否を確認済み
- [ ] PDH-verify: technical-reference.md 突合済み（下の「Technical reference 更新」欄に記録）
- [ ] PDH-human-review: ユーザに差分・検証結果・確認手順を提示し、人間レビューを依頼済み
- [ ] PDH-human-review: ユーザが確認手順を実施し、クローズを明示承認した

### Real Slack loop checklist (2026-07-30T16:24:29Z)

- [x] `slack-watch doctor` succeeds with real credentials and does not print token values.
- [x] `tail --no-state --once --include-self --channel C0123456789` receives a bot-authored top-level post as one NDJSON line.
- [x] Top-level post output has `root_ts == ts` (`1700000000.000001`).
- [x] `tail --no-state --once --include-self --channel C0123456789` receives a bot-authored thread reply with `ts`, `thread_ts`, and `root_ts`.
- [x] Thread reply output has `thread_ts == root_ts == 1700000000.000001`.
- [x] `tail --no-state --max-events 2 --include-self --channel C0123456789` receives top-level post and reply in one running process.
- [x] Default self-filter: `tail --no-state --channel C0123456789` emits no stdout for a bot-authored post observed for 7 seconds.
- [x] SIGINT exits the waiting tail process normally.
- [ ] `tail --no-state --channel example-channel` success path is verified with real Slack scopes. Current app returns `missing_scope` from `conversations.list`; see Open Questions.

## Technical reference 更新

- 2026-07-30: `technical-reference.md` に CLI/app/slackapi/socketmode/slackevents/profilelock の current architecture を記録済み。

## Provider Verification Deferred

- Deferred reason: channel-name lookup success path needs Slack App scopes for `conversations.list`; current ID-based live provider path is verified.
- Required command once Slack scopes are updated: `SLACK_APP_TOKEN=... SLACK_BOT_TOKEN=... slack-watch tail --no-state --once --channel example-channel`
- Constraint: token values must not be pasted into ticket notes, stdout captures, or commit messages.

## PDH-human-review. 人間レビュー

- Draft PR for human review: https://github.com/bloom-and-co/slack-watch/pull/1
- Human review remains pending.

## Discoveries

## Open Questions

- Slack App scope decision: add the scope(s) needed for `conversations.list` name lookup (`channels:read` for public channels, plus `groups:read` for private channels if needed; Slack response also listed `mpim:read,im:read`) or keep using channel IDs.

## Resume Point
