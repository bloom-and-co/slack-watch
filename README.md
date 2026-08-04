# slack-watch

`slack-watch` は、AI agentがSlackの会話を読み書きするためのmacOS / Linux向けCLIです。`tail` はBotから見えるライブメッセージに加え、停止中の新規トップレベル投稿と直近threadの返信をprofile別stateから補完します。`post`、`reply`、`reaction`は明示呼び出しだけでSlackへ書き込み、結果IDをJSONで返します。

この最初の実装は小さく保っています。常駐daemonではなく、LLMも呼び出さず、Slack token値をstdout、stderr、SQLite、READMEへ書きません。

## 現在できること

実装済み:

- `slack-watch tail`（SQLite stateによる停止中eventのcatch-up）
- `slack-watch tail --no-state`（ライブ受信のみ）
- `slack-watch thread --channel ID_OR_NAME --thread-ts TS`
- `slack-watch post --channel ID_OR_NAME (--text TEXT | --text-file PATH|-) [--image PATH]`
- `slack-watch reply --channel ID_OR_NAME --thread-ts TS (--text TEXT | --text-file PATH|-) [--image PATH]`
- `slack-watch reaction add/remove --channel ID_OR_NAME --ts TS --name REACTION`
- `slack-watch doctor`
- `slack-watch update`
- `slack-watch --help`、`doctor --help`、`tail --help`、`thread --help`、`update --help`から同じ自己完結したCLI referenceを表示
- Slack Socket Modeのライブmessage eventをNDJSONで出力
- スレッド返信の `ts`, `thread_ts`, `root_ts` 出力
- Bot自身の投稿をデフォルトで除外
- `--include-self` によるBot自身の投稿の明示的な出力
- message edit/delete eventの通常message出力からの除外
- 同一profileの `tail` 二重起動防止
- SIGINTでの正常終了
- `--channel ID_OR_NAME` によるSocket Mode接続前のチャンネル可視性チェック

`--help`はcoding agentがREADMEを別途読まなくても現在のCLI surfaceを復元できるように、全command/option、Slack App要件、configuration precedenceとsecret file safety、channel preflight、NDJSON contract、filtering、process lock、exit code、実行例、未実装範囲を含みます。help表示ではlocal configを読まずSlack APIも呼びません。

未実装:

- 画像やファイル本体のダウンロード
- message編集・削除、任意file種別のupload
- OS daemon / service登録

## threadの進捗確認と制限

AI agentが非同期作業の進捗を追う場合、Slack threadは親投稿だけで完結せず、時間を空けて返信が増えるため、単純なライブ監視より難しくなります。stateful `tail` はこの差分を補完し、`thread` は現在のsnapshotを明示取得します。

- 初回のstateful `tail`は過去30日をbaselineとして記録し、既存messageを一括出力しない
- 2回目以降は停止中の新規トップレベルmessageと、親が起動時点から30日以内のthreadに増えたreplyを時系列順に補完する
- Socket Modeを先に接続し、catch-up中のlive eventを保留して重複を除いた後に流す
- `slack-watch thread`は`conversations.replies`から指定threadの現在取得可能な全messageを時系列順に返す
- 親が30日より古いthreadへの停止中reply、停止中reaction、Slackの保持期間・権限・rate limitで取得不能なmessageは補完できない
- `--no-state`では停止中eventを一切補完しない
- message edit/deleteは通常messageとして出力しないため、過去に出力した本文の最新状態を復元できない
- `--channel`は接続前の可視性確認だけで、live streamをそのchannelだけにfilterしない
- CLIは「完了」「対応中」などの業務上の進捗状態を推論せず、Slack eventだけを出力する

SQLiteへ保存するのはchannel同期位置、message識別子、`reply_count`、`latest_reply`だけです。message本文、添付本体、private file URL、Slack tokenは保存しません。stdout成功後に配信済みstateを進めるため、異常終了の境界では再出力の可能性がありますが、取得可能なeventの欠落を避けます。consumerからのACKはないためend-to-end exactly-onceではありません。

