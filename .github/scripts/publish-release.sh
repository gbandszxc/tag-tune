#!/usr/bin/env bash
set -euo pipefail
TAG="v$VERSION"
BASE="$GITHUB_SERVER_URL/$GITHUB_REPOSITORY/releases/download/$TAG"
API="repos/$GITHUB_REPOSITORY"
BODY="release-body.md"

cp -v THIRD_PARTY_NOTICES.md dist/
cp -v licenses/*.txt dist/

expected=(
  "tagtune-setup-${VERSION}-amd64.exe"
  "tagtune-setup-${VERSION}-arm64.exe"
  "tagtune_${VERSION}_amd64.deb"
  "tagtune_${VERSION}_arm64.deb"
  "tagtune-${VERSION}-1.x86_64.rpm"
  "tagtune-${VERSION}-1.aarch64.rpm"
)
if [[ "${SKIP_MACOS:-false}" != true ]]; then
  expected+=("tagtune-${VERSION}.dmg" "tagtune-${VERSION}-arm64.dmg")
fi
for name in "${expected[@]}"; do
  if [[ ! -s "dist/$name" ]]; then
    echo "::error::缺少或为空的安装包：$name"
    exit 1
  fi
done
publish_assets=()
for name in "${expected[@]}"; do
  publish_assets+=("dist/$name")
done
publish_assets+=(dist/THIRD_PARTY_NOTICES.md dist/*.txt)

find_release() {
  gh api --paginate "$API/releases?per_page=100" |
    jq -sc --arg tag "$TAG" '[.[][] | select(.tag_name == $tag)] |
      if length > 1 then error("duplicate releases for tag") else .[0] // null end'
}

release=$(find_release)
refs=$(git ls-remote origin "refs/tags/$TAG" "refs/tags/$TAG^{}")
tag_sha=$(awk '$2 ~ /\^\{\}$/ {print $1; found=1} !found && NR==1 {first=$1} END {if (!found) print first}' <<< "$refs")
if [[ -n "$tag_sha" && "$tag_sha" != "$GITHUB_SHA" ]]; then
  echo "::error::$TAG 已指向 $tag_sha，而本次构建来自 $GITHUB_SHA。请使用原提交或新版本号；不会移动旧 Tag。"
  exit 1
fi

if [[ "$release" == null ]]; then
  gh release create "$TAG" --draft --target "$GITHUB_SHA" \
    --title "TagTune v$VERSION" --notes-file "docs/releases/$VERSION.md"
  release=$(find_release)
fi
if [[ "$release" == null ]]; then
  echo "::error::无法定位 Release，停止发布"
  exit 1
fi
release_id=$(jq -er '.id' <<< "$release")
draft=$(jq -r '.draft' <<< "$release")
if [[ -z "$tag_sha" ]] && { [[ "$draft" != true ]] || [[ "$(jq -r '.target_commitish' <<< "$release")" != "$GITHUB_SHA" ]]; }; then
  echo "::error::Release 无法验证对应的提交，停止发布以保护原有附件"
  exit 1
fi

fetch_assets() {
  gh api --paginate "$API/releases/$release_id/assets?per_page=100" | jq -sc 'add // []'
}

assets=$(fetch_assets)
for asset in "${publish_assets[@]}"; do
  name=${asset##*/}
  existing=$(jq -c --arg name "$name" '[.[] | select(.name == $name)] | .[0] // null' <<< "$assets")
  if [[ "$existing" != null ]]; then
    if jq -e '.state == "uploaded" and .size > 0' <<< "$existing" >/dev/null; then
      echo "保留已上传附件：$name"
      continue
    fi
    if jq -e '.state == "starter" and .size == 0' <<< "$existing" >/dev/null; then
      gh api --method DELETE "$API/releases/assets/$(jq -r '.id' <<< "$existing")"
    else
      echo "::error::附件 $name 状态异常，停止发布"
      exit 1
    fi
  fi
  gh release upload "$TAG" "$asset"
done

