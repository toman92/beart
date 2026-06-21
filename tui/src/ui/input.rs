use crate::app::{App, CommandAction, FocusPane, View};
use crate::proto;
use crossterm::event::{KeyCode, KeyEvent};

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum InputResult {
    Handled,
    Quit,
}

pub fn handle_key(app: &mut App, key: KeyEvent) -> InputResult {
    if app.help_open {
        return handle_help_key(app, key);
    }

    if app.command_palette.open {
        return handle_command_palette_key(app, key);
    }

    match key.code {
        KeyCode::Char('q') => return InputResult::Quit,
        KeyCode::Char('?') => {
            app.help_open = true;
            app.help_scroll = 0;
            app.help_visible_lines = 0;
        }
        KeyCode::Char('j') | KeyCode::Down => {
            if app.view == View::Activity {
                match app.focus {
                    FocusPane::Sidebar => {
                        let items = app.sidebar_entries().len();
                        app.sidebar_selected =
                            app.sidebar_selected.saturating_add(1).min(items.saturating_sub(1));
                    }
                    _ => {
                        app.activity_scroll_down();
                    }
                }
            } else {
                match app.focus {
                    FocusPane::IssueList => {
                        let next = app.selected_issue_idx.saturating_add(1).min(
                            app.issues.len().saturating_sub(1),
                        );
                        app.select_issue(next);
                    }
                    FocusPane::Sidebar => {
                        let items = app.sidebar_entries().len();
                        app.sidebar_selected =
                            app.sidebar_selected.saturating_add(1).min(items.saturating_sub(1));
                    }
                    _ => {}
                }
            }
        }
        KeyCode::Char('k') | KeyCode::Up => {
            if app.view == View::Activity {
                match app.focus {
                    FocusPane::Sidebar => {
                        app.sidebar_selected = app.sidebar_selected.saturating_sub(1);
                    }
                    _ => {
                        app.activity_selected = app.activity_selected.saturating_sub(1);
                    }
                }
            } else {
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
        }
        KeyCode::Char('h') | KeyCode::Left => {
            if app.view == View::Activity {
                app.focus = FocusPane::Sidebar;
            } else {
                app.focus = match app.focus {
                    FocusPane::Detail => FocusPane::IssueList,
                    FocusPane::IssueList => FocusPane::Sidebar,
                    FocusPane::Sidebar => FocusPane::Sidebar,
                };
            }
        }
        KeyCode::Char('l') | KeyCode::Right => {
            if app.view == View::Activity {
                app.focus = FocusPane::Detail;
            } else {
                app.focus = match app.focus {
                    FocusPane::Sidebar => FocusPane::IssueList,
                    FocusPane::IssueList => FocusPane::Detail,
                    FocusPane::Detail => FocusPane::Detail,
                };
            }
        }
        KeyCode::Tab => {
            if app.view == View::Activity {
                app.focus = match app.focus {
                    FocusPane::Sidebar => FocusPane::Detail,
                    FocusPane::Detail | FocusPane::IssueList => FocusPane::Sidebar,
                };
            } else {
                app.focus = match app.focus {
                    FocusPane::Sidebar => FocusPane::IssueList,
                    FocusPane::IssueList => FocusPane::Detail,
                    FocusPane::Detail => FocusPane::Sidebar,
                };
            }
        }
        KeyCode::Enter => {
            match app.focus {
                FocusPane::Sidebar => {
                    app.apply_sidebar_selection();
                }
                FocusPane::IssueList => {
                    if app.issues.get(app.selected_issue_idx).is_some() {
                        app.select_issue(app.selected_issue_idx);
                        app.focus = FocusPane::Detail;
                    }
                }
                FocusPane::Detail => {}
            }
        }
        KeyCode::Char('r') => {
            app.refresh();
            app.set_status("Refreshed".into());
        }
        KeyCode::Char(']') if app.view == View::Activity && app.focus != FocusPane::Sidebar => {
            if app.has_more_activities() {
                app.load_more_activities();
            } else {
                app.set_status("No more activity events".into());
            }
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
            app.reset_to_all_issues(true, "All issues");
            true
        }
        KeyCode::Char('p') => {
            app.enter_project_view();
            true
        }
        KeyCode::Char('i') => {
            app.enter_iteration_view();
            true
        }
        KeyCode::Char('b') => {
            app.view = View::Board;
            app.apply_filter_and_refetch();
            true
        }
        KeyCode::Char('B') => {
            app.view = View::Backlog;
            app.quick_filters.state = Some(proto::STATE_BACKLOG.into());
            app.quick_filters.assignee_id = None;
            app.quick_filters.blocked = None;
            app.set_status("View: backlog".into());
            app.focus = FocusPane::IssueList;
            app.apply_filter_and_refetch();
            true
        }
        KeyCode::Char('m') => {
            app.view = View::Mine;
            app.quick_filters.assignee_id = Some(app.client.actor.id.clone());
            app.quick_filters.state = None;
            app.quick_filters.blocked = None;
            app.set_status(format!(
                "View: mine ({})",
                app.actor_display_name(&app.client.actor.id)
            ));
            app.focus = FocusPane::IssueList;
            app.apply_filter_and_refetch();
            true
        }
        KeyCode::Char('k') => {
            app.view = View::Blocked;
            app.quick_filters.blocked = Some(true);
            app.quick_filters.state = None;
            app.quick_filters.assignee_id = None;
            app.set_status("View: blocked".into());
            app.focus = FocusPane::IssueList;
            app.apply_filter_and_refetch();
            true
        }
        KeyCode::Char('A') => {
            app.enter_activity_view();
            true
        }
        _ => false,
    }
}

pub fn handle_f_leader(app: &mut App, key: KeyEvent, f_state_pending: &mut bool) -> bool {
    match key.code {
        KeyCode::Char('x') => {
            app.reset_to_all_issues(true, "Filters cleared");
            true
        }
        KeyCode::Char('s') => {
            *f_state_pending = true;
            app.set_status("Filter state: b=backlog t=todo i=in_progress r=review d=done".into());
            true
        }
        KeyCode::Char('b') => {
            app.quick_filters.blocked = Some(true);
            app.set_status("Filter: blocked".into());
            app.apply_filter_and_refetch();
            true
        }
        KeyCode::Char('d') => {
            app.quick_filters.overdue = false;
            app.quick_filters.due_soon = true;
            app.set_status("Filter: due soon (7 days)".into());
            app.apply_filter_and_refetch();
            true
        }
        KeyCode::Char('D') => {
            app.quick_filters.due_soon = false;
            app.quick_filters.overdue = true;
            app.set_status("Filter: overdue".into());
            app.apply_filter_and_refetch();
            true
        }
        KeyCode::Char('P') => {
            app.focus = FocusPane::Sidebar;
            app.set_status("Filter by project: select in sidebar, press Enter".into());
            true
        }
        KeyCode::Char('l') => {
            app.cycle_label_filter();
            true
        }
        KeyCode::Char('a') => {
            app.quick_filters.assignee_id = Some(app.client.actor.id.clone());
            app.set_status(format!(
                "Filter: assignee {}",
                app.actor_display_name(&app.client.actor.id)
            ));
            app.apply_filter_and_refetch();
            true
        }
        KeyCode::Char('p') => {
            app.cycle_priority_filter();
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
    app.set_status(format!("Filter: state {state}"));
    app.apply_filter_and_refetch();
    true
}

fn handle_help_key(app: &mut App, key: KeyEvent) -> InputResult {
    match key.code {
        KeyCode::Char('?') | KeyCode::Esc => {
            app.help_open = false;
            app.help_scroll = 0;
        }
        KeyCode::Char('j') | KeyCode::Down => {
            let max = crate::ui::help_scroll_max(app.help_visible_lines);
            if app.help_scroll < max {
                app.help_scroll += 1;
            }
        }
        KeyCode::Char('k') | KeyCode::Up => {
            app.help_scroll = app.help_scroll.saturating_sub(1);
        }
        _ => {}
    }
    InputResult::Handled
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
                        match view {
                            View::AllIssues => {
                                app.reset_to_all_issues(true, "All issues");
                            }
                            View::Project => app.enter_project_view(),
                            View::Iteration => app.enter_iteration_view(),
                            View::Activity => app.enter_activity_view(),
                            other => {
                                app.view = other;
                                let _ = app.fetch_all_issues();
                            }
                        }
                    }
                    CommandAction::Refresh => {
                        app.refresh();
                    }
                    CommandAction::Help => {
                        app.help_open = true;
                        app.help_scroll = 0;
                        app.help_visible_lines = 0;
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
