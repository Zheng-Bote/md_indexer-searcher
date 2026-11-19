#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Zheng-Bote
# SPDX-License-Identifier: Apache-2.0
#
# Build script for macOS DMG containing md-indexer Desktop App,
# embedded and standalone CLI binaries, and configuration.

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "${ROOT_DIR}"

APP_DIR="${ROOT_DIR}/apps/desktop"
TAURI_DIR="${APP_DIR}/src-tauri"
ICONS_DIR="${TAURI_DIR}/icons"
DIST_DIR="${ROOT_DIR}/dist"
BIN_DIR="${ROOT_DIR}/bin"

# Styling
BOLD='\033[1m'
GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[0;33m'
RED='\033[0;31m'
NC='\033[0m' # No Color

info()  { echo -e "${BLUE}${BOLD}==>${NC} ${BOLD}$*${NC}"; }
step()  { echo -e "  ${GREEN}✔${NC} $*"; }
warn()  { echo -e "  ${YELLOW}▲${NC} $*"; }
error() { echo -e "${RED}${BOLD}ERROR:${NC} $*" >&2; exit 1; }

# 1. Prerequisites check
info "1/6 Prüfe Build-Voraussetzungen..."

command -v go >/dev/null 2>&1 || error "'go' nicht gefunden. Bitte Go installieren."
command -v node >/dev/null 2>&1 || error "'node' nicht gefunden. Bitte Node.js installieren."
command -v npm >/dev/null 2>&1 || error "'npm' nicht gefunden. Bitte npm installieren."
command -v rustc >/dev/null 2>&1 || error "'rustc' nicht gefunden. Bitte Rust installieren."
command -v hdiutil >/dev/null 2>&1 || error "'hdiutil' ist nur auf macOS verfügbar."

TARGET_TRIPLE="$(rustc -vV | sed -n 's/^host: //p')"
[[ -n "${TARGET_TRIPLE}" ]] || error "Konnte Rust Target-Triple nicht ermitteln."
step "Architektur / Target: ${TARGET_TRIPLE}"

APP_VERSION="$(sed -n 's/.*"version": *"\{0,1\}\([^",]*\)"\{0,1\}.*/\1/p' "${TAURI_DIR}/tauri.conf.json" | head -n1)"
APP_VERSION="${APP_VERSION:-0.5.0}"
step "Version: ${APP_VERSION}"

# 2. Build Go Binaries
info "2/6 Kompiliere Go-Binaries..."
mkdir -p "${BIN_DIR}"

go build -ldflags="-s -w" -o "${BIN_DIR}/md-indexer" ./cmd/indexer
step "md-indexer kompiliert"
go build -ldflags="-s -w" -o "${BIN_DIR}/md-search" ./cmd/md-search
step "md-search kompiliert"
go build -ldflags="-s -w" -o "${BIN_DIR}/md-api" ./cmd/md-api
step "md-api kompiliert"
go build -ldflags="-s -w" -o "${BIN_DIR}/md-ai" ./cmd/md-ai
step "md-ai kompiliert"

# 3. Prepare Tauri Sidecars
info "3/6 Bereite Tauri-Sidecars vor..."
mkdir -p "${TAURI_DIR}/binaries"
cp -f "${BIN_DIR}/md-indexer" "${TAURI_DIR}/binaries/md-indexer-${TARGET_TRIPLE}"
cp -f "${BIN_DIR}/md-api" "${TAURI_DIR}/binaries/md-api-${TARGET_TRIPLE}"
step "Sidecars in apps/desktop/src-tauri/binaries/ aktualisiert"

# 4. Build Desktop App with Tauri
info "4/6 Baue Desktop App mit Tauri..."
(
  cd "${APP_DIR}"
  if [[ ! -d "node_modules" ]]; then
    npm ci
  fi
  npm run tauri build
)

BUILT_APP="${TAURI_DIR}/target/release/bundle/macos/md-indexer-desktop.app"
[[ -d "${BUILT_APP}" ]] || error "Erwartetes App-Bundle nicht gefunden: ${BUILT_APP}"
step "Desktop App erfolgreich gebaut: ${BUILT_APP}"

# Embed local md-ai.yaml into Resources if present
if [[ -f "${ROOT_DIR}/md-ai.yaml" ]]; then
  cp -f "${ROOT_DIR}/md-ai.yaml" "${BUILT_APP}/Contents/Resources/md-ai.yaml"
  step "Aktuelle md-ai.yaml in App Contents/Resources/ eingebettet"
fi

# 5. Prepare DMG Staging Directory
info "5/6 Bereite DMG-Inhalt vor..."
STAGE_DIR="$(mktemp -d -t md_indexer_dmg_staging_XXXXXX)"
cleanup() {
  if [[ -d "${STAGE_DIR}" ]]; then
    rm -rf "${STAGE_DIR}"
  fi
}
trap cleanup EXIT

# Copy .app
cp -R "${BUILT_APP}" "${STAGE_DIR}/md-indexer-desktop.app"

# Applications Symlink
ln -s /Applications "${STAGE_DIR}/Applications"

# CLI Tools
mkdir -p "${STAGE_DIR}/cli"
cp -f "${BIN_DIR}/md-indexer" "${STAGE_DIR}/cli/"
cp -f "${BIN_DIR}/md-search"  "${STAGE_DIR}/cli/"
cp -f "${BIN_DIR}/md-api"     "${STAGE_DIR}/cli/"
cp -f "${BIN_DIR}/md-ai"      "${STAGE_DIR}/cli/"

# Configuration template
if [[ -f "${ROOT_DIR}/md-ai.yaml" ]]; then
  cp -f "${ROOT_DIR}/md-ai.yaml" "${STAGE_DIR}/md-ai.yaml"
elif [[ -f "${ROOT_DIR}/md-ai.example.yaml" ]]; then
  cp -f "${ROOT_DIR}/md-ai.example.yaml" "${STAGE_DIR}/md-ai.yaml"
fi

if [[ -f "${ROOT_DIR}/data/llm.env" ]]; then
  cp -f "${ROOT_DIR}/data/llm.env" "${STAGE_DIR}/example.env"
elif [[ -f "${ROOT_DIR}/example.env" ]]; then
  cp -f "${ROOT_DIR}/example.env" "${STAGE_DIR}/example.env"
fi

# Information text
cat << 'EOF' > "${STAGE_DIR}/LIESMICH.txt"
md-indexer macOS Release
========================

1. Desktop App Installation:
   Ziehe "md-indexer-desktop.app" einfach in den Ordner "Applications".

2. CLI-Tools:
   Im Ordner "cli/" befinden sich die eigenständigen Kommandozeilenwerkzeuge:
   - md-indexer : Indexiert Markdown-Vaults in eine SQLite-Vektordatenbank
   - md-search  : Volltext- und Graphtraversierungssuche
   - md-api     : HTTP REST API Server
   - md-ai      : Lokaler AI Assistant (RAG / GraphRAG über Ollama)

3. Konfiguration:
   Kopiere bei Bedarf "md-ai.yaml" nach ~/.config/md-indexer/ai.yaml
   Kopiere "example.env" nach ~/.config/md-indexer/.env (chmod 600)

Hinweis zu macOS Gatekeeper:
Da diese Open-Source-Version ad-hoc signiert ist, beim ersten Start ggf.
Rechtsklick -> "Öffnen" wählen oder im Terminal ausführen:
  xattr -cr /Applications/md-indexer-desktop.app
EOF

# Set volume icon if icon.icns is available
if [[ -f "${ICONS_DIR}/icon.icns" ]]; then
  cp -f "${ICONS_DIR}/icon.icns" "${STAGE_DIR}/.VolumeIcon.icns"
  if command -v SetFile >/dev/null 2>&1; then
    SetFile -c icnC "${STAGE_DIR}/.VolumeIcon.icns" || true
    SetFile -a C "${STAGE_DIR}" || true
  fi
fi

# 6. Generate DMG
info "6/6 Erstelle komprimiertes DMG..."
mkdir -p "${DIST_DIR}"

ARCH="$(uname -m)"
DMG_NAME="md-indexer-v${APP_VERSION}-macos-${ARCH}.dmg"
DMG_PATH="${DIST_DIR}/${DMG_NAME}"

# Remove existing DMG if present
rm -f "${DMG_PATH}"

hdiutil create \
  -volname "md-indexer" \
  -srcfolder "${STAGE_DIR}" \
  -ov \
  -format UDZO \
  "${DMG_PATH}"

step "DMG erfolgreich erstellt: ${DMG_PATH}"

# Checksum & Size
DMG_SIZE="$(du -h "${DMG_PATH}" | cut -f1)"
SHA256="$(shasum -a 256 "${DMG_PATH}" | cut -d ' ' -f 1)"

echo ""
echo -e "${GREEN}${BOLD}================================================================${NC}"
echo -e "${GREEN}${BOLD}✔ Build erfolgreich abgeschlossen!${NC}"
echo -e "  Datei:     ${BOLD}${DMG_PATH}${NC}"
echo -e "  Größe:     ${DMG_SIZE}"
echo -e "  SHA256:    ${SHA256}"
echo -e "${GREEN}${BOLD}================================================================${NC}"
