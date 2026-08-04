# Product Brief: slack-watch

Based on https://github.com/masuidrive/pdh/blob/4d27c41/templates/product-brief.md

## Background

Claude CodeやCodexを使った開発中に、Slack上の会話を参照し、必要に応じて返信やリアクションを行いたい。

Slackとの接続をMCPとしてLLMのコンテキストへ常時組み込むと、ツール定義や流入イベントがモデルのコンテキストを消費する。Slackイベントの受信自体は通常のCLIプロセスで行い、LLMには必要なイベントだけを渡したい。

一方で、ローカルマシンはスリープ・再起動・CLI停止が発生するため、ライブイベントだけでは新規メッセージやスレッド返信を見落とす。常駐サーバや外部daemonを導入せず、現実的な範囲で停止中の投稿を補完する必要がある。

## Who

ローカル環境でClaude CodeまたはCodex CLIを利用し、Slackの会話を開発作業の入力・出力として扱うエンジニア。

Slack管理画面で自分のワークスペース向けCustom Appを作成し、Botを必要なチャンネルへ参加させられることを前提とする。

## Problem

SlackのメッセージをUnixパイプで扱える軽量な入力ストリームがないため、coding agentからSlackを監視するには、MCP統合、独自daemon、または都度のAPI pollingが必要になる。

単純なライブ接続だけでは、マシン停止中の新規メッセージを見落とす。特に、既存の親メッセージへ停止中に追加されたスレッド返信は、チャンネルの新規メッセージ取得だけでは発見できない。

完全なSlack同期クライアントや常時稼働サービスを構築せずに、日常的に参照される最近の会話を実用上十分な範囲で復元したい。

## Solution

`slack-watch`というローカルCLIを提供する。

主要フローは次の通り。

1. ユーザまたはcoding agentが`slack-watch tail`を起動する。
2. CLIはSlack Socket Modeへ接続する。
3. 前回終了後の新規トップレベルメッセージを取得する。
4. 過去30日以内に作成された親メッセージを再走査する。
5. SQLiteに保存された`reply_count`および`latest_reply`と比較する。
6. 返信状態が変化したスレッドだけを取得し、新規返信を補完する。
7. 補完完了後はSocket ModeのライブイベントをNDJSONとしてstdoutへ流す。
8. Claude Code、Codex、`jq`、シェルスクリプトなどがstdoutを読む。
9. 必要に応じて別の`slack-watch`コマンドで返信、画像投稿、リアクション操作を行う。

提供する操作は以下とする。

```text
slack-watch tail
slack-watch thread
slack-watch post
slack-watch reply
slack-watch reaction add
slack-watch reaction remove
slack-watch file download
slack-watch doctor
```

メッセージの編集と削除は提供しない。

## Appetite

ローカルで完結する小規模CLIとして実装する。

常時稼働サーバ、完全なSlack履歴同期、全文検索インデックス、ジョブキュー、LLM orchestrationへは拡張しない。

まずは1つのSlack Custom Appと1つのワークスペースを日常利用できる状態を目指す。

## Constraints

- Slack Socket ModeとBot Tokenを使用する。
- 公開HTTP endpointを必要としない。
- CLIプロセスの実行中だけライブイベントを受信する。
- OSのサービス管理機構へ登録するdaemonは作らない。
- Botが閲覧できる会話だけを対象とする。
- private channelはBotが参加している場合だけ対象になる。
- トークンは環境変数またはOS側のsecret管理から渡し、SQLiteへ保存しない。
- 停止中のスレッド返信の補完対象は、起動時点で親メッセージが過去30日以内に作成されたスレッドに限る。
- 親が30日より古いスレッドへ停止中に追加された返信は補完できない。
- 起動中であれば、親の作成日時に関係なく新規返信をライブ受信できる。
- 停止中のリアクション追加・削除は補完しない。
- Slack APIの保持期間、権限、レート制限によって取得できないメッセージは補完できない。
- stdoutを読むプロセスからの受領ACKは存在しないため、end-to-endのexactly-once配送は保証しない。
- SQLiteは同期位置とスレッド状態のために使用し、メッセージ本文のアーカイブには使用しない。
- 初回起動時は過去30日をbaselineとして記録するが、既存メッセージをstdoutへ一括出力しない。
- 通常利用は社内・個人向けのSlack Custom Appを前提とする。
- 受信eventには添付fileの識別metadataだけを含め、file本体はfile IDを指定した明示commandでのみlocalへ保存する。
- Slackのprivate file URLはstdout、stderr、SQLiteへ出さない。

