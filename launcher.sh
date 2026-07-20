#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BIN_DIR="${ROOT_DIR}/bin"
IOS_BIN="${IOSGOGO_IOS_BIN:-${BIN_DIR}/ios}"
API_ADDR="${IOSGOGO_LISTEN:-127.0.0.1:8964}"

log() {
  printf '[launcher] %s\n' "$*"
}

ensure_binaries() {
  mkdir -p "${BIN_DIR}"
  if [[ ! -x "${IOS_BIN}" ]]; then
    log "編譯 go-ios CLI…"
    CGO_ENABLED=0 GOBIN="${BIN_DIR}" go install -trimpath -ldflags "-s -w" github.com/danielpaulus/go-ios@latest
    if [[ -x "${BIN_DIR}/go-ios" ]]; then
      mv "${BIN_DIR}/go-ios" "${BIN_DIR}/ios"
    fi
  fi
  if [[ ! -x "${BIN_DIR}/iosgogo" ]]; then
    log "編譯 iosgogo API…"
    CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "${BIN_DIR}/iosgogo" "${ROOT_DIR}"
  fi
}

run_api() {
  export IOSGOGO_IOS_BIN="${IOS_BIN}"
  export IOSGOGO_TUNNEL_AGENT="${IOSGOGO_TUNNEL_AGENT:-http://127.0.0.1:28100}"
  export IOSGOGO_LISTEN="${API_ADDR}"
  exec "${BIN_DIR}/iosgogo"
}

main() {
  cd "${ROOT_DIR}"
  log "=== iosgogo 啟動（內建 tunnel，不需 sudo）==="
  ensure_binaries
  run_api
}

cleanup() {
  log "收到中斷信號，正在停止…"
  pkill -f "${BIN_DIR}/iosgogo" 2>/dev/null || true
}

trap cleanup INT TERM

main "$@"
