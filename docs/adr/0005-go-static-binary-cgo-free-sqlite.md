# 0005. Go static binary with cgo-free SQLite

Date: 2026-12-08
Status: Accepted

## Context

The capture hook runs on every tool call of every agent session. A Python hook of a comparable tool (memory-stale) measures about 1.1 s per prompt. The target is p95 below 20 ms. The tool must cross-compile for Linux, Windows and macOS without a C toolchain.

## Decision

Core, hooks and adapters are written in Go and ship as one static binary. SQLite is `modernc.org/sqlite` (pure Go, no cgo) in WAL mode.

## Consequences

`CGO_ENABLED=0 go build` works for every target; CI builds `GOOS=linux|windows|darwin` for amd64 and arm64. Milestone 1 measured the hook at p95 2.1–3.2 ms (see `docs/briefs/report.md`), so the SQLite driver linked into the same binary does not need a separate hook binary.
