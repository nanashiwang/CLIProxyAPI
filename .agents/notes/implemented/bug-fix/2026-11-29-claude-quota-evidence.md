# Agent Note: Preserve verified Claude quota during usage throttling

Status: implemented

## Problem

A shared outage of the Claude OAuth usage endpoint excluded all four credentials during 113 Opus requests. A refresh grant on one account also reported a hold. A historical candidate error attached to each dispatch failure obscured the immediate exclusions.

## Decision

An HTTP 429 from a Claude usage query preserves admission only after successful verification. Every known window must still be fresh and below its sampled stop threshold. A failed query records its status and retains the existing broker cooldown. Repeated 429s cannot extend any observation or clear another failed check. The existing management state stays ready only while the quota guard admits the credential.

Successful generation attempts with matching credential and registration can merge the provider's explicit short and weekly utilization and reset headers into previously verified windows. Each update uses the isolated attempt start, validates the reset and fraction, and leaves omitted windows and the last full-read time intact. Active and passive updates respect each window's timestamp. Regular full checks still discover scoped limits. Token counts, failed inference and generic success without measurements supply no fresh quota.

A structured Claude OAuth invalid grant with an account hold follows terminal renewal handling and rejects the active token even before its expiry. Other invalid grants retain their existing recovery behavior. Single-provider, mixed-provider and selector failure paths log counts for the request-scoped Claude candidates. Historical upstream errors remain available through the existing error contract.

## Alternatives considered

Slower polling retains the immediate outage on the first failure. Ignoring stale windows risks exhausting reserves. Replacing a whole snapshot with generation headers loses Opus-specific windows. Classifying every invalid grant as terminal prevents recovery from transient grants.

## Consequences

Headerless or idle accounts can still go stale during persistent usage throttling. This preserves reserve protection. Large or concurrent generations can still overshoot between observations. Hold recovery requires remediation and working credentials.

This partially supersedes [failed-read protection](2026-11-11-quota-guard-freshness.md) for Claude usage 429 only. [Adaptive recovery](2026-11-12-adaptive-quota-recovery.md) owns retry escalation. [Linear polling](../feature/2026-11-12-linear-quota-polling.md) owns window age and sampling.
