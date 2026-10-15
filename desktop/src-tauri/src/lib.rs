use std::collections::HashMap;
use std::sync::Arc;

use serde_json::{json, Value};
use tauri::{Manager, State};
use tauri_plugin_shell::process::{CommandChild, CommandEvent};
use tauri_plugin_shell::ShellExt;
use tokio::sync::{oneshot, Mutex};

struct Sidecar {
    stdin: Mutex<CommandChild>,
    pending: Mutex<HashMap<String, oneshot::Sender<Value>>>,
}

fn internal_error(message: impl Into<String>) -> Value {
    json!({ "code": "internal", "message": message.into() })
}

#[tauri::command]
async fn rpc(
    state: State<'_, Arc<Sidecar>>,
    id: String,
    method: String,
    params: Value,
) -> Result<Value, Value> {
    let (tx, rx) = oneshot::channel();
    state.pending.lock().await.insert(id.clone(), tx);

    let line = json!({ "id": id, "method": method, "params": params }).to_string() + "\n";

    {
        let mut stdin = state.stdin.lock().await;
        if let Err(err) = stdin.write(line.as_bytes()) {
            state.pending.lock().await.remove(&id);
            return Err(internal_error(format!(
                "could not reach the database engine: {err}"
            )));
        }
    }

    match rx.await {
        Ok(response) => {
            if let Some(error) = response.get("error") {
                Err(error.clone())
            } else {
                Ok(response.get("result").cloned().unwrap_or(Value::Null))
            }
        }
        Err(_) => Err(internal_error("the database engine stopped responding")),
    }
}

async fn deliver(sidecar: &Sidecar, line: &str) {
    let line = line.trim();
    if line.is_empty() {
        return;
    }

    let response: Value = match serde_json::from_str(line) {
        Ok(value) => value,
        Err(err) => {
            eprintln!("[core] unparsable response: {err}: {line}");
            return;
        }
    };

    let id = match response.get("id").and_then(Value::as_str) {
        Some(id) => id.to_string(),
        None => {
            eprintln!("[core] response without an id: {line}");
            return;
        }
    };

    if let Some(tx) = sidecar.pending.lock().await.remove(&id) {
        let _ = tx.send(response);
    }
}

async fn fail_all_pending(sidecar: &Sidecar) {
    sidecar.pending.lock().await.clear();
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_shell::init())
        .plugin(tauri_plugin_opener::init())
        // Updater needs process for relaunch after install; both are desktop-only.
        .plugin(tauri_plugin_updater::Builder::new().build())
        .plugin(tauri_plugin_process::init())
        .setup(|app| {
            // Forwarded, not baked in: QUERYFLOW_SUPABASE_URL and
            // QUERYFLOW_SUPABASE_ANON_KEY have no safe hardcoded default the
            // way the cloud URL does (see account.BaseURL in core), and this
            // only reaches the sidecar if the process that launched the app
            // already had them set — true for `tauri:dev` from a shell with
            // them exported, not yet true for a double-clicked packaged app,
            // which inherits no shell environment at all. Packaging still
            // needs its own answer (e.g. a build-time substitution into
            // tauri.conf.json, or a bundled config file — the anon key is
            // meant to be public, so there's no secret-handling problem,
            // just a "how does it get onto disk" one).
            let mut sidecar_cmd = app.shell().sidecar("queryflow-core")?;
            for key in ["QUERYFLOW_CLOUD_URL", "QUERYFLOW_SUPABASE_URL", "QUERYFLOW_SUPABASE_ANON_KEY"] {
                if let Ok(value) = std::env::var(key) {
                    sidecar_cmd = sidecar_cmd.env(key, value);
                }
            }
            let (mut events, child) = sidecar_cmd.spawn()?;

            let sidecar = Arc::new(Sidecar {
                stdin: Mutex::new(child),
                pending: Mutex::new(HashMap::new()),
            });

            app.manage(sidecar.clone());

            tauri::async_runtime::spawn(async move {
                let mut buffer = String::new();

                while let Some(event) = events.recv().await {
                    match event {
                        CommandEvent::Stdout(bytes) => {
                            buffer.push_str(&String::from_utf8_lossy(&bytes));

                            while let Some(newline) = buffer.find('\n') {
                                let line: String = buffer.drain(..=newline).collect();
                                deliver(&sidecar, &line).await;
                            }
                        }
                        CommandEvent::Stderr(bytes) => {
                            eprint!("[core] {}", String::from_utf8_lossy(&bytes));
                        }
                        CommandEvent::Terminated(payload) => {
                            eprintln!("[core] sidecar exited: {payload:?}");
                            fail_all_pending(&sidecar).await;
                            break;
                        }
                        CommandEvent::Error(err) => {
                            eprintln!("[core] sidecar error: {err}");
                            fail_all_pending(&sidecar).await;
                            break;
                        }
                        _ => {}
                    }
                }

                if !buffer.trim().is_empty() {
                    deliver(&sidecar, &buffer).await;
                }
            });

            Ok(())
        })
        .invoke_handler(tauri::generate_handler![rpc])
        .run(tauri::generate_context!())
        .expect("error while running tauri application");
}
