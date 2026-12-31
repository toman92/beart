use crate::app::{App, CommandAction, FocusPane, View};
use crate::proto;
use crossterm::event::{KeyCode, KeyEvent, KeyModifiers};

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

    if app.modal.is_open() {
        return handle_modal_key(app, key);
    }

    if key.modifiers == KeyModifiers::SHIFT && key.code == KeyCode::Char('O') {
        app.toggle_issue_sort_order();
        return InputResult::Handled;
    }

    if key.modifiers == KeyModifiers::CONTROL && key.code == KeyCode::Char('z') {
        app.undo_last_action();
        return InputResult::Handled;
    }

    match key.code {
        KeyCode::Char('q') => return InputResult::Quit,
        KeyCode::Char('?') => {
            app.help_open = true;
            app.help_scroll = 0;
            app.help_visible_lines = 0;
        }
        KeyCode::Char('j') | KeyCode::Down => {
            if app.view == View::Board && app.board_detail_open {
                app.detail_scroll_down();
            } else if app.view == View::Activity {
                match app.focus {
                    FocusPane::Sidebar => {
                        let items = app.sidebar_entries().len();
                        app.sidebar_selected = app
                            .sidebar_selected
                            .saturating_add(1)
                            .min(items.saturating_sub(1));
                    }
                    _ => {
                        app.activity_scroll_down();
                    }
                }
            } else if app.view == View::Board && app.focus == FocusPane::Board {
                app.board_scroll_down();
            } else {
                match app.focus {
                    FocusPane::IssueList => {
                        app.issue_scroll_down();
                    }
                    FocusPane::Detail => app.detail_scroll_down(),
                    FocusPane::Sidebar => {
                        let items = app.sidebar_entries().len();
                        app.sidebar_selected = app
                            .sidebar_selected
                            .saturating_add(1)
                            .min(items.saturating_sub(1));
                    }
                    _ => {}
                }
            }
        }
        KeyCode::Char('k') | KeyCode::Up => {
            if app.view == View::Board && app.board_detail_open {
                app.detail_scroll_up();
            } else if app.view == View::Activity {
                match app.focus {
                    FocusPane::Sidebar => {
                        app.sidebar_selected = app.sidebar_selected.saturating_sub(1);
                    }
                    _ => {
                        app.activity_selected = app.activity_selected.saturating_sub(1);
                    }
                }
            } else if app.view == View::Board && app.focus == FocusPane::Board {
                app.board_scroll_up();
            } else {
                match app.focus {
                    FocusPane::IssueList => {
                        let next = app.selected_issue_idx.saturating_sub(1);
                        app.select_issue(next);
                    }
                    FocusPane::Detail => app.detail_scroll_up(),
                    FocusPane::Sidebar => {
                        app.sidebar_selected = app.sidebar_selected.saturating_sub(1);
                    }
                    _ => {}
                }
            }
        }
        KeyCode::Char('h') => {
            if app.view == View::Board && app.focus == FocusPane::Board && !app.board_detail_open {
                app.board_shift_column(-1);
            } else if app.view == View::Activity {
                app.focus = FocusPane::Sidebar;
            } else if app.view == View::Board {
                app.focus = match app.focus {
                    FocusPane::Detail => FocusPane::Board,
                    FocusPane::Board => FocusPane::Sidebar,
                    FocusPane::Sidebar => FocusPane::Sidebar,
                    FocusPane::IssueList => FocusPane::Sidebar,
                };
            } else {
                app.focus = match app.focus {
                    FocusPane::Detail => FocusPane::IssueList,
                    FocusPane::IssueList => FocusPane::Sidebar,
                    FocusPane::Sidebar => FocusPane::Sidebar,
                    FocusPane::Board => FocusPane::Sidebar,
                };
            }
        }
        KeyCode::Left => {
            if app.view == View::Board && app.focus == FocusPane::Board && !app.board_detail_open {
                app.board_shift_column(-1);
            } else if app.view == View::Activity {
                app.focus = FocusPane::Sidebar;
            } else if app.view == View::Board {
                app.focus = match app.focus {
                    FocusPane::Detail => FocusPane::Board,
                    FocusPane::Board => FocusPane::Sidebar,
                    FocusPane::Sidebar => FocusPane::Sidebar,
                    FocusPane::IssueList => FocusPane::Sidebar,
                };
            } else {
                app.focus = match app.focus {
                    FocusPane::Detail => FocusPane::IssueList,
                    FocusPane::IssueList => FocusPane::Sidebar,
                    FocusPane::Sidebar => FocusPane::Sidebar,
                    FocusPane::Board => FocusPane::Sidebar,
                };
            }
        }
        KeyCode::Char('l') => {
            if app.view == View::Board && app.focus == FocusPane::Board && !app.board_detail_open {
                app.board_shift_column(1);
            } else {
                app.cycle_issue_label();
            }
        }
        KeyCode::Right => {
            if app.view == View::Board && app.focus == FocusPane::Board && !app.board_detail_open {
                app.board_shift_column(1);
            } else if app.view == View::Activity {
                app.focus = FocusPane::Detail;
            } else if app.view == View::Board {
                app.focus = match app.focus {
                    FocusPane::Sidebar => FocusPane::Board,
                    FocusPane::Board => FocusPane::Detail,
                    FocusPane::Detail => FocusPane::Detail,
                    FocusPane::IssueList => FocusPane::Detail,
                };
            } else {
                app.focus = match app.focus {
                    FocusPane::Sidebar => FocusPane::IssueList,
                    FocusPane::IssueList => FocusPane::Detail,
                    FocusPane::Detail => FocusPane::Detail,
                    FocusPane::Board => FocusPane::Detail,
                };
            }
        }
        KeyCode::Char('{') | KeyCode::Char('[')
            if app.view == View::Board
                && app.focus == FocusPane::Board
                && !app.board_detail_open =>
        {
            app.move_board_issue_column(-1);
        }
        KeyCode::Char(']') if app.view == View::Activity && app.focus != FocusPane::Sidebar => {
            if app.has_more_activities() {
                app.load_more_activities();
            } else {
                app.set_status("No more activity events".into());
            }
        }
        KeyCode::Char(']')
            if app.shows_paginated_issue_list() && app.focus == FocusPane::IssueList =>
        {
            if app.has_more_issues() {
                app.load_more_issues();
            } else {
                app.set_status("No more issues".into());
            }
        }
        KeyCode::Char('}') | KeyCode::Char(']')
            if app.view == View::Board
                && app.focus == FocusPane::Board
                && !app.board_detail_open =>
        {
            app.move_board_issue_column(1);
        }
        KeyCode::Char('<') if app.view == View::Board && app.focus == FocusPane::Board => {
            app.cycle_selected_issue_state(true);
        }
        KeyCode::Char('>') if app.view == View::Board && app.focus == FocusPane::Board => {
            app.cycle_selected_issue_state(false);
        }
        KeyCode::Tab => {
            if app.view == View::Activity {
                app.focus = match app.focus {
                    FocusPane::Sidebar => FocusPane::Detail,
                    FocusPane::Detail | FocusPane::IssueList | FocusPane::Board => {
                        FocusPane::Sidebar
                    }
                };
            } else if app.view == View::Board {
                app.focus = match app.focus {
                    FocusPane::Sidebar => FocusPane::Board,
                    FocusPane::Board => FocusPane::Detail,
                    FocusPane::Detail | FocusPane::IssueList => FocusPane::Sidebar,
                };
            } else {
                app.focus = match app.focus {
                    FocusPane::Sidebar => FocusPane::IssueList,
                    FocusPane::IssueList => FocusPane::Detail,
                    FocusPane::Detail | FocusPane::Board => FocusPane::Sidebar,
                };
            }
        }
        KeyCode::Enter => match app.focus {
            FocusPane::Sidebar => {
                app.apply_sidebar_selection();
            }
            FocusPane::IssueList => {
                if app.issues.get(app.selected_issue_idx).is_some() {
                    app.select_issue(app.selected_issue_idx);
                    app.focus = FocusPane::Detail;
                }
            }
            FocusPane::Board => {
                if app.board_col_count(app.board_column) > 0 {
                    app.select_board_issue(app.board_column, app.board_selected[app.board_column]);
                    app.board_detail_open = true;
                    app.reset_detail_scroll();
                }
            }
            FocusPane::Detail => {}
        },
        KeyCode::Esc if app.view == View::Board && app.board_detail_open => {
            app.board_detail_open = false;
        }
        KeyCode::Char('r') => {
            app.refresh();
            app.set_status("Refreshed".into());
        }
        KeyCode::Char('n') => {
            app.open_create_issue_modal();
        }
        KeyCode::Char('u') => {
            app.undo_last_action();
        }
        KeyCode::Char('s') => {
            app.cycle_selected_issue_state(false);
        }
        KeyCode::Char('S') => {
            app.cycle_selected_issue_state(true);
        }
        KeyCode::Char('a') => app.cycle_issue_assignee(),
        KeyCode::Char('A') => app.open_assign_modal(),
        KeyCode::Char('b') => app.open_blocked_by_add_modal(),
        KeyCode::Char('B') => app.open_blocked_by_remove_modal(),
        KeyCode::Char('p') => app.cycle_issue_priority(),
        KeyCode::Char('d') => app.open_due_modal(),
        KeyCode::Char('i') => app.open_iteration_modal(),
        KeyCode::Char('R') => app.open_restore_modal(),
        KeyCode::Char('c') => app.open_comment_modal(),
        KeyCode::Char('x') => app.open_delete_confirm(),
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
        KeyCode::Char('o') => {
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

fn handle_modal_key(app: &mut App, key: KeyEvent) -> InputResult {
    use crate::app::Modal;

    if matches!(app.modal, Modal::CreateIssue(_)) {
        return handle_create_issue_modal_key(app, key);
    }

    match key.code {
        KeyCode::Esc => app.cancel_modal(),
        KeyCode::Enter => match &app.modal {
            Modal::TextInput(_) => app.submit_modal(),
            Modal::Confirm(_) => {}
            Modal::CreateIssue(_) => {}
            Modal::None => {}
        },
        KeyCode::Char('y') if matches!(app.modal, Modal::Confirm(_)) => app.confirm_modal(),
        KeyCode::Char('n') if matches!(app.modal, Modal::Confirm(_)) => app.cancel_modal(),
        KeyCode::Char(c) if matches!(app.modal, Modal::TextInput(_)) => app.modal_insert_char(c),
        KeyCode::Backspace if matches!(app.modal, Modal::TextInput(_)) => app.modal_delete_char(),
        _ => {}
    }
    InputResult::Handled
}

fn handle_create_issue_modal_key(app: &mut App, key: KeyEvent) -> InputResult {
    use crate::app::{CreateIssueField, Modal};
    use crossterm::event::KeyModifiers;

    match key.code {
        KeyCode::Esc => app.cancel_modal(),
        KeyCode::Enter => app.submit_create_issue(),
        KeyCode::Tab => {
            let reverse = key.modifiers.contains(KeyModifiers::SHIFT);
            app.create_modal_next_field(reverse);
        }
        KeyCode::Backspace => app.create_modal_delete_char(),
        KeyCode::Up | KeyCode::Char('k') => {
            if matches!(app.modal, Modal::CreateIssue(ref m) if m.focused == CreateIssueField::Project)
            {
                app.create_modal_cycle_project(-1);
            }
        }
        KeyCode::Down | KeyCode::Char('j') => {
            if matches!(app.modal, Modal::CreateIssue(ref m) if m.focused == CreateIssueField::Project)
            {
                app.create_modal_cycle_project(1);
            }
        }
        KeyCode::Char(c) => app.create_modal_insert_char(c),
        _ => {}
    }
    InputResult::Handled
}

pub fn handle_o_leader(app: &mut App, key: KeyEvent) -> bool {
    let field = match key.code {
        KeyCode::Char('w') => "state_importance",
        KeyCode::Char('u') => "updated_at",
        KeyCode::Char('c') => "created_at",
        KeyCode::Char('p') => "priority",
        KeyCode::Char('d') => "due_date",
        KeyCode::Char('k') => "sequence_number",
        _ => return false,
    };
    app.set_issue_sort_field(field);
    true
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
            app.enter_board_view();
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
        KeyCode::Char('D') => {
            app.enter_deleted_view();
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
                    CommandAction::SwitchView(view) => match view {
                        View::AllIssues => {
                            app.reset_to_all_issues(true, "All issues");
                        }
                        View::Project => app.enter_project_view(),
                        View::Iteration => app.enter_iteration_view(),
                        View::Activity => app.enter_activity_view(),
                        View::Board => app.enter_board_view(),
                        other => {
                            app.view = other;
                            let _ = app.fetch_all_issues();
                        }
                    },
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
