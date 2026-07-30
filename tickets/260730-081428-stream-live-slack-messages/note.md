# Work Notes: 260730-081428-stream-live-slack-messages

## Status: PDH-ticket-human-review (2026-07-30T08:22:00Z)

## PDH-ticket-review. Ticket contract check

- Why: Product Brief の「SlackイベントをMCPやdaemonなしでUnix streamとして受信する」に接続している。
- Consumer surface: CLI (`slack-watch tail --no-state`, `slack-watch doctor`), environment variables (`SLACK_APP_TOKEN`, `SLACK_BOT_TOKEN`), stdout NDJSON, stderr logs, exit code, profile lock, SIGINT handling, Slack Socket Mode live message path。
- AC: すべて観察可能な CLI / Slack event / stdout / stderr / exit code behavior として記述した。
- Ticket review change: 共有仕様本文の再整理版を受け、以前の広い MVP AC を `Ticket 1: Stream live Slack messages` に置き換えた。SQLite catch-up と write command は後続 ticket へ分離した。
- Architectural Invariants: AI-1, AI-2, AI-3, AI-8, AI-10, AI-12 と整合。
- Dependencies: なし。検証には Go toolchain と Slack Custom App credential が必要。
- User approval: 2026-07-30 の「まとめ直してもらったらこれ参照して進めて。」を、Product Brief 更新と Ticket 1 AC の実装開始承認として記録する。
- Gate Remaining: 実装前にこの更新を commit し、`ticket.sh start` で ticket branch を開始する。

## PDH-implement. 実装ログ

## PDH-review. 品質検証結果

### Findings (PDH-review-1)

| # | 観点 | Sev | 要旨 | 判定 | 理由 |
|---|---|---|---|---|---|
|   |      |     |      |      |      |

## PDH-verify. プロセスチェックリスト

PDH-verify 完了検証時にチェックする。
- [ ] PDH-ticket-review: Why が product-brief.md に接続し、AC が観察可能で、ユーザ承認済み
- [ ] PDH-ticket-review: Design Decisions / Out-of-scope / Dependencies / Architectural Invariants check が確認済み
- [ ] PDH-review: Directorが採用したCritical/Majorが解消し、非採用findingの分類根拠を記録
- [ ] PDH-implement: implementor が論理単位ごとに commit し、mega-commit にしていない
- [ ] PDH-implement: `scripts/test-all.sh` 全スイートパス確認済み
- [ ] PDH-implement: 外部 provider 経由 path は実 API 200 確認済み (deferred の場合は明示記録)
- [ ] PDH-implement: ticket の AC / Architectural Invariants / out-of-scope が implementor によって書き換えられていない
- [ ] PDH-verify: AC 裏取り Agent が各 AC の実質達成を verify 済み
- [ ] PDH-verify: Surface Observer 観察済み (純 backend ticket では skip 可、判断を 1 行記録)
- [ ] PDH-verify: ドキュメント更新の要否を確認済み
- [ ] PDH-verify: technical-reference.md 突合済み（下の「Technical reference 更新」欄に記録）
- [ ] PDH-human-review: ユーザに差分・検証結果・確認手順を提示し、人間レビューを依頼済み
- [ ] PDH-human-review: ユーザが確認手順を実施し、クローズを明示承認した

## Technical reference 更新

## PDH-human-review. 人間レビュー

## Discoveries

## Open Questions

## Resume Point
