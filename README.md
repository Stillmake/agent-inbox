# agent-inbox

English | [简体中文](README.CN.md)

Lightweight standalone CLI for coordinating terminal agents via independent named mailboxes.

## Install

```sh
brew install stillmake/tap/agent-inbox
```

Or download a prebuilt archive from GitHub Releases (`stillmake/agent-inbox`), extract it, and put `agent-inbox` on your `PATH`.

## Mental Model

Mailboxes are lightweight and disposable—create them as needed with unique names and leave them in place without cleanup. When coordinating via `tmux`, each receiving session can use its session name as its mailbox (run `agent-inbox workflow` for a complete example).

1. **Create a mailbox**: Run `agent-inbox create best-camera-app-filter-1`.
2. **Spawn a sub-task**: Start a worker agent in `tmux` (or any terminal tab) and tell it to report back via `agent-inbox send best-camera-app-filter-1 --title "..." --body "..."`.
3. **Wait in the background**: Run `agent-inbox wait best-camera-app-filter-1` in the background.
4. **Keep working in parallel**: Move on to the next task; when mail arrives, `wait` prints the title list and you `peek` or `pop` only what you need.

## Usage

```bash
# Register a new empty mailbox (prints its name, full UUID, and quick-start)
agent-inbox create best-camera-app-filter-1

# Send a mail with --title and --body (use --body - to read from stdin)
agent-inbox send best-camera-app-filter-1 --title "Tests passed" --body "All 42 specs green."

# List mail titles (read-only, sorted by time)
agent-inbox list best-camera-app-filter-1

# Read full body by 4-char mail ID
agent-inbox peek best-camera-app-filter-1 a3f9   # keep mail
agent-inbox pop  best-camera-app-filter-1 a3f9   # consume mail

# Wait for a new mail, then print the mailbox list (exits 124 on timeout)
agent-inbox wait best-camera-app-filter-1 --timeout 60

# List all registered mailboxes
agent-inbox mailboxes

# Print example workflows for coordinating Codex or Claude Code workers with tmux
agent-inbox workflow code
agent-inbox workflow claude
```

## Build & Test

```bash
make build
make test
```

## License

[MIT](LICENSE)