assets=$(fetch_assets)
for asset in "${publish_assets[@]}"; do
  name=${asset##*/}
  if ! jq -e --arg name "$name" 'any(.[]; .name == $name and .state == "uploaded" and .size > 0)' <<< "$assets" >/dev/null; then
    echo "::error::附件未成功上传：$name"
    exit 1
  fi
done
ASSETS=$(jq -r '.[] | select(.state == "uploaded" and .size > 0) | .name' <<< "$assets")
gh api "$API/releases/$release_id" --jq '.body // ""' > "$BODY"

link() {
  if printf '%s\n' "$ASSETS" | grep -Fqx -- "$1"; then
    printf '[%s](%s/%s)' "$2" "$BASE" "$1"
  else
    printf '—'
  fi
}

WIN_X64="tagtune-setup-${VERSION}-amd64.exe"
WIN_ARM64="tagtune-setup-${VERSION}-arm64.exe"
MAC_UNIVERSAL="tagtune-${VERSION}.dmg"
MAC_ARM64="tagtune-${VERSION}-arm64.dmg"
DEB_X64="tagtune_${VERSION}_amd64.deb"
DEB_ARM64="tagtune_${VERSION}_arm64.deb"
RPM_X64="tagtune-${VERSION}-1.x86_64.rpm"
RPM_ARM64="tagtune-${VERSION}-1.aarch64.rpm"

{
  echo '<!-- tagtune-installers:start -->'
  echo "## 安装包"
  echo
  echo "| 架构 | Windows | macOS | Linux |"
  echo "| --- | --- | --- | --- |"
  printf '| x86-64 (64-bit) | %s | %s | %s · %s |\n' \
    "$(link "$WIN_X64" EXE)" \
    "$(link "$MAC_UNIVERSAL" '通用 DMG')" \
    "$(link "$DEB_X64" deb)" \
    "$(link "$RPM_X64" rpm)"
  printf '| ARM64 | %s | %s | %s · %s |\n' \
    "$(link "$WIN_ARM64" EXE)" \
    "$(link "$MAC_ARM64" DMG)" \
    "$(link "$DEB_ARM64" deb)" \
    "$(link "$RPM_ARM64" rpm)"
  echo
  echo "macOS 通用 DMG 同时支持 Intel 与 Apple Silicon；ARM64 一行另给 Apple Silicon 专用包。未配置 Apple Developer ID 时使用 ad hoc 签名，首次打开可能需要在系统设置中确认。"
  echo "Windows 安装包为当前用户安装，未签名，可能出现 SmartScreen 提示。"
  echo "Linux 包要求 GTK 4.14+；deb / rpm 按系统包管理器安装。"
  echo "第三方许可证与 LGPL 源码获取、重建说明见仓库的 THIRD_PARTY_NOTICES.md 与 docs/licensing.md，许可证全文见本次 Release 附件。"
  echo '<!-- tagtune-installers:end -->'
} > installers.md


python3 - <<'PY'
from pathlib import Path

body = Path("release-body.md").read_text()
table = Path("installers.md").read_text().strip()
start = "<!-- tagtune-installers:start -->"
end = "<!-- tagtune-installers:end -->"
legacy_start = "\n## 安装包\n"
legacy_end = "第三方许可证与 LGPL 源码获取、重建说明见仓库的 THIRD_PARTY_NOTICES.md 与 docs/licensing.md，许可证全文见本次 Release 附件。"
if start in body and end in body:
    before, _, rest = body.partition(start)
    _, _, after = rest.partition(end)
    result = before + table + after
elif legacy_start + "\n| 架构 | Windows | macOS | Linux |\n" in body and legacy_end in body:
    before, _, rest = body.partition(legacy_start + "\n| 架构 | Windows | macOS | Linux |\n")
    if legacy_end in rest:
        _, _, after = rest.partition(legacy_end)
        result = before + "\n\n" + table + after
    else:
        result = body.rstrip() + "\n\n" + table + "\n"
else:
    result = body.rstrip() + "\n\n" + table + "\n"
Path("release-notes.md").write_text(result)
PY

if [[ "$draft" == true ]]; then
  gh release edit "$TAG" --notes-file release-notes.md --draft=false --latest
else
  gh release edit "$TAG" --notes-file release-notes.md
fi
