# Tauri startup investigation

## Goal
Make the production build include and locate the Go backend correctly, prevent the release executable from exiting immediately, and verify both development and packaged startup workflows.

## Phases
- [complete] Phase 1: Capture current state and reproduce startup failure
- [complete] Phase 2: Trace the failing process and runtime dependency chain
- [complete] Phase 3: Validate the development recovery path
- [complete] Phase 4: Verify production executable behavior and document fix scope
- [complete] Phase 5: Fix production resource paths and backend listener ownership
- [complete] Phase 6: Align build commands with the expected Tauri output
- [complete] Phase 7: Build and launch the release artifact end to end

## Errors Encountered
| Error | Attempt | Resolution |
|---|---:|---|
| `python` not found for planning session catch-up | 1 | Used current repo state and existing handoff; no retry needed for product diagnosis |
| `node`, `npm`, and `npx` not found in sandboxed PowerShell | 1 | Normal-permission probe confirmed Node 14.21.3; initial absence was sandbox access behavior |
| Vite: `Unexpected token '??='` | 1 | Confirmed Node 14.21.3 is unsupported; process-local Node 22.18.0 starts Vite and Tauri successfully |
| Go backend: port 9527 already in use | 1 | Identified PID 21964 (`main`) and the backend probe/bind implementation bug |
| Release executable exits immediately | 1 | Exit code 101 confirms release setup failure; staged resource paths do not match Rust lookups |
| `gofmt` paths not found from backend workdir | 1 | Retry with paths relative to the actual workdir |
| Go default build cache access denied by sandbox | 1 | Use a project-local `GOCACHE` for tests |
| `cargo fmt` unavailable because rustfmt is not installed | 1 | Rust code is manually formatted; `cargo check` passed |
| First release HTTP check ran after launcher shell ended and backend child was reclaimed | 1 | Re-run the release app in a persistent foreground session, then probe while that session remains alive |
