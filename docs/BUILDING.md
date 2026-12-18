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
CMD ["bash","-ec","npm ci --prefix frontend && npm run build --prefix frontend && go test ./... && wails build -s -clean -nopackage -tags desktop,webkit2_41"]
EOF
cat > build.sh <<'EOF'
#!/bin/bash
set -eu
cd "$(dirname "$0")"
p=(podman --root "$PWD/storage" --runroot "$PWD/run" --tmpdir "$PWD/tmp")
if ! "${p[@]}" image exists localhost/bashes-builder; then
  "${p[@]}" build -t localhost/bashes-builder builder
fi
"${p[@]}" run --rm -v "$PWD/src:/src" -v "$PWD/cache:/cache" localhost/bashes-builder
EOF
bash build.sh && ./src/build/bin/bashes
```

The first build downloads Go, Node.js (including npm), Wails and dependencies. For another build, run the following in a fresh terminal. Replace `main` with a test branch if needed. Run the binary on your desktop; it shares your normal Bashes data. Plugins are separate downloads.

```bash
cd "$HOME/bashes-build" || exit 1
git -C src fetch origin
git -C src switch main
git -C src pull --ff-only
bash build.sh && ./src/build/bin/bashes
```

### Build and test Remote Editor locally

After the desktop build above, close Bashes and select the Git branch you want to test in `src`. This script reuses the same Podman image and caches, builds Remote Editor from that checkout, checks its handshake and launches Bashes with a separate test database and plugin directory. No signing key or GitHub Actions required.

```bash
cd "$HOME/bashes-build" || exit 1
cat > test-editor.sh <<'EOF'
#!/bin/bash
set -eu
cd "$(dirname "$0")"
export XDG_DATA_HOME="$PWD/test-data"
plugins="$XDG_DATA_HOME/bashes/plugins"
mkdir -p "$plugins"
podman --root "$PWD/storage" --runroot "$PWD/run" --tmpdir "$PWD/tmp" \
  run --rm -v "$PWD/src:/src" -v "$PWD/cache:/cache" \
  localhost/bashes-builder bash -ec '
    node --test plugins/editorv2/update-check.test.js
    bash scripts/package-editor.sh linux amd64 webkit2_41 editorv2
    node scripts/check-editor-package.mjs dist/editorv2-stage/org.bashes.editorv2
  '
tar -xzf src/dist/plugin-editorv2-linux-amd64-webkit2_41.tar.gz -C "$plugins"
exec ./src/build/bin/bashes
EOF
bash test-editor.sh
```

In **Plugins > Manage Plugins**, enable the local **Remote Editor** (not Install or Update). Add a test host, connect over SSH and click **Remote Editor**. Edit a disposable file, save and verify the result in the terminal.

After plugin changes, close both windows and rerun `bash test-editor.sh`. Rebuild Bashes with `bash build.sh` first only if the core also changed. To reopen without rebuilding, run `XDG_DATA_HOME="$PWD/test-data" ./src/build/bin/bashes` from `~/bashes-build`.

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
