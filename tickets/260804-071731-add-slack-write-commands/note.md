# Work Notes: 260804-071731-add-slack-write-commands

## Status: PDH-verify (AC 9 partially passed; Slack scopes blocked)

## PDH-ticket-review. Ticket contract check
<!-- 実装前に ticket の契約を確認する。
     Why が product-brief.md に接続しているか、AC が観察可能か、
     Design Decisions / Out-of-scope / Dependencies が実装 agent に十分か、
     Architectural Invariants と矛盾しないか、ユーザ承認が必要な未確定判断が残っていないかを記録する。 -->

- 2026-08-04: Product BriefとREADMEで議論済みだったwrite commandを実backlog ticketとして作成。
- roadmap上は新着履歴・thread取得を先にし、その後post/reply/image/reactionの副作用を明示commandとして追加する。write API実装の物理的blockerではないためticketのDependenciesはなしとした。
- 2026-08-04: 先行の履歴ticketはclose済み。ユーザの「全部コーディングして」で実装意思は確認済みだが、PDHの各ticket gateに従いこのticketの契約を個別に復唱して明示承認を得る。
- CLI contractを確定。textは `--text` / `--text-file` の排他必須、stdinは `--text-file -`、画像は `--image`、成功JSONは `ok` / `operation` / `channel_id` / `ts`（replyは `thread_ts`、画像は `file_id`）とする。
- Slack公式仕様で `files.completeUploadExternal` はmessage `ts` を返さないため、画像は非共有upload完了後に `slack_file.id` Image Blockを `chat.postMessage` で投稿する。upload完了後のpost失敗だけは `file_id` 付きの部分成功errorとする。
- WhyはProduct Brief AI-2/5/8/9/11/12に接続し、AC 1〜9は観察可能。Out-of-scopeとDependenciesに不整合はなく、実装開始前の未確定判断はない。
- 2026-08-04: ユーザとの追加確認で、成功JSONはstdout、error JSONはstderr、失敗は非0 exitとする契約を確定。ユーザが「おけ」と明示承認した。

## PDH-implement. 実装ログ
<!-- 1 agent が investigate + implement + tests を 1 session で完遂する。
     実コードを読みながら直接実装し、設計判断 / scope 拡張・縮小の判断 / 実コードで発見した事実をここに append する。
     論理単位ごとの commit hash 一覧も記録する (mega-commit 禁止。commit 数は gate ではない)。 -->

- 影響layer: `cli`, `slack-api`, `docs`, `tests`, `pdh`。`config`, `watch-state`, `notify` の形式や永続stateは変更しない。
- `7b5e594`: `chat.postMessage`、`reactions.add/remove`、External Upload API、typed `APIError` を追加。upload URLへBot tokenを送らないHTTP contract testを追加。
- `7d9e8bb`: `ticket.sh start` の `started_at` を記録。
- `ea4f55d`: `post` / `reply` / `reaction add|remove`、text/stdin/image検証、channel preflight、stdout success JSON / stderr error JSON、partial successを実装。CLI contract testを追加。
- `b85029a`, `925c498`: README/help/technical-referenceを更新。File Providerが初回docs commitの末尾を途中までしかstageしなかったため、完全版を再stageして補修。HEADの末尾まで `git show` で確認済み。
- `19a88cc`: reviewで見つかったtimestamp preflight、画像snapshot/full decode、不確実なSlack結果、stdout書き込み失敗時の復旧IDを修正し、回帰testを追加。
- `de9cf6f`: external uploadのbody送信後に応答を失った場合も `partial:true` と既知の `file_id` を保持するよう修正し、transport-level regression testを追加。
- 画像はlocal regular fileのidentity、非空、detected MIME (`image/png`, `image/jpeg`, `image/gif`) をSlack呼び出し前に検証。External Uploadを非共有で完了し、`slack_file.id` Image Block付き `chat.postMessage` でtextと画像を1messageにしてtimestampを得る。
- 重複検出 skip: `similarity-generic` が実行環境に未install。変更ファイルの直接読みで同型の未共通化分岐を確認。
- 2026-08-04 / `925c498`: `scripts/test-all.sh` 6/6 PASS。fast-checks 3、installer 9、hosted bootstrap 9、release archive 3、全Go package test、Go buildがPASS。
- 2026-08-04 / `925c498`: `go test -race ./...` はcommand package以外の全10 package PASS。
- 2026-08-04 / `925c498`: 実binaryの `post --channel C123` はexit 2、stdout 0 byte、stderrは `usage_error` / `partial:false` のJSON 1件。
- 2026-08-04 / `925c498`: 実binary `doctor` で `SLACK_APP_TOKEN` / `SLACK_BOT_TOKEN` 両方の不在を確認。実Slack journey (AC 9) はcredential不在でdeferred。PASSとして扱わない。
- 2026-08-04 / `de9cf6f` + docs worktree: `scripts/test-all.sh` 6/6 PASS。fast-checks 3、installer 9、hosted bootstrap 9、release archive 3、全Go package test、Go buildがPASS。
- 2026-08-04 / `de9cf6f` + docs worktree: `go test -race ./...` はcommand package以外の全10 package PASS。
- 退避されていた `.env` をrepo直下へ復旧。通常file、mode `0600`、tracked `.gitignore` の有効ruleを確認し、`doctor` はBot認証とSocket Modeの両方で実API success。
- 実Slackの指定private channelで、ID指定のtext post、返却root timestampへのreply、返却IDによるthread再取得を実API successで確認。thread snapshotはrootとreplyを返した。
- 同channelで画像replyは `files:write`、reaction add/removeは `reactions:write` 不在により `missing_scope` / `partial:false` / exit 77。channel名指定は `channels:read` / `groups:read` 不在によりpreflightで停止。いずれも副作用前またはproviderのclean rejectionであり、AC 9は完全PASSではない。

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
| 1 | Security / side effects | Major | 不正なtimestampでも画像upload後まで到達し得る | 採用・解消 | `19a88cc`でAPI call前のtimestamp形式検証を追加。zero-call testを追加し、独立再reviewでRESOLVED。 |
| 2 | Security / image integrity | Major | magic bytesだけの検証とpreflight中の元file差し替え競合 | 採用・解消 | `19a88cc`でmode `0600` snapshotのfull decodeとsnapshot uploadへ変更。壊れたPNG・差し替えtestを追加し、独立再reviewでRESOLVED。 |
| 3 | Reliability / partial outcome | Major | providerへのdispatch・complete結果が不確実でもclean failureとなり復旧IDを失う | 採用・解消 | `19a88cc`でmessage/reaction/completeを、`de9cf6f`でexternal upload body送信後の応答喪失を補完。`OutcomeError`と既知の `file_id` を保持し、独立最終reviewでRESOLVED。 |
| 4 | Reliability / output | Major | Slack成功後のstdout failureが成功識別子を捨てる | 採用・解消 | `19a88cc`でoperation/channel/thread/message/reaction/fileの既知IDをstderr errorへ保持。focused testを追加し、独立再reviewでRESOLVED。 |

