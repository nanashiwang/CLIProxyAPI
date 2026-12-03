#!/usr/bin/env bash
# Download public build inputs; the caller pins the digest independently of transport.
set -euo pipefail

destination="${1:?destination is required}"
expected_sha256="${2:?SHA256 is required}"
shift 2
size=0
if [[ "${1:-}" == --size ]]; then
  size="${2:?pinned archive size is required}"
  [[ "$size" =~ ^[1-9][0-9]{0,11}$ ]] || { echo 'Invalid pinned size' >&2; exit 1; }
  shift 2
fi
[[ "$expected_sha256" =~ ^[a-f0-9]{64}$ ]] || { echo 'Invalid pinned SHA256' >&2; exit 1; }
[[ "$#" -gt 0 ]] || { echo 'No archive sources supplied' >&2; exit 1; }
partial="${destination}.partial"
parts="$(mktemp -d "${destination}.parts.XXXXXX")"
trap 'rm -rf "$parts"; rm -f "$partial"' EXIT
rm -f "$destination"

curl_args=(--fail --location --show-error --silent
  --proto '=https' --proto-redir '=https' --connect-timeout 15
  --max-time 300 --retry 2 --retry-max-time 600)
download() {
  local url="$1" start end length
  local chunk=$((4 * 1024 * 1024))
  if (( size <= chunk )); then
    curl "${curl_args[@]}" --output "$partial" "$url"
    return
  fi
  # Bound concurrency on the archive service. Each transfer has its own range,
  # time limit and retries. An origin ignoring Range cannot fill the disk.
  local args=() files=() part
  for ((start=0; start<size; start+=chunk)); do
    end=$((start + chunk - 1))
    if (( end >= size )); then end=$((size - 1)); fi
    length=$((end - start + 1))
    part="$parts/$start"
    if (( start > 0 )); then args+=(--next); fi
    args+=("${curl_args[@]}" --range "$start-$end" --max-filesize "$length" --output "$part" "$url")
    files+=("$part")
  done
  curl --parallel --parallel-immediate --parallel-max 6 --fail-early "${args[@]}" || return 1
  cat "${files[@]}" > "$partial"
}

for url in "$@"; do
  rm -f "$partial"
  printf 'Downloading pinned archive from %s\n' "$url"
  if download "$url"; then
    actual="$(sha256sum "$partial")"
    if [[ "${actual%% *}" == "$expected_sha256" ]]; then
      printf 'Verified SHA256: %s\n' "$expected_sha256"
      mv "$partial" "$destination"
      exit 0
    fi
    printf 'Pinned SHA256 mismatch; rejecting %s\n' "$url" >&2
  else
    printf 'Archive download failed: %s\n' "$url" >&2
  fi
done
printf 'No source delivered the pinned archive\n' >&2
exit 1
