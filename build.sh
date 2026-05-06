#!/usr/bin/env bash

set -euo pipefail

APP_NAME="instagram-comments-extractor"
VERSION="${VERSION:-0.1.0}"
CHANNEL="${CHANNEL:-release}"
TARGET_OS="${TARGET_OS:-windows}"
TARGET_ARCH="${TARGET_ARCH:-amd64}"
OUTPUT_DIR="${OUTPUT_DIR:-dist}"

COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo dev)"
BUILD_DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
OUTPUT_NAME="${APP_NAME}-${VERSION}-${TARGET_OS}-${TARGET_ARCH}"

if [[ "${TARGET_OS}" == "windows" ]]; then
  OUTPUT_NAME="${OUTPUT_NAME}.exe"
fi

mkdir -p "${OUTPUT_DIR}"

resource_compiler=""
for candidate in \
  "${WINDRES_BIN:-}" \
  "x86_64-w64-mingw32-windres" \
  "aarch64-w64-mingw32-windres" \
  "llvm-windres" \
  "windres"; do
  if [[ -n "${candidate}" ]] && command -v "${candidate}" >/dev/null 2>&1; then
    resource_compiler="${candidate}"
    break
  fi
done

resource_object=""
if [[ "${TARGET_OS}" == "windows" && -z "${resource_compiler}" ]]; then
  echo "Windows build requires a windres-compatible binary to embed icon/version resources." >&2
  echo "Install mingw-w64 or llvm, or set WINDRES_BIN to a compatible executable." >&2
  exit 1
fi

if [[ "${TARGET_OS}" == "windows" ]]; then
  resource_object="rsrc_windows_${TARGET_ARCH}.syso"
  "${resource_compiler}" -i app.rc -O coff -o "${resource_object}"
  trap 'rm -f "${resource_object}"' EXIT
fi

LDFLAGS=(
  "-s"
  "-w"
  "-X=main.appVersion=${VERSION}"
  "-X=main.buildCommit=${COMMIT}"
  "-X=main.buildDate=${BUILD_DATE}"
  "-X=main.buildChannel=${CHANNEL}"
)

GOOS="${TARGET_OS}" \
GOARCH="${TARGET_ARCH}" \
go build \
  -trimpath \
  -ldflags="${LDFLAGS[*]}" \
  -o "${OUTPUT_DIR}/${OUTPUT_NAME}" \
  .

echo "Built ${OUTPUT_DIR}/${OUTPUT_NAME}"
