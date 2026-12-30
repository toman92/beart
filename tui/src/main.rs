mod app;
mod client;
mod log;
mod proto;
mod ui;

use crate::app::App;
use crate::ui::input::{
    handle_f_leader, handle_f_state_sub, handle_g_leader, handle_key, handle_o_leader, InputResult,
};
use anyhow::{Context, Result};
use crossterm::event::{Event, KeyCode, KeyEventKind, KeyModifiers};
use crossterm::terminal::{
    disable_raw_mode, enable_raw_mode, EnterAlternateScreen, LeaveAlternateScreen,
};
use crossterm::ExecutableCommand;
use ratatui::backend::CrosstermBackend;
use ratatui::Terminal;
use std::io::stdout;
use std::time::{Duration, Instant};

fn main() -> Result<()> {
    log::init();
    log::info("starting beart-tui");

    let remote_env = std::env::var("BEART_REMOTE")
        .ok()
        .map(|s| s.trim().to_string())
        .filter(|s| !s.is_empty());

    let token = if remote_env.is_some() {
        std::env::var("BEART_AGENT_TOKEN")
            .ok()
            .filter(|s| !s.trim().is_empty())
            .or_else(|| {
                std::env::var("BEART_TOKEN")
                    .ok()
                    .filter(|s| !s.trim().is_empty())
            })
            .or_else(|| {
                let config_path = dirs_config_toml();
                std::fs::read_to_string(&config_path)
                    .ok()
                    .and_then(|c| extract_user_token(&c))
            })
            .unwrap_or_else(|| {
                eprintln!(
                    "BEART_REMOTE is set, but no BEART_AGENT_TOKEN, BEART_TOKEN, or user_token in {} was found",
                    dirs_config_toml()
                );
                std::process::exit(1);
            })
    } else {
        std::env::var("BEART_TOKEN")
            .ok()
            .filter(|s| !s.trim().is_empty())
            .or_else(|| {
                std::env::var("BEART_AGENT_TOKEN")
                    .ok()
                    .filter(|s| !s.trim().is_empty())
            })
            .or_else(|| {
                let config_path = dirs_config_toml();
                std::fs::read_to_string(&config_path)
                    .ok()
                    .and_then(|c| extract_user_token(&c))
            })
            .unwrap_or_else(|| {
                eprintln!(
                    "BEART_TOKEN not set and no user_token found in {}",
                    dirs_config_toml()
                );
                std::process::exit(1);
            })
    };

    let target = remote_env.unwrap_or_else(|| {
        std::env::var("BEART_SOCKET_PATH").unwrap_or_else(|_| {
            let runtime_dir = std::env::var("XDG_RUNTIME_DIR").unwrap_or_else(|_| {
                let uid = std::fs::read_to_string("/proc/self/loginuid")
                    .ok()
                    .and_then(|s| s.trim().parse::<u32>().ok())
                    .map(|u| format!("/run/user/{}", u))
                    .unwrap_or_else(|| "/run/user/1000".to_string());
                uid
            });
            format!("{}/local-tracker/core.sock", runtime_dir)
        })
    });

    log::info(format!("connecting to {target}"));
    let beart_client = client::connect(&target, &token)
        .with_context(|| format!("connect to daemon at {}", target))?;
    log::info(format!(
        "connected actor={} protocol={}",
        beart_client.actor.id, beart_client.protocol_version
    ));

    let _subscription = beart_client.subscribe(None)?;
    log::info("subscribed to daemon notifications");

    enable_raw_mode().context("enable raw mode")?;
    stdout()
        .execute(EnterAlternateScreen)
        .context("enter alternate screen")?;

    let mut terminal = Terminal::new(CrosstermBackend::new(stdout())).context("create terminal")?;
    terminal.clear().context("clear terminal")?;

    let mut app = App::new(beart_client, target, token);
    app.refresh();

    let mut last_tick = Instant::now();
    let tick_rate = Duration::from_millis(100);
    let mut g_pending = false;
    let mut f_pending = false;
    let mut f_state_pending = false;
    let mut o_pending = false;
    let result: Result<()> = run_event_loop(
        &mut terminal,
        &mut app,
        &mut g_pending,
        &mut f_pending,
        &mut f_state_pending,
        &mut o_pending,
        &mut last_tick,
        tick_rate,
    );

    disable_raw_mode().context("disable raw mode")?;
    stdout()
        .execute(LeaveAlternateScreen)
        .context("leave alternate screen")?;
    terminal.show_cursor().ok();

    result
}

