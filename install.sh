#!/usr/bin/env bash
set -euo pipefail

REPO="${OHAGENTS_REPO:-racconrad/ohagents}"
INSTALL_DIR="${BIN_DIR:-$HOME/.local/bin}"
CONFIG_DIR=""

UPDATE_GLOBAL=false
REGISTER_MCP=true
FROM_SOURCE=false
UNINSTALL=false
ASSUME_YES=false
DRY_RUN=false
PROVIDERS_ARG=""
PROVIDERS_SET=false
CLIENTS_ARG=""
CLIENTS_SET=false

CYAN='\033[0;36m'
GREEN='\033[0;32m'
YELLOW='\033[0;33m'
RED='\033[0;31m'
NC='\033[0m'

usage() {
    cat <<'EOF'
ohagents installer

Usage:
  ./install.sh [options]
  curl -fsSL https://raw.githubusercontent.com/racconrad/ohagents/main/install.sh | bash -s -- [options]

Options:
  --providers <ids>    Providers to enable, comma-separated (claude,codex,agy,opencode,acp,http);
                       all others are disabled in agents.yaml
  --clients <ids>      AI clients to register the MCP server in, comma-separated
                       (claude,codex,antigravity,gemini,opencode); registered clients left
                       out of the list are unregistered
  --yes, -y            Accept defaults without prompting
  --dry-run            Print the files and commands that would change; change nothing
  --config-dir <path>  ohagents config dir (default: ${XDG_CONFIG_HOME:-$HOME/.config}/ohagents)
  --dir <path>         Binary install directory (default: ~/.local/bin or $BIN_DIR)
  --update-global, -u  Regenerate agents.yaml (keeps a backup, keeps provider selection)
  --no-mcp             Skip MCP client registration
  --from-source        Build from Go source instead of downloading a release
  --uninstall          Remove the binary and MCP registrations; keeps agents.yaml
  -h, --help           Show this help

Interactive mode (a terminal is available and --yes is not given): numbered
checklists, for each list not set by --providers/--clients, show every provider and
client as detected/not found with its current state. Type numbers (e.g. 1,3) to toggle, Enter to accept. Defaults
are the current state on re-runs, otherwise what is detected. Piped installs read
from /dev/tty; without one they use the defaults.

Defaults never re-enable a provider you disabled. Every existing config file is
backed up once per run to <file>.ohagents-bak-<YYYYmmdd-HHMMSS> before it changes.
EOF
}

die() {
    echo -e "${RED}Error:${NC} $*" >&2
    exit 1
}

need_value() {
    [[ $# -ge 2 && -n "$2" ]] || die "$1 requires a value"
}

lower() { printf '%s' "$1" | tr '[:upper:]' '[:lower:]' | tr -d ' '; }

while [[ $# -gt 0 ]]; do
    case "$1" in
        --providers) need_value "$@"; PROVIDERS_ARG="$(lower "$2")"; PROVIDERS_SET=true; shift 2 ;;
        --clients) need_value "$@"; CLIENTS_ARG="$(lower "$2")"; CLIENTS_SET=true; shift 2 ;;
        --yes|-y) ASSUME_YES=true; shift ;;
        --dry-run) DRY_RUN=true; shift ;;
        --config-dir) need_value "$@"; CONFIG_DIR="$2"; shift 2 ;;
        --dir) need_value "$@"; INSTALL_DIR="$2"; shift 2 ;;
        --update-global|-u) UPDATE_GLOBAL=true; shift ;;
        --no-mcp) REGISTER_MCP=false; shift ;;
        --from-source) FROM_SOURCE=true; shift ;;
        --uninstall) UNINSTALL=true; shift ;;
        -h|--help) usage; exit 0 ;;
        *) echo -e "${RED}Unknown option: $1${NC}" >&2; usage >&2; exit 1 ;;
    esac
done

CONFIG_ARGS=()
if [[ -n "${CONFIG_DIR}" ]]; then
    CONFIG_ARGS=(--config "${CONFIG_DIR}/agents.yaml")
else
    CONFIG_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/ohagents"
