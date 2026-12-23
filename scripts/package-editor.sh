#!/usr/bin/env bash
set -euo pipefail
# Called on the desktop runners after their native toolchain is installed.
platform=${1:?OS}; arch=${2:?architecture}; extra=${3:-}
slug=${4:-editor}
root=dist/$slug-stage/org.bashes.$slug
mkdir -p "$root/ui"
(cd plugins/editorv2/icon && go run . "$platform" "$arch")
npm ci --prefix "plugins/$slug" --ignore-scripts
if [[ $slug == editorv2 ]]; then
  cp plugins/editorv2/icon/Tabler-LICENSE "$root/"
  NODE_OPTIONS=--max-old-space-size=6144 npm run build --prefix plugins/editorv2
  cp -R plugins/editorv2/dist/. "$root/ui/"
else
cp plugins/editor/ui/* "$root/ui/"
cp -R plugins/editor/node_modules/monaco-editor/min/vs "$root/ui/"
cp plugins/editor/node_modules/monaco-editor/LICENSE "$root/Monaco-LICENSE"
cp plugins/editor/node_modules/monaco-editor/ThirdPartyNotices.txt "$root/"
fi
name=editor
version=$(node -p "require('./plugins/$slug/manifest.json').version")
title=$(node -p "require('./plugins/$slug/manifest.json').name")
ldflags="-s -w -X main.packageID=org.bashes.$slug -X main.packageVersion=$version -X 'main.windowTitle=$title'"
if [[ -n ${PLUGIN_PREVIEW_RUN:-} ]]; then
  ldflags+=" -X main.previewRun=$PLUGIN_PREVIEW_RUN"
  if [[ $PLUGIN_PREVIEW_RUN != local ]]; then
    ldflags+=" -X github.com/signoredellarete/bashes/internal/plugin.previewBranch=${GITHUB_REF_NAME:?Missing preview branch}"
  fi
fi
if [[ $platform == windows ]]; then name=editor.exe; ldflags+=" -H windowsgui"; fi
build() { GOOS="$platform" GOARCH="$1" go build -tags "production,desktop,editorwindow${extra:+,$extra}" -ldflags "$ldflags" -o "$2" ./plugins/editor/cmd/editor; }
if [[ $arch == universal ]]; then
  export CGO_LDFLAGS="${CGO_LDFLAGS:-} -framework UniformTypeIdentifiers"
  for cpu in amd64 arm64; do CGO_ENABLED=1 build "$cpu" "dist/editor-$cpu"; done
  lipo -create dist/editor-amd64 dist/editor-arm64 -output "$root/$name"
  codesign --force --sign - "$root/$name"
else
  build "$arch" "$root/$name"
fi
archive="dist/plugin-$slug-$platform-$arch${extra:+-$extra}.tar.gz"
tmp=$(mktemp "$archive.XXXXXX")
trap 'rm -f "$tmp"' EXIT
cp "plugins/$slug/manifest.json" "$root/"
if [[ -f "plugins/$slug/action.json" ]]; then
  cp "plugins/$slug/action.json" "$root/"
fi
COPYFILE_DISABLE=1 tar -czf "$tmp" -C "dist/$slug-stage" "org.bashes.$slug"
mv -f "$tmp" "$archive"