#[allow(clippy::too_many_arguments)]
fn run_event_loop(
    terminal: &mut Terminal<CrosstermBackend<std::io::Stdout>>,
    app: &mut App,
    g_pending: &mut bool,
    f_pending: &mut bool,
    f_state_pending: &mut bool,
    o_pending: &mut bool,
    last_tick: &mut Instant,
    tick_rate: Duration,
) -> Result<()> {
    loop {
        terminal.draw(|f| {
            crate::ui::render(f, app);
        })?;

        let timeout = tick_rate.saturating_sub(last_tick.elapsed());
        let has_event = crossterm::event::poll(timeout).unwrap_or(false);

        if has_event {
            if let Ok(Event::Key(key)) = crossterm::event::read() {
                if key.kind == KeyEventKind::Press {
                    if *o_pending {
                        *o_pending = false;
                        handle_o_leader(app, key);
                        continue;
                    }
                    if *g_pending {
                        *g_pending = false;
                        handle_g_leader(app, key);
                        continue;
                    }
                    if *f_state_pending {
                        *f_state_pending = false;
                        if handle_f_state_sub(app, key) {
                            continue;
                        }
                        continue;
                    }
                    if *f_pending {
                        *f_pending = false;
                        if handle_f_leader(app, key, f_state_pending) {
                            continue;
                        }
                        continue;
                    }

                    let leaders_active =
                        !app.modal.is_open() && !app.help_open && !app.command_palette.open;

                    if leaders_active
                        && key.code == KeyCode::Char('o')
                        && key.modifiers != KeyModifiers::SHIFT
                    {
                        *o_pending = true;
                        continue;
                    }
                    if leaders_active && key.code == KeyCode::Char('g') {
                        *g_pending = true;
                        continue;
                    }
                    if leaders_active && key.code == KeyCode::Char('f') {
                        *f_pending = true;
                        continue;
                    }
                    if key.modifiers == KeyModifiers::CONTROL && key.code == KeyCode::Char('k') {
                        app.command_palette.open = !app.command_palette.open;
                        if app.command_palette.open {
                            app.command_palette.input = String::new();
                            app.command_palette.cursor = 0;
                            app.command_palette.matches = app.command_palette.build_matches();
                            app.command_palette.selected = 0;
                        }
                        continue;
                    }

                    if handle_key(app, key) == InputResult::Quit {
                        break;
                    }
                }
            }
        } else {
            let _now = Instant::now();
        }

        while let Ok(notif) = app.client.notif_rx.try_recv() {
            app.handle_notification(&notif);
        }

        if last_tick.elapsed() >= tick_rate {
            *last_tick = Instant::now();
            app.tick_status_bar();
            app.notifications
                .retain(|t| t.created_at.elapsed() < Duration::from_secs(5));
            if let Some((ref _msg, when)) = app.status_message {
                if when.elapsed() > Duration::from_secs(10) {
                    app.status_message = None;
                }
            }
        }
    }

    Ok(())
}

fn dirs_config_toml() -> String {
    if let Ok(config_dir) = std::env::var("XDG_CONFIG_HOME") {
        format!("{}/local-tracker/config.toml", config_dir)
    } else if let Ok(home) = std::env::var("HOME") {
        format!("{}/.config/local-tracker/config.toml", home)
    } else {
        "/etc/local-tracker/config.toml".to_string()
    }
}

fn extract_user_token(content: &str) -> Option<String> {
    let mut in_security = false;
    for line in content.lines() {
        let trimmed = line.trim();
        if trimmed.starts_with('#') || trimmed.is_empty() {
            continue;
        }
        if trimmed.starts_with('[') && trimmed.ends_with(']') {
            in_security = trimmed == "[security]";
            continue;
        }
        if in_security {
            if let Some((key, val)) = trimmed.split_once('=') {
                let key = key.trim();
                let val = val.trim().trim_matches('"');
                if key == "user_token" {
                    return Some(val.to_string());
                }
            }
        }
    }
    None
}
