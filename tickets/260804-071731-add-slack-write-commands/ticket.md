---
priority: 2
base_branch: default  # Override base branch for start/close (default: use default_branch from config)
description: "Add explicit Slack post, reply, image, and reaction commands for coding agents"
created_at: "2026-08-04T07:17:31Z"
started_at: 2026-08-04T13:20:16Z # Do not modify manually
closed_at: null   # Do not modify manually
canceled_at: null # Do not modify manually
---

## 260804-071731-add-slack-write-commands

### Why

Product Brief の「coding agentが受信したIDを使ってSlackへ返信・画像投稿・reaction操作を行う」出口を提供する。Slackへの副作用は明示commandに限定し、agentが結果IDを機械可読に受け取れるようにする。

### What / Acceptance Criteria
<!-- 完了を判定できる条件。プロダクトの観察可能な振る舞いだけを書く。
     coding agent はここを実装のゴールとして使う。
     例: 「/api/users に GET すると JSON 配列が返る」
     例: 「画面幅 375px 以下でメニューがハンバーガーに切り替わる」

     プロセス要件 (レビュー済み、テストパス等) はここには書かない。
     ワークフロー (SKILL.md) と作業ノート (note) が保証する。

     runtime で UX/Security invariant を強制する ticket では、AC に「runtime enforce の
     保証メカニズム」を 1 行明記する (例: editor 警告だけでなく 422 reject されること)。 -->
- [ ] AC 1: `slack-watch post --channel <ID_OR_NAME>` はUTF-8 textを明示引数またはstdinから受け取り、解決済みchannelへ1件投稿し、成功時はchannel IDと投稿timestampをJSONでstdoutへ出力する。
- [ ] AC 2: `slack-watch reply --channel <ID_OR_NAME> --thread-ts <TS>` はUTF-8 textを明示引数またはstdinから受け取り、指定threadへ1件replyし、成功時はchannel ID、親timestamp、reply timestampをJSONでstdoutへ出力する。
- [ ] AC 3: `post` と `reply` は任意のローカル画像fileを1件添付でき、画像投稿の成功結果をtext投稿と同じ識別子形式で返す。存在しないfile、非regular file、Slack拒否では非0終了し、部分成功の有無をstderrで明示する。
- [ ] AC 4: `slack-watch reaction add|remove --channel <ID_OR_NAME> --ts <TS> --name <REACTION>` は指定messageに自分のBotのreactionを追加または削除し、他userのreaction削除を試みない。成功結果は操作、channel ID、timestamp、reaction名をJSONでstdoutへ出力する。
- [ ] AC 5: channel指定は現行と同様にIDらしい値をまずIDとして検証し、利用不能なら `conversations.list` でchannel名として解決する。存在しない・閲覧不能・未参加のchannelは副作用の実行前に明示errorとなる。
- [ ] AC 6: 各write commandはSlackへの副作用を明示実行した時だけ行い、`--help`、引数error、credential/config error、channel preflight errorでは投稿・upload・reaction APIを呼ばない。
- [ ] AC 7: 成功時stdoutは機械可読JSONだけ、警告・errorはstderrだけに出し、token、入力text、画像内容をerrorや結果へ漏らさない。Slack/API失敗はagentが区別できる非0 exitとなる。
- [ ] AC 8: 必要なSlack App scope、Botのchannel membership、text入力、画像添付、戻り値、exit code、自分の投稿が既定の `tail` では除外されることを完全なCLI helpとREADMEから判断できる。
- [ ] AC 9: 実Slack上でpost、reply、画像付きreply、reaction add/removeを一巡し、返却されたIDで対象message/threadを再取得できる。

### Architectural Invariants check

Product Brief の AI-2、AI-5、AI-8、AI-9、AI-11、AI-12と矛盾しない。特にAI-11に従い、投稿・返信・画像添付・reactionは明示的なsubcommandだけが実行する。

### 確定判断 (Design Decisions)
<!-- 既知の設計判断と理由を箇条書きで明示。
     例: - データ保存形式: data URI (Files API は将来 ticket、本 ticket では不要)
     例: - 423 reject ではなく 422: validation error として扱う -->
- write commandはagentがpipelineで扱えるJSON結果を返し、人間向け成功文はstdoutへ混在させない。
- message編集・削除はProduct Briefのnon-goalのまま提供しない。
- User Tokenによる本人なりすましではなく、Slack Custom AppのBotとして操作する。
- textは `--text <UTF8_TEXT>` または `--text-file <PATH|->` のちょうど1つを必須とする。`--text-file -` のみstdinを読み、暗黙のstdin待ちは行わない。
- 画像は `--image <PATH>` で1件だけ指定する。symlinkを含む非regular fileと、Slack Image Block非対応の実content形式はupload前に拒否する。
- 画像は現行の `files.getUploadURLExternal` / external upload / `files.completeUploadExternal` で非共有fileとして作成し、その `slack_file.id` をImage Blockとして `chat.postMessage` に渡す。これによりtextと画像を1件のmessageとして投稿し、message timestampを確実に取得する。
- image file作成後にmessage投稿が失敗した場合は、stdoutは空のまま非0終了し、stderrに部分成功と残存する `file_id` を明示する。
- 成功JSONは次のfieldに固定する。post: `{"ok":true,"operation":"post","channel_id":"C...","ts":"..."}`、reply: `{"ok":true,"operation":"reply","channel_id":"C...","thread_ts":"...","ts":"..."}`、reaction: `{"ok":true,"operation":"reaction.add|reaction.remove","channel_id":"C...","ts":"...","name":"..."}`。画像付きpost/replyには `file_id` も追加する。
- 失敗時はstdoutを空にし、stderrへ `{"ok":false,"error":{"code":"...","message":"...","partial":false}}` 形式のJSONを1件出力して非0終了する。部分成功時は `partial:true` と回復に必要な識別子だけをerror objectへ追加する。`--help` は通常の人間・agent双方向けtextをstdoutへ出力する。

### Out-of-scope
<!-- やらないこと (scope creep 防止)。
     「ついでにやりそう」「次の ticket でやる」を明記する。 -->
- message編集・削除、他userが付けたreactionの削除、予約投稿、bulk投稿。
- 任意file種別の汎用upload、Slack全履歴のarchive・検索。
- 受信catch-upとthread取得。`260804-071731-recover-new-slack-history` で先に扱う。

▼ 以下は該当する情報がある場合のみ ▼

### Implementation Notes
<!-- ユーザの明示指示、またはユーザが会話で言及した事項のみ書く (関数名 / module 名レベルまで)。
     設計判断は「確定判断 (Design Decisions)」に書く。
     Coding Engineer は Implementation Notes が空でも実装できる責務を持つ。
     PM が自主的に実装詳細を書いてはならない (下流の自由度を奪う)。 -->

- ユーザは次stepとしてSlack書き込み系command案をticketへ積むよう明示した。
- 2026-08-04、ユーザは履歴・thread、書き込みcommand、file取得のbacklogに対し「全部コーディングして」と明示した。

### Dependencies
<!-- この ticket に着手するために完了が必要な他の ticket。
     「参考情報」ではなく「ブロッカー」だけ書く。なければ省略。
     ブロッカー = これが未完了だと実装・テストが物理的にできない依存。
     例: 「DB migration の ticket が先に必要」「認証 API が存在しないと結合できない」
     参考情報 (設計の参考にした ticket 等) は書かない。
     coding agent は未完了の依存がある場合、着手せず報告する。 -->

なし。roadmap上は `260804-071731-recover-new-slack-history` を先に行うが、write API自体を実装・検証する物理的blockerではない。

---
Work notes: `note.md`
