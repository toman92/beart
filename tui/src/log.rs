use std::fs::{File, OpenOptions};
use std::io::Write;
use std::sync::{Mutex, OnceLock};

static LOG_FILE: OnceLock<Mutex<Option<File>>> = OnceLock::new();

/// Initialize file logging when `BEART_TUI_LOG` is set. Safe to call multiple times.
pub fn init() {
    let _ = LOG_FILE.get_or_init(|| {
        let file = std::env::var("BEART_TUI_LOG").ok().and_then(|path| {
            match OpenOptions::new().create(true).append(true).open(&path) {
                Ok(f) => {
                    #[cfg(unix)]
                    {
                        use std::os::unix::fs::PermissionsExt;
                        let _ =
                            std::fs::set_permissions(&path, std::fs::Permissions::from_mode(0o600));
                    }
                    eprintln!("[beart-tui] logging to {path}");
                    Some(f)
                }
                Err(e) => {
                    eprintln!("[beart-tui] warning: cannot open BEART_TUI_LOG {path:?}: {e}");
                    None
                }
            }
        });
        Mutex::new(file)
    });
}

pub fn info(msg: impl AsRef<str>) {
    write("INFO", msg);
}

pub fn warn(msg: impl AsRef<str>) {
    write("WARN", msg);
}

pub fn error(msg: impl AsRef<str>) {
    write("ERROR", msg);
}

fn write(level: &str, msg: impl AsRef<str>) {
    let Some(mutex) = LOG_FILE.get() else {
        return;
    };
    let Ok(mut guard) = mutex.lock() else {
        return;
    };
    let Some(file) = guard.as_mut() else {
        return;
    };
    let line = format!("[beart-tui] {level} {}\n", msg.as_ref());
    let _ = file.write_all(line.as_bytes());
    let _ = file.flush();
}