## Architectural Invariants

- AI-1: `tail`のSlack接続は`tail`プロセスの寿命に従う。独立daemonへ分離しない。
- AI-2: stdoutには機械可読なNDJSONだけを出す。ログ、警告、進捗はstderrへ出す。
- AI-3: Slackイベントの受信、補完、重複排除ではLLMを呼び出さない。
- AI-4: SQLiteへメッセージ本文、添付ファイル本体、Slack tokenを保存しない。
- AI-5: Slackのtimestampは浮動小数点へ変換せず、文字列のまま保持する。
- AI-6: stateはstdoutへの書き込み成功後に更新する。CLIクラッシュ時には欠落より重複を許容する。
- AI-7: stdoutへの書き込み成功は、下流プロセスによる処理完了を意味しない。
- AI-8: 自分のBotが投稿したメッセージはデフォルトで`tail`出力から除外する。
- AI-9: メッセージ編集・削除操作を提供しない。受信した編集・削除イベントも通常のmessageとして出力しない。
- AI-10: 同一profileについて同時に実行できる`tail`は1つとする。複数consumerが必要な場合は、1つのstdoutを`tee`などで分岐する。
- AI-11: 投稿、返信、画像添付、リアクション操作、添付file downloadは明示的なサブコマンドでのみ実行する。
- AI-12: tokenをstdout、stderr、SQLite、クラッシュレポートへ出さない。

## Done

エンジニアがローカル端末で`slack-watch tail`を起動すると、Botから見えるSlackの新規メッセージとスレッド返信がNDJSONとして継続的に得られる。

マシンの再起動後に再度起動すると、前回終了後の新規トップレベルメッセージと、過去30日以内に作成された親メッセージへの新規返信が補完され、その後ライブ受信へ移行する。

受信したJSONに含まれる`channel_id`、`ts`、`root_ts`を使って、coding agentがスレッドを取得し、テキストまたは画像付きで返信できる。

受信したJSONに含まれるfile IDを使って、coding agentが閲覧権限のある画像またはfileを明示したlocal pathへ取得できる。

coding agentがメッセージへリアクションを追加し、自分が付けたリアクションを削除できる。

Slackを受信しているだけではLLM tokenを消費せず、必要なイベントだけをClaude CodeまたはCodexへ渡せる。

利用者が、どの停止中イベントが補完され、どのイベントが補完されないかをREADMEから判断できる。

## Non-goals

- OS起動時から常駐するdaemonまたはサービス
- 外部サーバや公開Webhook endpoint
- Slackワークスペースの完全バックアップ
- Slack全履歴のローカル全文検索
- 親が30日より古いスレッドに対する停止中返信の完全検出
- 停止中に発生したリアクション変更の復元
- exactly-onceまたはconsumer処理完了までの配送保証
- メッセージの編集
- メッセージの削除
- 他ユーザが付けたリアクションの削除
- User Tokenを利用したユーザ本人へのなりすまし投稿
- Slack上のファイルや画像の自動ダウンロード
- SlackイベントからClaude CodeやCodexを自動起動するorchestrator
- MCP server
- GUI
- 複数Slack workspaceの同時監視
- Slack Marketplace向けの一般配布

## Open Questions

- 初期配布をソースビルドだけにするか、Homebrew等のパッケージまで含めるか。
- 受信イベントにユーザ名・チャンネル名を含める名前解決オプションをv1へ含めるか。
