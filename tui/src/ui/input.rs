use crate::app::{App, CommandAction, FocusPane, View};
use crate::proto;
use crossterm::event::{KeyCode, KeyEvent};

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum InputResult {
    Handled,
    Quit,
}

pub fn handle_key(app: &mut App, key: KeyEvent) -> InputResult {
    if app.command_palette.open {
        return handle_command_palette_key(app, key);
    }

    match key.code {
        KeyCode::Char('q') => return InputResult::Quit,
        KeyCode::Char('?') => {
            app.set_status(
                "j/k ↓↑  h/l ← → panes  Tab cycle  s state  a assign  l labels  d due  p priority  c comment  x delete  / search  n new  r refresh  Enter open  g+letter views  f filter  : palette  ? help".into(),
            );
        }
        KeyCode::Char('j') | KeyCode::Down => {
            match app.focus {
                FocusPane::IssueList => {
                    let next = app.selected_issue_idx.saturating_add(1).min(
                        app.issues.len().saturating_sub(1),
                    );
                    app.select_issue(next);
                }
                FocusPane::Sidebar => {
                    let items = count_sidebar_items(app);
                    app.sidebar_selected =
                        app.sidebar_selected.saturating_add(1).min(items.saturating_sub(1));
                }
                _ => {}
            }
        }
        KeyCode::Char('k') | KeyCode::Up => {
            match app.focus {
                FocusPane::IssueList => {
                    let next = app.selected_issue_idx.saturating_sub(1);
                    app.select_issue(next);
                }
                FocusPane::Sidebar => {
                    app.sidebar_selected = app.sidebar_selected.saturating_sub(1);
                }
                _ => {}
            }
        }
        KeyCode::Char('h') | KeyCode::Left => {
            app.focus = match app.focus {
                FocusPane::Detail => FocusPane::IssueList,
                FocusPane::IssueList => FocusPane::Sidebar,
                FocusPane::Sidebar => FocusPane::Sidebar,
            };
        }
        KeyCode::Char('l') | KeyCode::Right => {
            app.focus = match app.focus {
                FocusPane::Sidebar => FocusPane::IssueList,
                FocusPane::IssueList => FocusPane::Detail,
                FocusPane::Detail => FocusPane::Detail,
            };
        }
        KeyCode::Tab => {
            app.focus = match app.focus {
                FocusPane::Sidebar => FocusPane::IssueList,
                FocusPane::IssueList => FocusPane::Detail,
                FocusPane::Detail => FocusPane::Sidebar,
            };
        }
        KeyCode::Enter => {
            if let Some(issue) = app.issues.get(app.selected_issue_idx) {
                let issue_id = issue.id.clone();
                let _ = app.fetch_issue_detail(&issue_id);
                let _ = app.fetch_issue_activities(&issue_id);
                let _ = app.fetch_issue_comments(&issue_id);
                app.focus = FocusPane::Detail;
            }
        }
        KeyCode::Char('r') => {
            app.refresh();
            app.set_status("Refreshed".into());
        }
        KeyCode::Char('n') => {
            app.set_status("To create an issue, use the CLI: beart issue create".into());
        }
        KeyCode::Char('s') => {
            if let Some(issue) = app.issues.get(app.selected_issue_idx).cloned() {
                cycle_state(app, &issue, false);
            }
        }
        KeyCode::Char('S') => {
            if let Some(issue) = app.issues.get(app.selected_issue_idx).cloned() {
                cycle_state(app, &issue, true);
            }
        }
        KeyCode::Char('/') => {
            app.command_palette.open = true;
            app.command_palette.input = String::new();
            app.command_palette.cursor = 0;
            app.command_palette.matches = app.command_palette.build_matches();
            app.command_palette.selected = 0;
        }
        KeyCode::Char('g') => {
            return InputResult::Handled;
        }
        KeyCode::Char('f') => {
            return InputResult::Handled;
        }
        KeyCode::Char(':') | KeyCode::Char(';') => {
            app.command_palette.open = true;
            app.command_palette.input = String::new();
            app.command_palette.cursor = 0;
            app.command_palette.matches = app.command_palette.build_matches();
            app.command_palette.selected = 0;
        }
        _ => {}
    }

    InputResult::Handled
}

pub fn handle_g_leader(app: &mut App, key: KeyEvent) -> bool {
    match key.code {
        KeyCode::Char('a') => {
            app.view = View::AllIssues;
            let _ = app.fetch_all_issues();
            true
        }
        KeyCode::Char('p') => {
            app.view = View::Project;
            let _ = app.fetch_all_issues();
            true
        }
        KeyCode::Char('i') => {
            app.view = View::Iteration;
            let _ = app.fetch_all_issues();
            true
        }
        KeyCode::Char('b') => {
            app.view = View::Board;
            let _ = app.fetch_all_issues();
            true
        }
        KeyCode::Char('B') => {
            app.view = View::Backlog;
            true
        }
        KeyCode::Char('m') => {
            app.view = View::Mine;
            true
        }
        KeyCode::Char('k') => {
            app.view = View::Blocked;
            true
        }
        KeyCode::Char('A') => {
            app.view = View::Activity;
            true
        }
        _ => false,
    }
}

