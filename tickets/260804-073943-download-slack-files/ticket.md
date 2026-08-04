---
priority: 2
base_branch: default  # Override base branch for start/close (default: use default_branch from config)
description: "Download an explicitly selected Slack image or file to a safe local path"
created_at: "2026-08-04T07:39:43Z"
started_at: null  # Do not modify manually
closed_at: null   # Do not modify manually
canceled_at: null # Do not modify manually
---

## 260804-073943-download-slack-files

### Why
受信eventが添付file metadataだけを返しても、coding agentは画像やdocumentの内容を参照できない。Product Briefの「必要なeventだけをagentへ渡す」方針を保ちながら、選択したfile IDだけを明示的かつ安全にlocalへ取得できるようにする。

### What / Acceptance Criteria
<!-- 完了を判定できる条件。プロダクトの観察可能な振る舞いだけを書く。
     coding agent はここを実装のゴールとして使う。
     例: 「/api/users に GET すると JSON 配列が返る」
     例: 「画面幅 375px 以下でメニューがハンバーガーに切り替わる」

     プロセス要件 (レビュー済み、テストパス等) はここには書かない。
     ワークフロー (SKILL.md) と作業ノート (note) が保証する。

     runtime で UX/Security invariant を強制する ticket では、AC に「runtime enforce の
     保証メカニズム」を 1 行明記する (例: editor 警告だけでなく 422 reject されること)。 -->
- [ ] AC 1: `tail`と `thread` のmessage NDJSONは添付ごとに少なくともfile ID、name、MIME type、sizeを返すが、file本体、thumbnail本体、`url_private`、`url_private_download`をstdoutまたはstderrへ出さない。
- [ ] AC 2: `slack-watch file download --file-id <FILE_ID> --output <PATH>` は指定された1件のSlack fileを、Botが閲覧可能な場合だけ指定local pathへ取得する。成功時stdoutはfile ID、保存path、MIME type、実sizeを含むJSON 1件だけを返す。
- [ ] AC 3: download前にSlack Web APIでfile IDとBotの閲覧権限を検証し、必要なBot Token Scope `files:read` がない、fileが存在しない・削除済み・非表示・download不能なremote fileである場合はlocal fileを作らず非0終了する。
- [ ] AC 4: private download URLへのrequestはHTTPSだけを許可し、Bot tokenをAuthorization headerで渡す。redirectを含め、tokenをSlackが認可したdownload先以外へ転送せず、private URLとtokenをstdout、stderr、state、crash reportへ出さない。
- [ ] AC 5: download内容は保存先directory内のmode `0600`一時regular fileへstreamし、完全成功後に同directory内でrenameする。失敗・中断・size上限超過では一時fileを削除し、既存の出力fileを変更しない。
- [ ] AC 6: 既存の出力pathは明示的な上書きoptionがない限り拒否する。directory、symlink、device、FIFOなどregular file以外への書き込み、および親directoryが存在しない・書込不能なpathはdownload開始前に拒否する。
- [ ] AC 7: commandは有限の既定download size上限を持ち、明示optionで上限を変更できる。Slack metadataの宣言sizeとstreamした実sizeの両方を検証し、上限超過時は部分fileを残さない。
- [ ] AC 8: `file download --help`とcomplete CLI help、READMEから、入力、保存・上書き・size制限、`files:read`、Bot visibility、成功JSON、exit code、fileの自動downloadを行わないことを判断できる。help pathではconfigを読まずSlack APIも呼ばない。
- [ ] AC 9: permanent testで認証header、HTTPS、token/URL非表示、redirect credential保護、atomic保存、mode `0600`、既存file保護、cleanup、size制限、config/API-free helpを確認し、実Slack上の画像1件と非画像file 1件をfile IDから取得して内容を確認する。

### Architectural Invariants check
Product BriefのAI-2、AI-4、AI-11、AI-12と矛盾しない。特にfile本体はSQLiteへ保存せず、明示commandの指定pathだけへ保存し、private URLとtokenを出力しない。

### 確定判断 (Design Decisions)
<!-- 既知の設計判断と理由を箇条書きで明示。
     例: - データ保存形式: data URI (Files API は将来 ticket、本 ticket では不要)
     例: - 423 reject ではなく 422: validation error として扱う -->
- 自動downloadは行わない。agentまたはuserがevent metadataのfile IDを選び、明示commandを実行する。
- binary内容をstdoutへ流さず、stdoutは成功JSONだけに保つ。
- 保存は既存installerと同じく、保存先directory内でstagingしてからrenameし、途中fileを最終pathとして見せない。
- Slack公式仕様に従い、file metadata取得とprivate URLの認証にはBot tokenの`files:read`を使用する。

### Out-of-scope
<!-- やらないこと (scope creep 防止)。
     「ついでにやりそう」「次の ticket でやる」を明記する。 -->
- channel/thread内の全添付の一括取得、event受信時の自動取得、workspace全fileの同期・archive。
- fileのupload、変換、preview生成、OCR、virus scan、内容解析。
- Slack Canvasなど通常fileとしてdownloadできないobjectの変換・export。

▼ 以下は該当する情報がある場合のみ ▼

### Implementation Notes
<!-- ユーザの明示指示、またはユーザが会話で言及した事項のみ書く (関数名 / module 名レベルまで)。
     設計判断は「確定判断 (Design Decisions)」に書く。
     Coding Engineer は Implementation Notes が空でも実装できる責務を持つ。
     PM が自主的に実装詳細を書いてはならない (下流の自由度を奪う)。 -->

- 2026-08-04 user asked whether attached images/files can be retrieved and instructed that capability to be added to the roadmap.
- Official Slack references checked during ticket drafting: `files.info` requires `files:read`; private file URLs require Bearer authorization. Exact redirect allowlist and default byte limit remain implementation-start review decisions.

### Dependencies
<!-- この ticket に着手するために完了が必要な他の ticket。
     「参考情報」ではなく「ブロッカー」だけ書く。なければ省略。
     ブロッカー = これが未完了だと実装・テストが物理的にできない依存。
     例: 「DB migration の ticket が先に必要」「認証 API が存在しないと結合できない」
     参考情報 (設計の参考にした ticket 等) は書かない。
     coding agent は未完了の依存がある場合、着手せず報告する。 -->

なし。roadmap上は `260804-071731-recover-new-slack-history` のmessage/thread取得後を推奨するが、file IDを用いたdownload実装の物理的blockerではない。

---
Work notes: `note.md`
