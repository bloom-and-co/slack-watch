---
priority: 2
base_branch: default  # Override base branch for start/close (default: use default_branch from config)
description: "Document and automate slack-watch installation"
created_at: "2026-08-03T03:38:33Z"
started_at: 2026-08-03T03:39:57Z # Do not modify manually
closed_at: 2026-08-04T08:45:42Z # Do not modify manually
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
- [x] AC 9: public repositoryの利用者がREADME記載の未認証 `curl -fsSL` ベースの1コマンドでinstall scriptを実行できる。installerは完全取得後にのみ実行し、実release assetからのinstallを実動確認する。
- [x] AC 10: 初回releaseを公開し、実際のrelease assetを使って少なくとも現在のmacOS arm64環境でinstall後のbinary起動を確認する。
- [x] AC 11: `README.md` に簡単インストール、install先変更、version指定、source build、release方法、対応OS/CPUが記載されている。
- [x] AC 12: current treeとpublicに到達可能な全branch/tag historyから実Slack workspace固有情報と個人emailを除去し、独立監査後にrepositoryをpublicへ変更する。secret値やlocal `.env` は公開しない。
- [x] AC 13: public Hangar Sitesの `https://slack-watch.aboutme.style/` がPOSIX shell bootstrapを返し、利用者が `curl slack-watch.aboutme.style | sh` で最新stable releaseをインストールできる。
- [x] AC 14: hosted bootstrapは `gh` に依存せず、latest tagを1回だけ解決して同じtagの `install.sh` を一時fileへ完全取得してから実行する。latest解決失敗、installer取得失敗、未対応platform、checksum不一致では部分installせず非0終了する。
- [x] AC 15: Hangar Sites上のinstaller siteはsubdomain `slack-watch`、access mode `public`、公開期限 `2099-12-31` として公開される。
- [x] AC 16: `README.md` に固定URLからの通常install、version固定、install先変更、利用者側が `gh` 不要であることが記載されている。
- [x] AC 17: GitHub未認証の環境から公開URLを使い、実release assetのinstall、binary起動、version固定経路を実動確認する。
- [x] AC 18: `doctor`と`tail`はcurrent directoryの `.env` とOS標準config directoryの `slack-watch/config.yaml` からSlack credentialを自動読込できる。process environment、個人用config、`.env`の順で優先し、file値をprocess environmentへexportしない。
- [x] AC 19: current directoryのcommit可能な `.slack-watch.yaml` から `tail.channel`、`tail.profile`、`tail.no_state`、`tail.include_self` のdefaultを読める。CLI flagはYAMLより優先し、credential fieldとunknown fieldはSlack接続前にconfig errorとなる。
- [x] AC 20: `.env`と個人用`config.yaml`は通常fileかつpermission `0600`を必須とする。Git worktree配下ではtracked fileを拒否し、trackedなrepository `.gitignore` の有効なruleでignoreされていなければ拒否する。安全性を検証できない場合も非0終了する。
- [x] AC 21: config読込・permission・Git safetyの失敗はSlack APIへ接続せずexit code `78`で終了し、stdout/stderrへtoken値を出さない。`help`はlocal configを読まず正常表示できる。
- [x] AC 22: READMEに自動読込path、設定例、優先順位、permission/Git要件、修正手順、YAMLが暗号化secret storeではないことを記載し、成功・失敗・precedenceをpermanent testで確認する。
- [x] AC 23: `slack-watch --help`、`slack-watch doctor --help`、`slack-watch tail --help` はlocal configやSlack APIを使わずexit `0`で同じ自己完結したhelpを返す。helpだけでagentが、実装済みcommandと全option、configuration source/precedence/safety、channel preflight、NDJSON contract、filtering、profile lock、exit code、実行例、未実装範囲を把握でき、permanent contract testが内容を検証する。
- [x] AC 24: `slack-watch update` はSlack config/APIを使わず、固定URL `https://slack-watch.aboutme.style` のbootstrapをHTTPS限定で一時fileへ完全取得してから`sh`で実行する。既定では現在実行中のbinaryと同じdirectoryを更新し、明示された`SLACK_WATCH_INSTALL_DIR`と`SLACK_WATCH_VERSION`を優先する。downloadまたはinstaller失敗はstderrを保持してexit `70`となり、一時fileを削除する。`update --help`を自己完結helpへ含め、取得失敗・installer失敗・更新先・環境変数・config/API非依存をpermanent testで検証する。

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
- Hangar Sitesにはreleaseごとに更新しない薄いbootstrapだけを置き、binaryはGitHub Releaseから取得する。
- hosted bootstrapはlatest tagを1回だけ確定し、そのtagのinstallerへ固定する。GitHubのmutableなdefault branchや、archive/checksumを別々にlatest解決する経路は使わない。
- installer siteは `slack-watch.aboutme.style` で全インターネットへ公開し、公開期限は `2099-12-31` とする。
- credentialはprocess environmentのほか、macOSでは`$HOME/Library/Application Support/slack-watch/config.yaml`、Linuxでは`${XDG_CONFIG_HOME:-$HOME/.config}/slack-watch/config.yaml`、current directoryの`.env`から読めるようにする。
- `.slack-watch.yaml`はproject default専用のcommit可能なfileとし、credentialを許可しない。credential fileの内容をprocess environmentへexportしない。
- secret-bearing fileはpermission `0600`を必須とし、Git worktree内ではtrackedでなく、trackedなrepository `.gitignore` ruleでignoreされていることを起動時に検証する。CLIは安全性を自動修正しない。
- CLI helpは人間とcoding agentの双方がREADMEなしで現在の全CLI surface、設定、安全境界、出力契約、制約を復元できる自己完結したreferenceとする。
- `update`は現在実行中のbinary pathをsymlink解決して既定install先を決める。`SLACK_WATCH_INSTALL_DIR`が明示済みなら上書きせず、`SLACK_WATCH_VERSION`もそのままbootstrapへ渡す。
- `update`はshell pipelineを組み立てず、`curl`でbootstrapを一時fileへ完全取得した後に別processの`sh`で実行する。child processのstdout/stderrはCLIへそのまま接続する。

