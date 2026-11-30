# Agent Note: November 29 upstream compatibility

Status: implemented

## Problem

The November 29 upstream releases add scoped prompt previews and provider attribution to usage diagnostics. CPA uses distinct configuration, account identity and storage models.

## Decision

The authenticated preview and final payload pipeline share the same Go matcher. An ordered first match edits the leading system text, including an empty replacement. Account brand choices use bundled assets and persist on the credential. The dashboard collects provider names after request filters and resolves the current account icon at read time.

## Alternatives considered

Copying the Rust store migration or Vue components would introduce upstream schemas that CPA does not use. Browser regex evaluation differs from the execution engine.

## Consequences

Unknown providers and historical records can lack icons. Historical provider names follow recorded traffic even after an account is rebranded. The editor keeps its sample ephemeral and uses the ordinary configuration save and reload flow.

## Verification

Regression coverage includes filtered aggregation, regex captures, deletion, provider scope, configuration cloning, YAML round trips and missing reasoning effort. Local browser verification exercises an authenticated preview and configuration save. The upstream monitor scheduling note owns the daily window independently.
