# ohagents

Run and coordinate Claude, Codex, Antigravity (`agy`), OpenCode/ACP, and HTTP/SSE models (Ollama, OpenAI) from a single Go binary, via MCP, TUI, or CLI.

```text
 ▄▀▀▄ █  █ ▄▀▀▄ ▄▀▀▀ █▀▀▀ █▄ █ ▀█▀ ▄▀▀▀
 █  █ █▀▀█ █▀▀█ █ ▀█ █▀▀  █ ▀█  █  ▀▀▀▄
 ▀▄▄▀ █  █ █  █ ▀▄▄▀ █▄▄▄ █  █  █  ▄▄▄▀
 mcp / tui -> hub -> [claude | codex | agy | opencode | http]
```

## Install

Requires Go 1.27.3+ (to build from source) and at least one authenticated provider CLI (`claude`, `codex`, `agy`, `opencode`) or an HTTP/SSE endpoint.

```sh
git clone https://github.com/racconrad/ohagents.git
cd ohagents
./install.sh
```

`install.sh` installs `ohagents` to `~/.local/bin`, writes `~/.config/ohagents/agents.yaml` (backing up any existing file), registers the MCP server in selected clients, and runs `ohagents doctor`.

Useful options (`./install.sh --help` for all):

```sh
./install.sh --dry-run --yes                          # preview changes
./install.sh --providers claude,codex --clients codex # pick providers and clients
./install.sh --uninstall                              # remove binary and MCP entries
```

## Usage

### MCP Server

Register `ohagents` in your AI clients or run it directly over `stdio`:

```sh
ohagents mcp install                # register in detected clients
ohagents mcp config                 # print manual JSON/TOML config
ohagents serve --config agents.yaml # run stdio MCP server directly
```

`ohagents serve` connects to a running local hub on `127.0.0.1:9099` (or starts one), so you can watch live runs in `ohagents ui`.

| Group | MCP Tools |
| --- | --- |
| Dispatch | `run_task`, `run_parallel`, `wait_tasks`, `cancel_task`, `cleanup_tasks` |
| Inspect | `peek_task`, `get_task`, `list_tasks` |
| Configure | `list_agents`, `manage_agent`, `manage_rules`, `list_models` |
| Diagnostics | `doctor` |

`run_task` and `run_parallel` support async execution (`wait=false`), `task_file`, `effort`, `session_id` resume, and `isolation: "worktree"`.

### TUI Dashboard

```sh
ohagents      # start hub and open TUI
ohagents ui   # attach TUI to a running hub
```

### CLI

```sh
ohagents delegate --task 'Fix typo in README'
ohagents delegate --to codex --task 'Review auth package'
ohagents providers list
ohagents status
ohagents doctor
```

## Configuration

Edit `agents.yaml` to define agents, shared rules, reusable tool rules, and optional weekly quota protection:

```yaml
rules:
  general:
    - "Keep changes minimal and verified."
  tools:
    - name: git
      command: git
      file: .git
      rule: "Check git status and diff before finishing."

weekly_quota:
  enabled: true
  min_remaining_pct: 10
  providers: [claude, codex]
  approval_token_hash: "<64-char-sha256-hex-digest>"
```

- **Failover**: rate-limited agents switch to `LIMITED` and auth failures to `NEEDS_HUMAN`; tasks can fail over to another available agent.
- **Loopback hub**: the local HTTP hub binds only to `127.0.0.1` / `localhost`.
- **Weekly quota reserve**: when a protected provider falls below `min_remaining_pct` (or reports `Unknown`), tasks stay `queued` until approved in an interactive terminal with `ohagents quota approve <task-id>`. MCP clients cannot bypass this hold.

## Development

```sh
go test -race ./...
go vet ./...
bash tests/install_test.sh
```

## License

[MIT](LICENSE)