fi
CONFIG_FILE="${CONFIG_DIR}/agents.yaml"
TARGET_BIN="${INSTALL_DIR}/ohagents"
REAL_TARGET_BIN="${TARGET_BIN}"
DRY=()
[[ "${DRY_RUN}" == true ]] && DRY=(--dry-run)

CLEANUP=()
cleanup() {
    if [[ ${#CLEANUP[@]} -gt 0 ]]; then rm -rf "${CLEANUP[@]}"; fi
}
trap cleanup EXIT
FILES_LOG="$(mktemp)"
CLEANUP+=("${FILES_LOG}")

say_cmd() { echo -e "${CYAN}+${NC} $*"; }

# oha runs the installed binary and moves its "[file] <action>\t<path>" lines into FILES_LOG.
oha() {
    [[ "${DRY_RUN}" == true ]] && say_cmd "ohagents $*"
    "${BIN}" "$@" | while IFS= read -r line; do
        case "${line}" in
            "[file] "*) printf '%s\n' "${line#"[file] "}" >>"${FILES_LOG}" ;;
            *) printf '%s\n' "${line}" ;;
        esac
    done
}

print_files() {
    echo -e "\n${CYAN}$1${NC}"
    if [[ ! -s "${FILES_LOG}" ]]; then
        echo "  (none)"
        return
    fi
    printf '  %-10s %s\n' ACTION PATH
    awk -F'\t' '!seen[$0]++ { printf "  %-10s %s\n", $1, $2 }' "${FILES_LOG}"
}

in_list() { [[ ",$2," == *",$1,"* ]]; }

join_selected() { # ids... -- sels...
    local -a ids=() out=()
    while [[ "$1" != "--" ]]; do ids+=("$1"); shift; done
    shift
    local i=0
    for sel in "$@"; do
        [[ "${sel}" == 1 ]] && out+=("${ids[$i]}")
        i=$((i + 1))
    done
    local IFS=,
    echo "${out[*]:-}"
}

check_ids() { # kind valid-csv given-csv
    local id
    local -a given=()
    IFS=, read -r -a given <<<"$3"
    for id in ${given[@]+"${given[@]}"}; do
        [[ -z "${id}" ]] && continue
        in_list "${id}" "$2" || die "unknown $1 '${id}' (valid: $2)"
    done
}

list_backups() {
    local path b found=false
    for path in "$@"; do
        for b in "${path}".ohagents-bak-*; do
            [[ -e "${b}" ]] || continue
            ${found} || echo -e "\n${YELLOW}Leftover backups (safe to delete):${NC}"
            found=true
            echo "  ${b}"
        done
    done
}

if [[ "${UNINSTALL}" == true ]]; then
    echo -e "${CYAN}Uninstalling ohagents...${NC}"
    CLIENT_PATHS=()
    if [[ -x "${TARGET_BIN}" ]]; then
        BIN="${TARGET_BIN}"
        while IFS=$'\t' read -r _ _ _ path; do CLIENT_PATHS+=("${path}"); done < <("${BIN}" mcp clients --plain)
        oha mcp uninstall ${DRY[@]+"${DRY[@]}"} || echo -e "${YELLOW}Warning:${NC} some MCP registrations could not be removed" >&2
        if [[ "${DRY_RUN}" == true ]]; then say_cmd rm -f "${TARGET_BIN}"; else rm -f "${TARGET_BIN}"; fi
        printf 'removed\t%s\n' "${TARGET_BIN}" >>"${FILES_LOG}"
    else
        echo -e "${YELLOW}Binary not found at ${TARGET_BIN}${NC}"
    fi
    print_files "Files touched$([[ "${DRY_RUN}" == true ]] && echo " (dry run, nothing changed)"):"
    list_backups "${CONFIG_FILE}" ${CLIENT_PATHS[@]+"${CLIENT_PATHS[@]}"}
    echo -e "${GREEN}Uninstall complete.${NC} Config preserved at ${CONFIG_FILE}."
    exit 0
fi

BIN_BEFORE=""
[[ -f "${TARGET_BIN}" ]] && BIN_BEFORE="$(cksum <"${TARGET_BIN}")"
if [[ "${DRY_RUN}" == true ]]; then
    INSTALL_DIR="$(mktemp -d)"
    CLEANUP+=("${INSTALL_DIR}")
    TARGET_BIN="${INSTALL_DIR}/ohagents"
    echo -e "${CYAN}Dry run:${NC} building into a temporary directory; would install to ${REAL_TARGET_BIN}"
else
    printf '%b\n' "${CYAN}"
    cat <<'EOF'
  _          _                    _
 | |__   ___| |__   __ _  __ _  ___| |_ ___
 | '_ \ / _ \ '_ \ / _` |/ _` |/ _ \ __/ __|
 | | | |  __/ | | | (_| | (_| |  __/ |_\__ \\
 |_| |_|\___|_| |_|\__,_|\__, |\___|\__|___/
                          |___/
EOF
    printf '%b\n' "${NC}"
    echo -e "${CYAN}Installing ohagents...${NC}"
    mkdir -p "${INSTALL_DIR}"
fi

SCRIPT_DIR=""
if [[ -n "${BASH_SOURCE[0]:-}" && -f "${BASH_SOURCE[0]}" ]]; then
    SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
fi

install_from_local_repo() {
    local repo_dir="$1"
    if ! command -v go >/dev/null 2>&1; then
        die "Go 1.22+ is required to compile from source."
    fi
    echo -e "${CYAN}Compiling ohagents from ${repo_dir} ($(go version | awk '{print $3}'))...${NC}"
    local tmp_bin
    tmp_bin="$(mktemp "${INSTALL_DIR}/.ohagents.XXXXXX")"
    CLEANUP+=("${tmp_bin}")
    (
        cd "${repo_dir}"
        go build -buildvcs=false -o "${tmp_bin}" ./cmd/ohagents
    )
    chmod +x "${tmp_bin}"
    mv -f "${tmp_bin}" "${TARGET_BIN}"
}

install_from_release() {
    local os arch tag asset url tmp_dir
    os="$(uname -s | tr '[:upper:]' '[:lower:]')"
    arch="$(uname -m)"
    case "${arch}" in
        x86_64|amd64) arch="amd64" ;;
        arm64|aarch64) arch="arm64" ;;
        *) return 1 ;;
    esac
    case "${os}" in
        linux|darwin) ;;
        *) return 1 ;;
    esac

    if ! command -v curl >/dev/null 2>&1; then
        return 1
    fi

    tag="$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" 2>/dev/null | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n1)"
    [[ -z "${tag}" ]] && return 1

    local ver="${tag#v}"
    asset="ohagents_${ver}_${os}_${arch}.tar.gz"
    url="https://github.com/${REPO}/releases/download/${tag}/${asset}"

    tmp_dir="$(mktemp -d)"
    CLEANUP+=("${tmp_dir}")

    echo -e "${CYAN}Downloading ${asset}...${NC}"
    curl -fsSL "${url}" -o "${tmp_dir}/${asset}" || return 1
    if curl -fsSL "https://github.com/${REPO}/releases/download/${tag}/checksums.txt" -o "${tmp_dir}/checksums.txt" 2>/dev/null; then
        if command -v sha256sum >/dev/null 2>&1; then
            (cd "${tmp_dir}" && grep " ${asset}$" checksums.txt | sha256sum -c - >/dev/null) || {
                echo -e "${RED}Checksum verification failed for ${asset}${NC}" >&2
                return 1
            }
        elif command -v shasum >/dev/null 2>&1; then
            (cd "${tmp_dir}" && grep " ${asset}$" checksums.txt | shasum -a 256 -c - >/dev/null) || {
                echo -e "${RED}Checksum verification failed for ${asset}${NC}" >&2
                return 1
            }
        fi
    fi

    tar -xzf "${tmp_dir}/${asset}" -C "${tmp_dir}" ohagents || return 1
    chmod +x "${tmp_dir}/ohagents"
    mv -f "${tmp_dir}/ohagents" "${TARGET_BIN}"
}