## Slackへ書き込む

textは `--text` または `--text-file` のちょうど1つを指定します。stdinは `--text-file -` でだけ読みます。

```sh
slack-watch post --channel example-channel --text "Build finished"
printf '%s' "Screenshot attached" | slack-watch reply \
  --channel C123 --thread-ts 1700000000.000001 \
  --text-file - --image ./screenshot.png
slack-watch reaction add --channel C123 --ts 1700000000.000001 --name eyes
slack-watch reaction remove --channel C123 --ts 1700000000.000001 --name eyes
```

`--image` は実contentがPNG、JPEG、GIFの通常fileを1件だけ受け付けます。symlink、directory、空file、対応外・壊れたcontentはSlack APIを呼ぶ前に拒否します。検証時にmode `0600`の一時fileへsnapshotし、preflight中に元fileが変更されても検証済みbytesだけをuploadします。書き込み前には `tail` と同じchannel ID/名前解決と参加確認を行います。

成功時はstdoutへJSONを1件出力します。

```json
{"ok":true,"operation":"reply","channel_id":"C123","thread_ts":"1700000000.000001","ts":"1700000001.000002","file_id":"F123"}
```

失敗時はstdoutを空にし、stderrへJSONを1件出力して非0終了します。画像fileが残る場合、Slackが部分成功可能なerrorを返した場合、またはSlack成功後にstdoutへ結果を書けなかった場合は `partial:true` とし、既知の `operation`、`channel_id`、timestamp、reaction名、`file_id` をerror objectへ追加します。token、入力text、画像内容、local pathは成功・失敗JSONに含めません。

```json
{"ok":false,"error":{"code":"missing_scope","message":"Slack rejected or could not complete the write operation","partial":false}}
```

自分のBotが書いたmessageはself loop防止のため、既定の `tail` では出力されません。再取得する場合は `thread`、または `tail --include-self` を使います。

## 対応環境

GitHub Releaseでは次のbinaryを配布します。

| OS | CPU | Release asset |
| --- | --- | --- |
| macOS | Apple Silicon (`arm64`) | `slack-watch_darwin_arm64.tar.gz` |
| Linux | ARM64 (`arm64` / `aarch64`) | `slack-watch_linux_arm64.tar.gz` |
| Linux | x86-64 (`amd64` / `x86_64`) | `slack-watch_linux_amd64.tar.gz` |

WindowsとmacOS Intel (`amd64`) は現在対象外です。macOS binaryのcode signing / notarizationも未対応です。

## 簡単インストール

認証なしで最新releaseを解決し、installerとrelease assetを同じtagに固定してinstallします。利用者側に `gh` は不要です。

```sh
sh -c '
set -eu
bootstrap="$(mktemp)"
trap "rm -f \"$bootstrap\"" 0
curl --proto "=https" --tlsv1.2 -fsSL -o "$bootstrap" \
  https://slack-watch.aboutme.style
sh "$bootstrap"
'
```

`curl slack-watch.aboutme.style | sh` というschemeなしの短縮形も動作しますが、最初の取得が平文HTTPになり、pipelineではその `curl` の失敗も確実に伝播できません。上のHTTPS限定・完全取得後実行のcommandを使用してください。

固定URLが返すbootstrapは最新tagを1回だけ解決し、そのtagの `install.sh` を一時fileへ完全取得してから実行します。installerはOS/CPUに合うpublic GitHub Release assetと `checksums.txt` を `curl` で取得します。SHA-256一致を確認した後、既定では `$HOME/.local/bin/slack-watch` へ同一directory内のstaging fileから配置します。

`$HOME/.local/bin` が `PATH` にない場合:

```sh
export PATH="$HOME/.local/bin:$PATH"
```

install先を変更する場合:

```sh
export SLACK_WATCH_INSTALL_DIR="$HOME/bin"
# 続けて上のinstall commandを実行
```

versionを固定する場合。未指定なら最新releaseを使います。

```sh
export SLACK_WATCH_VERSION=v0.1.0
# 続けて上のinstall commandを実行
```

