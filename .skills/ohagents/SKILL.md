---
name: ohagents
description: "Trigger: ohagents, multi-agent orchestration, run_task, run_parallel. Use when coordinating coding work through the ohagents CLI or MCP server."
license: Apache-2.0
metadata:
  author: racconrad
  version: "1.0"
---

# ohagents

## Activation Contract

Use this skill when the user asks to run, coordinate, or inspect work using an ohagents team. Do not load it for unrelated coding or general MCP questions.

## Hard Rules

- Preserve the user's task scope, workspace, and existing changes. Do not commit, push, publish, or install unless explicitly requested.
- Treat provider tasks as token-consuming. Never run live agents as a test; use local tests and synthetic providers instead.
- Check weekly quota before dispatch. If less than 10% remains, do not continue unless the user explicitly authorizes it. Unknown weekly quota is blocked by default. A terminal approval applies only to the named queued task and must not override a hard 100% limit.
- Never claim CLI presence proves authentication. `ohagents doctor` checks executable/protocol readiness without sending prompts.

## Decision Gates

| Need | Use |
|---|---|
| Inspect readiness/config | `ohagents doctor` and `ohagents providers list` |
| One independent task | MCP `run_task` or `ohagents delegate` |
| Independent parallel tasks | MCP `run_parallel` |
| Track queued/running work | `peek_task`, `wait_tasks`, `get_task` |
| Watch activity locally | `ohagents ui` |

## Execution Steps

1. Inspect `ohagents doctor` and list configured agents before dispatch; do not change config unless requested.
2. Split only genuinely independent work for `run_parallel`; otherwise dispatch one task with a precise scope, files, constraints, and verification command.
3. Preserve returned task IDs and wait for completion. Read results and inspect changed files yourself; agent output is not proof of correctness.
4. Run local verification. Do not execute provider-backed smoke tests unless the user explicitly requests live provider work.
5. Report task IDs, changed files, test evidence, quota/installation caveats, and unfinished work.

## Output Contract

Summarize completed work, verification evidence, token-sensitive actions taken or avoided, and remaining tasks. Distinguish provider CLI detection from authentication and MCP registration.

## References

- [README.md](../../README.md) — installation, configuration, CLI, MCP, and quota behavior.
- [agents.yaml](../../agents.yaml) — example team configuration.
