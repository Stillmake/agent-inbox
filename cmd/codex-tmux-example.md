# Example: Coordinating Codex Workers with tmux and agent-inbox

An orchestration workflow for delegating parallel implementation tasks to Codex workers in `tmux` sessions, coordinated asynchronously via `agent-inbox`.

## Roles

- **Orchestrator (main agent)**: plans, lands shared contracts first, visually inspects UI mockups before writing UI plans, reviews every worker's diff line-by-line, and sends follow-ups until the result matches. Does not edit non-trivial code directly.
- **Workers**: execute bounded, disjoint tasks in their own `tmux` sessions and report milestones, blockers, and completion via `agent-inbox`.

## Prerequisites

`tmux`, `codex` CLI, and `agent-inbox` CLI (`brew install stillmake/tap/agent-inbox`).

## Model and Approval Mode

Use the same model, reasoning level, and approval mode across workers unless requested otherwise (check `codex --help` for version-specific flags):

```sh
# Balanced: automatic approval review + workspace-write sandbox
codex --approve-for-me -m "<model>" -c 'model_reasoning_effort="max"' "<TASK DESCRIPTION>"

# Flagship model: YOLO skips approval prompts and sandbox
codex --yolo -m "<model>" -c 'model_reasoning_effort="max"' "<TASK DESCRIPTION>"
```

## Naming Convention

Use lowercase `a-z`, `0-9`, and `-` only (never `.` or `:`, which `tmux` treats as separators). Both `tmux` sessions and mailboxes are lightweight and disposable—create them as needed and leave them in place without cleanup unless requested.

- **`tmux` session & same-name inbox**: `<project>-<feature>-<task>-<n>`
  - `<project>` scopes `tmux ls` and `agent-inbox mailboxes` by repo; `<feature>` groups a batch of parallel workers; `<task>` names the disjoint slice; `<n>` is a 1-based attempt number incremented only after a working-tree reset (check `tmux has-session -t <session>` first).
  - Each `tmux` session uses a mailbox with the same name as its session by default (`<session>` is both session name and inbox address).
  - Example: `webapp-search-editor-1`, `webapp-search-api-1`
- **Agents without a `tmux` session**: choose any unique mailbox name (e.g. `webapp-orch-1`).
- **Plan / step files**: `{tmp}/agent-workflow/<session>/<nn>-<slug>.md` (e.g. `01-plan.md`, `02-fix.md`).

## Dispatching Tasks

1. **Prep**: Land shared data models first so parallel workers read real types from disk; visually inspect target mockups before writing UI plans.
2. **Create mailboxes as needed**: Use your `tmux` session name as `<coordinator-mailbox>` (or a unique name if not in `tmux`). Create `<session>` too if the worker will wait on its own inbox:

```sh
agent-inbox create <coordinator-mailbox>
# Optional: when the worker will also wait for incoming messages
agent-inbox create <session>
```

3. **Write a self-contained plan** at `{tmp}/agent-workflow/<session>/<step>.md` covering:
   - **Problem & Approach**: what is missing/broken (files, symbols), existing code to reuse, and what must not change.
   - **Constraints**: project rules (`AGENTS.md`), read-only Git only, allowed files, and parallel conflict rule (stop and report on conflict).
   - **Reporting & Evidence**: exact verification commands/pass criteria, plus the reporting command for blockers, milestones, and completion:

```sh
agent-inbox send <coordinator-mailbox> \
  --title "<session>: <status>" \
  --body "<summary + exact evidence output>"
```

4. **Launch each worker in a detached `tmux` session** from the repo root (ensure sandbox/approval settings allow repo, plan file, and `agent-inbox` access):

```sh
tmux new-session -d -s <session> -- \
  codex --approve-for-me -m "<model>" -c 'model_reasoning_effort="max"' \
  "Read and execute {tmp}/agent-workflow/<session>/<step>.md. Report blockers and final completion to <coordinator-mailbox> via agent-inbox send."
```

   Launch disjoint tasks in parallel under distinct `<session>` names. Attach live anytime with `tmux attach -t <session>`. To steer a running worker, send a message directly to its prompt and press Enter. Codex typically receives it after the current tool call finishes.

5. **Wait and read independently** (no polling loop): Any agent can wait on its own mailbox with `wait`, then read with `peek` or `pop`. Because `wait` only triggers on new mail arriving after it starts (exit `124` on timeout), check `list` before waiting—or after a timeout—to catch mail that arrived between waits:

```sh
agent-inbox wait <coordinator-mailbox> --timeout 300
agent-inbox list <coordinator-mailbox>
agent-inbox pop <coordinator-mailbox> <mail-id>   # or `peek` to keep unread
```

## Review and Follow-Up Loop

Never accept a first pass on trust alone. After popping a report:

1. Inspect the actual diff line-by-line against the plan, project rules, and mockups.
2. For any defect, write `{tmp}/agent-workflow/<session>/<next-step>.md` (e.g. `02-fix.md`) with `file:line` findings, required fixes, updated evidence, and the `agent-inbox send` command.
3. Deliver to the **same `<session>`**:
   - If the worker is waiting on its same-named inbox, send via `agent-inbox send <session> --title "..." --body "..."`.
   - If the worker is running or has returned to the interactive Codex prompt, deliver via `load-buffer` + `paste-buffer` (avoid raw multi-line `send-keys`):

```sh
printf '%s' "Read and execute {tmp}/agent-workflow/<session>/<next-step>.md. Report completion to <coordinator-mailbox> via agent-inbox send." \
  | tmux load-buffer -
tmux paste-buffer -t <session>
sleep 0.3
tmux send-keys -t <session> Enter
```

4. Start `<n+1>` only after a working-tree reset, since an old session remembers discarded work.
