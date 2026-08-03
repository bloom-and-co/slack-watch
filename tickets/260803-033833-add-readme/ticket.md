---
priority: 2
base_branch: default  # Override base branch for start/close (default: use default_branch from config)
description: "Document and automate slack-watch installation"
created_at: "2026-08-03T03:38:33Z"
started_at: 2026-08-03T03:39:57Z # Do not modify manually
closed_at: null   # Do not modify manually
canceled_at: null # Do not modify manually
---

## 260803-033833-add-readme

### Why

Product Brief の「ローカル端末で `slack-watch tail` を起動してSlackイベントをNDJSONとして扱う」流れを、初見の利用者がrepo rootで把握し、macOS / Linuxへ認証なしの短い手順で導入できるようにする。

### What / Acceptance Criteria

- [x] AC 1: repo root の `README.md` を読むと、`slack-watch` が何をするCLIか、現在実装済みの範囲、未実装の範囲が分かる。
- [x] AC 2: `README.md` に、必要なSlack App設定・環境変数・scope・botをチャンネルへ参加させる前提が記載されている。
- [x] AC 3: `README.md` に、build/test/doctor/tail の具体的なコマンド例が記載されている。
- [x] AC 4: `README.md` に、NDJSON出力例と主要フィールド (`ts`, `thread_ts`, `root_ts`) の意味が記載されている。
- [x] AC 5: `README.md` に、token値をstdout/stderr/READMEへ書かない注意が記載されている。
- [x] AC 6: pull request と `main` push のGitHub Actionsでテストを実行し、`darwin/arm64`、`linux/arm64`、`linux/amd64` の3対象をcross-buildできる。
- [x] AC 7: `v*` tagのGitHub Actionsが3対象のarchiveとSHA-256 checksumをGitHub Releaseへ公開し、workflow権限は必要最小限に制限されている。
- [x] AC 8: install scriptはOS/CPUを判定し、対応archiveを一時ディレクトリへ取得し、SHA-256を検証してから、既定では `$HOME/.local/bin/slack-watch` へatomicに配置する。未対応環境、取得失敗、checksum不一致は非0で明示的に失敗する。
- [ ] AC 9: public repositoryの利用者がREADME記載の未認証 `curl -fsSL` ベースの1コマンドでinstall scriptを実行できる。installerは完全取得後にのみ実行し、実release assetからのinstallを実動確認する。
- [x] AC 10: 初回releaseを公開し、実際のrelease assetを使って少なくとも現在のmacOS arm64環境でinstall後のbinary起動を確認する。
- [x] AC 11: `README.md` に簡単インストール、install先変更、version指定、source build、release方法、対応OS/CPUが記載されている。
- [ ] AC 12: current treeとpublicに到達可能な全branch/tag historyから実Slack workspace固有情報と個人emailを除去し、独立監査後にrepositoryをpublicへ変更する。secret値やlocal `.env` は公開しない。

### Architectural Invariants check

AI-1 CLI lifecycle、AI-2 stdout NDJSON、AI-3 No implicit LLM、AI-8 self-loop prevention、AI-12 token非表示と矛盾しない。release/install処理はSlack credentialを参照しない。

### 確定判断 (Design Decisions)

- READMEは現在の実装状態を説明する。将来予定は未実装として明記する。
- 実Slackのtoken値、workspace固有のsecret、private message本文はREADMEへ記載しない。
- Goのcross compileを使い、成果物は `darwin/arm64`、`linux/arm64`、`linux/amd64` の3対象に限定する。
- archiveは固定名でreleaseへ添付し、installerは対応するSHA-256 checksumを検証する。
- install先の既定値は管理者権限を必要としない `$HOME/.local/bin` とし、環境変数で変更可能にする。
- repositoryは全reachable historyの公開安全性を独立監査した後にpublicへ変更し、`curl`を使う未認証1コマンドをREADMEの主経路とする。
- 初回GitHub Release tagは `v0.1.0` とする。

### Out-of-scope

- Slack scope追加
- `tail`以外の未実装コマンド実装
- Homebrew formula / tap
- Windows、macOS amd64向けbinary
- macOS code signing / notarization
- Homebrew以外のpackage registryへの追加

▼ 以下は該当する情報がある場合のみ ▼

### Implementation Notes

User requests:

- 「readmeも書いて」
- 「github actionsの設定でもいいので、macos arm, linux arm/x86のbuildをして簡単にインストールできるようにしてreadmeにも書いて。curl ...|shとかで簡単にインストールできるようにしておいてほしい」

### Resolved Decisions

- Repository visibility: userがreachable historyの削除とforce overwriteを明示承認したため、実Slack固有情報と個人emailを全reachable refsから除去し、再監査後にpublicへ変更する。
- Initial version: `v0.1.0`。2026-08-03 user approved revised AC with this version.

### Dependencies
<!-- この ticket に着手するために完了が必要な他の ticket。
     「参考情報」ではなく「ブロッカー」だけ書く。なければ省略。
     ブロッカー = これが未完了だと実装・テストが物理的にできない依存。
     例: 「DB migration の ticket が先に必要」「認証 API が存在しないと結合できない」
     参考情報 (設計の参考にした ticket 等) は書かない。
     coding agent は未完了の依存がある場合、着手せず報告する。 -->

---
Work notes: `note.md`
