# プロジェクト概要

@product-brief.md を参照すること
@PDH-AGENTS.md

`slack-watch` は macOS / Linux 向けの Slack 監視 CLI。PDH の 2 層 flow に従い、Product Brief と ticket を判断の正とする。

## ディレクトリ構造

```
product-brief.md                 # プロダクト概要・方針【変更にはユーザーの明示的な承認が必要】
technical-reference.md           # 現在の実装構造
cmd/slack-watch/                 # CLI entrypoint
internal/                        # Go internal packages
docs/product-delivery-hierarchy.md
tickets/                         # ticket.sh 管理
scripts/                         # PDH verification helpers
```

# 基本方針

- 共有仕様 URL の本文が読めない場合は、推測で仕様確定せず ticket human gate で明示する。
- Slack secret 値を repository、ticket、note、会話に書かない。保存場所や環境変数名だけを書く。
- main ブランチでソースコードを書き換える作業は ticket 化してから進める。
- 公開 CLI surface (`subcommand`, `flag`, `config key`, exit code) は ticket の AC に明記する。

# 開発環境

## サーバー起動

このプロジェクトは CLI なので通常の dev server はない。UI / HTTP API surface を追加する ticket では、その ticket で `scripts/dev-server.sh` を更新する。

## テスト

- 全スイート: `scripts/test-all.sh`
- Go が入っていて `go.mod` が存在する場合: `go test ./...`
- Go 未導入で `go.mod` が存在する場合は検証失敗として扱う。
- Slack 実 API 経路は credential がある環境で 1 経路以上確認する。credential 不在時は deferred として note に記録し、完了扱いにしない。

# PDH (Ticket) 運用

PDH 汎用ルールは `PDH-AGENTS.md`、フローの詳細・ステップ定義・レビュー構造は `.agents/skills/pdh-dev/SKILL.md` が正。

## 影響範囲の明示（必須）

チケット作成・実装計画・テスト計画では、影響するレイヤーを必ず列挙する。

対象レイヤー: `cli` · `config` · `slack-api` · `watch-state` · `notify` · `docs` · `tests` · `pdh`

# チーム運用

## チーム構成・モデル設定

| 役割 | step | 上書き例 | 備考 |
|---|---|---|---|
| PM（Director） | 全体 | （main） | 進行・dispatch・統合・判断・ユーザ報告 |
| Ticket contract | ticket contract / AC gate | （main） | 共有仕様本文またはユーザ承認済み AC を正にする |
| Coding Engineer | implementation | （main） | `.agents/skills/pdh-coding/SKILL.md` を読む |
| QA Engineer | tests / verification | （main） | `scripts/test-all.sh` と必要な実 Slack API 確認 |
| Devil's Advocate | review | （main） | secret 管理、read-only invariant、CLI surface 逸脱を重点確認 |
| AC 裏取り | verification | （main） | ticket AC と実 CLI 動作の対応を確認 |
| Surface Observer | surface check | （main） | CLI help / stdout / config validation / Slack API 経路を観察 |

# Based on https://github.com/masuidrive/pdh/blob/4d27c41/templates/CLAUDE.md
