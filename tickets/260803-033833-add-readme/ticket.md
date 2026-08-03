---
priority: 2
base_branch: default  # Override base branch for start/close (default: use default_branch from config)
description: "Add README for slack-watch"
created_at: "2026-08-03T03:38:33Z"
started_at: 2026-08-03T03:39:57Z # Do not modify manually
closed_at: null   # Do not modify manually
canceled_at: null # Do not modify manually
---

## 260803-033833-add-readme

### Why

Product Brief の「ローカル端末で `slack-watch tail` を起動してSlackイベントをNDJSONとして扱う」流れを、初見の利用者がrepo rootで把握できるようにする。

### What / Acceptance Criteria

- [ ] AC 1: repo root の `README.md` を読むと、`slack-watch` が何をするCLIか、現在実装済みの範囲、未実装の範囲が分かる。
- [ ] AC 2: `README.md` に、必要なSlack App設定・環境変数・scope・botをチャンネルへ参加させる前提が記載されている。
- [ ] AC 3: `README.md` に、build/test/doctor/tail の具体的なコマンド例が記載されている。
- [ ] AC 4: `README.md` に、NDJSON出力例と主要フィールド (`ts`, `thread_ts`, `root_ts`) の意味が記載されている。
- [ ] AC 5: `README.md` に、token値をstdout/stderr/READMEへ書かない注意が記載されている。

### Architectural Invariants check

AI-1 CLI lifecycle、AI-2 stdout NDJSON、AI-3 No implicit LLM、AI-8 self-loop prevention、AI-12 token非表示と矛盾しない。

### 確定判断 (Design Decisions)

- READMEは現在の実装状態を説明する。将来予定は未実装として明記する。
- 実Slackのtoken値、workspace固有のsecret、private message本文はREADMEへ記載しない。

### Out-of-scope

- コード変更
- Slack scope追加
- `tail`以外の未実装コマンド実装
- package release / Homebrew / CI追加

▼ 以下は該当する情報がある場合のみ ▼

### Implementation Notes

User request: 「readmeも書いて」

### Dependencies
<!-- この ticket に着手するために完了が必要な他の ticket。
     「参考情報」ではなく「ブロッカー」だけ書く。なければ省略。
     ブロッカー = これが未完了だと実装・テストが物理的にできない依存。
     例: 「DB migration の ticket が先に必要」「認証 API が存在しないと結合できない」
     参考情報 (設計の参考にした ticket 等) は書かない。
     coding agent は未完了の依存がある場合、着手せず報告する。 -->

---
Work notes: `note.md`
