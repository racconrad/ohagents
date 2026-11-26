# ohagents — Versatile MCP & TUI Multi-Agent Orchestrator

Orchestrate Claude, Codex, Antigravity (`agy`), OpenCode/ACP, and HTTP/SSE models (Ollama, OpenAI) directly from your AI's native environment via **MCP**, or monitor and coordinate them live from any terminal with the built-in **TUI dashboard**.

```text
  _          _                    _
 | |__   ___| |__   __ _  __ _  ___| |_ ___
 | '_ \\ / _ \\ '_ \\ / _` |/ _` |/ _ \\ __/ __|
 | | | |  __/ | | | (_| | (_| |  __/ |_\\__ \\
 |_| |_|\\___|_| |_|\\__,_|\\__, |\\___|\\__|___/
                            |___/
```

No terminal-specific lock-in, no external vault dependencies — just a single Go binary.

## Quick Start

### Prerequisites & Source Install

- **Go 1.27.3+** (to build from source).
- **Provider CLIs**:
  - **Claude**: `claude` CLI authenticated (`~/.claude/.credentials.json`).
  - **Antigravity (`agy`)**: `agy` CLI authenticated (`~/.gemini/antigravity-cli/antigravity-oauth-token`). Note: Antigravity quota buckets omit duration; weekly quota surfaces as `Unknown` rather than inferring.
  - **Codex**: `codex` CLI authenticated (`~/.codex/auth.json` or active sessions).

To build directly from source:

```sh
go build -o bin/ohagents ./cmd/ohagents
# Or run installer from source:
./install.sh --from-source
```

### Install from the repository

```sh
# Authenticate to GitHub if needed, then clone the private repository:
gh auth login
gh repo clone racconrad/ohagents
cd ohagents

# Build and install from the checkout:
./install.sh
```

The installer compiles/installs `ohagents` into `~/.local/bin`, writes `~/.config/ohagents/agents.yaml` with the chosen providers enabled, registers the MCP server in the chosen AI clients, and runs `ohagents doctor`. Detected OpenCode is enabled as a provider and registered as an MCP client by default; use `--providers` and `--clients` to override those selections independently. Detection is informational: a detected executable is not proof of authentication, and selecting an AI client for MCP registration does not enable its provider. The installer does not send prompts or call provider APIs.

| Flag | Effect |
|------|--------|
| `--providers a,b` | Providers to enable (`claude,codex,agy,opencode,acp,http`); the rest are disabled |
| `--clients a,b` | AI clients to register (`claude,codex,antigravity,gemini,opencode`); registered clients left out are unregistered |
| `--yes` | Accept defaults without prompting |
| `--dry-run` | Print the files and commands that would change; change nothing |
| `--config-dir <path>` | Config dir (default `${XDG_CONFIG_HOME:-$HOME/.config}/ohagents`) |
| `--dir <path>`, `--update-global`, `--no-mcp`, `--from-source` | Binary dir, regenerate agents.yaml, skip MCP, build from source |
| `--uninstall` | Remove the binary and MCP registrations; keep agents.yaml |

```sh
./install.sh --dry-run --yes                      # preview
./install.sh --providers codex,claude --clients codex
curl -fsSL .../install.sh | bash -s -- --yes      # non-interactive
```

In a terminal, without `--yes`, the installer shows numbered checklists (providers, then AI clients) with each item marked `detected`/`not found` and its current state. Type numbers such as `1,3` to toggle and Enter to accept. Defaults are the current state on re-runs, otherwise what is detected; a provider you disabled stays disabled unless you select it. Piped installs read answers from `/dev/tty`, or use the defaults when there is none.

The checklist distinguishes provider executables from MCP-capable AI clients. For example, `claude detected enabled` means the Claude CLI is on `PATH` and its provider is enabled in `agents.yaml`; `codex detected registered` in the client list means the Codex client config contains an ohagents MCP registration. Missing/unregistered entries are not used. Use `--providers` and `--clients` to set these independently, or `--dry-run --yes` to preview file changes.

Re-running is idempotent. Before changing an existing `agents.yaml` or AI client config, ohagents writes one backup per run, `<file>.ohagents-bak-<YYYYmmdd-HHMMSS>`, with the same permissions; unchanged files get no backup. The installer ends with a table of touched files (`created`, `updated`, `backed up`, `unchanged`).

