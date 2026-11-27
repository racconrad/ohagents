# ohagents

Run and coordinate Claude, Codex, Antigravity (`agy`), OpenCode/ACP, and HTTP/SSE models (Ollama, OpenAI) from a single Go binary, via MCP, TUI, or CLI.

```text
 ▄▀▀▄ █  █ ▄▀▀▄ ▄▀▀▀ █▀▀▀ █▄ █ ▀█▀ ▄▀▀▀
 █  █ █▀▀█ █▀▀█ █ ▀█ █▀▀  █ ▀█  █  ▀▀▀▄
 ▀▄▄▀ █  █ █  █ ▀▄▄▀ █▄▄▄ █  █  █  ▄▄▄▀
 mcp / tui -> hub -> [claude | codex | agy | opencode | http]
```

## Install

Requires Go 1.27.3+ and at least one authenticated provider CLI (`claude`, `codex`, `agy`, `opencode`) or an HTTP/SSE endpoint.

```sh
git clone https://github.com/racconrad/ohagents.git
cd ohagents
./install.sh
```

To pick specific providers and MCP clients (run `./install.sh --help` for all options):

```sh
./install.sh --providers claude,codex --clients claude,codex
```

Verify your setup:

```sh
ohagents doctor
```

## Examples

### 1. Open the TUI dashboard

```sh
ohagents      # start the local hub and open the TUI
ohagents ui   # attach the TUI to a hub already running on 127.0.0.1:9099
```

### 2. Delegate tasks from the CLI

```sh
# Auto-route to an available agent
ohagents delegate --task "Fix typo in README"

# Send a task to a specific agent
ohagents delegate --to codex --task "Write unit tests for internal/router"

# Inspect active agents and providers
ohagents status
ohagents providers list
```

### 3. Orchestrate from your AI client (MCP)

Register `ohagents` in your AI clients once:

```sh
ohagents mcp install
```

Then ask your AI client to call `ohagents` tools directly:

- Run a single task in an isolated git worktree (`run_task`):

```json
{
  "agent": "codex",
  "task": "Refactor retry logic in internal/hub",
  "isolation": "worktree"
}
```

- Run independent tasks concurrently (`run_parallel`):

```json
{
  "tasks": [
    { "agent": "claude", "task": "Review auth middleware" },
    { "agent": "codex", "task": "Add tests for config loader" }
  ]
}
```

Watch live progress from any terminal with `ohagents ui`.

### 4. Use the bundled agent skill

This repository includes [.skills/ohagents/SKILL.md](.skills/ohagents/SKILL.md) to teach AI agents safe dispatch and quota checks. Copy it into your client's skills directory to use it across projects:

```sh
cp -r .skills/ohagents ~/.claude/skills/ohagents
# or for Antigravity / Codex:
cp -r .skills/ohagents ~/.gemini/antigravity-cli/skills/ohagents
cp -r .skills/ohagents ~/.codex/skills/ohagents
```

## License

[MIT](LICENSE)
