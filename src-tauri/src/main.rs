#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

use std::{env, fs, path::PathBuf, process::{Child, Command, Stdio}, sync::Mutex, thread, time::{Duration, Instant}};
use url::Url;
use tauri::{AppHandle, Manager, State, Window};
use tauri_plugin_dialog::DialogExt;

struct Backend(Mutex<Option<Child>>);

fn backend_path(app: &AppHandle) -> PathBuf {
    if cfg!(debug_assertions) {
        let mut path = PathBuf::from(env!("CARGO_MANIFEST_DIR"));
        path.push("..");
        path.push("dist-backend");
        path.push(if cfg!(target_os = "windows") { "qcheck-server.exe" } else { "qcheck-server" });
        path
    } else {
        let mut path = app.path().resource_dir().expect("resource directory unavailable");
        path.push("_up_");
        path.push("dist-backend");
        path.push(if cfg!(target_os = "windows") { "qcheck-server.exe" } else { "qcheck-server" });
        path
    }
}

fn data_dir(app: &AppHandle) -> PathBuf {
    app.path().app_data_dir().expect("app data directory unavailable")
}

fn backend_port(app: &AppHandle) -> Option<u16> {
    let path = data_dir(app).join(".backend-port");
    fs::read_to_string(path).ok()?.trim().parse().ok()
}

fn wait_for_backend(app: &AppHandle) -> Result<u16, String> {
    let deadline = Instant::now() + Duration::from_secs(30);
    loop {
        if let Some(port) = backend_port(app) {
            return Ok(port);
        }
        if Instant::now() >= deadline {
            return Err("后端启动超时：未找到端口文件".to_string());
        }
        thread::sleep(Duration::from_millis(250));
    }
}

fn start_backend(app: &AppHandle) -> Result<Child, String> {
    let executable = backend_path(app);
    if !executable.exists() {
        return Err(format!("后端可执行文件不存在：{}", executable.display()));
    }

    let frontend_dir = if cfg!(debug_assertions) {
        PathBuf::from(env!("CARGO_MANIFEST_DIR")).join("..").join("frontend").join("dist")
    } else {
        app.path()
            .resource_dir()
            .map_err(|e| e.to_string())?
            .join("_up_")
            .join("frontend")
            .join("dist")
    };
    let data_dir = data_dir(app);
    fs::create_dir_all(&data_dir).map_err(|e| e.to_string())?;
    let _ = fs::remove_file(data_dir.join(".backend-port"));

    Command::new(executable)
        .args(["-port", "9527", "-serve", "-frontend-dir"])
        .arg(frontend_dir)
        .env("QUALITY_INSPECT_DATA_DIR", data_dir)
        .stdin(Stdio::null())
        .stdout(Stdio::inherit())
        .stderr(Stdio::inherit())
        .spawn()
        .map_err(|e| format!("无法启动后端：{e}"))
}

#[tauri::command]
async fn select_directory(app: AppHandle) -> Result<Option<String>, String> {
    app.dialog().file().blocking_pick_folder().map(|p| Ok(p.to_string())).transpose()
}

#[tauri::command]
fn get_app_version() -> &'static str {
    env!("CARGO_PKG_VERSION")
}

#[tauri::command]
fn get_platform() -> &'static str {
    if cfg!(target_os = "windows") { "win32" } else if cfg!(target_os = "macos") { "darwin" } else { "linux" }
}

#[tauri::command]
fn get_backend_port(app: AppHandle) -> Option<u16> {
    backend_port(&app)
}

#[tauri::command]
async fn minimize_window(window: Window<tauri::Wry>) -> Result<(), String> {
    window.minimize().map_err(|e| e.to_string())
}

#[tauri::command]
async fn close_window(window: Window<tauri::Wry>, state: State<'_, Backend>) -> Result<(), String> {
    if let Ok(mut child) = state.0.lock() {
        if let Some(mut process) = child.take() { let _ = process.kill(); }
    }
    window.close().map_err(|e| e.to_string())
}

#[tauri::command]
async fn is_maximized(window: Window<tauri::Wry>) -> Result<bool, String> {
    window.is_maximized().map_err(|e| e.to_string())
}

#[tauri::command]
async fn toggle_maximize(window: Window<tauri::Wry>) -> Result<(), String> {
    if window.is_maximized().unwrap_or(false) {
        window.unmaximize().map_err(|e| e.to_string())
    } else {
        window.maximize().map_err(|e| e.to_string())
    }
}

fn main() {
    tauri::Builder::default()
        .plugin(tauri_plugin_dialog::init())
        .manage(Backend(Mutex::new(None)))
        .invoke_handler(tauri::generate_handler![select_directory, get_app_version, get_platform, get_backend_port, minimize_window, close_window, is_maximized, toggle_maximize])
        .setup(|app| {
            if !cfg!(debug_assertions) {
                let child = start_backend(&app.handle()).map_err(std::io::Error::other)?;
                *app.state::<Backend>().0.lock().unwrap() = Some(child);
                let port = wait_for_backend(&app.handle()).map_err(std::io::Error::other)?;
                let window = app.get_webview_window("main").ok_or_else(|| std::io::Error::other("main window unavailable"))?;
                let url = Url::parse(&format!("http://127.0.0.1:{port}")).map_err(std::io::Error::other)?;
                window.navigate(url).map_err(std::io::Error::other)?;
            }
            Ok(())
        })
        .run(tauri::generate_context!())
        .expect("error while running Quality Inspect");
}