After install, change providers with `ohagents providers list | enable | disable | set <ids>`; disabling the orchestrator's provider re-points the orchestrator to the first enabled agent, and disabling every provider is refused. `ohagents mcp clients` shows MCP registration per client.

### Diagnostics (`doctor`)

```sh
ohagents doctor
ohagents doctor --json
```

`doctor` checks binary PATH, config source, local hub port health, an in-process MCP JSON-RPC self-test, MCP registration across detected native AI clients, provider CLI readiness (without sending prompts or consuming tokens), and configured tool rules.

### 1. Use as an MCP Server (Native AI Orchestration)

Register automatically in detected AI clients (or print snippets for manual setup):

```sh
ohagents mcp install
# or selectively:
ohagents mcp install --clients claude,codex,antigravity
# or print manual JSON/TOML snippets:
ohagents mcp config
# or remove entries:
ohagents mcp uninstall
```

Or run directly over `stdio`:

```sh
bin/ohagents serve --config agents.yaml
# equivalent to: bin/ohagents mcp serve --config agents.yaml
```

`ohagents serve` automatically connects to an existing local hub (or starts one on `127.0.0.1:9099`), so you can open `ohagents ui` in any terminal at any time to watch live agent activity, streaming output, and office view while your native AI orchestrates via MCP.

The reusable [ohagents skill](.skills/ohagents/SKILL.md) documents safe agent dispatch, quota handling, and token-free verification rules. In an ohagents chat, invoke it explicitly with `#ohagents`; list discovered skills with `ohagents skills`.

#### MCP Tools

| Tool | Purpose |
| --- | --- |
| `list_agents` | List configured agents with status, role, model, availability, rules, and tools |
| `run_task` | Delegate a task to an agent or auto-routed worker; waits up to `timeout_seconds` (default 300, max 960), `wait=false` returns the task ID |
| `run_parallel` | Run independent tasks concurrently; `wait=false` returns all task IDs at once |
| `wait_tasks` | Wait for many `task_ids` under one timeout; returns results and the IDs still pending |
| `peek_task` | Current step and recent tool calls of a running task (`window_seconds`, default 10, max 60) |
| `get_task` | Status, duration, tokens, `session_id`, `files_changed`, and output of a task |
| `list_tasks` | List recent/active tasks filtered by status or agent |
| `cancel_task` | Cancel a running or queued task |
| `cleanup_tasks` | Drop finished tasks from hub memory and remove their clean worktrees |
| `manage_agent` | Add, configure (`model`, `effort`, `enabled`, `base_prompt`, `rules`, `tools`), reactivate, or promote an agent |
| `manage_rules` | Inspect or configure general rules, reusable tool rules, and per-agent rule/tool assignments |
| `list_models` | Models and effort levels per provider and agent |
| `doctor` | Structured `ohagents doctor` report (read-only) |

Per-task parameters of `run_task` and `run_parallel` items:

- `task` or `task_file` (exactly one; the file is absolute or relative to `cwd`, a regular file up to 1 MiB).
- `effort`: `auto|low|medium|high|max` for this task only (claude and codex agents).
- `session_id`: resume the provider session returned by an earlier result (needs `agent`; claude, codex, agy, opencode/acp).
- `isolation: "worktree"`: run in a temporary git worktree on branch `ohagents/wt-*`; the result carries `worktree` and `worktree_branch`.

`run_task`, `get_task`, and `wait_tasks` return a compact summary by default; `verbose=true` returns the full record. `max_output_chars` (default 8000) truncates output and reports `output_chars_dropped`. Results in a git repository list `files_changed`. When agents are busy or `hub.max_concurrent_tasks` (default: `orchestrator.max_parallel`, else 4) is reached, tasks wait in the queue (up to 10) with status `queued`.

### 2. Use the TUI Dashboard (Any Terminal)

```sh
bin/ohagents launch --config agents.yaml
# or connect to a hub started by MCP/hub mode:
bin/ohagents ui
```

### 3. CLI Delegation

```sh
bin/ohagents delegate --task 'Fix a typo in README'
bin/ohagents delegate --to codex --task 'Inspect the authentication module'
bin/ohagents status
```

## Configurable Rules & Tools

