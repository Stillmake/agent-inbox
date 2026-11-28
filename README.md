# agent-inbox

Lightweight standalone CLI (built with [Cobra](https://github.com/spf13/cobra)) for coordinating terminal agents via independent named mailboxes.

## Install

```sh
brew install stillmake/tap/agent-inbox
```

## Features

- **Explicit mailbox registration**: Register a mailbox with a custom case-insensitive name (e.g. `Newton`) and a generated full UUID v4; address it by either name or UUID.
- **Progressive disclosure**: `list` is strictly read-only and shows only mail titles with 4-char hex IDs sorted by time; read full bodies explicitly via `peek` (keep) or `pop` (consume).
- **No daemon required**: Backed by a single local JSON file synchronized with `flock` and atomic temp-file renames.
- **7-day automatic retention**: Mails older than 7 days are pruned automatically (capped at 200 mails per mailbox) while keeping the mailbox registered.

## Build & Test

```bash
make build
make test
```

## Usage

```bash
# Register a new empty mailbox (prints its name, full UUID, and quick-start)
agent-inbox create Newton

# Send a mail with --title and --body (use --body - to read from stdin)
agent-inbox send Newton --title "Tests passed" --body "All 42 specs green."

# List mail titles (read-only, sorted by time)
agent-inbox list newton

# Read full body by 4-char mail ID
agent-inbox peek Newton a3f9   # keep mail
agent-inbox pop  Newton a3f9   # consume mail

# Wait for a new mail, then print the mailbox list (exits 124 on timeout)
agent-inbox wait Newton --timeout 60

# List all registered mailboxes
agent-inbox mailboxes
```
