# 0030. A claim's completeness covers the events captured before its `remember`

Date: 2026-12-08
Status: Accepted

Amends [0024](0024-verification-at-read-time.md).

## Context

A claim took the session's `read_set_incomplete` when it was written. `remember` first ingests the spool inline, which also picks up calls captured after `remember` started, such as a tool call running in parallel. An unknown read that happened after the claim then made the claim incomplete, and a session that was ever incomplete could never write a valid claim again.

## Decision

- At `remember`, the claim is incomplete when any event of the session captured before `remember`'s PreToolUse has an `incomplete_reason` ([0025](0025-incompleteness-reason-per-event.md)). Capture order is `captured_at_ns`, the order the hook spooled the events. The result is stored on the claim; `recall` uses the claim's value.
- A `recall` that serves an unverifiable claim records `recall served an unverifiable claim` on its own PreToolUse event, so claims written after it inherit the incompleteness.

## Consequences

- An unknown read before `remember` keeps the claim from ever being `valid`; one after it has no effect. Both are adversarial-gate tests, with mutations of the capture-order bound and of the session-level flag caught.
- The session flag still summarizes the whole session for statistics.