Instead of hardcoding external services, `ohagents` lets you define general rules, reusable tool rules (such as `codegraph`, `engram`, linters, or custom CLIs), and assign them to specific agents in `agents.yaml` or live via the `manage_rules` MCP tool:

```yaml
rules:
  general:
    - "Keep changes minimal and verified."
  tools:
    - name: codegraph
      command: codegraph
      file: .codegraph
      rule: "Use codegraph before grep or broad file reads."
      agents: [agy, claude] # omit or leave empty to apply to all agents
    - name: engram
      command: engram
      rule: "Save key architectural decisions in engram."
```

Each agent can also declare its own `rules` and opt into named `tools`:

```yaml
agents:
  - id: codex
    role: worker
    app: codex
    command: codex
    rules:
      - "Run go test -race before completing."
    tools: [codegraph]
```

## Availability & Failover

- Agent availability is tracked per agent (`IDLE`, `WORKING`, `LIMITED`, `NEEDS_HUMAN`, `ERROR`).
- Quota/rate-limit failures mark an agent `LIMITED` until reset; login/permission failures mark it `NEEDS_HUMAN` until reactivated.
- Failed tasks can automatically fail over to another available worker with partial output context.
- The local HTTP hub binds strictly to loopback (`127.0.0.1` / `localhost`) and rejects browser-origin requests.

## Configurable Weekly Quota Reserve

`ohagents` provides a configurable weekly quota reserve to prevent accidental exhaustion of subscription rate-limit allowances (such as Claude's 7-day or Codex's 7-day limits).

### Configuration (`agents.yaml`)

Weekly quota protection is opt-in per provider. Existing configurations remain disabled by default.

```yaml
weekly_quota:
  enabled: true
  min_remaining_pct: 10 # Default: 10.0%. Strict < 10% blocks; exactly 10% allows.
  providers:
    - claude
    - codex
  approval_token_hash: "<paste-the-64-character-sha256-digest>" # SHA-256 hex digest
```

| Field | Description |
|---|---|
| `enabled` | `true` activates weekly quota gating for allowlisted providers |
| `min_remaining_pct` | Minimum remaining percentage required to dispatch work (default: `10.0`). Strictly `< threshold` blocks; at exactly `threshold` allow. |
| `providers` | Allowlist of protected providers (`claude`, `codex`, `agy`, `opencode`, `acp`, `http`) or recognized aliases (`anthropic`, `chatgpt`, `gemini`) |
| `approval_token_hash` | Lowercase 64-character SHA-256 hex digest of your private approval token. Stored locally; the raw token is never stored in config or emitted in status/APIs. |

### Strict Weekly Telemetry vs. What "Unknown" Means

- **Verified Weekly Windows Only**: `ohagents` strictly checks genuine 7-day / weekly metadata reported by the provider (e.g. Claude `seven_day`, `seven_day_opus`, `seven_day_sonnet`, or Codex 10080-minute / 604800-second windows). Shorter windows (such as Claude 5h) are preserved for UI dashboard display but are never treated as weekly limits. Window duration is never inferred from a reset timestamp, a model name, or a shorter period.
- **What "Unknown" Means**: A provider's weekly quota surfaces as `Unknown` if:
  1. Provider telemetry does not specify duration in its quota buckets (e.g. Antigravity / `agy` Code Assist buckets, which report model ID and remaining fraction without window duration).
  2. The usage telemetry endpoint returns an HTTP/authentication error or token expiration.
  3. Telemetry is stale (> 15 minutes without fresh fetch) or the window's `resets_at` timestamp is in the past.
- **Fail-Safe Gating**: When weekly quota protection is enabled for a provider and its weekly status is `Unknown`, `ohagents` blocks new dispatches and requires the same explicit terminal confirmation rather than guessing.
- **Hard Limit Protection**: For non-protected providers, the existing 100%-exhaustion protection continues to operate. Furthermore, a provider that is truly 100% exhausted or in cooldown cannot be bypassed even with an approval token.

### Explicit Terminal Approval Flow

When a dispatch is held by the weekly quota reserve:

1. **Queued State**: The task is kept in the hub queue with status `queued`, a task ID supplied by the running hub, and a clear routing reason. The following is a format example; the ID and percentages are illustrative, not captured output:
   ```
   queued: weekly quota reserve: claude remaining <remaining>% < 10.0% (approval required: ohagents quota approve <task-id>)
   ```
