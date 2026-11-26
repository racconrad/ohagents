#!/usr/bin/env bash
# End-to-end checks for install.sh under throwaway HOMEs with fake provider CLIs.
set -euo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOT="$(mktemp -d)"
trap 'rm -rf "${ROOT}"' EXIT

# Reuse the real Go caches so each install builds quickly; nothing else leaks from the real HOME.
export GOCACHE="$(go env GOCACHE)" GOMODCACHE="$(go env GOMODCACHE)" GOPATH="$(go env GOPATH)" GOTOOLCHAIN=local
export TMPDIR="${ROOT}/tmp"
mkdir -p "${TMPDIR}" "${ROOT}/fake"
GO_DIR="$(dirname "$(command -v go)")"
for c in claude codex opencode; do
    printf '#!/bin/sh\nexit 0\n' >"${ROOT}/fake/${c}"
    chmod +x "${ROOT}/fake/${c}"
done
TEST_PATH="${ROOT}/fake:${GO_DIR}:/usr/bin:/bin"
for c in claude codex agy gemini; do
    found="$(PATH="${TEST_PATH}" command -v "${c}" || true)"
    if [[ -n "${found}" && "${found}" != "${ROOT}/fake/"* ]]; then
        echo "SKIP: real ${c} at ${found} would leak into detection" >&2
        exit 1
    fi
done

PASS=0
fail() {
    echo "FAIL: $*" >&2
    [[ -f "${ROOT}/out.log" ]] && sed 's/^/  | /' "${ROOT}/out.log" >&2
    exit 1
}
ok() { PASS=$((PASS + 1)); echo "ok - $*"; }

in_home() { # home cmd...
    local h="$1"
    shift
    (cd "${ROOT}" && env HOME="${h}" XDG_CONFIG_HOME="${h}/.config" PATH="${TEST_PATH}" BIN_DIR= "$@")
}
install() { # home args...
    local h="$1"
    shift
    in_home "${h}" bash "${REPO}/install.sh" --dir "${h}/bin" "$@" </dev/null >"${ROOT}/out.log" 2>&1 ||
        fail "install.sh $* exited non-zero"
}
# The go toolchain writes telemetry counters under $HOME/.config/go while building; ignore them
# (each test HOME pre-creates .config so only the installer's own paths can appear).
snapshot() { (cd "$1" && find . \( -path ./bin -o -path ./.config/go \) -prune -o -print | sort &&
    find . -path ./.config/go -prune -o -type f -exec cksum {} + | sort); }
backups() { find "$1" -name '*.ohagents-bak-*' | sort; }
providers() { in_home "$1" "$1/bin/ohagents" providers list --plain --config "$1/.config/ohagents/agents.yaml" | cut -f1,3 | tr '\t\n' '= '; }
registered() { in_home "$1" "$1/bin/ohagents" mcp clients --plain | awk -F'\t' '$3 == "registered" { printf "%s ", $1 }'; }

# 1. --dry-run changes nothing.
H="${ROOT}/h1"
mkdir -p "${H}/.codex" "${H}/.config"
printf 'model = "o3"\n' >"${H}/.codex/config.toml"
before="$(snapshot "${H}")"
install "${H}" --dry-run --yes
[[ "$(snapshot "${H}")" == "${before}" ]] || fail "dry run modified HOME"
[[ ! -e "${H}/bin" ]] || fail "dry run created the bin dir"
grep -q "would be touched" "${ROOT}/out.log" || fail "dry run printed no file plan"
grep -q "backed up.*config.toml.ohagents-bak-" "${ROOT}/out.log" || fail "dry run did not list the planned backup"
grep -q "created.*agents.yaml" "${ROOT}/out.log" || fail "dry run did not list agents.yaml"
ok "--dry-run changes nothing and prints the plan"

# 2. --yes enables detected providers only and registers detected clients; re-run is a no-op.
H="${ROOT}/h2"
mkdir -p "${H}"
install "${H}" --yes
grep -q 'Installing ohagents' "${ROOT}/out.log" || fail "installer status missing"
grep -q 'Provider CLIs detected: claude,codex' "${ROOT}/out.log" || fail "provider detection summary missing"
grep -q 'AI clients detected: claude,codex,opencode' "${ROOT}/out.log" || fail "OpenCode client detection missing"
grep -q 'AI clients selected for MCP registration: claude,codex,opencode' "${ROOT}/out.log" || fail "OpenCode default selection missing"
got="$(providers "${H}")"
[[ "${got}" == "claude=enabled codex=enabled agy=disabled opencode=enabled acp=absent http=absent " ]] || fail "providers after --yes: ${got}"
[[ "$(registered "${H}")" == "claude codex opencode " ]] || fail "clients after --yes: $(registered "${H}")"
grep -q "Files touched" "${ROOT}/out.log" || fail "no files table"
ok "--yes selects detected providers and clients"

before="$(snapshot "${H}")"
install "${H}" --yes
[[ "$(snapshot "${H}")" == "${before}" ]] || fail "second run changed config files"
[[ -z "$(backups "${H}")" ]] || fail "second run created backups: $(backups "${H}")"
! grep -Eq '^  (updated|created|backed up) .*\.(json|toml|yaml)' "${ROOT}/out.log" || fail "second run reported config changes"
ok "second run is a no-op without backups"

# 3. --providers codex --clients codex; an existing client config gets exactly one backup.
H="${ROOT}/h3"
mkdir -p "${H}/.codex"
printf 'model = "o3"\n' >"${H}/.codex/config.toml"
chmod 600 "${H}/.codex/config.toml"
printf '{"mcpServers":{"engram":{"command":"engram"}}}' >"${H}/.claude.json"
claude_sum="$(cksum <"${H}/.claude.json")"
install "${H}" --providers codex --clients codex
got="$(providers "${H}")"
[[ "${got}" == "claude=disabled codex=enabled agy=disabled opencode=disabled acp=absent http=absent " ]] || fail "providers: ${got}"
[[ "$(registered "${H}")" == "codex " ]] || fail "clients: $(registered "${H}")"
[[ "$(cksum <"${H}/.claude.json")" == "${claude_sum}" ]] || fail "unselected claude config was modified"
baks="$(backups "${H}")"
[[ "$(wc -l <<<"${baks}")" -eq 1 && "${baks}" == "${H}/.codex/config.toml.ohagents-bak-"* ]] || fail "backups: ${baks}"
[[ "$(stat -c %a "${baks}")" == 600 ]] || fail "backup mode $(stat -c %a "${baks}")"
ok "--providers codex --clients codex enables and registers only Codex"

install "${H}" --providers codex --clients codex
[[ "$(backups "${H}")" == "${baks}" ]] || fail "re-run added backups: $(backups "${H}")"
ok "existing client config gets exactly one backup"

# 4. --uninstall removes registrations and the binary, keeps agents.yaml.
H="${ROOT}/h2"
install "${H}" --uninstall
[[ -f "${H}/.config/ohagents/agents.yaml" ]] || fail "agents.yaml removed"
[[ ! -e "${H}/bin/ohagents" ]] || fail "binary not removed"
! grep -q ohagents "${H}/.claude.json" || fail "claude registration left"
! grep -q 'mcp_servers.ohagents' "${H}/.codex/config.toml" || fail "codex registration left"
! grep -q ohagents "${H}/.config/opencode/opencode.json" || fail "OpenCode registration left"
grep -q "Leftover backups" "${ROOT}/out.log" || fail "uninstall did not mention backups"
ok "--uninstall removes registrations and keeps agents.yaml"

echo "PASS: ${PASS} checks"
