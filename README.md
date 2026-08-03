# slack-watch

`slack-watch` は、ローカル端末でSlackのライブメッセージイベントをNDJSONとして読むためのCLIです。macOS / Linuxで動き、実行中の `tail` プロセスがSlack Socket Modeへ接続して、Botから見えるメッセージをstdoutへ1行JSONで出力します。

この最初の実装は小さく保っています。常駐daemonではなく、LLMも呼び出さず、Slack token値をstdout、stderr、SQLite、READMEへ書きません。

## 現在できること

実装済み:

- `slack-watch tail --no-state`
- `slack-watch doctor`
- Slack Socket Modeのライブmessage eventをNDJSONで出力
- スレッド返信の `ts`, `thread_ts`, `root_ts` 出力
- Bot自身の投稿をデフォルトで除外
- `--include-self` によるBot自身の投稿の明示的な出力
- message edit/delete eventの通常message出力からの除外
- 同一profileの `tail` 二重起動防止
- SIGINTでの正常終了
- `--channel ID_OR_NAME` によるSocket Mode接続前のチャンネル可視性チェック

未実装:

- SQLite stateと停止中eventのcatch-up
- `slack-watch thread`
- `slack-watch post`
- `slack-watch reply`
- `slack-watch reaction add/remove`
- 画像やファイルのダウンロード
- OS daemon / service登録

## 必要なもの

- Go `1.26.5`
- Slack workspaceへinstall済みのCustom App
- Socket Mode有効化
- `SLACK_APP_TOKEN` に入れるapp-level token
- `SLACK_BOT_TOKEN` に入れるbot token

Slack token値はsecretです。README、issue、ticket note、共有するshell history、コマンド出力の貼り付けに含めないでください。

## Slack App設定

Slack Custom Appを作り、Socket Modeを有効にします。

App-level token:

- token type: app-level token
- 必要scope: `connections:write`
- 環境変数: `SLACK_APP_TOKEN`

Bot token:

- 環境変数: `SLACK_BOT_TOKEN`
- public channelのmessage eventを読む場合: channel messageのbot event subscriptionと、channel historyを読むためのscopeを設定します。
- private channelのmessage eventを読む場合: Botを対象private channelへinviteし、private channel historyを読むためのscopeを設定します。
- `--channel example-channel` のようなチャンネル名解決を使う場合: `conversations.list` が対象conversation typeを読めるscopeが必要です。Slackは `channels:read` や `groups:read` などを要求することがあります。

Botは、自分が見えるconversationだけを監視できます。private channelでは先にBotをinviteしてください。

```text
/invite @your-bot-name
```

## 環境変数

```sh
export SLACK_APP_TOKEN='xapp-...'
export SLACK_BOT_TOKEN='xoxb-...'
```

ローカル開発では、gitignoreされた `.env` を使うと便利です。

```sh
SLACK_APP_TOKEN=xapp-...
SLACK_BOT_TOKEN=xoxb-...
```

読み込み例:

```sh
set -a
. ./.env
set +a
```

## Build

```sh
go build -o ./slack-watch ./cmd/slack-watch
```

`go build ./cmd/slack-watch` はrepo rootに `slack-watch` binaryを書きます。必要な場合以外は `-o` で出力先を明示してください。rootの `slack-watch` binaryはgitignoreされています。

## Test

```sh
scripts/test-all.sh
```

race check:

```sh
go test -race ./...
```

## Slack credential確認

```sh
./slack-watch doctor
```

成功時は次のようなJSONをstdoutへ出します。

```json
{"bot_id":"B1234567890","bot_user_id":"U1234567890","ok":true,"socket_mode_ok":true,"team_id":"T1234567890"}
```

`doctor` はteam ID、Bot user ID、Bot ID、Socket Mode確認結果を出します。token値は出しません。

## ライブメッセージを読む

基本:

```sh
./slack-watch tail --no-state
```

現在の実装ではSQLite catch-upが未実装なので、`--no-state` が必須です。

チャンネルが分かっている場合は、Socket Mode接続前に可視性チェックできます。

```sh
./slack-watch tail --no-state --channel C0123456789
```

`--channel` にはSlack channel IDまたはチャンネル名を渡せます。

```sh
./slack-watch tail --no-state --channel example-channel
./slack-watch tail --no-state --channel '#example-channel'
```

IDらしい値はまずIDとして `conversations.history` で確認します。その確認に失敗した場合、または値がSlack channel IDらしくない場合は、`conversations.list` で名前解決し、解決したchannel IDを再度 `conversations.history` で確認します。Botがそのチャンネルを見えない、または読めない場合は、Socket Mode待機に入る前に非ゼロ終了します。

Bot自身の投稿も出力する:

```sh
./slack-watch tail --no-state --include-self --channel C0123456789
```

1 eventだけ受け取って終了:

```sh
./slack-watch tail --no-state --once --channel C0123456789
```

N event受け取って終了:

```sh
./slack-watch tail --no-state --max-events 2 --channel C0123456789
```

profileを分ける:

```sh
./slack-watch tail --no-state --profile work --channel C0123456789
```

同一profileでは、同時に1つの `tail` だけが起動できます。

## NDJSON出力

stdoutにはNDJSONだけを出します。ログ、警告、エラーはstderrへ出します。

トップレベル投稿の例:

```json
{"schema":"slack-watch.event.v1","event":"message","source":"live","event_id":"Ev123","team_id":"T123","channel_id":"C123","channel_type":"channel","ts":"1700000000.000001","root_ts":"1700000000.000001","user_id":"U123","text":"hello"}
```

スレッド返信の例:

```json
{"schema":"slack-watch.event.v1","event":"message","source":"live","event_id":"Ev124","team_id":"T123","channel_id":"C123","channel_type":"channel","ts":"1785428558.396239","thread_ts":"1700000000.000001","root_ts":"1700000000.000001","user_id":"U123","text":"reply"}
```

主要フィールド:

- `schema`: NDJSON schema version。現在は `slack-watch.event.v1`。
- `source`: event source。ライブ受信では `live`。
- `channel_id`: Slack conversation ID。
- `ts`: Slack message timestamp。文字列のまま扱います。
- `thread_ts`: スレッド返信のroot timestamp。トップレベル投稿では省略されます。
- `root_ts`: トップレベル投稿では `ts`、スレッド返信では `thread_ts`。
- `user_id`: Slackが提供する投稿者user ID。
- `files`: file metadataのみ。file本体やprivate URLは出力しません。

## フィルタリング

デフォルトでは、自分のBotが投稿したmessageはself loop防止のため出力しません。

```sh
./slack-watch tail --no-state --channel C0123456789
```

Bot自身の投稿を使って検証する場合や、自分の投稿も明示的に読みたい場合は `--include-self` を使います。

```sh
./slack-watch tail --no-state --include-self --channel C0123456789
```

message edit、message delete、join、leaveなど、通常messageではないsubtypeは通常messageとして出力しません。

## Exit Codes

| Code | Meaning |
| ---: | --- |
| `0` | success |
| `2` | CLI usage error |
| `70` | internal error |
| `73` | 同じprofileの `tail` が既に起動中 |
| `77` | Slack authentication、permission、channel access error |
| `78` | 設定不足または未実装のstateful mode |

## 開発メモ

- このrepoはPDHに従います。Product intentは `product-brief.md`、実装ticketは `tickets/` にあります。
- 現在の実装構造は `technical-reference.md` にあります。
- `tail` のSlack接続は `tail` processの寿命に従います。background daemonはありません。
- stdoutは機械可読なNDJSON専用です。
- Slack timestampは文字列です。浮動小数点に変換しないでください。