2. **Terminal Approval**: Run the approval command from an interactive controlling terminal:
   ```sh
   ohagents quota approve <task-id>
   ```
3. **No-Echo Input**: The CLI prompts for your approval token with echo disabled (`term.ReadPassword`).
4. **Loopback Constant-Time Comparison**: The hub accepts approval requests strictly over loopback (`127.0.0.1` / `::1`), computes the SHA-256 digest of the supplied token, and performs a constant-time comparison against `approval_token_hash`.
5. **Single-Use Binding**: Upon verification, an in-memory quota permit is created, bound exclusively to that `task-id` and its target provider. When the task begins execution, the permit is consumed immediately and cannot be reused or transferred to other tasks.
6. **Guard Boundary**: This mechanism is an internal admission guard within the running `ohagents` hub to prevent automated runaway consumption. It does not provide sandbox isolation from software running with permissions to edit `agents.yaml` or invoke provider CLIs directly.

### Querying and Waiting via MCP

AI environments coordinating via MCP cannot bypass or approve quota exceptions through tool arguments or JSON fields:

- `run_task` with `wait=false`: returns the task record immediately with `status: "queued"` and `routing_reason` detailing the quota block.
- `get_task`: returns the stable task record, remaining queued until approved or canceled.
- `wait_tasks`: holds until the task is approved from the terminal and completes, or until the timeout expires.
- No MCP tool exists to approve quota exceptions or set bypass flags.

### Copyable 2-Provider Tutorial

This tutorial sets up a dual-provider configuration with `@leader` on Claude and `@codex` as a worker, protects both under the 10% weekly reserve, and demonstrates the terminal approval workflow.

#### Step 1: Generate an Approval Token Digest

Generate a high-entropy secret token and its SHA-256 digest:

```sh
# Generate a high-entropy token without displaying it, then print only its digest.
TOKEN="$(openssl rand -hex 32)"
printf '%s' "$TOKEN" | sha256sum | awk '{print $1}'
# Keep TOKEN private; configure only the printed digest below.
```

#### Step 2: Configure `agents.yaml`

```yaml
orchestrator:
  enabled: true
  agent_id: leader

weekly_quota:
  enabled: true
  min_remaining_pct: 10
  providers:
    - claude
    - codex
  approval_token_hash: "<paste-the-64-character-sha256-digest>"

agents:
  - id: leader
    title: "Team Leader (Claude)"
    role: leader
    app: claude
    command: claude
    model: sonnet
    models:
      - id: sonnet
        tier: medium
      - id: haiku
        tier: low
    token_limit: 100000
    cwd: "."

  - id: codex
    title: "Worker: Codex"
    role: worker
    app: codex
    command: codex
    model: default
    token_limit: 75000
    cwd: "."
```

#### Step 3: Check Quota Configuration

```sh
ohagents quota status --config agents.yaml
```

Output:
```
Weekly Quota Reserve Configuration:
  Enabled:               true
  Min Remaining Reserve: 10.0%
  Protected Providers:   [claude codex]
  Approval Token Hash:   true (configured: true)
```

#### Step 4: Dispatch Work and Observe Quota Hold

Dispatch a task intended for the leader when weekly quota is below 10%:

```sh
# From CLI:
ohagents delegate --to leader --task 'Refactor auth service'

# Or from MCP:
# run_task(agent="leader", task="Refactor auth service", wait=false)
```

Output:
```
Queued <task-id> (1 waiting): weekly quota reserve: claude remaining <remaining>% < 10.0% (approval required: ohagents quota approve <task-id>)
```

#### Step 5: Approve from an Interactive Terminal

In your terminal:

```sh
ohagents quota approve <task-id>
```

Prompt:
```
Approval token: <enter your token without echo>
Task <task-id> quota override approved for provider claude. Dispatch unblocked.
```

The task starts immediately, executes to completion, and consumes the approval permit. Unrelated tasks for other providers (e.g. `@codex`) are never blocked behind quota-held tasks.

## Tests

```sh
go test ./...
go test -race ./...
go vet ./...
bash tests/install_test.sh   # installer end-to-end, temp HOME only
```
