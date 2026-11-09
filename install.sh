#!/usr/bin/env bash
set -euo pipefail

# Default installation directory
INSTALL_DIR="${BIN_DIR:-$HOME/.local/bin}"
CONFIG_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/ohagents"
CONFIG_FILE="${CONFIG_DIR}/agents.yaml"

# Colors and Nerd Font glyphs
CYAN='\033[0;36m'
GREEN='\033[0;32m'
YELLOW='\033[0;33m'
RED='\033[0;31m'
NC='\033[0m' # No Color

echo -e "${CYAN}󰄛 Installing ohagents...${NC}"

# 1. Verify Go toolchain
if ! command -v go >/dev/null 2>&1; then
    echo -e "${RED}󰅚 Error: Go toolchain not found. Please install Go 1.22+ to build ohagents.${NC}" >&2
    exit 1
fi

GO_VERSION=$(go version | awk '{print $3}')
echo -e "${GREEN}󰄬 Detected Go:${NC} ${GO_VERSION}"

# 2. Build ohagents binary
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
mkdir -p "${INSTALL_DIR}"

TARGET_BIN="${INSTALL_DIR}/ohagents"
echo -e "${CYAN}󰈸 Compiling ohagents binary...${NC}"
# Build to a temp file and rename, so a running ohagents keeps its old inode instead of failing.
TMP_BIN="$(mktemp "${INSTALL_DIR}/.ohagents.XXXXXX")"
trap 'rm -f "${TMP_BIN}"' EXIT
(
    cd "${SCRIPT_DIR}"
    go build -buildvcs=false -o "${TMP_BIN}" ./cmd/ohagents
)
chmod +x "${TMP_BIN}"
mv -f "${TMP_BIN}" "${TARGET_BIN}"
ln -sf "${TARGET_BIN}" "${INSTALL_DIR}/kagents"
echo -e "${GREEN}󰄬 Installed binary:${NC} ${TARGET_BIN} ($("${TARGET_BIN}" version))"
echo -e "${GREEN}󰄬 Symlink created:${NC} ${INSTALL_DIR}/kagents -> ${TARGET_BIN}"

# The hub runs inside the TUI process, so an open kagents keeps serving the old build.
if pgrep -x kagents >/dev/null 2>&1; then
    echo -e "${YELLOW}󰀦 kagents is running with the previous build.${NC} Close it and run kagents again to load this one."
fi

# 3. Check if INSTALL_DIR is in PATH
if [[ ":$PATH:" != *":${INSTALL_DIR}:"* ]]; then
    echo -e "${YELLOW}󰀦 Warning:${NC} ${INSTALL_DIR} is not in your \$PATH."
    echo -e "  Add it to your shell configuration (e.g. ~/.bashrc or ~/.zshrc):"
    echo -e "  export PATH=\"${INSTALL_DIR}:\$PATH\""
fi

# 4. Global Configuration handling (never overwrites existing config by default)
if [[ "${1:-}" == "--update-global" || "${1:-}" == "-u" ]]; then
    echo -e "${CYAN}󰒓 Updating global configuration with project agents.yaml template...${NC}"
    mkdir -p "${CONFIG_DIR}"
    cp "${SCRIPT_DIR}/agents.yaml" "${CONFIG_FILE}"
    echo -e "${GREEN}󰄬 Global configuration updated:${NC} ${CONFIG_FILE}"
elif [[ ! -f "${CONFIG_FILE}" ]]; then
    echo -e "${CYAN}󰒓 Installing configured agents.yaml as global configuration in ${CONFIG_FILE}...${NC}"
    mkdir -p "${CONFIG_DIR}"
    if [[ -f "${SCRIPT_DIR}/agents.yaml" ]]; then
        cp "${SCRIPT_DIR}/agents.yaml" "${CONFIG_FILE}"
        echo -e "${GREEN}󰄬 Installed project agents.yaml as global configuration:${NC} ${CONFIG_FILE}"
    else
        "${TARGET_BIN}" init --global
    fi
else
    echo -e "${GREEN}󰄬 Existing global configuration preserved (never overwritten):${NC} ${CONFIG_FILE}"
    echo -e "  ${CYAN}(To update global configuration with this agents.yaml template, run: ./install.sh --update-global)${NC}"
fi

# 5. Check environment and providers
echo -e "\n${CYAN}󰒋 Checking environment dependencies:${NC}"

if command -v kitty >/dev/null 2>&1; then
    echo -e "  ${GREEN}󰄬 kitty:${NC} $(kitty --version 2>/dev/null || echo 'installed')"
else
    echo -e "  ${YELLOW}󰀦 kitty:${NC} not found in PATH (required for full split-pane orchestration)"
fi

for provider in claude codex agy; do
    if command -v "${provider}" >/dev/null 2>&1; then
        echo -e "  ${GREEN}󰄬 ${provider}:${NC} $(command -v "${provider}")"
    else
        echo -e "  ${YELLOW}󰀦 ${provider}:${NC} not found in PATH (optional, enable only installed CLIs in agents.yaml)"
    fi
done

# 6. Run kagents doctor
echo -e "\n${CYAN}󰚩 Running kagents doctor:${NC}"
"${TARGET_BIN}" doctor

echo -e "\n${GREEN}󰄬 kagents installation complete!${NC}"
echo -e "To launch in any project:"
echo -e "  ${CYAN}kagents${NC}          # Starts background hub (if needed) & opens TUI"
echo -e "  ${CYAN}kagents panels${NC}   # Opens Kitty with one live panel per agent"
echo -e "  ${CYAN}kagents doctor${NC}   # Verifies provider readiness"
echo -e "  ${CYAN}kagents --help${NC}   # Shows all CLI options"
