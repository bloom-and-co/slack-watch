# Work Notes: 260804-071731-recover-new-slack-history

## Status: PDH-human-review

## PDH-ticket-review. Ticket contract check
<!-- 実装前に ticket の契約を確認する。
     Why が product-brief.md に接続しているか、AC が観察可能か、
     Design Decisions / Out-of-scope / Dependencies が実装 agent に十分か、
     Architectural Invariants と矛盾しないか、ユーザ承認が必要な未確定判断が残っていないかを記録する。 -->

- 2026-08-04: Product Briefとユーザの再確認をもとにbacklog ticketとして作成。
- 中心契約は、停止中に増えたトップレベルmessageと直近30日内の親threadに増えたreplyを、live受信開始前に一つの新着履歴として復元すること。単なる `thread` snapshot commandではない。
- ACは観察可能なdraft。ticket未着手・未承認であり、`ticket.sh start` 前にユーザのAC承認を得る。
- 2026-08-04: user instructed all queued tickets to be coded, then explicitly approved closing the predecessor and starting these tickets. AC 1-9 are approved.
- Affected layers: `cli`, `slack-api`, `watch-state`, `docs`, `tests`, `pdh`. `config` keeps its current keys; `notify` is not used.
- Official Slack contract: `conversations.history` and `conversations.replies` are cursor paginated; internal customer-built apps retain Tier 3 / 50+ requests per minute and large page limits, while commercially distributed non-Marketplace apps can be limited to one request per minute and 15 objects. Implementation must honor cursors and surface rate-limit failures without advancing state.
- SQLite driver decision: use `modernc.org/sqlite`, a `database/sql` driver with no CGO requirement and documented darwin/arm64, linux/arm64, and linux/amd64 support. This preserves the existing cross-build targets.
- Boundary decision: establish Socket Mode first and buffer/ACK live events while catch-up runs. After catch-up NDJSON is written and state is advanced, drain buffered live events through the same persistent dedupe path. This avoids a blind interval between the final history request and Socket connection.

### Implementation plan

1. Add SQLite state with baseline/channel/thread/delivered metadata only, mode-safe local paths, migrations, pruning, and transaction tests.
2. Add paginated joined-channel/history/replies Slack API methods and tests for query parameters, ordering inputs, pagination, rate-limit/error secrecy.
3. Add catch-up planning/output with first-run baseline, subsequent top-level and changed-thread reply recovery, chronological order, stdout-before-state, and crash-safe dedupe tests.
4. Add Socket-ready live buffering and stateful `tail`; add explicit `thread` snapshot command and complete help/docs.
5. Run focused/full/race/vet, perform real Slack stop/post/reply/restart and thread journeys, then independent review and AC verification.

## PDH-implement. 実装ログ
<!-- 1 agent が investigate + implement + tests を 1 session で完遂する。
     実コードを読みながら直接実装し、設計判断 / scope 拡張・縮小の判断 / 実コードで発見した事実をここに append する。
     論理単位ごとの commit hash 一覧も記録する (mega-commit 禁止。commit 数は gate ではない)。 -->

- TDD started with persistent state and Slack history API contracts before app wiring.
- `ebe0175`: approved ticket contract and source decisions.
- `0382cd2`: mode-`0600` SQLite metadata store, snapshot transactions, delivered identifiers, and pruning.
- `a705dac`: cursor-paginated joined-channel/history/replies API reads and Slack message reply metadata.
- `cf409a6`: silent first baseline, chronological top-level/reply recovery, stdout-before-state ordering, crash-safe dedupe, 30-day window, and Slack `thread_ts == ts` root normalization.
- `0ef28bb`: Socket-ready boundary and structured live-event buffer during catch-up.
- `4dc483c`: stateful `tail`, explicit `thread`, live/catch-up dedupe, immediate event limits, channel resolution reuse, and CLI contract tests.
- `2eca9c2`: README/help/technical reference for recovery behavior and limitations.
- The original local Git objects became macOS File Provider `dataless` stubs after disk exhaustion. A materialized reviewer snapshot plus remote `main` was used to reconstruct the exact final source into the seven logical commits above; the recovered tree was then rerun through all gates.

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
| 1 | Slack history normalization | Major | `thread_ts == ts` rootをreplyとして除外し、baseline/thread走査から落とす | 採用・解消 | `cf409a6`でrootを正規化し、実Slack形式の回帰testを追加 |
| 2 | Stateful event limit | Major | `--once`が1件目のlive event後に終了せず2件目を待つ | 採用・解消 | `4dc483c`でNth成功delivery直後にlimit signalを返し、integration/direct callback testを追加 |

### Findings (PDH-review-2)

| # | 観点 | Sev | 要旨 | 判定 | 理由 |
|---|---|---|---|---|---|
| 3 | Test determinism | Minor | live-limit testの固定100ms sleepがslow runnerで不安定 | 採用・解消 | `4dc483c`の最終内容では固定sleepを除去し、delivery callbackを直接検証 |

