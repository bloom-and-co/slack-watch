# Technical Reference: slack-watch

Based on https://github.com/masuidrive/pdh/blob/4d27c41/templates/technical-reference.md

## Architecture overview

No product code exists yet. The repository is initialized with PDH governance, `ticket.sh`, and project-level documentation.

Expected implementation shape:

- `cmd/slack-watch/`: CLI entrypoint.
- `internal/config/`: configuration loading and validation.
- `internal/slackapi/`: small Slack Web API client boundary.
- `internal/watch/`: polling, cursor/state handling, and match evaluation.
- `internal/notify/`: local stdout / webhook / future notification adapters.

## Design decisions

- Go is the preferred implementation language because the target deliverable is a macOS / Linux single binary CLI. 2026-07-30 / initial setup.
- The tool is read-only against Slack by invariant; write-capable Slack features require a Product Brief change first. 2026-07-30 / initial setup.

## 実装の注意・地雷

- Do not commit Slack token values, webhook URLs, sample real workspace IDs, or captured private Slack message bodies.
- The shared ChatGPT specification URL is currently inaccessible to the agent; do not treat inferred behavior as source-approved without a ticket human gate.
