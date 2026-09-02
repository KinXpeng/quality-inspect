# Progress

## 2026-09-02
- Started a fresh end-to-end startup investigation after the user reported the project still does not start.
- Created persistent diagnostic notes before reproducing the issue.
- Captured the dirty worktree without reverting user migration work.
- Environment probe found that Node/npm/npx are unavailable from the active PowerShell `PATH`; Rust and Go are available.
- Planning skill catch-up script could not run because `python` is also unavailable; continued using the existing handoff and live repository state.
- Checked Node resolution and found the configured Node path is present in `PATH` but inaccessible to the sandbox, so elevated reproduction is required to distinguish environment isolation from a real setup problem.
- Reproduced startup under normal permissions. Vite failed on `Unexpected token '??='` with Node 14.21.3, while the backend failed to bind occupied port 9527.
- Confirmed installed NVM versions include Node 22.18.0; the machine currently selects Node 14.21.3.
- Stopped the failed Tauri dev attempt cleanly after capturing logs.
- Traced backend startup and identified a mismatched probe/bind address plus release-before-bind race in port selection.
- Confirmed the frontend has fallback scanning, but the Vite proxy and Tauri/Go port-file locations are not consistently aligned.
- Ran the full dev command with a process-local Node 22 PATH. Vite and the Tauri executable started successfully; the backend port collision remains.
- Observed an active webview-to-Vite connection and identified PID 21964 as the 9527 listener.
- Verified the full development HTTP chain with proxy bypass: frontend 200, proxied API 200, direct API 200.
- Stopped the Node 22 development validation session; Ctrl+C produced the expected Windows control-C exit code from the Tauri child.
- Inspected release artifacts and found that bundled resource locations do not match the paths used by `src-tauri/src/main.rs`.
- Ran the existing release executable and captured exit code 101, validating the silent release startup failure.
- Completed diagnosis without changing application source beyond the earlier migration work already present in the worktree.
