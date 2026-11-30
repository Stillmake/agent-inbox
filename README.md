# agent-inbox

English | [简体中文](README.CN.md)

Lightweight standalone CLI for coordinating terminal agents via independent named mailboxes.

## Install

```sh
brew install stillmake/tap/agent-inbox
```

Or download a prebuilt archive from GitHub Releases (`stillmake/agent-inbox`), extract it, and put `agent-inbox` on your `PATH`.

## Mental Model

1. **Create a mailbox**: Run `agent-inbox create Newton`.
2. **Spawn a sub-task**: Start a worker agent in `tmux` (or any terminal tab) and tell it to report back via `agent-inbox send Newton --title "..." --body "..."`.
3. **Wait in the background**: Run `agent-inbox wait Newton` in the background.
4. **Keep working in parallel**: Move on to the next task; when mail arrives, `wait` prints the title list and you `peek` or `pop` only what you need.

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

# Print an example Codex and tmux coordination workflow
agent-inbox workflow
```

## Build & Test

```bash
make build
make test
```

## License

[MIT](LICENSE)
