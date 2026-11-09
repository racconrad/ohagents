# ohagents — multi-provider orchestration framework

Run Claude, Codex, Antigravity (`agy`), OpenCode, and local/remote HTTP/SSE models (Ollama, OpenAI) through a local Go hub with a unified TUI dashboard, live token streaming, office view, fuzzy history search, and cross-provider workflows.

## Start

```sh
go build -o bin/ohagents ./cmd/ohagents
bin/ohagents init --out agents.yaml
# Review agents.yaml, enable the providers you use, and configure their models.
bin/ohagents doctor --config agents.yaml
bin/ohagents launch --config agents.yaml
```

Each provider CLI must already be installed and authenticated independently (HTTP/SSE models like Ollama or OpenAI can run directly without local CLIs). `doctor` checks executable/protocol readiness without sending prompts or testing authentication. If building from an exported source tree with incomplete Git metadata, add `-buildvcs=false` to `go build`.

`launch` runs the dashboard in the current terminal. Kitty is optional: when its socket is unavailable, chat, delegation, inspection and cancellation continue without panes. To disable pane control explicitly for a newly started hub:

```sh
bin/ohagents launch --config agents.yaml --standalone
# Or: bin/ohagents --standalone
```

`--standalone` does not reconfigure an already running hub. An empty `kitty.socket` also disables pane control. `/status` reports `terminal_mode` as `kitty` when panes are reachable, otherwise `standalone`; `kitty_connected` remains available for existing clients.

To run the hub and dashboard separately:

```sh
bin/ohagents hub --config agents.yaml --standalone
# In another terminal:
bin/ohagents ui
bin/ohagents delegate --task 'Fix a typo in README'
# Select an agent explicitly:
bin/ohagents delegate --to codex --task 'Inspect the authentication module'
```

## Configure the principal and workers

`init` generates the complete configuration. This fragment changes the principal; it is not a standalone configuration:

```yaml
orchestrator:
  enabled: true
  agent_id: leader
  model: sonnet
  max_parallel: 2
  max_steps: 6
```

Every agent has its own `app`, `command`, `model`, `enabled`, `token_limit`, working directory and model catalog:

```yaml
models:
  - id: haiku
    tier: low
  - id: sonnet
    tier: medium
  - id: opus
    tier: high
```

Model IDs belong to that agent's CLI, not a shared cross-provider list. Use IDs available to your account. `default` omits the model flag and uses the CLI's own configured model; its capability is unknown unless you add a catalog entry. Claude aliases in the generated config are not fixed model versions.

For each model you can set `input_cost_per_million`, `output_cost_per_million` and `quality`. Prices and quality are user declarations, not live rates or measured benchmarks. Zero prices mean unknown, not free. Routing filters for sufficient declared tier and readiness/budget, then compares known input/output rate sums, tier and quality deterministically. This is a heuristic, not proof of the lowest final bill. Unknown-capability defaults remain usable but are identified in the routing reason.

Disable an unused provider with `enabled: false`. To disable automatic model selection, set `model_routing.enabled: false`; each agent then keeps its configured default, subject to declared capability checks. Global legacy model choices no longer assign one provider's models to another provider.

## Communication and execution

- Recognized greetings/thanks reply locally without provider calls. Questions and ordinary conversation go directly to the configured principal once, without a routing/planning model call. Recent conversational context is bounded.
- Simple tasks select one worker. Complex modification requests use the principal to decompose work. Explicit plan requests return readable steps without executing workers. Intent is a conservative English/Spanish prefix heuristic, not semantic classification.
- An `@agent` selects a worker only for task requests; mentioning an agent in a question or planning request cannot turn it into a write-capable task. Complexity uses a keyword heuristic; `delegate --complexity low|medium|high` overrides it.
- Other chat requests use the principal's configured model to return a bounded JSON plan. Cycles, missing dependencies, duplicate IDs and oversized steps are rejected.
- Workers receive only their task and bounded prerequisite outputs, not the whole chat history. Task IDs correlate routing, completion, errors and usage.
- Parallel tasks require separate non-overlapping working directories or worktrees. Dependent steps stay in the same workspace; cross-worktree dependencies stop for an explicit merge. No automatic worktree creation or merging is performed.
- Failed work is not automatically replayed on another provider: replay could duplicate edits and spend.
- Principal planning uses provider-native restrictions: Claude plan mode with tools disabled, Codex read-only filesystem sandbox, or `agy` plan/sandbox mode. Codex filesystem restrictions do not guarantee isolation from configured remote MCP tools. Custom planners and overriding principal arguments are rejected.

