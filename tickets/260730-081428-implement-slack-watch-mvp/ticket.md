---
priority: 2
base_branch: default  # Override base branch for start/close (default: use default_branch from config)
description: "Implement the first approved slack-watch CLI slice"
created_at: "2026-07-30T08:14:28Z"
started_at: null  # Do not modify manually
closed_at: null   # Do not modify manually
canceled_at: null # Do not modify manually
---

## 260730-081428-implement-slack-watch-mvp

### Why

Product Brief の Problem / Solution に接続する最初の実装として、macOS / Linux で動く Slack 監視 CLI の最小 usable slice を作る。

共有仕様 URL の本文が agent から取得できないため、この ticket の AC は代替 MVP として human approval 待ち。

### What / Acceptance Criteria

- [ ] AC 1: `slack-watch --help` が利用可能な CLI surface を表示し、設定ファイル、state file、dry-run、poll interval の指定方法が分かる。
- [ ] AC 2: `slack-watch validate --config <path>` が設定ファイルを検証し、必須項目不足・不正な match 種別・不正な channel 定義を non-zero exit と具体的なエラーメッセージで返す。
- [ ] AC 3: `slack-watch watch --config <path> --once --dry-run` が Slack API 書き込みを行わず、対象 channel の新着メッセージ取得・match 判定・通知予定内容の stdout 出力までを 1 回実行する。
- [ ] AC 4: 前回処理済み timestamp はローカル state file に保存され、同じ message が次回実行で重複通知されない。
- [ ] AC 5: Slack token は environment variable 参照で受け取り、設定ファイル、state file、ログ、stdout に token 値を出力しない。

### Architectural Invariants check

AI-1〜AI-4 と矛盾しない。read-only Slack API client、ローカル state file、secret 非出力、credential 不在時の実 API 検証 deferred を維持する。

### 確定判断 (Design Decisions)

- 実装言語: Go。ユーザが「golangがいいかなぁ」と指定。
- platform: macOS / Linux。ユーザ指定。
- GitHub target: `bloom-and-co/slack-watch`。private repo として初期作成済み。
- 共有仕様 URL: 2026-07-30 時点で agent から本文未取得。代替 AC は明示承認が必要。

### Out-of-scope

- Slack への message 投稿・更新・削除など write operation。
- daemon supervisor / launchd / systemd unit。
- Web UI。
- Secret manager の独自実装。
- 複雑な rule engine。初期版は keyword / regex 程度に留める。

### Implementation Notes

- Go / macOS / Linux。

---
Work notes: `note.md`
