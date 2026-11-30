# Example: Coordinating Codex Workers with tmux and agent-inbox

A general-purpose orchestration workflow for delegating implementation work to parallel Codex workers inside `tmux` sessions, coordinated asynchronously via `agent-inbox`.

## Roles

- **Orchestrator (main agent)**: plans, lands or defines shared data models first, visually inspects design mockups (e.g. Figma screenshots) before writing UI plans, reviews every worker's diff line-by-line against the spec, and sends targeted follow-ups until the result matches. Does not edit non-trivial code directly.
- **Codex workers**: execute bounded, disjoint implementation tasks inside their own `tmux` sessions and report milestones, blockers, and completion through `agent-inbox`.

## Prerequisites

- `tmux`
- `codex` CLI
- `agent-inbox` CLI — if not installed:

```sh
brew install stillmake/tap/agent-inbox
```

## Model, Reasoning, and Approval Mode

Choose a model available in your Codex configuration for workers. Set the reasoning effort to a level supported by the chosen model.

For a balance of autonomy and isolation, use automatic approval review with the workspace-write sandbox:

```sh
codex --approve-for-me -m "<model>" -c 'model_reasoning_effort="max"' "<TASK DESCRIPTION>"
```

For a reliable flagship model in an externally isolated environment, YOLO mode is another option:

```sh
codex --yolo -m "<model>" -c 'model_reasoning_effort="max"' "<TASK DESCRIPTION>"
```

`--yolo` skips approval prompts and the Codex sandbox. Model reliability does not provide isolation; use this mode only when the environment and task scope are trusted. Select the same model, reasoning level, and approval mode for each worker unless the user specifies otherwise. Approval behavior and available options can vary by Codex version; check `codex --help`.

## Naming Convention

Because sessions are kept alive rather than cleaned up, use a collision-free, grep-friendly naming scheme with lowercase `a-z`, `0-9`, and `-` only (never use `.` or `:`, which `tmux` parses as window/pane separators):

- **Worker `tmux` session**: `codex-<feature>-<task>-<n>`
  - Prefix `codex-` separates Codex workers from helper sessions (such as `figma-<doc-key>-<port>`).
  - `<feature>` groups a batch of parallel workers so `tmux ls | rg '^codex-<feature>-'` lists all workers for that feature.
  - `<task>` names the worker's disjoint slice (`model`, `renderers`, `search`, `editor`, etc.).
  - `<n>` is a 1-based attempt number (`1`, `2`, …); increment only when starting a fresh session after a working-tree reset. Check `tmux has-session -t <session>` before launching.
  - Example: `codex-example-feature-editor-1`
- **Coordinator `agent-inbox` mailbox**: `coord-<feature>-<n>`
  - Scopes each orchestration run so concurrent features never mix mail.
  - Example: `coord-example-feature-1`
- **Plan / step files**: `{tmp}/codex-workflow/<session>/<nn>-<slug>.md`
  - Example: `{tmp}/codex-workflow/codex-example-feature-editor-1/01-plan.md`, `02-fix.md`

## Dispatching Tasks

1. **Land shared contracts first**: When a feature spans multiple parallel tasks, land the shared data model first so every parallel worker reads the real types directly from disk instead of relying on a prompt-only contract.
2. **Inspect designs visually**: Before writing any UI plan, visually inspect the target mockup frames (exporting preview images when needed) so layout, radii, colors, icons, and spacing are exact rather than inferred from node names alone.
3. **Create a coordinator mailbox** (once per orchestration run):

```sh
agent-inbox create <coordinator-mailbox>
```

4. **Write a self-contained plan** per worker at `{tmp}/codex-workflow/<session>/<step>.md` containing:
   - **Problem**: what is wrong or missing, where (files, symbols), and why.
   - **Approach**: reuse existing code first (name it) and state what must not change.
   - **Constraints**: project rules (`AGENTS.md`, feature workflow docs), build policy, read-only Git commands only, exact files allowed to change, and parallel conflict rule (stop and report if another task's edits conflict).
   - **Progress & completion reporting**: instruct the worker to send blockers, milestones, and final completion to `<coordinator-mailbox>`:

```sh
agent-inbox send <coordinator-mailbox> \
  --title "<session>: <status>" \
  --body "<summary + exact evidence output>"
```

   - **Evidence**: exact verification commands and pass rules the worker must run and include in its mail body.
5. **Launch each worker in a detached `tmux` session** from the repository root. This example uses automatic approval review. Ensure the sandbox and approval settings allow workers to access the repository, plan files, and `agent-inbox` mailbox:

```sh
tmux new-session -d -s <session> -- \
  codex --approve-for-me -m "<model>" -c 'model_reasoning_effort="max"' \
  "Read and execute {tmp}/codex-workflow/<session>/<step>.md. Report blockers and final completion to <coordinator-mailbox> via agent-inbox send."
```

   Tasks that touch disjoint files may be launched in parallel under distinct session names (`codex-<feature>-<task>-<n>`). Users can attach live anytime with `tmux attach -t <session>`.

6. **Wait reactively for reports** (no polling loop):

```sh
agent-inbox wait <coordinator-mailbox> --timeout 300
```

   Read incoming reports with:

```sh
agent-inbox list <coordinator-mailbox>
agent-inbox pop <coordinator-mailbox> <mail-id>   # or `peek` to keep unread
```

## Review and Follow-Up Loop

Never accept a worker's first pass on trust alone. After popping its report:

1. Inspect the actual diff and changed files line-by-line against the plan, project rules, and visual mockup.
2. For any defect or visual mismatch, write a follow-up step file `{tmp}/codex-workflow/<session>/<next-step>.md` (for example `02-fix.md`) listing each finding with `file:line`, concrete failure, required fix, updated evidence, and the `agent-inbox send` reporting command.
3. Deliver the follow-up to the **same `<session>`** using `load-buffer` + `paste-buffer` (safe for multi-line text; avoid raw multi-line `send-keys`):

```sh
printf '%s' "Read and execute {tmp}/codex-workflow/<session>/<next-step>.md. Report completion to <coordinator-mailbox> via agent-inbox send." \
  | tmux load-buffer -
tmux paste-buffer -t <session>
sleep 0.3
tmux send-keys -t <session> Enter
```

4. Start a new session (`<task>-<n+1>`) only after the working tree is reset, since an old session remembers discarded work.

## Cleanup Policy

Session cleanup is not required: leave `tmux` sessions, mailboxes, and local helper services (such as `design-preview-server.js`) running for inspection and reuse (unless the user explicitly requests it).
