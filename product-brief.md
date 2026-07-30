# Product Brief: slack-watch

Based on https://github.com/masuidrive/pdh/blob/4d27c41/templates/product-brief.md

## Background

Slack 上の重要な投稿は、常にリアルタイムで見ていないと流れやすい。`slack-watch` は macOS / Linux 上で動く小さな CLI として、指定した Slack workspace / channel の投稿を監視し、ユーザが決めた条件に合う投稿を見つけやすくする。

共有仕様 URL `https://chatgpt.com/share/e/6a6b05d3-ae50-83e8-a8f9-5e3f13613d94` は 2026-07-30 時点で agent から取得できず、`share_not_found` または Cloudflare challenge になった。該当仕様の本文は未確認。

## Who

Slack の複数 channel を追っているが、常時 Slack クライアントを開いて監視したくない開発者・運用担当者。

macOS / Linux のローカル端末やサーバで、Slack の特定 channel / query を継続監視したい人。

## Problem

重要なメッセージ、障害兆候、依頼、キーワードを見逃したことに後で気づく。

Slack の標準通知だけでは、workspace / channel / query ごとの監視条件を Git 管理しにくく、CLI や自動化に組み込みにくい。

## Solution

Go 製の single binary CLI として提供する。設定ファイルで Slack token、監視対象、match 条件、通知先を定義し、前回処理位置をローカル state に保存して重複通知を避ける。

初期版は小さく保ち、macOS / Linux の CLI 実行、設定検証、dry-run、実 Slack API に対する監視ループを中心にする。

## Appetite

小さな運用ツールとして始める。daemon supervisor、Web UI、複雑な rule engine は必要になるまで足さない。

## Constraints

- 言語は Go を第一候補にする。
- 対応 platform は macOS / Linux。
- Slack credential は environment variable またはローカル設定参照で渡す。secret 値を repository に置かない。
- Slack API の実 credential がない環境では、実 Slack API 経路の完了検証は deferred として明示する。
- 共有仕様 URL の本文が取得できるまで、仕様由来の細部は確定扱いにしない。

## Architectural Invariants

- AI-1: Slack token や webhook URL などの secret 値を repository、ticket、note、会話のいずれにも保存しない。
- AI-2: 監視状態はローカル state file に保存し、Slack 側のメッセージや channel 設定を変更しない read-only tool とする。
- AI-3: CLI の公開 subcommand / flag / config key は ticket の Acceptance Criteria に明記してから追加する。
- AI-4: 実 Slack API 経路を持つ機能は、credential 不在時に完了扱いにせず deferred evidence として記録する。

## Done

`slack-watch` を GitHub repository として管理し、PDH ticket 単位で機能を増やせる状態になっている。

ユーザが config を置いて `slack-watch` を実行すると、対象 Slack channel の新着メッセージを条件に基づいて検出できる。

## Non-goals

- Slack workspace の設定変更、message の削除・更新・投稿など write operation。
- Web UI。
- SaaS 化、multi-tenant server 化。
- Secret manager の独自実装。

## Open Questions

- OQ-1: 共有仕様 URL の本文が未取得。実装 ticket の AC は、本文が貼られるか、代替 AC が明示承認されるまで確定しない。