固定URLのbootstrap自体と、bootstrapがGitHubから取得するinstallerの両方を一時fileへ完全取得してから実行します。未対応platform、latest解決失敗、installerまたはrelease assetの取得失敗、checksum不一致ではinstallせず非ゼロ終了します。

## Update

`update` commandを持つreleaseを一度installした後は、現在実行中のbinaryを次で更新できます。

```sh
slack-watch update
```

`update`は`https://slack-watch.aboutme.style`をHTTPS限定の`curl`でmode `0600`の一時fileへ完全取得し、成功・非空・同一通常fileであることを確認してから`sh`で実行します。network responseを直接shellへpipeしません。Slack credentialや`.env`、`.slack-watch.yaml`は読みません。

child processへ渡すenvironmentは、PATH/HOME/TMP、locale、proxy/certificate、および`SLACK_WATCH_INSTALL_DIR`と`SLACK_WATCH_VERSION`に限定します。`SLACK_APP_TOKEN`、`SLACK_BOT_TOKEN`、その他の無関係なsecret環境変数は`curl`やdownloadしたbootstrapへ渡しません。

既定の更新先はsymlink解決後の現在のbinaryと同じdirectoryです。明示的なinstall先とversionはinstallerと同じ環境変数で指定できます。

```sh
SLACK_WATCH_INSTALL_DIR="$HOME/bin" slack-watch update
SLACK_WATCH_VERSION=v1.2.3 slack-watch update
```

downloadまたはinstallerが失敗した場合はchild processの診断をstderrへ残し、exit code `70`で終了して一時fileを削除します。公開済み`v0.1.0`は`update` commandより前のreleaseなので、最初のupdate対応releaseだけは「簡単インストール」の外部commandで導入する必要があります。

## 必要なもの

- `curl`、`sh`、`tar`、`sha256sum`または`shasum`（releaseからinstall/updateする場合）
- Slack workspaceへinstall済みのCustom App
- Socket Mode有効化
- `SLACK_APP_TOKEN` に入れるapp-level token
- `SLACK_BOT_TOKEN` に入れるbot token

Slack token値はsecretです。README、issue、ticket note、共有するshell history、コマンド出力の貼り付けに含めないでください。

## Slack App設定

