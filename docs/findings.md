# Findings

## Known context
- Earlier checks found an IPv4/IPv6 mismatch around Vite and changed the dev URL to `127.0.0.1`.
- Earlier isolated checks reported that Vite, the Go API, `npm run build`, and `cargo check` could pass.
- A prior bundle attempt reached WiX download and timed out; that is a packaging/network failure, not yet proof of the current startup symptom.

## Current reproduction
- In the current PowerShell environment, `cargo`, `rustc`, and `go` resolve, but `node`, `npm`, and `npx` do not resolve from `PATH`.
- `package.json` declares Volta Node `24.18.0`, but a Volta declaration does not install Node or inject Volta into `PATH` by itself.
- The current `tauri:dev` script runs `concurrently` and `cargo tauri dev`; Tauri then invokes `npm run dev:frontend` via `beforeDevCommand`, so Node/npm are hard startup prerequisites.
- `scripts/tauri-dev.js` is currently not referenced by any package script, so its Vite wait logic cannot affect normal startup.
- The active `PATH` includes `C:\Program Files\nodejs`, but sandboxed directory access is denied there. The missing Node result may therefore be an execution-sandbox artifact and must be checked outside the sandbox before treating it as the user's root cause.
- Root `node_modules` exists and includes `concurrently`; this is not an uninstalled-dependencies failure at first glance.
- Normal-permission `npm run tauri:dev` reproduced two independent startup blockers:
  - Vite runs under Node `14.21.3` and crashes parsing the modern `??=` operator.
  - The Go backend exits because TCP port `9527` is already occupied.
- Tauri then keeps waiting for `http://127.0.0.1:5173`, which is only the downstream symptom; Vite never successfully binds that port.
- The `volta.node = 24.18.0` declaration is ineffective on this machine because Volta is not installed/resolved and PATH selects the nvm-managed Node 14 installation.
- System NVM has Node 22.18.0 and 18.20.3 installed, but currently selects 14.21.3. Node 22.18.0 is the straightforward available runtime for this project.
- The existing service on 9527 responds successfully to the project's `/api/rules/builtin` endpoint, strongly indicating a previously started Quality Inspect backend rather than an unrelated listener.
- Backend port selection has a correctness bug: `findAvailablePort` probes `127.0.0.1:PORT`, closes that listener, then `http.Server` binds `:PORT`. On Windows those bindings are not equivalent, and releasing before the real bind also creates a TOCTOU race. This explains why probing selected 9527 but `ListenAndServe` immediately reported it occupied.
- Development backend discovery is inconsistent: Go writes `%APPDATA%/QualityInspect/.backend-port`, while Tauri reads its framework app-data directory derived from the bundle identifier. The frontend's broad port scan masks this mismatch in some runs.
- The Vite proxy is fixed to 9527, so automatic backend fallback to 9528+ does not help ordinary browser development and may connect to a stale backend instead.
- With PATH temporarily preferring installed Node 22.18.0, Vite starts, Rust compiles, and `target/debug/quality-inspect.exe` runs successfully.
- The Tauri webview process established a TCP connection to Vite on 127.0.0.1:5173, confirming that the desktop shell reached the frontend dev server.
- Port 9527 is held by PID 21964. The new Go process still exits instead of falling back due to the probe/bind mismatch described above.
- Proxy-bypassed checks under Node 22 returned HTTP 200 for the Vite homepage, Vite `/api` proxy, and direct backend API. Earlier 502 results came from the diagnostic shell's proxy settings, not the application.
- The 9527 owner is a process named `main`, consistent with a compiled child left behind by `go run main.go` on Windows.
- Release resource paths are broken. Tauri staged files under `target/release/_up_/dist-backend/...` and `_up_/frontend/dist/...`, while Rust expects `resource_dir/qcheck-server.exe` and `resource_dir/dist`. Both expected paths are absent.
- Because release builds use the Windows GUI subsystem, setup failure can make the executable exit without a visible console message, matching a 'double-click does nothing' report.
- Launching the existing release executable produced exit code 101, confirming the release startup failure.
- Windows bundle config uses `targets: "all"` while local/CI expectations are NSIS. This unnecessarily invokes WiX/MSI and explains the previously observed WiX download timeout before NSIS packaging completes.

## Implementation decision
- Keep Tauri's existing resource layout and update Rust to the observed stable `_up_/dist-backend` and `_up_/frontend/dist` paths; this is smaller than restructuring all bundle resource mappings.
- Replace probe-then-close with a function that returns the live `net.Listener`, then serve on that listener. This fixes both the address mismatch and the bind race in one place.
- Make root `npm run build` invoke platform-appropriate Tauri bundling. Tauri's `beforeBuildCommand` already owns frontend and backend compilation, so no duplicate build orchestration is needed.

## Verification after fixes
- `go test ./...` passes, including the occupied-port fallback test.
- `cargo check` passes.
- Root `npm run build` now runs frontend build, backend build, Rust release build, and NSIS packaging successfully.
- The generated installer is `src-tauri/target/release/bundle/nsis/Quality Inspect_1.0.0_x64-setup.exe`.
- The rebuilt raw release executable remained alive after startup and launched `_up_/dist-backend/qcheck-server.exe`; the previous exit-code-101 failure is fixed.
- The first post-launch API probe was invalidated because the short-lived command runner reclaimed the console backend child after its shell exited. The app process remained alive, so a persistent-session launch is required for a valid end-to-end probe.
- A subsequent release launch stayed alive with the packaged backend listening on `127.0.0.1:9527`; both `/` and `/api/rules/builtin` returned HTTP 200.
