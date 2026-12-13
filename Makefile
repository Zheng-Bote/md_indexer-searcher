
build:
	go build -o bin/md-indexer ./cmd/indexer

search:
	go build -o bin/md-search ./cmd/md-search

api:
	go build -o bin/md-api ./cmd/md-api

api-run: api
	./bin/md-api -port 8081

ai:
	go build -o bin/md-ai ./cmd/md-ai

mcp:
	go build -o bin/md-mcp ./cmd/md-mcp

test:
	go test -v ./...


DESKTOP_DIR := apps/desktop
TARGET_TRIPLE = $(shell rustc -vV | sed -n 's/^host: //p')

desktop-sidecars: build api
	mkdir -p $(DESKTOP_DIR)/src-tauri/binaries
	cp bin/md-indexer $(DESKTOP_DIR)/src-tauri/binaries/md-indexer-$(TARGET_TRIPLE)
	cp bin/md-api $(DESKTOP_DIR)/src-tauri/binaries/md-api-$(TARGET_TRIPLE)

desktop-dev: desktop-sidecars
	npm --prefix $(DESKTOP_DIR) run tauri dev

desktop: desktop-sidecars
	npm --prefix $(DESKTOP_DIR) run tauri build

# Builds all Go binaries and the release build of the desktop app.
all: build search api ai mcp desktop

# Installs the launcher and icons for the current user, so Wayland compositors show the app icon
# (also for `desktop-dev`); Exec points to the release binary built by `make desktop`.
XDG_DATA_HOME ?= $(HOME)/.local/share
DESKTOP_ICONS := $(DESKTOP_DIR)/src-tauri/icons
DESKTOP_EXEC ?= $(CURDIR)/$(DESKTOP_DIR)/src-tauri/target/release/md-indexer-desktop

desktop-launcher:
	install -Dm644 $(DESKTOP_ICONS)/32x32.png $(XDG_DATA_HOME)/icons/hicolor/32x32/apps/md-indexer-desktop.png
	install -Dm644 $(DESKTOP_ICONS)/128x128.png $(XDG_DATA_HOME)/icons/hicolor/128x128/apps/md-indexer-desktop.png
	install -Dm644 $(DESKTOP_ICONS)/128x128@2x.png $(XDG_DATA_HOME)/icons/hicolor/256x256/apps/md-indexer-desktop.png
	install -Dm644 $(DESKTOP_ICONS)/icon.png $(XDG_DATA_HOME)/icons/hicolor/512x512/apps/md-indexer-desktop.png
	install -Dm644 $(DESKTOP_ICONS)/app-icon.svg $(XDG_DATA_HOME)/icons/hicolor/scalable/apps/md-indexer-desktop.svg
	mkdir -p $(XDG_DATA_HOME)/applications
	sed 's|^Exec=.*|Exec=$(DESKTOP_EXEC)|' \
		$(DESKTOP_DIR)/src-tauri/md-indexer-desktop.desktop > $(XDG_DATA_HOME)/applications/md-indexer-desktop.desktop
	-update-desktop-database $(XDG_DATA_HOME)/applications
	-kbuildsycoca6 --noincremental 2>/dev/null

# Installs all binaries for the current user (Linux) plus menu entry and desktop shortcut for the
# desktop app. md-indexer and md-api lie next to md-indexer-desktop, where Tauri resolves its sidecars.
PREFIX ?= $(HOME)/.local
BINDIR := $(PREFIX)/bin
DESKTOP_SHORTCUT_DIR ?= $(shell xdg-user-dir DESKTOP 2>/dev/null || echo $(HOME)/Desktop)

install: all
	install -Dm755 -t $(BINDIR) bin/md-indexer bin/md-search bin/md-api bin/md-ai bin/md-mcp \
		$(DESKTOP_DIR)/src-tauri/target/release/md-indexer-desktop
	$(MAKE) desktop-launcher DESKTOP_EXEC=$(BINDIR)/md-indexer-desktop
	install -Dm755 $(XDG_DATA_HOME)/applications/md-indexer-desktop.desktop $(DESKTOP_SHORTCUT_DIR)/md-indexer-desktop.desktop

# Installs md-mcp into $(BINDIR) (macOS and Linux compatible).
install-mcp: mcp
	mkdir -p "$(BINDIR)"
	install -m 755 bin/md-mcp "$(BINDIR)/md-mcp"

# Installs the Antigravity (agy) plugin template into ~/.gemini/config/plugins/md-vault.
# Usage: make install-agy-plugin VAULT=/path/to/vault [PLUGIN_NAME=md-vault]
AGY_PLUGINS_DIR ?= $(HOME)/.gemini/config/plugins
PLUGIN_NAME ?= md-vault
install-agy-plugin: install-mcp
	@test -n "$(VAULT)" || { echo "Usage: make install-agy-plugin VAULT=/path/to/vault" >&2; exit 1; }
	mkdir -p "$(AGY_PLUGINS_DIR)/$(PLUGIN_NAME)/skills/md-vault" "$(AGY_PLUGINS_DIR)/$(PLUGIN_NAME)/rules"
	install -m 644 plugins/agy/md-vault/skills/md-vault/SKILL.md "$(AGY_PLUGINS_DIR)/$(PLUGIN_NAME)/skills/md-vault/SKILL.md"
	install -m 644 plugins/agy/md-vault/rules/AGENTS.md "$(AGY_PLUGINS_DIR)/$(PLUGIN_NAME)/rules/AGENTS.md"
	python3 -c 'import json, os, sys; plugin_dir, name, bin_path, vault = sys.argv[1:5]; \
		open(os.path.join(plugin_dir, "plugin.json"), "w").write(json.dumps({"name": name}, indent=2) + "\n"); \
		open(os.path.join(plugin_dir, "mcp_config.json"), "w").write(json.dumps({"mcpServers": {name: {"command": bin_path, "args": ["--vault", vault]}}}, indent=2) + "\n")' \
		"$(AGY_PLUGINS_DIR)/$(PLUGIN_NAME)" "$(PLUGIN_NAME)" "$(BINDIR)/md-mcp" "$(VAULT)"
	@echo "Installed agy plugin '$(PLUGIN_NAME)' to $(AGY_PLUGINS_DIR)/$(PLUGIN_NAME) for vault $(VAULT)"