The provider boundary uses direct process arguments, never interpolated shell commands. Claude returns JSON; Codex emits JSONL. The locally verified `agy` wrapper uses print/text output and does not provide verified usage accounting. This is an adapter for that wrapper, not a claim that every Antigravity desktop installation exposes a compatible headless CLI.

Other executables can use `app: custom`, `command`, and an `args` list containing `{prompt}` and optionally `{model}`. Custom output is text with unknown token usage. Legacy shell `command_template` and raw shell delegation are rejected. Provider CLI permissions remain in effect; unattended runs may fail when they require interactive approval. Worker `args` can configure supported CLI permissions, but kagents does not add approval-bypass flags.

The local HTTP hub binds to loopback, rejects browser-origin requests and caps request bodies. It is for trusted local processes, not a remote or multi-user service. It does not implement ACP or A2A, and does not provide MCP tool servers.

## Tokens and limits

The dashboard separates:

| Counter | Meaning |
| --- | --- |
| Reported | Input/output tokens returned by native provider results |
| Reserved | Prompt-byte estimate plus tier-dependent output allowance for active runs |
| Unverified | Retained reservation when a completed/failed call did not report usage |

Admission checks session and per-agent budgets before execution. `max_task_tokens` limits the admission reservation; it is **not** a guaranteed provider-side generation cap. CLIs may consume extra context or tools internally and exceed estimates. Unknown usage remains conservatively charged until an explicit reset; it is never presented as zero consumption. Accounting and task history are in memory and reset on hub restart; they are not durable billing controls. Financial limits must also be configured at the provider.

## Dashboard and diagnostics

The dashboard separates conversation from a selectable agent inspector. At 70 columns and above, chat and agents remain side by side; smaller terminals switch panels with Tab. Teal marks focus/selection, amber indicates quiet activity, and red highlights errors. Plans, routing telemetry and duplicate task records stay out of the conversation.

The inspector shows the selected agent's task, actual process PID/state, captured output tail, elapsed time, completion/error and reported/reserved/unverified tokens. After 90 seconds without captured output, the run is marked quiet for inspection; silence does not prove a process is stuck. Tokens are reported on completion when available, not fabricated from live output. Cancellation stops the tracked provider process group; it does not undo changes already made.

Hub connection, Kitty socket connectivity and CLI readiness remain separate. Actual Kitty monitor focus requires a workspace started with `kagents panels`; inspection and cancellation also work in separate `hub`/`ui` mode. Unavailable pane actions provide `kagents watch` or `kagents attach` commands to run in another terminal. Animation reflects active execution, not successful text delivery.

| Key | Action |
| --- | --- |
| Enter | Send chat, or open the selected agent's Kitty monitor |
| Tab | Switch chat/agent keyboard focus |
| Up / Down or j / k | Select agent while sidebar is focused |
| Mouse click | Select an agent without changing the principal |
| F2 | Switch principal among ready configured agents |
| F3 | Cycle only the principal's configured models |
| Ctrl+R | Reset counters when no work is active |
| PgUp / PgDn or mouse wheel | Scroll conversation or selected agent details |
| Ctrl+X, then y / n | Confirm or reject cancellation of the selected running task |
| Esc / Ctrl+C | Leave dashboard |

`kagents watch --agent codex` monitors one agent and reconnects to the hub. A failed or disconnected chat send preserves the draft. `kagents status` prints reported, reserved and unverified tokens. Launch refuses to delete an existing socket or continue when the hub port cannot be bound.

## Tests

```sh
go test ./...
go test -race ./...
go vet ./...
```

Tests use fake executables/results, not paid model calls. Real Kitty rendering, provider authentication, account model availability and billed usage require validation in your own session.

## Related implementations

- [OpenCode providers](https://opencode.ai/docs/providers): separates provider connections and model selection.
- [Aider architect/editor modes](https://aider.chat/docs/usage/modes.html): separates planning and editing while documenting the extra request cost.
- [LiteLLM reliability](https://docs.litellm.ai/docs/router/learn/reliability): distinguishes retries, fallbacks and cooldowns, including budget checks before fallback.