### Out-of-scope

- Slack scope追加
- Slack write系の未実装コマンド (`post`、`reply`、`thread`、`reaction`等) の実装
- Homebrew formula / tap
- Windows、macOS amd64向けbinary
- macOS code signing / notarization
- Homebrew以外のpackage registryへの追加
- macOS Keychain / Linux Secret Service integration
- credential fileの暗号化

▼ 以下は該当する情報がある場合のみ ▼

### Implementation Notes

User requests:

- 「readmeも書いて」
- 「github actionsの設定でもいいので、macos arm, linux arm/x86のbuildをして簡単にインストールできるようにしてreadmeにも書いて。curl ...|shとかで簡単にインストールできるようにしておいてほしい」
- 「curl slack-watch.aboutme.style | sh でインストールできるようにscript作れる？ hanger sitesで公開できる？最新のバイナリは固定的に取得する方法あるの？」
- 「ghコマンドには依存してない？」
- 2026-08-04 user approved the proposed AC and instructed implementation to proceed.
- 「.env 自動読み込みはサポートして。 .slack-watch.yamlもあったらいいかなぁ。」
- 「slack-watch起動時に600必須、git配下の場合、.gitignoreで指定されていない場合はエラー出すとか？」
- 2026-08-04 user explicitly approved the proposed credential/config separation, precedence, permission, and Git safety contract by instructing implementation to proceed.
- 「--helpはagentが読んで、これの全機能を理解できるようにしておいて」
- 2026-08-04 user explicitly requested the self-contained help behavior in AC 23.
- 「slack-watch updateとかでさっきのコマンドを実行するようにして」
- 2026-08-04 user explicitly approved AC 24 for the self-update command.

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