Slack Custom Appを作り、[Socket Mode](https://docs.slack.dev/apis/events-api/using-socket-mode/)を有効にします。

App-level token:

- token type: app-level token
- 必要scope: `connections:write`
- 環境変数: `SLACK_APP_TOKEN`

Event Subscriptionsの「Subscribe to bot events」:

- public channel: `message.channels`
- private channel: `message.groups`

OAuth & Permissionsの「Bot Token Scopes」:

| 対象 | 必要scope | 用途 |
| --- | --- | --- |
| public channel | `channels:history`, `channels:read` | `conversations.history` で可視性を確認し、`conversations.list` で名前解決する |
| private channel | `groups:history`, `groups:read` | `conversations.history` で可視性を確認し、`conversations.list` で名前解決する |
| message投稿・reply | `chat:write` | Botとして `chat.postMessage` を実行する |
| reaction追加・削除 | `reactions:write` | このBotのreactionを追加・削除する |
| 画像付き投稿 | `files:write` | External Upload APIでSlack image fileを作成する |

scopeまたはevent subscriptionを変更したら、Slack Appをworkspaceへinstallまたは再installし、Bot tokenを `SLACK_BOT_TOKEN` に設定します。

この実装は `conversations.list` を `public_channel,private_channel` に限定して名前解決し、`conversations.history` で対象channelを読めることを確認します。live messageはSocket Mode経由の上記Bot Event Subscriptionsから受信します。

public/privateともBotが対象channelに参加している必要があります。private channelはinvite必須です。対象channelで次を実行してください。

```text
/invite @your-bot-name
```

## Slack credential

credentialは次の優先順位で読みます。

1. 実行時のprocess environment
2. OSのuser config directoryにある `slack-watch/config.yaml`
3. current directoryの `.env`

process environmentを使う場合:

```sh
export SLACK_APP_TOKEN='xapp-...'
export SLACK_BOT_TOKEN='xoxb-...'
```

個人用YAMLのpath:

- macOS: `$HOME/Library/Application Support/slack-watch/config.yaml`
- Linux: `${XDG_CONFIG_HOME:-$HOME/.config}/slack-watch/config.yaml`

個人用YAMLの例:

```yaml
credentials:
  app_token: xapp-...
  bot_token: xoxb-...
```

このfileはcredentialを含むためcommitしません。directoryは本人だけがアクセスできるようにし、file permissionを厳密に `0600` にしてください。

```sh
chmod 600 "$HOME/Library/Application Support/slack-watch/config.yaml" # macOS
chmod 600 "${XDG_CONFIG_HOME:-$HOME/.config}/slack-watch/config.yaml"  # Linux
```

current directoryの `.env` も自動で読みます。

```sh
SLACK_APP_TOKEN=xapp-...
SLACK_BOT_TOKEN=xoxb-...
```

`.env`はshellとして実行せず、上の2変数だけを内部で読みます。process environmentへexportしません。permissionは厳密に `0600` が必要です。

```sh
chmod 600 .env
```

`.env`または個人用`config.yaml`がGit worktree内にある場合、次も必須です。

- Gitにtrackされていない
- repository内のtrack済み `.gitignore` ruleでignoreされている

current directoryの `.env` を使う設定例:

```sh
printf '\n.env\n' >> .gitignore
git add .gitignore
chmod 600 .env
```

既にcredential fileをGitへ追加したことがある場合は、ignore追加だけでは不十分です。tokenをrotateし、Git historyからsecretを除去してください。安全性を検証できないfile、symlink、`0600`以外のfile、trackedまたはunignoredなfileは、Slack APIへ接続する前にexit code `78`で拒否します。token値はerrorへ表示しません。

YAMLや`.env`は暗号化secret storeではありません。同じOS userの権限で動くprocessから読める可能性があります。macOS KeychainとLinux Secret Serviceは現在未対応です。

## Project設定

current directoryの `.slack-watch.yaml` へ、commit可能な `tail` defaultを書けます。credential fieldは許可されません。

```yaml
tail:
  channel: example-channel
  profile: default
  no_state: false
  include_self: false
```

CLI flagはYAMLより優先されます。unknown field、credential field、不正なYAMLはSlack接続前にexit code `78`となります。上の設定があれば、通常起動は次だけです。

```sh
slack-watch tail
```

## Source build

sourceからbuildする場合はGo `1.26.5` が必要です。

```sh
go build -o ./slack-watch ./cmd/slack-watch
```

`go build ./cmd/slack-watch` はrepo rootに `slack-watch` binaryを書きます。必要な場合以外は `-o` で出力先を明示してください。rootの `slack-watch` binaryはgitignoreされています。

## Test

```sh
scripts/test-all.sh
```

このsuiteにはGo unit test/buildに加えて、installerの成功・失敗経路と3 platformのrelease archive検証が含まれます。

race check:

```sh
go test -race ./...
```

## Slack credential確認

```sh
slack-watch doctor
```

成功時は次のようなJSONをstdoutへ出します。

```json
{"bot_id":"B1234567890","bot_user_id":"U1234567890","ok":true,"socket_mode_ok":true,"team_id":"T1234567890"}
```

`doctor` はteam ID、Bot user ID、Bot ID、Socket Mode確認結果を出します。token値は出しません。

## 新着メッセージを読む

profile別stateで停止中eventを補完してからライブ受信へ移る基本形:

```sh
slack-watch tail
```

初回は過去30日の状態だけをbaselineとして保存し、既存messageは出力しません。2回目以降は前回からの差分を`source: "catch_up"`で先に出し、その後`source: "live"`へ移ります。stateはmacOS/Linuxのuser cache directory配下にprofile別SQLite fileとして作られ、mode `0600`を必須とします。

停止中eventを補完せず、ライブ受信だけにする場合:

```sh
slack-watch tail --no-state
```

チャンネルが分かっている場合は、Socket Mode接続前に可視性チェックできます。

```sh
slack-watch tail --channel C0123456789
```

`--channel` にはSlack channel IDまたはチャンネル名を渡せます。

```sh
slack-watch tail --channel example-channel
slack-watch tail --channel '#example-channel'
```

IDらしい値はまずIDとして `conversations.history` で確認します。その確認に失敗した場合、または値がSlack channel IDらしくない場合は、`conversations.list` で名前解決し、解決したchannel IDを再度 `conversations.history` で確認します。Botがそのチャンネルを見えない、または読めない場合は、Socket Mode待機に入る前に非ゼロ終了します。

Bot自身の投稿も出力する:

```sh
slack-watch tail --include-self --channel C0123456789
```

1 eventだけ受け取って終了:

```sh
slack-watch tail --once --channel C0123456789
```

N event受け取って終了:

```sh
slack-watch tail --max-events 2 --channel C0123456789
```

profileを分ける:

```sh
slack-watch tail --profile work --channel C0123456789
```

同一profileでは、同時に1つの `tail` だけが起動できます。

指定threadの現在取得可能な全messageを読む:

```sh
slack-watch thread --channel C0123456789 --thread-ts 1700000000.000001
```

`thread`はBot tokenだけを使い、`source: "thread"`のNDJSONをtimestamp順に出力します。channel名も利用できます。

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
- `source`: event source。ライブ受信は `live`、停止中補完は `catch_up`、明示的なthread取得は `thread`。
- `channel_id`: Slack conversation ID。
- `ts`: Slack message timestamp。文字列のまま扱います。
- `thread_ts`: スレッド返信のroot timestamp。トップレベル投稿では省略されます。
- `root_ts`: トップレベル投稿では `ts`、スレッド返信では `thread_ts`。
- `user_id`: Slackが提供する投稿者user ID。
- `files`: file metadataのみ。file本体やprivate URLは出力しません。

## フィルタリング

デフォルトでは、自分のBotが投稿したmessageはself loop防止のため出力しません。

```sh
slack-watch tail --no-state --channel C0123456789
```

Bot自身の投稿を使って検証する場合や、自分の投稿も明示的に読みたい場合は `--include-self` を使います。

```sh
slack-watch tail --no-state --include-self --channel C0123456789
```

message edit、message delete、join、leaveなど、通常messageではないsubtypeは通常messageとして出力しません。

## Exit Codes

| Code | Meaning |
| ---: | --- |
| `0` | success |
| `2` | CLI usage error |
| `70` | internal、update、Socket Mode、stdout write error |
| `73` | 同じprofileの `tail` が既に起動中 |
| `77` | Slack authentication、permission、channel access、write API error |
| `78` | 設定不足、または安全でない設定file |

## Release

`v*` tagをpushすると `.github/workflows/release.yml` が全testを実行し、3 platformのarchiveと `checksums.txt` をGitHub Releaseへ公開します。初回releaseは `v0.1.0` です。

```sh
git tag v0.1.0
git push origin v0.1.0
```

releaseを作らずに同じassetをローカル生成する:

```sh
scripts/build-release.sh v0.1.0 dist
```

CIはpull requestと `main` pushで全testと3 platformのcross-buildを実行します。workflowの `GITHUB_TOKEN` は、CIでは `contents: read`、releaseを作るjobだけ `contents: write` に制限しています。GitHubのpermission仕様は[Workflow syntax](https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax#permissions)、release commandは[`gh release create`](https://cli.github.com/manual/gh_release_create)を参照してください。

## 開発メモ

- このrepoはPDHに従います。Product intentは `product-brief.md`、実装ticketは `tickets/` にあります。
- 現在の実装構造は `technical-reference.md` にあります。
- `tail` のSlack接続は `tail` processの寿命に従います。background daemonはありません。
- stdoutは機械可読なNDJSON/JSON専用です。write commandのerror JSONはstderrに出ます。
- Slack timestampは文字列です。浮動小数点に変換しないでください。