install_via_go_install() {
    if ! command -v go >/dev/null 2>&1; then
        die "no release binary available and Go toolchain is not installed."
    fi
    echo -e "${CYAN}Installing via go install github.com/${REPO}/cmd/ohagents@latest...${NC}"
    GOBIN="${INSTALL_DIR}" go install "github.com/${REPO}/cmd/ohagents@latest"
}

if [[ -n "${SCRIPT_DIR}" && -f "${SCRIPT_DIR}/go.mod" && -d "${SCRIPT_DIR}/cmd/ohagents" ]]; then
    install_from_local_repo "${SCRIPT_DIR}"
elif [[ "${FROM_SOURCE}" == false ]] && install_from_release; then
    :
else
    install_via_go_install
fi
BIN="${TARGET_BIN}"

if [[ "${DRY_RUN}" == true ]]; then
    printf '%s\t%s\n' "$([[ -n "${BIN_BEFORE}" ]] && echo updated || echo created)" "${REAL_TARGET_BIN}" >>"${FILES_LOG}"
else
    if [[ -z "${BIN_BEFORE}" ]]; then
        bin_action=created
    elif [[ "${BIN_BEFORE}" == "$(cksum <"${TARGET_BIN}")" ]]; then
        bin_action=unchanged
    else
        bin_action=updated
    fi
    printf '%s\t%s\n' "${bin_action}" "${TARGET_BIN}" >>"${FILES_LOG}"
    echo -e "${GREEN}Installed binary:${NC} ${TARGET_BIN} ($("${BIN}" version))"
    if pgrep -x ohagents >/dev/null 2>&1; then
        echo -e "${YELLOW}Note:${NC} an existing ohagents process is running; restart it to use the new binary."
    fi
