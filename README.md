# agent-inbox

Lightweight standalone CLI (built with [Cobra](https://github.com/spf13/cobra)) for coordinating terminal agents via independent named mailboxes.

## Install

```sh
brew install stillmake/tap/agent-inbox
```

## Features

- **No daemon required**: Backed by a single local JSON file synchronized with `flock` and atomic temp-file renames.
- **Burn-on-read by default**: `list` and `wait` pop matched messages atomically so concurrent agents never double-process a message (`--peek` reads non-destructively).
- **7-day automatic retention**: Messages older than 7 days are pruned automatically (capped at 200 messages per mailbox).
- **Actor-compatible environment variables**: Automatically reads `ACTOR_SESSION_ID` / `AGENT_INBOX_ID` for `self` and `ACTOR_PARENT_SESSION_ID` / `AGENT_INBOX_PARENT_ID` for `parent`.

## Build & Test

```bash
go mod tidy
go test ./...
go build -o agent-inbox .
```

## Usage

```bash
# Send a message to a named mailbox (or 'parent')
agent-inbox send main --type done "tests passed"

# Read and consume messages (use --peek to keep them)
agent-inbox list main
agent-inbox list --peek --json main

# Block until a matching message arrives (exits 124 on timeout)
agent-inbox wait main --from worker1 --timeout 60

# Manage mailboxes
agent-inbox mailboxes
agent-inbox clear main
```