pub fn handle_f_leader(app: &mut App, key: KeyEvent) -> bool {
    match key.code {
        KeyCode::Char('x') => {
            app.quick_filters = crate::app::QuickFilter::default();
            app.set_status("Filters cleared".into());
            let _ = app.fetch_all_issues();
            true
        }
        KeyCode::Char('s') => {
            app.set_status("Filter by state: b=backlog t=todo i=in_progress r=review d=done".into());
            true
        }
        KeyCode::Char('b') => {
            app.quick_filters.blocked = Some(true);
            let _ = app.fetch_all_issues();
            true
        }
        KeyCode::Char('d') => {
            app.quick_filters.due_soon = true;
            let _ = app.fetch_all_issues();
            true
        }
        KeyCode::Char('D') => {
            app.quick_filters.overdue = true;
            let _ = app.fetch_all_issues();
            true
        }
        KeyCode::Char('P') => {
            app.set_status("Filter by project: select from sidebar".into());
            true
        }
        _ => false,
    }
}

pub fn handle_f_state_sub(app: &mut App, key: KeyEvent) -> bool {
    let state = match key.code {
        KeyCode::Char('b') => proto::STATE_BACKLOG,
        KeyCode::Char('t') => proto::STATE_TODO,
        KeyCode::Char('i') => proto::STATE_IN_PROGRESS,
        KeyCode::Char('r') => proto::STATE_REVIEW,
        KeyCode::Char('d') => proto::STATE_DONE,
        _ => return false,
    };
    app.quick_filters.state = Some(state.into());
    let _ = app.fetch_all_issues();
    true
}

fn handle_command_palette_key(app: &mut App, key: KeyEvent) -> InputResult {
    match key.code {
        KeyCode::Esc => {
            app.command_palette.open = false;
            app.command_palette.input = String::new();
            app.command_palette.cursor = 0;
        }
        KeyCode::Enter => {
            if let Some(action) = app.command_palette.selected_action() {
                match action {
                    CommandAction::SwitchView(view) => {
                        app.view = view;
                        let _ = app.fetch_all_issues();
                    }
                    CommandAction::Refresh => {
                        app.refresh();
                    }
                    CommandAction::Help => {
                        app.set_status("j/k ↓↑  h/l ← → panes  Tab cycle  s state  a assign  l labels  d due  p priority  c comment  x delete  / search  n new  r refresh  Enter open  g+letter views  f filter  : palette  ? help".into());
                    }
                    CommandAction::Quit => return InputResult::Quit,
                    CommandAction::JumpIssue(_issue_key) => {}
                    CommandAction::Search(query) => {
                        let _ = app.search_issues(&query);
                    }
                }
            } else if !app.command_palette.input.is_empty() {
                let query = app.command_palette.input.clone();
                let _ = app.search_issues(&query);
            }
            app.command_palette.open = false;
            app.command_palette.input = String::new();
            app.command_palette.cursor = 0;
        }
        KeyCode::Char(c) => {
            app.command_palette.insert_char(c);
        }
        KeyCode::Backspace => {
            app.command_palette.delete_char();
        }
        KeyCode::Left => {
            app.command_palette.move_cursor_left();
        }
        KeyCode::Right => {
            app.command_palette.move_cursor_right();
        }
        KeyCode::Up => {
            app.command_palette.select_prev();
        }
        KeyCode::Down => {
            app.command_palette.select_next();
        }
        KeyCode::Tab => {
            app.command_palette.select_next();
        }
        _ => {}
    }
    InputResult::Handled
}

fn cycle_state(app: &mut App, issue: &proto::Issue, reverse: bool) {
    let next = if !reverse {
        match issue.state.as_str() {
            proto::STATE_BACKLOG => proto::STATE_TODO,
            proto::STATE_TODO => proto::STATE_IN_PROGRESS,
            proto::STATE_IN_PROGRESS => proto::STATE_REVIEW,
            proto::STATE_REVIEW => proto::STATE_DONE,
            proto::STATE_DONE => proto::STATE_TODO,
            _ => proto::STATE_TODO,
        }
    } else {
        match issue.state.as_str() {
            proto::STATE_BACKLOG => proto::STATE_DONE,
            proto::STATE_TODO => proto::STATE_BACKLOG,
            proto::STATE_IN_PROGRESS => proto::STATE_TODO,
            proto::STATE_REVIEW => proto::STATE_IN_PROGRESS,
            proto::STATE_DONE => proto::STATE_REVIEW,
            _ => proto::STATE_BACKLOG,
        }
    };

    let params = proto::IssueUpdateStateParams {
        issue_id: issue.id.clone(),
        state: next.to_string(),
        expected_version: issue.version,
        idempotency_key: None,
    };

    match serde_json::to_value(params) {
        Ok(params_value) => {
            match app
                .client
                .call(proto::METHOD_ISSUE_UPDATE_STATE, Some(params_value))
            {
                Ok(resp) => {
                    if resp.error.is_some() {
                        app.set_status(format!("Failed to update state: {:?}", resp.error));
                    } else {
                        app.set_status(format!("{} → {}", issue.issue_key, next));
                        let _ = app.fetch_all_issues();
                    }
                }
                Err(e) => {
                    app.set_status(format!("Error: {}", e));
                }
            }
        }
        Err(e) => {
            app.set_status(format!("Serialization error: {}", e));
        }
    }
}

fn count_sidebar_items(app: &App) -> usize {
    3 + app.projects.len() + app.iterations.len() + app.labels.len()
}
