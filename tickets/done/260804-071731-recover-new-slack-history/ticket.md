---
priority: 1
base_branch: default  # Override base branch for start/close (default: use default_branch from config)
description: "Recover top-level messages and recent-thread replies missed while tail was stopped"
created_at: "2026-08-04T07:17:31Z"
started_at: 2026-08-04T08:46:15Z # Do not modify manually
closed_at: 2026-08-04T13:09:49Z # Do not modify manually
canceled_at: null # Do not modify manually
---

## 260804-071731-recover-new-slack-history

### Why

Product Brief の「ライブイベントだけでは、停止中の新規トップレベルメッセージと既存スレッドへの新規返信を見落とす」という問題を解く。coding agent が `tail` を再開するだけで、両方の新着を一つのNDJSON履歴として受け取り、その後のライブ監視へ連続して移れるようにする。

### What / Acceptance Criteria
<!-- 完了を判定できる条件。プロダクトの観察可能な振る舞いだけを書く。
     coding agent はここを実装のゴールとして使う。
     例: 「/api/users に GET すると JSON 配列が返る」
     例: 「画面幅 375px 以下でメニューがハンバーガーに切り替わる」

     プロセス要件 (レビュー済み、テストパス等) はここには書かない。
     ワークフロー (SKILL.md) と作業ノート (note) が保証する。

     runtime で UX/Security invariant を強制する ticket では、AC に「runtime enforce の
     保証メカニズム」を 1 行明記する (例: editor 警告だけでなく 422 reject されること)。 -->
- [ ] AC 1: profileごとの永続stateを有効にした `slack-watch tail` の初回起動は、起動時点から過去30日以内のトップレベルメッセージと各スレッドの返信状態をbaselineとして記録するが、既存メッセージをstdoutへ一括出力せず、その後ライブ受信へ移行する。
- [ ] AC 2: 2回目以降の `tail` はライブ受信を出力する前に、前回state更新後に投稿された新規トップレベルメッセージを取得し、通常messageと同じNDJSON schemaでstdoutへ時系列順に出力する。
- [ ] AC 3: 2回目以降の `tail` はライブ受信を出力する前に、起動時点で親メッセージが過去30日以内に作成されたスレッドを再走査し、保存済みの `reply_count` / `latest_reply` から変化したthreadだけを取得して、前回state更新後の新規replyを通常replyと同じNDJSON schemaでstdoutへ時系列順に出力する。
- [ ] AC 4: catch-up開始からライブ接続へ切り替わる境界で同じSlack messageが取得された場合、1回の `tail` 実行中のstdoutには重複して出力しない。Slack timestampは全経路で文字列として保持する。
- [ ] AC 5: 永続stateは同期位置、message識別子、`reply_count`、`latest_reply`など補完と重複排除に必要なmetadataだけを保存し、message本文、添付本体、Slack tokenを保存しない。
- [ ] AC 6: catch-up messageのstateはそのmessageのNDJSONをstdoutへ正常に書き込んだ後にだけ進める。途中終了後の再実行では欠落せず、ACKのないstdout境界に起因する再出力は許容する。
- [ ] AC 7: `slack-watch thread --channel <ID_OR_NAME> --thread-ts <TS>` は指定threadの現在取得可能な全messageを同じNDJSON schemaで時系列順に出力し、channel解決、credential保護、stdout/stderr分離は `tail` と同じ規則に従う。
- [ ] AC 8: stateなしmodeは起動間catch-upを行わず現行のライブ受信だけを行う。親が30日より古いthreadへの停止中reply、停止中reaction、Slackの保持期間・権限・rate limitで取得不能なmessageは補完されないことをhelpとREADMEから判断できる。
- [ ] AC 9: 同一profileの排他、Bot自身のmessage除外、編集・削除event除外、private channelのmembership不足を含む現行 `tail` 契約はcatch-upと `thread` によって後退しない。

### Architectural Invariants check

Product Brief の AI-1〜AI-10、AI-12、および停止中補完の30日制限と矛盾しない。特にAI-4（本文/token非保存）、AI-5（timestamp文字列）、AI-6（stdout成功後state更新）をruntimeで強制する。

### 確定判断 (Design Decisions)
<!-- 既知の設計判断と理由を箇条書きで明示。
     例: - データ保存形式: data URI (Files API は将来 ticket、本 ticket では不要)
     例: - 423 reject ではなく 422: validation error として扱う -->
- catch-up対象は「新規トップレベルメッセージ」と「過去30日以内に作成された親への新規reply」の両方であり、thread replyだけの機能にはしない。
- 初回は過去30日をbaseline化して既存履歴を流さない。2回目以降だけ前回成功位置との差分を流す。
- 完全同期ではなく、Product Briefで確定した30日windowとSlack APIの制約内で実用的な新着復元を行う。
- `thread` は保存済み本文を読むcommandではなく、Slackから現在のthread snapshotを取得する。

### Out-of-scope
<!-- やらないこと (scope creep 防止)。
     「ついでにやりそう」「次の ticket でやる」を明記する。 -->
- Slack投稿、返信、画像添付、reaction操作。`260804-071731-add-slack-write-commands` で扱う。
- Slack全履歴のarchive・全文検索、常駐daemon、公開webhook、exactly-once配送。
- 親が30日より古いthreadへの停止中reply、停止中reaction、編集・削除eventの復元。

▼ 以下は該当する情報がある場合のみ ▼

### Implementation Notes
<!-- ユーザの明示指示、またはユーザが会話で言及した事項のみ書く (関数名 / module 名レベルまで)。
     設計判断は「確定判断 (Design Decisions)」に書く。
     Coding Engineer は Implementation Notes が空でも実装できる責務を持つ。
     PM が自主的に実装詳細を書いてはならない (下流の自由度を奪う)。 -->

- ユーザの明示した難所は「threadを取得すること」単体ではなく、停止中に増えたトップレベルmessageと、既存の直近threadに増えたreplyをまとめて新着履歴として回収すること。
- Product BriefはSQLiteへ同期位置と `reply_count` / `latest_reply` を保存する方針を確定済み。

### Dependencies
<!-- この ticket に着手するために完了が必要な他の ticket。
     「参考情報」ではなく「ブロッカー」だけ書く。なければ省略。
     ブロッカー = これが未完了だと実装・テストが物理的にできない依存。
     例: 「DB migration の ticket が先に必要」「認証 API が存在しないと結合できない」
     参考情報 (設計の参考にした ticket 等) は書かない。
     coding agent は未完了の依存がある場合、着手せず報告する。 -->

なし。

---
Work notes: `note.md`
