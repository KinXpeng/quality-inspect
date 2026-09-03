#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

use std::{fs, path::PathBuf, process::{Child, Command, Stdio}, sync::Mutex};
use tauri::{AppHandle, Manager};

struct Backend(Mutex<Option<Child>>);

fn stop_backend(app: &AppHandle) {
    if let Ok(mut child) = app.state::<Backend>().0.lock() {
        if let Some(mut process) = child.take() {
            let _ = process.kill();
        }
    }
}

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

    let mut command = Command::new(executable);
    command
        .args(["-port", "9527", "-serve", "-frontend-dir"])
        .arg(frontend_dir)
        .env("QUALITY_INSPECT_DATA_DIR", data_dir)
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null());

    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        command.creation_flags(0x0800_0000);
    }

    command
        .spawn()
        .map_err(|e| format!("无法启动后端：{e}"))
}

fn main() {
    tauri::Builder::default()
        .plugin(tauri_plugin_dialog::init())
        .manage(Backend(Mutex::new(None)))
        .setup(|app| {
            if !cfg!(debug_assertions) {
                let child = start_backend(&app.handle()).map_err(std::io::Error::other)?;
                *app.state::<Backend>().0.lock().unwrap() = Some(child);
            }
            Ok(())
        })
        .on_window_event(|window, event| {
            if matches!(
                event,
                tauri::WindowEvent::CloseRequested { .. } | tauri::WindowEvent::Destroyed
            ) {
                stop_backend(&window.app_handle());
            }
        })
        .run(tauri::generate_context!())
        .expect("error while running Quality Inspect");
}
