# Tauri startup investigation

## Goal
Reproduce the reported startup failure, identify the root cause across the launcher, Vite, Tauri, and Go backend, and verify the diagnosis against both development and release workflows.

## Phases
- [complete] Phase 1: Capture current state and reproduce startup failure
- [complete] Phase 2: Trace the failing process and runtime dependency chain
- [complete] Phase 3: Validate the development recovery path
- [complete] Phase 4: Verify production executable behavior and document fix scope

## Errors Encountered
| Error | Attempt | Resolution |
|---|---:|---|
| `python` not found for planning session catch-up | 1 | Used current repo state and existing handoff; no retry needed for product diagnosis |
| `node`, `npm`, and `npx` not found in sandboxed PowerShell | 1 | Normal-permission probe confirmed Node 14.21.3; initial absence was sandbox access behavior |
| Vite: `Unexpected token '??='` | 1 | Confirmed Node 14.21.3 is unsupported; process-local Node 22.18.0 starts Vite and Tauri successfully |
| Go backend: port 9527 already in use | 1 | Identified PID 21964 (`main`) and the backend probe/bind implementation bug |
| Release executable exits immediately | 1 | Exit code 101 confirms release setup failure; staged resource paths do not match Rust lookups |
