---
priority: 2
base_branch: default  # Override base branch for start/close (default: use default_branch from config)
description: "Stream live Slack messages as NDJSON"
created_at: "2026-07-30T08:14:28Z"
started_at: 2026-07-30T09:23:15Z # Do not modify manually
closed_at: 2026-07-30T16:33:36Z # Do not modify manually
canceled_at: null # Do not modify manually
---

## 260730-081428-stream-live-slack-messages

### Why

Product Briefの「SlackイベントをMCPやdaemonなしでUnix streamとして受信する」を最小の動作単位として実現する。

### What / Acceptance Criteria

- [ ] AC 1: `SLACK_APP_TOKEN`と`SLACK_BOT_TOKEN`が設定された環境で`slack-watch tail --no-state`を実行するとSocket Modeへ接続できる。
- [ ] AC 2: Botが閲覧できるconversationへ通常メッセージを投稿すると、1行のJSONがstdoutへ出力される。
- [ ] AC 3: スレッド返信を投稿すると、JSONに`ts`、`thread_ts`、`root_ts`が含まれる。
- [ ] AC 4: トップレベル投稿では`root_ts`が`ts`と等しい。
- [ ] AC 5: Bot自身の投稿はデフォルトで出力されない。
- [ ] AC 6: `--include-self`指定時はBot自身の投稿も出力される。
- [ ] AC 7: message editとmessage deleteイベントは通常メッセージとして出力されない。
- [ ] AC 8: ログと再接続情報はstderrへ出力され、stdoutにはNDJSON以外が出力されない。
- [ ] AC 9: Socket Modeの接続更新または切断後に再接続し、その後のイベントを出力できる。
- [ ] AC 10: 同じprofileで2つ目の`tail`を起動すると非ゼロ終了する。
- [ ] AC 11: SIGINTを受信すると正常終了する。
- [ ] AC 12: `slack-watch doctor`がteam IDとBot user IDを表示し、token値を表示しない。
- [ ] AC 13: `slack-watch tail --no-state --channel <channel>`は、Slack channel IDまたはchannel名を受け付ける。IDらしい値はまずIDとしてチャンネル可視性を確認し、失敗した場合は`conversations.list`で名前として解決してから確認する。見えないチャンネルはSocket Mode待機へ入る前に非ゼロ終了する。

### Architectural Invariants check

AI-1 CLI lifecycle、AI-2 Unix stream、AI-3 No implicit LLM、AI-8 Self-loop prevention、AI-10 One active tail、AI-12 Secrets stay secretと矛盾しない。

### 確定判断 (Design Decisions)

- stdout formatは`slack-watch.event.v1`のNDJSONとする。
- Slack timestampは文字列として扱う。
- Socket Modeイベントは受信後速やかにACKする。
- 起動中の一時的な重複は`event_id`で除外する。
- stateおよびcatch-upは本ticketへ含めない。
- Product Briefの更新とこのticket contractは、2026-07-30にユーザが添付した再整理版を正として反映した。

### Out-of-scope

- SQLite
- 停止中イベントの補完
- 投稿、返信、画像、リアクション操作
- 出力JSONへのuser/channel名付与
- message edit/delete

### Dependencies

なし。

---
Work notes: `note.md`
