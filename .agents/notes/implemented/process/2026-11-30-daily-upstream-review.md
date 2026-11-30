# Agent Note: Daily codex-proxy-rs review window

Status: implemented

## Problem

The weekly review delays actionable updates. The historical comparison also includes changes that predate yesterday.

## Decision

Actions collects default-branch commits by committer date and formal releases by publication date for the previous Shanghai calendar day. The 10:50 review uses the 10:43 report or reads GitHub directly if the report is delayed. Feature and repository baselines provide context for adaptation decisions.

## Alternatives considered

Increasing the schedule frequency alone repeats the cumulative comparison every day. A rolling 24-hour window shifts with Actions queue delays.

## Consequences

The date window is stable across delays within a day. Paging through releases also covers older tags published yesterday. A late push of an older commit may appear only in the cumulative comparison.

## Verification

The monitor regression suite checks Shanghai midnight boundaries, paginated commits and releases, and the daily schedule. The existing [transport note](../feature/2026-11-17-upstream-health-transport.md) covers transient API failures.