- AC裏取りAgent (`gpt-5.4`) は `925c498` 時点でAC 1〜8をPASS、AC 9をcredential不在でDEFERREDと判定。Ticket本文・Architectural Invariants・out-of-scopeの書き換えがないことも確認した。
- AC裏取り時点で指摘されたprocess trail不足は、このnoteへのcommit/test/review記録追加で解消した。AC 9は実Slackで一部だけ成功しているため完全PASSへ読み替えない。

## PDH-verify. プロセスチェックリスト
PDH-verify 完了検証時にチェックする。
- [x] PDH-ticket-review: Why が product-brief.md に接続し、AC が観察可能で、ユーザ承認済み
- [x] PDH-ticket-review: Design Decisions / Out-of-scope / Dependencies / Architectural Invariants check が確認済み
- [x] PDH-review: Directorが採用したCritical/Majorが解消し、非採用findingの分類根拠を記録
- [x] PDH-implement: implementor が論理単位ごとに commit し、mega-commit にしていない
- [x] PDH-implement: `scripts/test-all.sh` 全スイートパス確認済み
- [ ] PDH-implement: 外部 provider 経由 path は実 API 200 確認済み (deferred の場合は明示記録)
- [x] PDH-implement: ticket の AC / Architectural Invariants / out-of-scope が implementor によって書き換えられていない
- [ ] PDH-verify: AC 裏取り Agent が各 AC の実質達成を verify 済み
- [x] PDH-verify: Surface Observer観察は非visual CLI ticketのためskip。実binaryのhelp・success/error JSONをterminalで観察済み
- [x] PDH-verify: ドキュメント更新の要否を確認済み（README / CLI helpを更新）
- [x] PDH-verify: technical-reference.md 突合済み（下の「Technical reference 更新」欄に記録）
- [ ] PDH-human-review: ユーザに差分・検証結果・確認手順を提示し、人間レビューを依頼済み
- [ ] PDH-human-review: ユーザが確認手順を実施し、クローズを明示承認した

## Technical reference 更新
<!-- この ticket の差分に因果がある追記・上書きの内容、または「該当なし」＋理由を 1 行以上必ず書く。
     他 ticket 由来の記述を消したくなったら、消さずにここへ削除候補として記録する。 -->

- `technical-reference.md` のarchitecture / CLI surface / write flow / error contract / exit 77 / Design Decisionsを現行実装へ更新。

## PDH-human-review. 人間レビュー
<!-- agent は PDH-verify まで自動で進め、この stage で人間レビューを依頼する。
     ユーザの明示承認なしに PDH-close へ進まない。
     途中で疑問・判断不能・blocker・完了見込みなしが出た場合は、この stage まで待たずユーザに確認する。 -->

## Discoveries
<!-- 実装中に発見した想定外の事実を記録する。
     例: API の未文書化の挙動、ライブラリの制約、既存コードの隠れた依存関係。
     Implementation で対応した場合は実装ログに合わせて、ticket に書き戻しが必要な場合は PM に flag する。 -->

## Open Questions
<!-- 実装中の可逆な迷いと採用した default 値を検出時点で append する
     （運用は pdh-coding「Open Questions protocol」が正）。 -->

## Resume Point
<!-- 中断時の最終 commit・理由・再開手順を記録する（pdh-coding「中断手順」が正）。 -->

- Implementation HEAD `de9cf6f`。docs/evidenceはこのnoteと同時にcommit済み。独立reviewのMajor 4件とlocal suite/raceはPASS。実Slackはtext post/reply/thread再取得までPASSし、画像・reaction・channel名解決は必要scope追加待ち。scope追加後に指定private channelでimage reply -> reaction add/remove -> thread再取得を行い、AC 9を再verifyする。