### Findings (PDH-review-3)

| # | 観点 | Sev | 要旨 | 判定 | 理由 |
|---|---|---|---|---|---|
| - | 全観点 | - | findingなし | 解消確認 | independent reviewerはCritical/Major/Minorなしと判定 |

## PDH-verify. プロセスチェックリスト
PDH-verify 完了検証時にチェックする。
- [x] PDH-ticket-review: Why が product-brief.md に接続し、AC が観察可能で、ユーザ承認済み
- [x] PDH-ticket-review: Design Decisions / Out-of-scope / Dependencies / Architectural Invariants check が確認済み
- [x] PDH-review: Directorが採用したCritical/Majorが解消し、非採用findingの分類根拠を記録
- [x] PDH-implement: implementor が論理単位ごとに commit し、mega-commit にしていない
- [x] PDH-implement: `scripts/test-all.sh` 全スイートパス確認済み
- [x] PDH-implement: 外部 provider 経由 path は実 API 200 確認済み (deferred の場合は明示記録)
- [x] PDH-implement: ticket の AC / Architectural Invariants / out-of-scope が implementor によって書き換えられていない
- [x] PDH-verify: AC 裏取り Agent がAC 1〜9をPASS判定。実stateful APIのみ`missing_scope`でdeferred
- [x] PDH-verify: Surface Observer観察済み。CLI ticketのためbrowserはskipし、実Slack NDJSON stdout/stderrをconsumer視点で確認
- [x] PDH-verify: READMEとagent向け`--help`をstateful recovery/thread/limitsへ更新
- [x] PDH-verify: technical-reference.md 突合済み（下の「Technical reference 更新」欄に記録）
- [x] PDH-human-review: ユーザに差分・検証結果・確認手順を提示し、人間レビューを依頼済み
- [x] PDH-human-review: 2026-08-04、ユーザが `y` でクローズを明示承認した

## Technical reference 更新
<!-- この ticket の差分に因果がある追記・上書きの内容、または「該当なし」＋理由を 1 行以上必ず書く。
     他 ticket 由来の記述を消したくなったら、消さずにここへ削除候補として記録する。 -->

- `internal/watchstate`, `internal/catchup`, `internal/eventbuffer`, paginated Slack history APIs, Socket ready/emit boundary, stateful `tail`, `thread`, source値、30日制限を追記。旧「live only / stateful未実装」を更新した。

## PDH-human-review. 人間レビュー
<!-- agent は PDH-verify まで自動で進め、この stage で人間レビューを依頼する。
     ユーザの明示承認なしに PDH-close へ進まない。
     途中で疑問・判断不能・blocker・完了見込みなしが出た場合は、この stage まで待たずユーザに確認する。 -->

- Real Slack `doctor`: success（credentialとSocket Mode）。
- Real Slack `thread`: test channelへ一時root/replyを投稿し、`source: thread`の2 NDJSONを時系列取得。Slackがrootへ返した`thread_ts == ts`を正規化し、再確認後に両投稿を削除。
- Real Slack stateful catch-up: `conversations.list`が`missing_scope`を返したためdeferred。tailは黙って待機せず `tail catch-up failed: ... missing_scope` で終了した。必要scopeを追加できる時点で初回baseline → 停止中post/reply → `--max-events 2 --include-self` を再確認する。
- Final recovered HEAD verification: `scripts/test-all.sh` 6/6 PASS（fast-checks, installer, hosted bootstrap, 3-platform release build, go test, go build）、`go vet ./...` PASS、`go test -race ./...` PASS。

## Discoveries
<!-- 実装中に発見した想定外の事実を記録する。
     例: API の未文書化の挙動、ライブラリの制約、既存コードの隠れた依存関係。
     Implementation で対応した場合は実装ログに合わせて、ticket に書き戻しが必要な場合は PM に flag する。 -->

- Slack `conversations.replies`はthread rootにも`thread_ts == ts`を返しうる。rootでは`thread_ts`を省き、replyだけに保持する。
- 現Slack Appには`conversations.list`に必要なread scopeがなく、stateful pathの実API検証は現在不可。unit/integration testは全経路を検証済み。
- ディスク空きが約88MiBまで低下した際、Documents配下のrepoと`.env`がFile Providerのdataless stubになりproviderがdetachedした。repoはmaterialized snapshotから復旧したが、secretを永続化しない契約どおり`.env`内容は復元不能。ユーザによる再作成が必要。

## Open Questions
<!-- 実装中の可逆な迷いと採用した default 値を検出時点で append する
     （運用は pdh-coding「Open Questions protocol」が正）。 -->

## Resume Point
<!-- 中断時の最終 commit・理由・再開手順を記録する（pdh-coding「中断手順」が正）。 -->

- Recovered and pushed implementation HEAD `45b5200`。AC 1〜9は独立verifierがPASS判定。PDH-human-reviewの明示承認までcloseしない。
