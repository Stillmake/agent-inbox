# agent-inbox

Lightweight standalone CLI (built with [Cobra](https://github.com/spf13/cobra)) for coordinating terminal agents via independent named mailboxes.

## Install

```sh
brew install stillmake/tap/agent-inbox
```

## Features

- **Explicit mailbox registration**: Register a mailbox with a custom case-insensitive name (e.g. `Newton`) and a generated full UUID v4; address it by either name or UUID.
- **No daemon required**: Backed by a single local JSON file synchronized with `flock` and atomic temp-file renames.
- **Burn-on-read by default**: `list` and `wait` pop matched messages atomically so concurrent agents never double-process a message (`--peek` reads non-destructively).
- **7-day automatic retention**: Messages older than 7 days are pruned automatically (capped at 200 messages per mailbox) while keeping the mailbox registered.

## Build & Test

```bash
make build
make test
```

## Usage

```bash
# Register a new empty mailbox (prints its name, full UUID, and quick-start)
agent-inbox create Newton

# Send a message (by name or UUID; names are case-insensitive)
agent-inbox send Newton --from worker1 --type done "tests passed"

# Read and consume messages (use --peek to keep them)
agent-inbox list newton
agent-inbox list --peek --json Newton

# Block until a matching message arrives (exits 124 on timeout)
agent-inbox wait Newton --from worker1 --timeout 60

# List registered mailboxes
agent-inbox mailboxes
```
