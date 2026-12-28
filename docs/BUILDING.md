# Building From Source

## Ubuntu 26.04 LTS (amd64): isolated build with Podman

Run in Bash as your regular user. Only Podman, Git and the desktop runtime are installed on Ubuntu. The checkout, build tools, images, caches and binary live under `~/bashes-build`. No GitHub Actions, host Go/npm or graphical session is needed to compile.

```bash
sudo apt update
sudo apt install -y podman uidmap git libwebkit2gtk-4.1-0
mkdir "$HOME/bashes-build" && cd "$HOME/bashes-build" || exit 1
git clone https://github.com/signoredellarete/bashes.git src
mkdir cache builder
cat > builder/Containerfile <<'EOF'
FROM docker.io/library/node:24-bookworm-slim AS node
FROM docker.io/library/golang:1.26.4-bookworm
COPY --from=node /usr/local/ /usr/local/
RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev \
    libsoup-3.0-dev && rm -rf /var/lib/apt/lists/*
RUN go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
WORKDIR /src
ENV GOMODCACHE=/cache/mod GOCACHE=/cache/build npm_config_cache=/cache/npm
EOF
```

### Build and run Bashes with local plugins

If you already have a local build, paste just this first block to create the launcher. It always uses the test database and plugins under `test-data/bashes`, even when started from another directory.

```bash
cd "$HOME/bashes-build" || exit 1
cat > launch.sh <<'EOF'
#!/bin/bash
set -eu
cd "$(dirname "$0")"
if [[ ! -x ./src/build/bin/bashes ]]; then
  echo "Build Bashes first: bash build-all.sh" >&2
  exit 1
fi
export XDG_DATA_HOME="$PWD/test-data"
exec ./src/build/bin/bashes
EOF
```

To build and launch, close Bashes and Remote Editor, then paste this block. No signing key or GitHub Actions required. After a reboot, the script clears only this workspace's stale Podman runtime directories. Images, caches and test data are preserved.

```bash
cd "$HOME/bashes-build" || exit 1
cat > build-all.sh <<'EOF'
#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
mode=${1:-all}
case "$mode" in
  all|core|plugins) ;;
  *) echo "Usage: bash build-all.sh [core|plugins]" >&2; exit 2 ;;
esac
app=src/build/bin/bashes
if ! grep -Fq 'previewRun == "local"' src/internal/plugin/catalog.go; then
  echo "This checkout does not support local-only plugins. Switch to a compatible branch." >&2
  exit 1
fi
if [[ $mode == plugins && ! -x $app ]]; then
  echo "Build Bashes first: bash build-all.sh" >&2
  exit 1
fi
p=(podman --root "$PWD/storage" --runroot "$PWD/run" --tmpdir "$PWD/tmp")
exec 9>.build.lock
flock -n 9 || { echo "Another build is running in $PWD" >&2; exit 1; }
check_builder() {
  status=0
  message=$(LC_ALL=C "${p[@]}" image exists localhost/bashes-builder 2>&1) || status=$?
}
check_builder
if [[ $status == 125 && $message == *"current system boot ID differs from cached boot ID"* ]]; then
  echo "Resetting stale Podman runtime after reboot..."
  rm -rf -- "$PWD/run" "$PWD/tmp"
  check_builder
fi
case "$status" in
  0) ;;
  1) "${p[@]}" build -t localhost/bashes-builder builder ;;
  *) echo "$message" >&2; exit "$status" ;;
esac
plugins="$PWD/test-data/bashes/plugins"
mkdir -p "$plugins" "$PWD/cache/packages"
"${p[@]}" run --rm -i -v "$PWD/src:/src" -v "$PWD/cache:/cache" \
  -v "$PWD/cache/packages:/src/dist" localhost/bashes-builder bash -se -- "$mode" <<'BUILD'
if [[ $1 != plugins ]]; then
  npm ci --prefix frontend
  npm run build --prefix frontend
  go test ./...
  wails build -s -clean -nopackage -tags desktop,webkit2_41 -ldflags "-X main.pluginPreviewRun=local"
fi
if [[ $1 != core ]]; then
  slugs=$(node -p 'require("./plugins/catalog.json").plugins.map(p=>p.slug).join(" ")')
  for slug in $slugs; do
    case "$slug" in
      editorv2)
        node --test plugins/editorv2/update-check.test.js
        rm -rf dist/editorv2-stage
        PLUGIN_PREVIEW_RUN=local bash scripts/package-editor.sh linux amd64 webkit2_41 editorv2
        node scripts/check-editor-package.mjs dist/editorv2-stage/org.bashes.editorv2 ;;
      *) echo "Missing local build recipe for $slug" >&2; exit 1 ;;
    esac
  done
  echo "$slugs" > dist/built-plugins
fi
BUILD
if [[ $mode != core ]]; then
  for slug in $(cat cache/packages/built-plugins); do
    tar -xzf "cache/packages/plugin-$slug-linux-amd64-webkit2_41.tar.gz" -C "$plugins"
  done
fi
exec 9>&-
exec bash ./launch.sh
EOF
bash build-all.sh
```

Run the full build once after updating this script. Both binaries must come from a checkout supporting local mode. **Plugins > Manage Plugins** uses the local catalog in `cache/packages`, not GitHub. Uninstall removes only the test installation; choose **Install** to restore it without rebuilding. Remote Editor skips online update checks. Enable it, connect to a test host and edit a disposable file.

### Rebuild after changes

Close both windows first. Use a branch with local plugin support. Run **one** build command; each launches Bashes on success.

```bash
cd "$HOME/bashes-build" || exit 1
git -C src fetch origin
git -C src switch main
git -C src pull --ff-only
bash build-all.sh           # core + plugins
# bash build-all.sh core    # keep the installed test plugins
# bash build-all.sh plugins # reuse the existing desktop binary
```

To reopen without rebuilding, run `bash ~/bashes-build/launch.sh`. Starting the binary directly can select your normal database and hide the local plugin catalog.

### Cleanup

Close the app and stop builds first. This deletes the entire build folder, including the test database and any local source changes, but leaves host packages, your normal Bashes data and unrelated Podman images alone.

```bash
cd "$HOME" && podman unshare rm -rf -- "$HOME/bashes-build"
```

## Native build

Required tools:

- Go matching `go.mod`
- Node.js and npm
- Wails CLI v2
- Native Wails desktop dependencies for the target OS

Install frontend dependencies:

```bash
npm install --prefix frontend
```

Run tests:

```bash
go test ./...
```

Build the frontend:

```bash
npm run build --prefix frontend
```

Regenerate app icons after replacing `icons/bashes.png`:

```bash
scripts/generate-icons.sh
```

`icons/bashes.png` is the source image for the in-app logo, Wails app icon, Linux hicolor icons and Windows `.ico` file.

Build the desktop app:

```bash
wails build -tags desktop
```

On Linux, run `wails doctor` and install only the missing GTK/WebKitGTK packages required by Wails for your distribution.

[← Back to README](../README.md)
