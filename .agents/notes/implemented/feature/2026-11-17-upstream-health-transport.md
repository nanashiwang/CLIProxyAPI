# Agent Note: Usage health and provider transport evidence

Status: implemented

## Problem

The usage dashboard mixes caller cancellation with service failure. Codex transport selection uses a fixed size threshold and ignores explicit no-more-retry advice. The upstream monitor aborts immediately on transient GitHub failures.

## Decision

Extend existing Go/React statistics with optional service-health counters and rates, preserving legacy totals and billing. Persist allowlisted failure evidence; old records with insufficient evidence remain unknown. Count retained usage records, never infer final request outcomes from intermediate diagnostic attempts. Use each upstream connection's advertised size limit, retain conservative continuation replay fences and reject oversized warmup. Honor structured NO_MORE_RETRY without relaxing account permissions, leases or replay rules. Retry transient read-only GitHub failures at most three times.

An upstream 1009 can arrive between Go WebSocket write fragments. The reader attaches it to the active turn before acknowledging the close, and any response text closes that turn’s recovery window. Stream setup resolves an eligible rejection before exposing headers. HTTP handles the fallback and owns its usage record. Lease-bound and active duplex attempts retain the upstream rejection because closing their socket also ends ownership or interrupts independent client input.

Responses forwards repeated `x-codex-exclude` values. Account and model overrides apply before checking the handshake profile. An independent turn can redial. An incremental turn with changed exclusions needs a full replay and does not evict the original socket.

A stream error and a session disconnect can report the same upstream 429 after output has reached the client. Both use the downstream writer’s existing close ownership. Handler cleanup waits for the subscriber to finish its terminal frame and only interrupts that write on downstream cancellation. An unconditional socket close during cleanup can truncate the winning write and leave the client with EOF. A client can also receive the previous data frame before its write returns. A terminal application error now waits up to 100 ms for that write slot before closing a stuck socket. Keepalive treats an owned terminal close as normal shutdown. A pipe regression delivers response.created to the peer, pauses its writer and checks that 429 follows it.

The Responses handler snapshots the authenticated caller scope at upgrade and replaces it on successful per-turn authentication. Home can still update the usage principal. Request metadata and interceptor hooks both read the same captured scope, including an explicitly empty scope. This adapts router-for-me/CLIProxyAPI commit c023f9f50 to the existing execution metadata contract.

## Alternatives considered

Replacing totals changes historical reports and billing interpretation. Inferring cancellation from running diagnostic snapshots misclassifies observations captured before completion. Copying Rust storage or scheduling would duplicate CPA ownership. Keeping a fixed size boundary cannot use larger upstream connections. Unbounded monitoring retries hide outages. Retrying after a TCP reset or the first metadata frame risks duplicate generation. Comparing the first exclusion value would silently retain stale response fields when later values change.

## Validation

Passed outcome/persistence/dashboard tests; advertised limit, UTF-8 boundary, invalid/redial limit, HTTP fallback and continuation integration tests; no-more-retry terminal conversion, local/Home refresh, alias and bootstrap tests. Full Go suite, binary build and real management smoke passed. Targeted race tests and 19 offline monitor tests passed. Paired React verification and desktop/mobile local usage-route browser checks passed. Release assets are verified separately during publishing.

The upload and handshake regressions pass in the non-streaming, buffered and unbuffered executor entry points. The partial-upload test waits for the peer’s close acknowledgement between fragments. Wire tests check the count of HTTP attempts, repeated header values, operator precedence and socket reuse. Targeted race tests pass across three runs.

The terminal-frame regression uses an unread in-memory pipe to hold the disconnect writer while the handler exits. The previous cleanup produces EOF in this ordering. Reading the pipe releases the final 429 frame.

## Consequences

Older backend responses lack new fields, so the frontend must retain legacy presentation. Missing handshake limits provide no size evidence. No change permits replay after delivery or across an unauthorized account boundary.

## Related-note audit

The existing [stream-truncated-no-replay note](../bug-fix/2026-11-08-stream-truncated-no-replay.md) remains authoritative for replay. The October usage/diagnostic notes retain accounting and snapshot boundaries. This adds health evidence and transport negotiation without superseding those decisions.

Error origin is an independent stored dimension. A recorded upstream rejection, a typed transport failure, or an explicit local failure supplies evidence. A synthesized HTTP status alone cannot distinguish a proxy rejection from an upstream one. Unknown historical failures are filterable. OAuth replay cleanup examines the whole input for references before discarding optional inline text IDs.

A failed attempt can carry the upstream Retry-After header as whole seconds. HTTP dates are relative to the response observation time. The reporter clears the previous attempt and checks the status before attaching this observation. The same nullable field survives record export, import, list and detail. Tests cover missing, malformed, zero, date and superseded values.

## December 2 upstream integration

A failed AI Studio relay may already have supplied usage and a response model. Account for the recorded data once even on cancellation. Kimi Responses treats clean EOF without a terminal event as a truncated stream, and accepts a terminal event observed before the tool payload bridge reformats it. A scheduler can explicitly stop a request with its own status and retry hint. Terminal overload on a WebSocket has a distinct close code. The local disconnect writer keeps ownership until it finishes.

Codex SSE continuation reuses the selected credential's socket only for an authenticated caller and explicit session. Reserving an idle socket after credential selection preserves account-pool and lease enforcement. The key includes the caller, account scope, model, credential and request headers. A completed upstream response with known output can be continued only when the next final payload matches its prefix, properties and socket. The pool is bounded and expires idle sockets after one minute. A full or busy pool falls back to HTTP. Wire tests compare the actual upstream frames and exercise cross-caller and new-connection isolation.
