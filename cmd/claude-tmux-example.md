# Example: Coordinating Claude Code Workers with tmux and agent-inbox

An orchestration workflow for delegating parallel implementation tasks to Claude Code workers in `tmux` sessions, coordinated asynchronously via `agent-inbox`.

## Roles

- **Orchestrator (main agent)**: plans work, lands shared contracts first, reviews every worker's diff line-by-line, and sends follow-ups or steers workers directly until the result matches. Does not edit non-trivial code directly.
- **Workers**: execute bounded, disjoint tasks in their own `tmux` sessions and report milestones, blockers, and completion to the orchestrator's inbox via `agent-inbox send`.

## Prerequisites

`tmux`, `claude` CLI, and `agent-inbox` CLI (`brew install stillmake/tap/agent-inbox`).

## Model and Approval Mode

Use the same model, reasoning level, and approval mode across workers unless requested otherwise:

List available models and their reasoning levels using the CLI's stream protocol:

```sh
printf '%s\n' '{"type":"control_request","request_id":"models","request":{"subtype":"initialize"}}' |
  claude -p --input-format stream-json --output-format stream-json --verbose |
  jq -r 'select(.type == "control_response") | .response.response.models[] | "\(.value)\t\((.supportedEffortLevels // []) | join(", "))"'
```

```sh
# Automatically accept file edits and allow inbox reports; other commands may prompt.
claude "<TASK DESCRIPTION>" --model "<model>" --effort max --permission-mode acceptEdits --allowedTools 'Bash(agent-inbox *)'

# Skip permission prompts entirely when appropriate for the environment.
claude "<TASK DESCRIPTION>" --model "<model>" --effort max --dangerously-skip-permissions
```

Put the prompt before `--allowedTools`, which accepts multiple values.

## Naming Convention

Use lowercase `a-z`, `0-9`, and `-` only (never `.` or `:`, which `tmux` treats as separators). Both `tmux` sessions and mailboxes are lightweight and disposable—create them as needed and leave them in place without cleanup unless requested.

- **`tmux` session**: `<project>-<feature>-<task>-<n>`
  - `<project>` scopes `tmux ls` and `agent-inbox mailboxes` by repo; `<feature>` groups a batch of parallel workers; `<task>` names the disjoint slice; `<n>` is a 1-based attempt number incremented only after a working-tree reset (check `tmux has-session -t <session>` first).
  - Example: `best-camera-app-filter-leica-1`, `best-camera-app-filter-fuji-1`
- **Mailbox**: uses the receiving `tmux` session's name (the session name doubles as its inbox address, e.g. `<coordinator-session>`).
- **Plan / step files**: `{tmp}/agent-workflow/<session>/<nn>-<slug>.md` (e.g. `01-plan.md`, `02-fix.md`).

## Planning

Complete these steps before launching any worker:

1. **Land shared contracts first**: Define and write shared interfaces, schemas, or data models on disk so parallel workers code against real types instead of prompt-only assumptions.
2. **Partition disjoint slices**: Split the feature into bounded tasks touching disjoint files so workers can run in parallel without edit conflicts.
3. **Write a self-contained plan** per worker at `{tmp}/agent-workflow/<session>/<step>.md` containing:
   - **Problem & Approach**: what is missing or broken (files, symbols), existing code to reuse, and what must not change.
   - **Constraints**: project rules (`AGENTS.md`), read-only Git only, allowed files, and the parallel conflict rule (stop and report on conflict).
   - **Design System References (UI tasks)**: for UI work, list concrete existing file paths as design-system references so workers match tokens, components, and layout patterns.
   - **Verification & Reporting**: exact verification commands and pass criteria, plus the reporting command for blockers, milestones, and completion:

```sh
agent-inbox send <coordinator-session> \
  --title "<session>: <status>" \
  --body "<summary + exact evidence output>"
```

## Dispatching and Waiting

1. **Create the coordinator mailbox** using `<coordinator-session>`:

```sh
agent-inbox create <coordinator-session>
```

2. **Launch each worker in a detached `tmux` session** from the repo root (ensure sandbox/approval settings allow repo, plan file, and `agent-inbox` access):

```sh
tmux new-session -d -s <session> -- \
  claude "Read and execute {tmp}/agent-workflow/<session>/<step>.md. Report blockers and final completion via 'agent-inbox send <coordinator-session>'." \
  --model "<model>" --effort max --permission-mode acceptEdits --allowedTools 'Bash(agent-inbox *)'
```

   Launch disjoint tasks in parallel under distinct `<session>` names. Attach live with `tmux attach -t <session>` to handle trust or approval prompts; trust only folders you trust. To steer a running worker, send a message directly to its prompt and press Enter. The worker may queue the message while it is working.

3. **Wait reactively for reports** (no polling loop): Wait on `<coordinator-session>` with `wait`, then read with `peek` or `pop`. Because `wait` only triggers on new mail arriving after it starts (exit `124` on timeout), check `list` before waiting—or after a timeout—to catch mail that arrived between waits:

```sh
agent-inbox wait <coordinator-session> --timeout 300
agent-inbox list <coordinator-session>
agent-inbox pop <coordinator-session> <mail-id>   # or `peek` to keep unread
```

## Review and Follow-Up Loop

Never accept a first pass on trust alone. After popping a report:

1. Inspect the actual diff line-by-line against the plan and project rules.
2. For any defect, write `{tmp}/agent-workflow/<session>/<next-step>.md` (e.g. `02-fix.md`) with `file:line` findings, required fixes, updated evidence, and the `agent-inbox send` command.
3. Deliver the follow-up directly to the **same `<session>`** via `load-buffer` + `paste-buffer` (avoid raw multi-line `send-keys`):

```sh
printf '%s' "Read and execute {tmp}/agent-workflow/<session>/<next-step>.md. Report completion via 'agent-inbox send <coordinator-session>'." \
  | tmux load-buffer -
tmux paste-buffer -t <session>
sleep 0.3
tmux send-keys -t <session> Enter
```

4. Start `<n+1>` only after a working-tree reset, since an old session remembers discarded work.
