# Agent Note: Verify archived build inputs and publish personal containers

Status: implemented

## Problem

The FreeBSD amd64 job fails while downloading its pinned 14.3 sysroot, blocking the entire personal release despite successful Linux builds. Quiet wget output hides the transport failure. The inherited DockerHub workflow targets the upstream namespace and is not dispatched by the personal tag workflow, so a successful binary release does not deliver a personal container.

## Decision

Keep the 14.3 baseline and pinned SHA256. Download the official archive in bounded HTTPS ranges and verify its pinned digest before extraction. The original Princeton fallback was retired in December after the mirror removed 14.3. Publish repository-owned GHCR containers from the same release tag after all binary release gates succeed, using the existing Dockerfile and native amd64/arm64 runners. A manual run accepts an existing published release tag, resolves its exact Git commit and rebuilds that source with the corrected workflow. This allows delivery fixes without changing an already published tag. Container smoke tests run with the runner UID/GID in their mounted temporary working directory, so cleanup can remove all test data. Serialize container publication and update latest only for GitHub's current public release.

The container source job fetches the authoritative remote release tag into a separate `refs/cpa/release-source` ref with automatic tag following disabled. Actions checkout can synthesize a lightweight local tag for an annotated remote tag, so fetching into the same tag name fails even when both identify the same commit. The separate ref preserves the local tag and still verifies the peeled commit against the published Release.

The FreeBSD prerequisite step reuses available unversioned or versioned LLVM executables, publishing versioned-tool shims through GITHUB_PATH. Only missing tools require apt; repeated Ubuntu DNS failures must not force downloads of redundant meta-packages. Both the release and standalone verification workflows share the same prerequisite script. The sysroot digest and all-platform publication gates remain unchanged.

Deployment bundles receive the previous published stable release as an explicit ancestor base. An unfinished intermediate tag must not hide application changes from the next deployment patch. The builder verifies ancestry and still supports the historical automatic base for standalone callers.

Darwin archives use macOS Intel runners. Generic source verification uses Ubuntu, matching the upstream PR workflow and release management smoke gate, so a scarce macOS runner does not prevent Linux/Windows jobs from starting. Darwin-specific power/renewal runtime tests remain covered by the local Darwin suite. Apple clang and the SDK retain CGO for both Darwin targets; Go supplies the target architecture flags and lipo verifies the exact resulting architecture before packaging. Hosted macOS arm64 capacity constraints repeatedly leave jobs unacquired and cancelled, so publication does not depend on that runner pool. Native Linux arm64 container verification remains unchanged.

Final checksums are generated from the current Release archives and compared with GitHub asset digests before publication. Workflow reruns can retain different artifacts with the same archive name, so merging workflow artifacts is not authoritative for Release bytes. Missing digests, missing/extra archives, duplicate entries and stale attempt hashes fail verification. Corrections to a published checksum file retain the already verified binary bytes and tag; delivery-only repairs can use the existing `[skip release]` mechanism.

## Alternatives considered

- Merging workflow artifacts avoids another Release download, but duplicate names across rerun attempts can select old build timestamps and produce a checksum for different bytes. Current Release downloads plus digest validation are authoritative.
- Retrying the macOS arm64 queue preserves native compilation but repeatedly fails before a runner is acquired. Intel macOS with the Apple SDK builds both architectures without removing CGO; archive architecture checks prevent a host-architecture packaging mistake. Native arm64 runtime testing remains covered locally, while the complete generic CI suite executes natively on Linux.
- Force-replacing the local tag would avoid the conflict, but an isolated fetch ref leaves checkout metadata intact and keeps the release source verification explicit.
- Skipping FreeBSD or publishing the incomplete draft bypasses the existing release completeness gate; rejected. Repeating unconditional apt installs does not address persistent mirror DNS failures when the actual compiler and linker already exist.
- The official HTTP archive is also unreachable from the GitHub runner and offers no availability improvement; preserve HTTPS-only downloads.
- Upgrading the sysroot changes the compatibility baseline without need; retain the pinned archive.
- Using the upstream DockerHub namespace requires unrelated credentials and risks publishing to another owner; use GHCR with the repository token.
- Migrating production from systemd to Docker exceeds artifact delivery; preserve binary assets and leave deployment to the operator.

## Testing

Four local download regression tests pass, including primary failure, fallback success, corrupt bodies, complete failure and stale-file cleanup. Shell syntax and actionlint pass. The server builds and the management API smoke suite passes. GitHub FreeBSD verification run 39060235999 downloads the Princeton copy, verifies the original SHA256 and successfully compiles the CGO binary after the official source times out. The .59 release passes all ten binary targets and publishes its checksums and deployment bundle. Both container architectures pass version and management assertions; their first delivery attempt exposes root-owned temporary data cleanup and is correctly rejected. The corrected workflow uses the runner UID/GID. Container run 39061682934 passes both architectures, their management tests and cleanup, then publishes the multi-platform manifest. Anonymous registry verification returns both Linux architectures and digest `sha256:1dbfcde56944cf4275a8d790a30fc768933e2274fba29bc0ebb9c69ba7596b1c`. The Linux amd64 release archive and deployment ZIP also match their published checksums. Production rollout and live Claude-provider acceptance remain operator-owned and unperformed.

Local Darwin arm64 native and amd64 CGO cross-builds pass lipo architecture assertions; the native management smoke suite and full Go tests pass. The release job applies the same architecture assertion to its Intel-hosted arm64 build. GitHub run annotations identify capacity constraints and unacquired macOS arm64 runners, rather than a compiler failure.

Four checksum regression tests cover current archives, stale attempt hashes, missing/extra/duplicate entries, absent digests and empty releases. The verifier also accepts the corrected .70 checksum file against the published asset metadata.

## Consequences

The official archive is a single-location service. Every HTTPS source is authenticated by a fixed in-repository digest, never by a checksum dynamically trusted from the same download. The Princeton mirror has pruned 14.3. Two December release attempts exhausted the three-minute timeout with only 11 MB of the 210 MB sysroot. The official server supports byte ranges. Bounded parallel 4 MiB transfers fit the existing build window and only the full pinned SHA-256 can admit the joined archive. Real HTTPS fixture tests cover out-of-order independent parts, a short final range and corrupt content. Network outages can still prevent release. GHCR package visibility is verified separately from build success. Containers do not imply a production rollout or live Claude acceptance.

## Related-note audit

The capability-review process note supplies the documentation contract; no existing release/download note owns this decision. The Claude capability note concerns runtime behavior and remains independent.

A local Git fixture reproduces the annotated-remote/lightweight-local tag conflict and verifies that the isolated fetch resolves the release commit without modifying the local tag.
