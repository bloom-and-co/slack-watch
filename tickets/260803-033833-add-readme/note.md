# Work Notes: 260803-033833-add-readme

## Status: PDH-implement

## Scope change: release and installation

- 2026-08-03 user requested GitHub Actions builds for macOS arm64, Linux arm64, and Linux amd64, plus a one-command installer and README instructions.
- This materially expands the original docs-only ticket and invalidates the previous implementation review evidence for the final ticket state.
- `gh repo view` confirmed `bloom-and-co/slack-watch` is private. Unauthenticated `raw.githubusercontent.com` and release downloads therefore cannot be the primary installer path without changing repository visibility.
- Proposed default: keep the repository private, use an authenticated `gh api ... | sh` entrypoint, build checksummed release archives, and publish initial `v0.1.0` after approval.
- 2026-08-03 user explicitly approved the revised AC with private visibility and initial version `v0.1.0`.
- User allowed public visibility only if no secrets or Bloom-specific information existed. Local full-history audit found no committed `.env`, private key, or credential-shaped value, but did find reachable history containing real Slack channel name/ID, Bot name, message text, and workspace-specific verification notes. Public conversion was therefore rejected without history rewrite; implementation remains private.

## PDH-ticket-review. Ticket contract check
<!-- 実装前に ticket の契約を確認する。
     Why が product-brief.md に接続しているか、AC が観察可能か、
     Design Decisions / Out-of-scope / Dependencies が実装 agent に十分か、
     Architectural Invariants と矛盾しないか、ユーザ承認が必要な未確定判断が残っていないかを記録する。 -->

- Why は product-brief.md の local `slack-watch tail` NDJSON workflow と接続している。
- AC は `README.md` の記載内容として観察可能。
- Design Decisions / Out-of-scope / Architectural Invariants check は docs-only 実装に十分。
- User request 「readmeも書いて」により README 追加は承認済み。クローズは明示承認待ち。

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

## PDH-review. 品質検証結果
<!-- PDH-review-1 / PDH-review-2 のように attempt ごとに記録する。
     独立 reviewer（1 人以上。構成と model は CLAUDE.md「チーム構成・モデル設定」）の
     実装後 review 結果を統合。
     2 attempt 同種 Critical 再発で root cause 診断 → escalation。
     実装後 review 特有 gate: Ticket 不可侵 / logical commit cadence / E2E real API / テスト全件 PASS -->

### Findings (PDH-review-1)
<!-- 記録・分類・提示の運用は pdh-dev `_review.md`
     「スコープ外問題と過剰実装の扱い」が正。 -->

| # | 観点 | Sev | 要旨 | 判定 | 理由 |
|---|---|---|---|---|---|
| 1 | Scope | - | README addition only | OK | Code, Slack scopes, release packaging, and CI were not changed. |
| 2 | Secrets | - | Token leakage check | OK | Diff grep found no real-looking `xoxb-` / `xapp-` token values. |
| 3 | Test gate | Major | `scripts/test-all.sh` did not complete because `go test ./...` hung after fast-checks passed | Deferred | This ticket is docs-only. The hang also reproduced with `go test -run '^$' -count=0 ./internal/app`; record as residual verification risk before close. |

## PDH-verify. プロセスチェックリスト
PDH-verify 完了検証時にチェックする。
- [x] PDH-ticket-review: Why が product-brief.md に接続し、AC が観察可能で、ユーザ承認済み
- [x] PDH-ticket-review: Design Decisions / Out-of-scope / Dependencies / Architectural Invariants check が確認済み
- [ ] PDH-review: Directorが採用したCritical/Majorが解消し、非採用findingの分類根拠を記録
- [ ] PDH-implement: implementor が論理単位ごとに commit し、mega-commit にしていない
- [ ] PDH-implement: `scripts/test-all.sh` 全スイートパス確認済み
- [ ] PDH-implement: 外部 provider 経由 path は実 API 200 確認済み (deferred の場合は明示記録)
- [ ] PDH-implement: ticket の AC / Architectural Invariants / out-of-scope が implementor によって書き換えられていない
- [ ] PDH-verify: AC 裏取り Agent が各 AC の実質達成を verify 済み
- [ ] PDH-verify: Surface Observer 観察済み (純 backend ticket では skip 可、判断を 1 行記録)
- [ ] PDH-verify: ドキュメント更新の要否を確認済み（必要なら `.agents/skills/pdh-update/SKILL.md` or `.claude/skills/pdh-update/SKILL.md`）
- [ ] PDH-verify: technical-reference.md 突合済み（下の「Technical reference 更新」欄に記録）
- [ ] PDH-human-review: ユーザに差分・検証結果・確認手順を提示し、人間レビューを依頼済み
- [ ] PDH-human-review: ユーザが確認手順を実施し、クローズを明示承認した

## Technical reference 更新
<!-- この ticket の差分に因果がある追記・上書きの内容、または「該当なし」＋理由を 1 行以上必ず書く。
     他 ticket 由来の記述を消したくなったら、消さずにここへ削除候補として記録する。 -->

- README 追加のみ。`technical-reference.md` は実装構造の現在形と整合しており、更新不要。

## PDH-human-review. 人間レビュー
<!-- agent は PDH-verify まで自動で進め、この stage で人間レビューを依頼する。
     ユーザの明示承認なしに PDH-close へ進まない。
     途中で疑問・判断不能・blocker・完了見込みなしが出た場合は、この stage まで待たずユーザに確認する。 -->

- Human review pending. Present README diff and note that `scripts/test-all.sh` was attempted but did not complete because `go test ./...` hung after fast-checks passed.

## Discoveries
<!-- 実装中に発見した想定外の事実を記録する。
     例: API の未文書化の挙動、ライブラリの制約、既存コードの隠れた依存関係。
     Implementation で対応した場合は実装ログに合わせて、ticket に書き戻しが必要な場合は PM に flag する。 -->

- `go test ./...` hung with no package output after `scripts/test-all.sh` completed fast-checks.
- `go test -run '^$' -count=0 ./internal/app` also hung and was interrupted, while `go list ./...` completed. This appears unrelated to the README change but blocks full automated test confirmation.

## Open Questions
<!-- 実装中の可逆な迷いと採用した default 値を検出時点で append する
     （運用は pdh-coding「Open Questions protocol」が正）。 -->

## Resume Point
<!-- 中断時の最終 commit・理由・再開手順を記録する（pdh-coding「中断手順」が正）。 -->

- Resume from README implementation commit if interrupted. Re-check `README.md`, inspect `git status`, and either investigate Go test hang or ask user for close approval if docs are acceptable.
