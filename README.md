# ohagents — Versatile MCP & TUI Multi-Agent Orchestrator

Orchestrate Claude, Codex, Antigravity (`agy`), OpenCode/ACP, and HTTP/SSE models (Ollama, OpenAI) directly from your AI's native environment via **MCP**, or monitor and coordinate them live from any terminal with the built-in **TUI dashboard**.

No terminal-specific lock-in, no external vault dependencies — just a single Go binary.

## Quick Start

```sh
go build -o bin/ohagents ./cmd/ohagents
bin/ohagents init --out agents.yaml
bin/ohagents doctor --config agents.yaml
```

### 1. Use as an MCP Server (Native AI Orchestration)

Print a ready-to-paste MCP configuration for Claude Code, Antigravity, OpenCode, Cursor, or Codex:

```sh
bin/ohagents mcp config
```

Or run directly over `stdio`:

```sh
bin/ohagents serve --config agents.yaml
# equivalent to: bin/ohagents mcp serve --config agents.yaml
```

`ohagents serve` automatically connects to an existing local hub (or starts one on `127.0.0.1:9099`), so you can open `ohagents ui` in any terminal at any time to watch live agent activity, streaming output, and office view while your native AI orchestrates via MCP.

#### MCP Tools

| Tool | Purpose |
| --- | --- |
| `list_agents` | List configured agents with status, role, model, availability, rules, and tools |
| `run_task` | Delegate a task to a specific agent or auto-routed worker (`wait=true` by default) |
| `run_parallel` | Run multiple independent tasks concurrently across agents in a single call |
| `get_task` | Fetch status, output, error, duration, and token usage for a task |
| `list_tasks` | List recent/active tasks filtered by status or agent |
| `cancel_task` | Cancel an active running task |
| `manage_agent` | Add, configure (`model`, `effort`, `enabled`, `base_prompt`, `rules`, `tools`), reactivate, or promote an agent |
| `manage_rules` | Inspect or configure general rules, reusable tool rules, and per-agent rule/tool assignments |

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

## Tests

```sh
go test ./...
go test -race ./...
go vet ./...
```