fi

if [[ ":$PATH:" != *":${REAL_TARGET_BIN%/ohagents}:"* ]]; then
    echo -e "${YELLOW}Warning:${NC} ${REAL_TARGET_BIN%/ohagents} is not in your \$PATH."
    echo -e "  Add to your shell profile (~/.bashrc or ~/.zshrc):"
    echo -e "  export PATH=\"${REAL_TARGET_BIN%/ohagents}:\$PATH\""
fi

TTY=""
if [[ "${ASSUME_YES}" == false ]]; then
    if [[ -t 0 ]]; then
        TTY=/dev/stdin
    elif { : </dev/tty; } 2>/dev/null; then
        TTY=/dev/tty
    fi
fi

# checklist toggles L_SEL (0/1 per item) from numbered input read on TTY.
checklist() {
    local title="$1" line n i mark
    local -a nums
    while true; do
        echo -e "\n${CYAN}${title}${NC}" >&2
        for i in "${!L_LABEL[@]}"; do
            mark=" "
            [[ "${L_SEL[$i]}" == 1 ]] && mark=x
            printf '  %d) [%s] %s\n' $((i + 1)) "${mark}" "${L_LABEL[$i]}" >&2
        done
        printf 'Toggle numbers (e.g. 1,3), Enter to accept: ' >&2
        line=""
        IFS= read -r line <"${TTY}" || true
        [[ -z "${line//[[:space:]]/}" ]] && return 0
        IFS=', ' read -r -a nums <<<"${line}"
        for n in ${nums[@]+"${nums[@]}"}; do
            if [[ "${n}" =~ ^[0-9]+$ ]] && ((n >= 1 && n <= ${#L_LABEL[@]})); then
                i=$((n - 1))
                L_SEL[$i]=$((1 - L_SEL[$i]))
            elif [[ -n "${n}" ]]; then
                echo "  ignoring '${n}'" >&2
            fi
        done
    done
}

# Providers: explicit flag, else current agents.yaml state, else detected CLIs.
P_IDS=() P_CLI=() P_STATE=() P_SEL=()
while IFS=$'\t' read -r id cli state; do
    P_IDS+=("${id}") P_CLI+=("${cli}") P_STATE+=("${state}")
done < <("${BIN}" providers list --plain --config "${CONFIG_FILE}")
P_VALID="$(IFS=,; echo "${P_IDS[*]}")"
check_ids provider "${P_VALID}" "${PROVIDERS_ARG}"
P_HAS_STATE=false
for state in "${P_STATE[@]}"; do [[ "${state}" != absent ]] && P_HAS_STATE=true; done
L_LABEL=() L_SEL=()
for i in "${!P_IDS[@]}"; do
    if [[ "${PROVIDERS_SET}" == true ]]; then
        in_list "${P_IDS[$i]}" "${PROVIDERS_ARG}" && sel=1 || sel=0
    elif [[ "${P_HAS_STATE}" == true ]]; then
        [[ "${P_STATE[$i]}" == enabled ]] && sel=1 || sel=0
    else
        [[ "${P_CLI[$i]}" == detected ]] && sel=1 || sel=0
    fi
    L_SEL+=("${sel}")
    cli="${P_CLI[$i]}"
    [[ "${cli}" == missing ]] && cli="not found"
    state="${P_STATE[$i]}"
    [[ "${state}" == absent ]] && state=""
    L_LABEL+=("$(printf '%-9s %-10s %s' "${P_IDS[$i]}" "${cli}" "${state}")")
done
PROVIDERS_CHOSEN="${PROVIDERS_SET}"
if [[ -n "${TTY}" && "${PROVIDERS_SET}" == false ]]; then
    checklist "Providers to enable in ${CONFIG_FILE}:"
    PROVIDERS_CHOSEN=true
fi
SEL_PROVIDERS="$(join_selected "${P_IDS[@]}" -- "${L_SEL[@]}")"
DETECTED_PROVIDERS=()
for i in "${!P_IDS[@]}"; do [[ "${P_CLI[$i]}" == detected ]] && DETECTED_PROVIDERS+=("${P_IDS[$i]}"); done
printf 'Provider CLIs detected: %s\n' "$(IFS=,; echo "${DETECTED_PROVIDERS[*]:-none}")"
printf 'Providers selected: %s\n' "${SEL_PROVIDERS:-none}"
if [[ "${PROVIDERS_CHOSEN}" == true && -z "${SEL_PROVIDERS}" ]]; then
    die "refusing to disable every provider; select at least one"
fi

PROVIDER_ARGS=()
if [[ -n "${SEL_PROVIDERS}" && ("${PROVIDERS_CHOSEN}" == true || "${P_HAS_STATE}" == true) ]]; then
    PROVIDER_ARGS=(--providers "${SEL_PROVIDERS}")
fi
if [[ -f "${CONFIG_FILE}" && "${UPDATE_GLOBAL}" == false ]]; then
    if [[ "${PROVIDERS_CHOSEN}" == true ]]; then
        oha providers set "${SEL_PROVIDERS}" --config "${CONFIG_FILE}" ${DRY[@]+"${DRY[@]}"}
    else
        echo -e "${GREEN}Preserved existing config:${NC} ${CONFIG_FILE} (use --providers to change)"
        printf 'unchanged\t%s\n' "${CONFIG_FILE}" >>"${FILES_LOG}"
    fi
elif [[ "${UPDATE_GLOBAL}" == true && -n "${SCRIPT_DIR}" && -f "${SCRIPT_DIR}/agents.yaml" ]]; then
    oha init --out "${CONFIG_FILE}" --force --template "${SCRIPT_DIR}/agents.yaml" ${PROVIDER_ARGS[@]+"${PROVIDER_ARGS[@]}"} ${DRY[@]+"${DRY[@]}"}
else
    echo -e "${CYAN}Writing ${CONFIG_FILE}...${NC}"
    oha init --out "${CONFIG_FILE}" --force --yes ${PROVIDER_ARGS[@]+"${PROVIDER_ARGS[@]}"} ${DRY[@]+"${DRY[@]}"} </dev/null
fi

# MCP clients: explicit flag, else currently registered, else detected.
if [[ "${REGISTER_MCP}" == true ]]; then
    C_IDS=() C_DET=() C_STATE=()
    while IFS=$'\t' read -r id det state _; do
        C_IDS+=("${id}") C_DET+=("${det}") C_STATE+=("${state}")
    done < <("${BIN}" mcp clients --plain)
    check_ids client "$(IFS=,; echo "${C_IDS[*]}")" "${CLIENTS_ARG}"
    C_HAS_STATE=false
    for state in "${C_STATE[@]}"; do [[ "${state}" == registered ]] && C_HAS_STATE=true; done
    L_LABEL=() L_SEL=()
    for i in "${!C_IDS[@]}"; do
        if [[ "${CLIENTS_SET}" == true ]]; then
            in_list "${C_IDS[$i]}" "${CLIENTS_ARG}" && sel=1 || sel=0
        elif [[ "${C_HAS_STATE}" == true ]]; then
            [[ "${C_STATE[$i]}" == registered ]] && sel=1 || sel=0
        else
            [[ "${C_DET[$i]}" == detected ]] && sel=1 || sel=0
        fi
        L_SEL+=("${sel}")
        det="${C_DET[$i]}"
        [[ "${det}" == missing ]] && det="not found"
        state="${C_STATE[$i]}"
        [[ "${state}" == unregistered ]] && state=""
        L_LABEL+=("$(printf '%-12s %-10s %s' "${C_IDS[$i]}" "${det}" "${state}")")
    done
    if [[ -n "${TTY}" && "${CLIENTS_SET}" == false ]]; then
        checklist "AI clients to register the ohagents MCP server in:"
    fi
    SEL_CLIENTS="$(join_selected "${C_IDS[@]}" -- "${L_SEL[@]}")"
    DETECTED_CLIENTS=()
    for i in "${!C_IDS[@]}"; do [[ "${C_DET[$i]}" == detected ]] && DETECTED_CLIENTS+=("${C_IDS[$i]}"); done
    printf 'AI clients detected: %s\n' "$(IFS=,; echo "${DETECTED_CLIENTS[*]:-none}")"
    printf 'AI clients selected for MCP registration: %s\n' "${SEL_CLIENTS:-none}"
    REMOVE=()
    for i in "${!C_IDS[@]}"; do
        [[ "${C_STATE[$i]}" == registered && "${L_SEL[$i]}" == 0 ]] && REMOVE+=("${C_IDS[$i]}")
    done

    MCP_CONFIG_ARGS=()
    [[ ${#CONFIG_ARGS[@]} -gt 0 ]] && MCP_CONFIG_ARGS=(--config "${CONFIG_FILE}")
    if [[ -n "${SEL_CLIENTS}" ]]; then
        echo -e "\n${CYAN}Registering ohagents MCP server in: ${SEL_CLIENTS}${NC}"
        oha mcp install --clients "${SEL_CLIENTS}" --bin "${REAL_TARGET_BIN}" ${MCP_CONFIG_ARGS[@]+"${MCP_CONFIG_ARGS[@]}"} ${DRY[@]+"${DRY[@]}"} ||
            echo -e "${YELLOW}Warning:${NC} some MCP registrations failed" >&2
    else
        echo -e "\n${YELLOW}No AI client selected; skipping MCP registration.${NC}"
    fi
    if [[ ${#REMOVE[@]} -gt 0 ]]; then
        oha mcp uninstall --clients "$(IFS=,; echo "${REMOVE[*]}")" ${DRY[@]+"${DRY[@]}"} ||
            echo -e "${YELLOW}Warning:${NC} some MCP registrations could not be removed" >&2
    fi
fi

if [[ "${DRY_RUN}" == true ]]; then
    say_cmd "ohagents doctor ${CONFIG_ARGS[*]:-}"
    print_files "Files that would be touched (dry run, nothing changed):"
    exit 0
fi

echo -e "\n${CYAN}Running ohagents doctor:${NC}"
"${BIN}" doctor ${CONFIG_ARGS[@]+"${CONFIG_ARGS[@]}"} || true

print_files "Files touched:"
echo -e "\n${GREEN}ohagents installation complete.${NC}"
echo -e "Next steps:"
echo -e "  ${CYAN}ohagents${NC}                    # Open TUI dashboard (auto-starts local hub)"
echo -e "  ${CYAN}ohagents providers list${NC}     # Show or change enabled providers"
echo -e "  ${CYAN}ohagents mcp clients${NC}        # Show MCP registration per AI client"
echo -e "  ${CYAN}ohagents doctor${NC}             # Run environment, hub, MCP, and provider checks"
