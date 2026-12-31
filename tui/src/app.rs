use crate::client::{Client, ClientError, NotificationEnvelope};
use crate::proto;
use anyhow::Result;
use chrono::{Duration, Utc};
use ratatui::widgets::ListState;
use std::collections::HashMap;
use std::time::Instant;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum View {
    AllIssues,
    Project,
    Iteration,
    Board,
    Backlog,
    Mine,
    Blocked,
    Search,
    Activity,
    Deleted,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum FocusPane {
    Sidebar,
    IssueList,
    Board,
    Detail,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum TextInputKind {
    DueDate,
    Comment,
    Assign,
    BlockedByAdd,
    BlockedByRemove,
    Iteration,
    Restore,
}

#[derive(Debug, Clone)]
pub struct TextInputModal {
    pub title: String,
    pub input: String,
    pub cursor: usize,
    pub kind: TextInputKind,
}

#[derive(Debug, Clone)]
pub struct ConfirmModal {
    pub title: String,
    pub message: String,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum CreateIssueField {
    Project,
    Title,
    Description,
}

#[derive(Debug, Clone)]
pub struct CreateIssueModal {
    pub project_idx: usize,
    pub title: String,
    pub title_cursor: usize,
    pub description: String,
    pub description_cursor: usize,
    pub focused: CreateIssueField,
    pub parent_id: Option<String>,
}

#[derive(Debug, Clone)]
pub enum Modal {
    None,
    TextInput(TextInputModal),
    Confirm(ConfirmModal),
    CreateIssue(CreateIssueModal),
}

impl Modal {
    pub fn is_open(&self) -> bool {
        !matches!(self, Modal::None)
    }
}

pub const BOARD_COLUMN_COUNT: usize = 5;
const UNDO_STACK_LIMIT: usize = 32;

#[derive(Debug, Clone)]
enum UndoAction {
    State {
        issue_id: String,
        issue_key: String,
        previous_state: String,
        applied_state: String,
    },
}

#[derive(Debug, Clone)]
pub struct NotificationToast {
    pub message: String,
    pub created_at: Instant,
}

#[derive(Debug, Clone)]
pub struct CommandPalette {
    pub open: bool,
    pub input: String,
    pub cursor: usize,
    pub matches: Vec<CommandMatch>,
    pub selected: usize,
}

#[derive(Debug, Clone)]
pub struct CommandMatch {
    pub label: String,
    pub action: CommandAction,
}

#[allow(dead_code)]
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum CommandAction {
    SwitchView(View),
    JumpIssue(String),
    Search(String),
    Help,
    Quit,
    Refresh,
}

#[derive(Default)]
pub struct QuickFilter {
    pub state: Option<String>,
    pub assignee_id: Option<String>,
    pub label_key: Option<String>,
    pub priority: Option<String>,
    pub project_id: Option<String>,
    pub iteration_id: Option<String>,
    pub blocked: Option<bool>,
    pub due_soon: bool,
    pub overdue: bool,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum SidebarEntryKind {
    Header,
    Project,
    Iteration,
    Label,
}

#[derive(Debug, Clone)]
pub struct SidebarEntry {
    pub label: String,
    pub kind: SidebarEntryKind,
    pub id: Option<String>,
    pub header_count: usize,
}

pub struct App {
    pub client: Client,
    socket_path: String,
    token: String,
    connection_lost: bool,
    pub view: View,
    pub focus: FocusPane,
    pub issues: Vec<proto::Issue>,
    pub projects: Vec<proto::Project>,
    pub iterations: Vec<proto::Iteration>,
    pub labels: Vec<proto::Label>,
    /// Actor UUID → display name (users and agents).
    pub actors: HashMap<String, String>,
    pub selected_issue_idx: usize,
    pub sidebar_selected: usize,
    pub issue_list_state: ListState,
    pub sidebar_list_state: ListState,
    pub activity_selected: usize,
    pub activity_list_state: ListState,
    pub activity_next_cursor: Option<String>,
    pub activity_loading: bool,
    pub detail_issue: Option<proto::IssueGetResult>,
    pub detail_activities: Vec<proto::Activity>,
    pub detail_comments: Vec<proto::IssueComment>,
    pub pagination: Option<String>,
    pub issues_loading: bool,
    pub quick_filters: QuickFilter,
    pub command_palette: CommandPalette,
    pub help_open: bool,
    pub help_scroll: usize,
    /// Body lines visible in help overlay (updated each frame); used to clamp scroll.
    pub help_visible_lines: usize,
    pub notifications: Vec<NotificationToast>,
    pub status_message: Option<(String, Instant)>,
    pub search_query: String,

    pub board_column: usize,
    pub board_selected: [usize; BOARD_COLUMN_COUNT],
    pub board_list_states: [ListState; BOARD_COLUMN_COUNT],
    pub board_detail_open: bool,

    pub detail_scroll: usize,
    pub detail_total_lines: usize,
    pub detail_visible_lines: usize,

    pub label_cycle_idx: usize,

    /// Mirrors daemon `[policy] forbid_done_to_backlog` (default true).
    pub forbid_done_to_backlog: bool,

    pub issue_sort: String,
    pub issue_sort_desc: bool,

    undo_stack: Vec<UndoAction>,

    /// Marquee scroll offset for status-bar key hints when the terminal is narrow.
    pub status_marquee_offset: usize,
    pub status_marquee_active: bool,

    pub modal: Modal,

    pub last_refresh: Instant,
    pub loading: bool,
    pub error_message: Option<String>,
}

impl CommandPalette {
    pub fn new() -> Self {
        CommandPalette {
            open: false,
            input: String::new(),
            cursor: 0,
            matches: vec![],
            selected: 0,
        }
    }

    pub fn build_matches(&self) -> Vec<CommandMatch> {
        let all_commands = vec![
            CommandMatch {
                label: "View: All Issues".into(),
                action: CommandAction::SwitchView(View::AllIssues),
            },
            CommandMatch {
                label: "View: Project".into(),
                action: CommandAction::SwitchView(View::Project),
            },
            CommandMatch {
                label: "View: Iteration".into(),
                action: CommandAction::SwitchView(View::Iteration),
            },
            CommandMatch {
                label: "View: Board".into(),
                action: CommandAction::SwitchView(View::Board),
            },
            CommandMatch {
                label: "View: Backlog".into(),
                action: CommandAction::SwitchView(View::Backlog),
            },
            CommandMatch {
                label: "View: Mine".into(),
                action: CommandAction::SwitchView(View::Mine),
            },
            CommandMatch {
                label: "View: Blocked".into(),
                action: CommandAction::SwitchView(View::Blocked),
            },
            CommandMatch {
                label: "View: Activity".into(),
                action: CommandAction::SwitchView(View::Activity),
            },
            CommandMatch {
                label: "Refresh".into(),
                action: CommandAction::Refresh,
            },
            CommandMatch {
                label: "Help (?)".into(),
                action: CommandAction::Help,
            },
            CommandMatch {
                label: "Quit (q)".into(),
                action: CommandAction::Quit,
            },
        ];

        if self.input.is_empty() {
            return all_commands;
        }

        let lower = self.input.to_lowercase();
        let mut filtered: Vec<CommandMatch> = all_commands
            .into_iter()
            .filter(|m| m.label.to_lowercase().contains(&lower))
            .collect();

        if !self.input.is_empty() {
            filtered.push(CommandMatch {
                label: format!("Search: {}", self.input),
                action: CommandAction::Search(self.input.clone()),
            });
        }
        filtered
    }

    pub fn insert_char(&mut self, c: char) {
        self.input.insert(self.cursor, c);
        self.cursor += 1;
        self.matches = self.build_matches();
        self.selected = 0;
    }

    pub fn delete_char(&mut self) {
        if self.cursor > 0 {
            self.cursor -= 1;
            self.input.remove(self.cursor);
            self.matches = self.build_matches();
            self.selected = 0;
        }
    }

    pub fn move_cursor_left(&mut self) {
        if self.cursor > 0 {
            self.cursor -= 1;
        }
    }

    pub fn move_cursor_right(&mut self) {
        if self.cursor < self.input.len() {
            self.cursor += 1;
        }
    }

    pub fn select_prev(&mut self) {
        if self.selected > 0 {
            self.selected -= 1;
        }
    }

    pub fn select_next(&mut self) {
        if self.selected + 1 < self.matches.len() {
            self.selected += 1;
        }
    }

    pub fn selected_action(&self) -> Option<CommandAction> {
        self.matches.get(self.selected).map(|m| m.action.clone())
    }
}

impl App {
    pub fn new(client: Client, socket_path: String, token: String) -> Self {
        let issues = Vec::new();
        let mut cmd_palette = CommandPalette::new();
        cmd_palette.matches = cmd_palette.build_matches();
        App {
            client,
            socket_path,
            token,
            connection_lost: false,
            view: View::AllIssues,
            focus: FocusPane::IssueList,
            issues,
            projects: Vec::new(),
            iterations: Vec::new(),
            labels: Vec::new(),
            actors: HashMap::new(),
            selected_issue_idx: 0,
            sidebar_selected: 0,
            issue_list_state: ListState::default(),
            sidebar_list_state: ListState::default(),
            activity_selected: 0,
            activity_list_state: ListState::default(),
            activity_next_cursor: None,
            activity_loading: false,
            detail_issue: None,
            detail_activities: Vec::new(),
            detail_comments: Vec::new(),
            pagination: None,
            issues_loading: false,
            quick_filters: QuickFilter::default(),
            command_palette: cmd_palette,
            help_open: false,
            help_scroll: 0,
            help_visible_lines: 0,
            notifications: Vec::new(),
            status_message: None,
            search_query: String::new(),

            board_column: 0,
            board_selected: [0; BOARD_COLUMN_COUNT],
            board_list_states: std::array::from_fn(|_| ListState::default()),
            board_detail_open: false,

            detail_scroll: 0,
            detail_total_lines: 0,
            detail_visible_lines: 0,

            label_cycle_idx: 0,

            forbid_done_to_backlog: true,

            issue_sort: "state_importance".into(),
            issue_sort_desc: false,

            undo_stack: Vec::new(),

            status_marquee_offset: 0,
            status_marquee_active: false,

            modal: Modal::None,

            last_refresh: Instant::now(),
            loading: false,
            error_message: None,
        }
    }

    pub fn fetch_projects(&mut self) -> Result<()> {
        let result: proto::PageResponse<proto::Project> =
            self.client.call_typed(proto::METHOD_PROJECT_LIST, None)?;
        self.projects = result.items;
        Ok(())
    }

    pub fn fetch_all_issues(&mut self) -> Result<()> {
        self.fetch_issues(true).map(|_| ())
    }

    fn fetch_issues(&mut self, reset: bool) -> Result<usize> {
        if !reset && self.pagination.is_none() {
            return Ok(0);
        }
        if self.issues_loading {
            return Ok(0);
        }
        self.issues_loading = true;
        if reset {
            self.loading = true;
        }

        let cursor = if reset { None } else { self.pagination.clone() };
        let mut filter = build_filter_from_quick(&self.quick_filters);
        if self.view == View::Deleted {
            let mut deleted_filter = filter.unwrap_or_default();
            deleted_filter.deleted = true;
            filter = Some(deleted_filter);
        }
        const ISSUE_PAGE_SIZE: i32 = 50;
        let params = proto::IssueListParams {
            page: proto::PageRequest {
                limit: ISSUE_PAGE_SIZE,
                cursor,
                sort: Some(self.issue_sort.clone()),
                order: Some(if self.issue_sort_desc {
                    "desc".into()
                } else {
                    "asc".into()
                }),
                filter,
            },
        };
        let params_value = serde_json::to_value(params)?;
        let result: proto::PageResponse<proto::Issue> = match self
            .client
            .call_typed(proto::METHOD_ISSUE_LIST, Some(params_value))
        {
            Ok(r) => r,
            Err(e) => {
                self.issues_loading = false;
                if reset {
                    self.loading = false;
                }
                return Err(e);
            }
        };

        let mut items = result.items;
        if self.view == View::Deleted {
            items.retain(|issue| {
                issue
                    .deleted_at
                    .as_ref()
                    .is_some_and(|deleted_at| !deleted_at.is_empty())
            });
        }
        let fetched = items.len();
        if reset {
            self.issues = items;
            self.issue_list_state =
                ListState::default().with_selected(Some(self.selected_issue_idx));
        } else {
            self.issues.extend(items);
        }
        self.pagination = if result.next_cursor.is_empty() {
            None
        } else {
            Some(result.next_cursor)
        };

        if self.selected_issue_idx >= self.issues.len() {
            self.selected_issue_idx = self.issues.len().saturating_sub(1);
        }
        if reset {
            self.loading = false;
            if self.detail_issue.is_none() && !self.issues.is_empty() {
                let idx = self.selected_issue_idx;
                self.select_issue(idx);
            }
        }

        self.issues_loading = false;
        Ok(fetched)
    }

    pub fn has_more_issues(&self) -> bool {
        self.pagination.is_some()
    }

    pub fn shows_paginated_issue_list(&self) -> bool {
        !matches!(self.view, View::Activity | View::Board)
    }

    pub fn load_more_issues(&mut self) -> bool {
        let prev_len = self.issues.len();
        match self.fetch_issues(false) {
            Ok(0) => false,
            Ok(n) => {
                if self.issues.len() > prev_len {
                    self.selected_issue_idx = prev_len;
                    self.issue_list_state = ListState::default()
                        .with_offset(prev_len)
                        .with_selected(Some(prev_len));
                    self.select_issue(prev_len);
                }
                let more = if self.has_more_issues() {
                    " (more available — ] or j at end)"
                } else {
                    ""
                };
                self.set_status(format!(
                    "Loaded {n} more — {} issues total{more}",
                    self.issues.len()
                ));
                true
            }
            Err(e) => {
                self.handle_client_error("load issues", e);
                false
            }
        }
    }

    pub fn issue_scroll_down(&mut self) {
        let at_bottom = self.selected_issue_idx + 1 >= self.issues.len();
        if at_bottom && self.has_more_issues() {
            self.load_more_issues();
            return;
        }
        let next = self
            .selected_issue_idx
            .saturating_add(1)
            .min(self.issues.len().saturating_sub(1));
        self.select_issue(next);
    }

    pub fn fetch_issue_detail(&mut self, issue_id: &str) -> Result<()> {
        let params = proto::IssueGetParams {
            issue_id: issue_id.to_string(),
        };
        let params_value = serde_json::to_value(params)?;
        let result: proto::IssueGetResult = self
            .client
            .call_typed(proto::METHOD_ISSUE_GET, Some(params_value))?;
        self.detail_issue = Some(result);
        Ok(())
    }

    pub fn fetch_issue_activities(&mut self, issue_id: &str) -> Result<()> {
        let params = proto::AuditListActivitiesParams {
            issue_id: Some(issue_id.to_string()),
            page: proto::PageRequest {
                limit: 20,
                cursor: None,
                sort: None,
                order: None,
                filter: None,
            },
        };
        let params_value = serde_json::to_value(params)?;
        let result: proto::PageResponse<proto::Activity> = self
            .client
            .call_typed(proto::METHOD_AUDIT_LIST_ACTIVITIES, Some(params_value))?;
        self.detail_activities = result.items;
        Ok(())
    }

    pub fn fetch_global_activities(&mut self, reset: bool) -> Result<usize> {
        if !reset && self.activity_next_cursor.is_none() {
            return Ok(0);
        }
        if self.activity_loading {
            return Ok(0);
        }
        self.activity_loading = true;

        let cursor = if reset {
            None
        } else {
            self.activity_next_cursor.clone()
        };

        const PAGE_SIZE: i32 = 50;
        let params = proto::AuditListActivitiesParams {
            issue_id: None,
            page: proto::PageRequest {
                limit: PAGE_SIZE,
                cursor,
                sort: None,
                order: None,
                filter: None,
            },
        };
        let params_value = serde_json::to_value(params)?;
        let result: proto::PageResponse<proto::Activity> = match self
            .client
            .call_typed(proto::METHOD_AUDIT_LIST_ACTIVITIES, Some(params_value))
        {
            Ok(r) => r,
            Err(e) => {
                self.activity_loading = false;
                return Err(e);
            }
        };

        let fetched = result.items.len();
        if reset {
            self.detail_activities = result.items;
            self.activity_selected = 0;
        } else {
            self.detail_activities.extend(result.items);
        }

        self.activity_next_cursor = if result.next_cursor.is_empty() {
            None
        } else {
            Some(result.next_cursor)
        };

        if self.activity_selected >= self.detail_activities.len() {
            self.activity_selected = self.detail_activities.len().saturating_sub(1);
        }
        if !reset {
            // Preserve list offset when appending; load_more_activities sets offset for new pages.
        } else {
            self.activity_list_state =
                ListState::default().with_selected(Some(self.activity_selected));
        }

        self.activity_loading = false;
        Ok(fetched)
    }

    pub fn has_more_activities(&self) -> bool {
        self.activity_next_cursor.is_some()
    }

    pub fn load_more_activities(&mut self) -> bool {
        let prev_len = self.detail_activities.len();
        match self.fetch_global_activities(false) {
            Ok(0) => false,
            Ok(n) => {
                if self.detail_activities.len() > prev_len {
                    // Land on the first row of the new page with it at the top of the viewport.
                    self.activity_selected = prev_len;
                    self.activity_list_state = ListState::default()
                        .with_offset(prev_len)
                        .with_selected(Some(prev_len));
                }
                let more = if self.has_more_activities() {
                    " (more available — ] or j at end)"
                } else {
                    ""
                };
                self.set_status(format!(
                    "Loaded {n} more — {} events total{more}",
                    self.detail_activities.len()
                ));
                true
            }
            Err(e) => {
                self.handle_client_error("load activity feed", e);
                false
            }
        }
    }

    pub fn activity_scroll_down(&mut self) {
        let at_bottom = self.activity_selected + 1 >= self.detail_activities.len();
        if at_bottom && self.has_more_activities() {
            self.load_more_activities();
            return;
        }
        self.activity_selected = self
            .activity_selected
            .saturating_add(1)
            .min(self.detail_activities.len().saturating_sub(1));
        self.activity_list_state
            .select(Some(self.activity_selected));
    }

    pub fn board_states() -> [&'static str; BOARD_COLUMN_COUNT] {
        [
            proto::STATE_BACKLOG,
            proto::STATE_TODO,
            proto::STATE_IN_PROGRESS,
            proto::STATE_REVIEW,
            proto::STATE_DONE,
        ]
    }

    pub fn board_state_for_column(col: usize) -> &'static str {
        Self::board_states()[col.min(BOARD_COLUMN_COUNT - 1)]
    }

    pub fn board_issue_indices(&self, col: usize) -> Vec<usize> {
        let state = Self::board_state_for_column(col);
        self.issues
            .iter()
            .enumerate()
            .filter(|(_, issue)| issue.state == state)
            .map(|(idx, _)| idx)
            .collect()
    }

    pub fn board_col_count(&self, col: usize) -> usize {
        self.board_issue_indices(col).len()
    }

    pub fn board_issue_at(&self, col: usize, row: usize) -> Option<&proto::Issue> {
        self.board_issue_indices(col)
            .get(row)
            .map(|&idx| &self.issues[idx])
    }

    pub fn enter_board_view(&mut self) {
        self.view = View::Board;
        self.focus = FocusPane::Board;
        self.board_detail_open = false;
        self.set_status(
            "Board — h/l column · {/} move issue · j/k scroll · s state · Enter detail".into(),
        );
        self.apply_filter_and_refetch();
        self.sync_board_selection();
    }

    pub fn sync_board_selection(&mut self) {
        for col in 0..BOARD_COLUMN_COUNT {
            let count = self.board_col_count(col);
            if count > 0 {
                self.board_column = col;
                let row = self.board_selected[col].min(count - 1);
                self.board_selected[col] = row;
                self.select_board_issue(col, row);
                return;
            }
        }
        self.board_column = 0;
        self.board_selected[0] = 0;
    }

    pub fn select_board_issue(&mut self, col: usize, row: usize) {
        if let Some(issue) = self.board_issue_at(col, row) {
            if let Some(global_idx) = self.issues.iter().position(|i| i.id == issue.id) {
                self.board_column = col;
                self.board_selected[col] = row;
                self.board_list_states[col].select(Some(row));
                self.select_issue(global_idx);
            }
        }
    }

    pub fn board_scroll_down(&mut self) {
        let col = self.board_column;
        let count = self.board_col_count(col);
        if count == 0 {
            return;
        }
        let next = self.board_selected[col].saturating_add(1).min(count - 1);
        self.select_board_issue(col, next);
    }

    pub fn board_scroll_up(&mut self) {
        let col = self.board_column;
        if self.board_col_count(col) == 0 {
            return;
        }
        let next = self.board_selected[col].saturating_sub(1);
        self.select_board_issue(col, next);
    }

    pub fn board_shift_column(&mut self, delta: i32) {
        let new_col =
            (self.board_column as i32 + delta).clamp(0, BOARD_COLUMN_COUNT as i32 - 1) as usize;
        if new_col == self.board_column {
            return;
        }
        self.board_column = new_col;
        let state_name = Self::board_state_for_column(new_col);
        let count = self.board_col_count(new_col);
        if count > 0 {
            let row = self.board_selected[new_col].min(count.saturating_sub(1));
            self.select_board_issue(new_col, row);
            self.set_status(format!("Column: {state_name} ({count} issues)"));
        } else {
            self.board_list_states[new_col].select(None);
            self.set_status(format!("Column: {state_name} (empty)"));
        }
    }

    fn clamp_board_selection_after_change(&mut self, col: usize) {
        let count = self.board_col_count(col);
        if count == 0 {
            self.board_selected[col] = 0;
            self.sync_board_selection();
        } else if self.board_selected[col] >= count {
            self.board_selected[col] = count - 1;
            self.select_board_issue(col, self.board_selected[col]);
        } else {
            self.select_board_issue(col, self.board_selected[col]);
        }
    }

    pub fn move_board_issue_column(&mut self, delta: i32) {
        let col = self.board_column;
        let row = self.board_selected[col];
        let Some(issue) = self.board_issue_at(col, row).cloned() else {
            return;
        };
        let new_col = (col as i32 + delta).clamp(0, BOARD_COLUMN_COUNT as i32 - 1) as usize;
        if new_col == col {
            return;
        }
        let new_state = Self::board_state_for_column(new_col);
        self.update_issue_state(&issue, new_state);
        self.clamp_board_selection_after_change(col);
    }

    pub fn cycle_selected_issue_state(&mut self, reverse: bool) {
        let Some(issue) = self.issues.get(self.selected_issue_idx).cloned() else {
            return;
        };
        let next = next_issue_state(&issue.state, reverse, self.forbid_done_to_backlog);
        self.update_issue_state(&issue, next);
        if self.view == View::Board {
            self.clamp_board_selection_after_change(self.board_column);
        }
    }

    pub fn tick_status_bar(&mut self) {
        if self.status_marquee_active {
            self.status_marquee_offset = self.status_marquee_offset.wrapping_add(1);
        }
    }

    pub fn update_issue_state(&mut self, issue: &proto::Issue, new_state: &str) {
        self.update_issue_state_inner(issue, new_state, true);
    }

    fn push_undo_state(&mut self, issue: &proto::Issue, previous_state: &str, applied_state: &str) {
        if previous_state == applied_state {
            return;
        }
        self.undo_stack.push(UndoAction::State {
            issue_id: issue.id.clone(),
            issue_key: issue.issue_key.clone(),
            previous_state: previous_state.to_string(),
            applied_state: applied_state.to_string(),
        });
        if self.undo_stack.len() > UNDO_STACK_LIMIT {
            let drop = self.undo_stack.len() - UNDO_STACK_LIMIT;
            self.undo_stack.drain(0..drop);
        }
    }

    fn fetch_issue_by_id(&mut self, issue_id: &str) -> Result<proto::Issue> {
        let params = proto::IssueGetParams {
            issue_id: issue_id.to_string(),
        };
        let params_value = serde_json::to_value(params)?;
        let result: proto::IssueGetResult = self
            .client
            .call_typed(proto::METHOD_ISSUE_GET, Some(params_value))?;
        Ok(result.issue)
    }

    pub fn undo_last_action(&mut self) {
        let Some(action) = self.undo_stack.pop() else {
            self.set_status("Nothing to undo".into());
            return;
        };
        match action {
            UndoAction::State {
                issue_id,
                issue_key,
                previous_state,
                applied_state,
            } => {
                let issue = match self.issues.iter().find(|i| i.id == issue_id).cloned() {
                    Some(issue) => issue,
                    None => match self.fetch_issue_by_id(&issue_id) {
                        Ok(issue) => issue,
                        Err(e) => {
                            self.handle_client_error("fetch issue for undo", e);
                            return;
                        }
                    },
                };
                self.update_issue_state_inner(&issue, &previous_state, false);
                self.set_status(format!(
                    "Undid: {issue_key} {applied_state} → {previous_state}"
                ));
            }
        }
    }

    fn update_issue_state_inner(
        &mut self,
        issue: &proto::Issue,
        new_state: &str,
        record_undo: bool,
    ) {
        if self.connection_lost && !self.try_reconnect_quiet() {
            return;
        }
        let params = proto::IssueUpdateStateParams {
            issue_id: issue.id.clone(),
            state: new_state.to_string(),
            expected_version: issue.version,
            idempotency_key: None,
        };
        match serde_json::to_value(params) {
            Ok(params_value) => match self
                .client
                .call(proto::METHOD_ISSUE_UPDATE_STATE, Some(params_value))
            {
                Ok(resp) => {
                    if let Some(err) = resp.error {
                        let msg = format_state_update_error(&err, issue, new_state);
                        self.set_status(msg);
                    } else {
                        if record_undo {
                            self.push_undo_state(issue, &issue.state, new_state);
                        }
                        self.set_status(format!("{} → {}", issue.issue_key, new_state));
                        if let Err(e) = self.fetch_all_issues() {
                            self.handle_client_error("refresh issues", e);
                        } else if let Err(e) = self.load_issue_detail(&issue.id) {
                            self.handle_client_error("refresh issue detail", e);
                        }
                    }
                }
                Err(e) => self.handle_client_error("update issue state", e),
            },
            Err(e) => self.set_status(format!("Serialization error: {e}")),
        }
    }

    pub fn selected_issue(&self) -> Option<&proto::Issue> {
        self.issues.get(self.selected_issue_idx)
    }

    pub fn refresh_selected_issue(&mut self) {
        let Some(issue_id) = self.selected_issue().map(|i| i.id.clone()) else {
            return;
        };
        if let Err(e) = self.fetch_all_issues() {
            self.handle_client_error("refresh issues", e);
            return;
        }
        if let Some(idx) = self.issues.iter().position(|i| i.id == issue_id) {
            self.selected_issue_idx = idx;
        }
        if let Err(e) = self.load_issue_detail(&issue_id) {
            self.handle_client_error("refresh issue detail", e);
        }
    }

    pub fn format_sort_label(&self) -> String {
        let field = if self.issue_sort == "state_importance" {
            "workflow"
        } else {
            self.issue_sort.as_str()
        };
        let dir = if self.issue_sort_desc { "desc" } else { "asc" };
        format!("sort: {field} {dir}")
    }

    pub fn set_issue_sort_field(&mut self, field: &str) {
        self.issue_sort = field.to_string();
        if field == "state_importance" {
            self.issue_sort_desc = false;
        }
        self.set_status(format!(
            "Sort: {} {}",
            field,
            if self.issue_sort_desc { "desc" } else { "asc" }
        ));
        self.apply_filter_and_refetch();
    }

    pub fn toggle_issue_sort_order(&mut self) {
        self.issue_sort_desc = !self.issue_sort_desc;
        self.set_status(format!(
            "Sort: {} {}",
            self.issue_sort,
            if self.issue_sort_desc { "desc" } else { "asc" }
        ));
        self.apply_filter_and_refetch();
    }

    pub fn cycle_issue_priority(&mut self) {
        let Some(issue) = self.selected_issue().cloned() else {
            self.set_status("Select an issue first".into());
            return;
        };
        const PRIORITIES: &[&str] = &[
            proto::PRIORITY_URGENT,
            proto::PRIORITY_HIGH,
            proto::PRIORITY_MEDIUM,
            proto::PRIORITY_LOW,
            proto::PRIORITY_NONE,
        ];
        let next = PRIORITIES
            .iter()
            .position(|p| *p == issue.priority.as_str())
            .map(|i| (i + 1) % PRIORITIES.len())
            .unwrap_or(0);
        let priority = PRIORITIES[next];
        let params = proto::IssueSetPriorityParams {
            issue_id: issue.id.clone(),
            priority: priority.to_string(),
            expected_version: issue.version,
            idempotency_key: None,
        };
        self.rpc_mutate(
            proto::METHOD_ISSUE_SET_PRIORITY,
            "set priority",
            params,
            |app| app.refresh_selected_issue(),
        );
    }

    pub fn cycle_issue_assignee(&mut self) {
        let Some(issue) = self.selected_issue().cloned() else {
            self.set_status("Select an issue first".into());
            return;
        };
        let me = self.client.actor.id.clone();
        let next = match issue.assignee_id.as_deref() {
            None => Some(me),
            Some(current) if current == me => None,
            Some(_) => Some(me),
        };
        let params = proto::IssueSetAssigneeParams {
            issue_id: issue.id.clone(),
            actor_id: next.clone(),
            idempotency_key: None,
        };
        let label = next
            .as_ref()
            .map(|id| format!("@{}", self.actor_display_name(id)))
            .unwrap_or_else(|| "unassigned".into());
        self.rpc_mutate_with_status(
            proto::METHOD_ISSUE_SET_ASSIGNEE,
            "set assignee",
            params,
            format!("{} assignee → {label}", issue.issue_key),
            |app| app.refresh_selected_issue(),
        );
    }

    pub fn cycle_issue_label(&mut self) {
        let Some(issue) = self.selected_issue().cloned() else {
            self.set_status("Select an issue first".into());
            return;
        };
        if self.labels.is_empty() {
            self.set_status("No labels — create via CLI".into());
            return;
        }
        let detail_labels: Vec<String> = self
            .detail_issue
            .as_ref()
            .map(|d| d.refs.labels.iter().map(|l| l.id.clone()).collect())
            .unwrap_or_default();

        let idx = self.label_cycle_idx % self.labels.len();
        let label = self.labels[idx].clone();
        self.label_cycle_idx = (idx + 1) % self.labels.len();

        if detail_labels.iter().any(|id| {
            self.labels
                .iter()
                .find(|l| &l.id == id)
                .map(|l| l.name.as_str())
                == Some(label.name.as_str())
        }) {
            let params = proto::LabelUnassignParams {
                issue_id: issue.id.clone(),
                label_names: vec![label.name.clone()],
                label_ids: vec![],
            };
            self.rpc_mutate_with_status(
                proto::METHOD_LABEL_UNASSIGN,
                "remove label",
                params,
                format!("{} − label {}", issue.issue_key, label.name),
                |app| app.refresh_selected_issue(),
            );
        } else {
            let params = proto::LabelAssignParams {
                issue_id: issue.id.clone(),
                label_names: vec![label.name.clone()],
                label_ids: vec![],
            };
            self.rpc_mutate_with_status(
                proto::METHOD_LABEL_ASSIGN,
                "add label",
                params,
                format!("{} + label {}", issue.issue_key, label.name),
                |app| app.refresh_selected_issue(),
            );
        }
    }

    pub fn detail_scroll_max(&self) -> usize {
        self.detail_total_lines
            .saturating_sub(self.detail_visible_lines)
    }

    pub fn detail_scroll_down(&mut self) {
        if self.detail_scroll < self.detail_scroll_max() {
            self.detail_scroll += 1;
        }
    }

    pub fn detail_scroll_up(&mut self) {
        self.detail_scroll = self.detail_scroll.saturating_sub(1);
    }

    pub fn reset_detail_scroll(&mut self) {
        self.detail_scroll = 0;
    }

    pub fn open_due_modal(&mut self) {
        if self.selected_issue().is_none() {
            self.set_status("Select an issue first".into());
            return;
        }
        let current = self
            .detail_issue
            .as_ref()
            .and_then(|d| d.issue.due_date.clone())
            .unwrap_or_default();
        self.modal = Modal::TextInput(TextInputModal {
            title: "Set due date (YYYY-MM-DD, empty to clear)".into(),
            input: current.clone(),
            cursor: current.len(),
            kind: TextInputKind::DueDate,
        });
    }

    pub fn open_assign_modal(&mut self) {
        if self.selected_issue().is_none() {
            self.set_status("Select an issue first".into());
            return;
        }
        self.modal = Modal::TextInput(TextInputModal {
            title: "Assign to actor handle or ID (empty to unassign)".into(),
            input: String::new(),
            cursor: 0,
            kind: TextInputKind::Assign,
        });
    }

    pub fn open_blocked_by_add_modal(&mut self) {
        if self.selected_issue().is_none() {
            self.set_status("Select an issue first".into());
            return;
        }
        self.modal = Modal::TextInput(TextInputModal {
            title: "Blocked by issue key or ID (that issue blocks this one)".into(),
            input: String::new(),
            cursor: 0,
            kind: TextInputKind::BlockedByAdd,
        });
    }

    pub fn open_blocked_by_remove_modal(&mut self) {
        if self.selected_issue().is_none() {
            self.set_status("Select an issue first".into());
            return;
        }
        self.modal = Modal::TextInput(TextInputModal {
            title: "Remove blocked-by issue key or ID".into(),
            input: String::new(),
            cursor: 0,
            kind: TextInputKind::BlockedByRemove,
        });
    }

    pub fn open_iteration_modal(&mut self) {
        if self.selected_issue().is_none() {
            self.set_status("Select an issue first".into());
            return;
        }
        self.modal = Modal::TextInput(TextInputModal {
            title: "Iteration ID or name (empty to clear)".into(),
            input: String::new(),
            cursor: 0,
            kind: TextInputKind::Iteration,
        });
    }

    pub fn open_restore_modal(&mut self) {
        let prefill = self
            .selected_issue()
            .filter(|issue| {
                issue
                    .deleted_at
                    .as_ref()
                    .is_some_and(|deleted_at| !deleted_at.is_empty())
            })
            .map(|issue| issue.issue_key.clone())
            .unwrap_or_default();
        self.modal = Modal::TextInput(TextInputModal {
            title: "Restore deleted issue key or ID".into(),
            cursor: prefill.len(),
            input: prefill,
            kind: TextInputKind::Restore,
        });
    }

    pub fn enter_deleted_view(&mut self) {
        self.view = View::Deleted;
        self.quick_filters = QuickFilter::default();
        self.set_status("View: deleted".into());
        self.focus = FocusPane::IssueList;
        self.apply_filter_and_refetch();
    }

    pub fn open_comment_modal(&mut self) {
        if self.selected_issue().is_none() {
            self.set_status("Select an issue first".into());
            return;
        }
        self.modal = Modal::TextInput(TextInputModal {
            title: "Add comment (Enter to submit, Esc to cancel)".into(),
            input: String::new(),
            cursor: 0,
            kind: TextInputKind::Comment,
        });
    }

    pub fn open_delete_confirm(&mut self) {
        let Some(issue) = self.selected_issue() else {
            self.set_status("Select an issue first".into());
            return;
        };
        self.modal = Modal::Confirm(ConfirmModal {
            title: "Delete issue".into(),
            message: format!(
                "Delete {} — {}?  [y] confirm  [Esc] cancel",
                issue.issue_key, issue.title
            ),
        });
    }

    fn default_create_project_idx(&self) -> usize {
        if let Some(ref pid) = self.quick_filters.project_id {
            if let Some(i) = self.projects.iter().position(|p| p.id == *pid) {
                return i;
            }
        }
        0
    }

    pub fn open_create_issue_modal(&mut self) {
        if self.projects.is_empty() {
            self.set_status("No projects loaded — press r to refresh".into());
            return;
        }
        let parent_id = self.detail_issue.as_ref().map(|d| d.issue.id.clone());
        crate::log::info(format!("open create issue modal parent={parent_id:?}"));
        self.modal = Modal::CreateIssue(CreateIssueModal {
            project_idx: self.default_create_project_idx(),
            title: String::new(),
            title_cursor: 0,
            description: String::new(),
            description_cursor: 0,
            focused: CreateIssueField::Title,
            parent_id,
        });
    }

    pub fn create_modal_next_field(&mut self, reverse: bool) {
        if let Modal::CreateIssue(ref mut m) = self.modal {
            m.focused = match (m.focused, reverse) {
                (CreateIssueField::Project, false) => CreateIssueField::Title,
                (CreateIssueField::Title, false) => CreateIssueField::Description,
                (CreateIssueField::Description, false) => CreateIssueField::Project,
                (CreateIssueField::Project, true) => CreateIssueField::Description,
                (CreateIssueField::Title, true) => CreateIssueField::Project,
                (CreateIssueField::Description, true) => CreateIssueField::Title,
            };
        }
    }

    pub fn create_modal_cycle_project(&mut self, delta: i32) {
        if let Modal::CreateIssue(ref mut m) = self.modal {
            if self.projects.is_empty() {
                return;
            }
            let len = self.projects.len() as i32;
            let next = (m.project_idx as i32 + delta).rem_euclid(len);
            m.project_idx = next as usize;
        }
    }

    pub fn create_modal_insert_char(&mut self, c: char) {
        if let Modal::CreateIssue(ref mut m) = self.modal {
            match m.focused {
                CreateIssueField::Title => {
                    m.title.insert(m.title_cursor, c);
                    m.title_cursor += 1;
                }
                CreateIssueField::Description => {
                    m.description.insert(m.description_cursor, c);
                    m.description_cursor += 1;
                }
                CreateIssueField::Project => {}
            }
        }
    }

    pub fn create_modal_delete_char(&mut self) {
        if let Modal::CreateIssue(ref mut m) = self.modal {
            match m.focused {
                CreateIssueField::Title if m.title_cursor > 0 => {
                    m.title_cursor -= 1;
                    m.title.remove(m.title_cursor);
                }
                CreateIssueField::Description if m.description_cursor > 0 => {
                    m.description_cursor -= 1;
                    m.description.remove(m.description_cursor);
                }
                _ => {}
            }
        }
    }

    pub fn submit_create_issue(&mut self) {
        let Modal::CreateIssue(m) = self.modal.clone() else {
            return;
        };
        if m.title.trim().is_empty() {
            self.set_status("Title is required".into());
            return;
        }
        let Some(project) = self.projects.get(m.project_idx) else {
            self.set_status("Select a project".into());
            return;
        };
        let title = m.title.trim().to_string();
        let description = if m.description.trim().is_empty() {
            None
        } else {
            Some(m.description.trim().to_string())
        };
        let idempotency_key = Some(format!(
            "tui-create-{}",
            std::time::SystemTime::now()
                .duration_since(std::time::UNIX_EPOCH)
                .map(|d| d.as_nanos())
                .unwrap_or(0)
        ));
        let params = proto::IssueCreateParams {
            project_id: project.id.clone(),
            title: title.clone(),
            description,
            state: None,
            priority: None,
            parent_id: m.parent_id.clone(),
            iteration_id: None,
            assignee_id: None,
            due_date: None,
            labels: vec![],
            idempotency_key,
        };
        crate::log::info(format!(
            "create issue project={} title={title:?} parent={:?}",
            project.id, m.parent_id
        ));
        self.modal = Modal::None;
        if self.connection_lost && !self.try_reconnect_quiet() {
            return;
        }
        match serde_json::to_value(&params) {
            Ok(value) => match self.client.call(proto::METHOD_ISSUE_CREATE, Some(value)) {
                Ok(resp) => {
                    if let Some(err) = resp.error {
                        crate::log::error(format!("create issue failed: {:?}", err));
                        self.set_status(format!("create issue failed: {:?}", err));
                    } else if let Some(result) = resp.result {
                        match serde_json::from_value::<proto::Issue>(result) {
                            Ok(issue) => {
                                crate::log::info(format!("created {}", issue.issue_key));
                                self.set_status(format!("Created {}", issue.issue_key));
                                if let Err(e) = self.fetch_all_issues() {
                                    self.handle_client_error("refresh issues", e);
                                    return;
                                }
                                if let Some(idx) = self.issues.iter().position(|i| i.id == issue.id)
                                {
                                    self.select_issue(idx);
                                }
                            }
                            Err(e) => {
                                crate::log::error(format!("parse create issue result: {e}"));
                                self.set_status(format!("Created issue but parse failed: {e}"));
                                let _ = self.fetch_all_issues();
                            }
                        }
                    }
                }
                Err(e) => self.handle_client_error("create issue", e),
            },
            Err(e) => self.set_status(format!("Serialization error: {e}")),
        }
    }

    pub fn cancel_modal(&mut self) {
        self.modal = Modal::None;
    }

    pub fn modal_insert_char(&mut self, c: char) {
        if let Modal::TextInput(ref mut m) = self.modal {
            m.input.insert(m.cursor, c);
            m.cursor += 1;
        }
    }

    pub fn modal_delete_char(&mut self) {
        if let Modal::TextInput(ref mut m) = self.modal {
            if m.cursor > 0 {
                m.cursor -= 1;
                m.input.remove(m.cursor);
            }
        }
    }

    pub fn submit_modal(&mut self) {
        match self.modal.clone() {
            Modal::TextInput(m) => match m.kind {
                TextInputKind::DueDate => self.submit_due_modal(m.input),
                TextInputKind::Comment => self.submit_comment_modal(m.input),
                TextInputKind::Assign => self.submit_assign_modal(m.input),
                TextInputKind::BlockedByAdd => self.submit_blocked_by_modal(m.input, true),
                TextInputKind::BlockedByRemove => self.submit_blocked_by_modal(m.input, false),
                TextInputKind::Iteration => self.submit_iteration_modal(m.input),
                TextInputKind::Restore => self.submit_restore_modal(m.input),
            },
            Modal::Confirm(_) => {}
            Modal::CreateIssue(_) => self.submit_create_issue(),
            Modal::None => {}
        }
    }

    pub fn confirm_modal(&mut self) {
        let Some(issue) = self.selected_issue().cloned() else {
            self.cancel_modal();
            return;
        };
        let params = proto::IssueDeleteParams {
            issue_id: issue.id.clone(),
            idempotency_key: None,
        };
        self.modal = Modal::None;
        self.rpc_mutate_with_status(
            proto::METHOD_ISSUE_DELETE,
            "delete issue",
            params,
            format!("Deleted {}", issue.issue_key),
            |app| {
                app.detail_issue = None;
                app.detail_activities.clear();
                app.detail_comments.clear();
                let _ = app.fetch_all_issues();
            },
        );
    }

    fn submit_due_modal(&mut self, input: String) {
        let Some(issue) = self.selected_issue().cloned() else {
            self.cancel_modal();
            return;
        };
        let due = if input.trim().is_empty() {
            None
        } else {
            Some(input.trim().to_string())
        };
        let params = proto::IssueSetDueParams {
            issue_id: issue.id.clone(),
            due_date: due.clone(),
            expected_version: issue.version,
            idempotency_key: None,
        };
        self.modal = Modal::None;
        let label = due.unwrap_or_else(|| "cleared".into());
        self.rpc_mutate_with_status(
            proto::METHOD_ISSUE_SET_DUE,
            "set due date",
            params,
            format!("{} due → {label}", issue.issue_key),
            |app| app.refresh_selected_issue(),
        );
    }

    fn submit_assign_modal(&mut self, input: String) {
        let Some(issue) = self.selected_issue().cloned() else {
            self.cancel_modal();
            return;
        };
        let actor = input.trim();
        let actor_id = if actor.is_empty() {
            None
        } else {
            Some(actor.to_string())
        };
        let label = actor_id.clone().unwrap_or_else(|| "unassigned".into());
        let params = proto::IssueSetAssigneeParams {
            issue_id: issue.id.clone(),
            actor_id,
            idempotency_key: None,
        };
        self.modal = Modal::None;
        self.rpc_mutate_with_status(
            proto::METHOD_ISSUE_SET_ASSIGNEE,
            "set assignee",
            params,
            format!("{} assignee → {label}", issue.issue_key),
            |app| app.refresh_selected_issue(),
        );
    }

    fn submit_blocked_by_modal(&mut self, input: String, add: bool) {
        let Some(issue) = self.selected_issue().cloned() else {
            self.cancel_modal();
            return;
        };
        let other = input.trim();
        if other.is_empty() {
            self.set_status("Enter the blocking issue key or ID".into());
            return;
        }
        let Some(blocker_id) = self.resolve_issue_id(other) else {
            return;
        };
        if blocker_id == issue.id {
            self.set_status("An issue cannot be blocked by itself".into());
            return;
        }
        // Selected issue is blocked by the entered issue.
        let (blocking_issue_id, blocked_issue_id) = blocked_by_edge(&issue.id, &blocker_id);
        self.modal = Modal::None;
        if add {
            let params = proto::DependencyAddParams {
                blocking_issue_id,
                blocked_issue_id,
                idempotency_key: None,
            };
            self.rpc_mutate_with_status(
                proto::METHOD_DEPENDENCY_ADD,
                "add dependency",
                params,
                format!("{} blocked by {other}", issue.issue_key),
                |app| app.refresh_selected_issue(),
            );
        } else {
            let params = proto::DependencyRemoveParams {
                blocking_issue_id,
                blocked_issue_id,
                idempotency_key: None,
            };
            self.rpc_mutate_with_status(
                proto::METHOD_DEPENDENCY_REMOVE,
                "remove dependency",
                params,
                format!("{} no longer blocked by {other}", issue.issue_key),
                |app| app.refresh_selected_issue(),
            );
        }
    }

    fn resolve_issue_id(&mut self, id_or_key: &str) -> Option<String> {
        let params = proto::IssueGetParams {
            issue_id: id_or_key.to_string(),
        };
        let params_value = match serde_json::to_value(params) {
            Ok(value) => value,
            Err(e) => {
                self.set_status(format!("Serialization error: {e}"));
                return None;
            }
        };
        match self
            .client
            .call_typed::<proto::IssueGetResult>(proto::METHOD_ISSUE_GET, Some(params_value))
        {
            Ok(result) => Some(result.issue.id),
            Err(e) => {
                self.handle_client_error("resolve issue", e);
                None
            }
        }
    }

    fn submit_iteration_modal(&mut self, input: String) {
        let Some(issue) = self.selected_issue().cloned() else {
            self.cancel_modal();
            return;
        };
        let trimmed = input.trim();
        let iteration_id = if trimmed.is_empty() {
            None
        } else {
            match resolve_iteration_ref(&self.iterations, &issue.project_id, trimmed) {
                Ok(id) => Some(id),
                Err(message) => {
                    self.set_status(message);
                    return;
                }
            }
        };
        let label = iteration_id
            .as_ref()
            .and_then(|id| self.iterations.iter().find(|iteration| &iteration.id == id))
            .map(|iteration| iteration.name.clone())
            .unwrap_or_else(|| "cleared".into());
        let params = proto::IssueChangeIterationParams {
            issue_id: issue.id.clone(),
            iteration_id,
            expected_version: issue.version,
            idempotency_key: None,
        };
        self.modal = Modal::None;
        self.rpc_mutate_with_status(
            proto::METHOD_ISSUE_CHANGE_ITERATION,
            "set iteration",
            params,
            format!("{} iteration → {label}", issue.issue_key),
            |app| app.refresh_selected_issue(),
        );
    }

    fn submit_restore_modal(&mut self, input: String) {
        let id_or_key = input.trim();
        if id_or_key.is_empty() {
            self.set_status("Enter the deleted issue key or ID".into());
            return;
        }
        let params = proto::IssueRestoreParams {
            issue_id: id_or_key.to_string(),
        };
        self.modal = Modal::None;
        self.rpc_mutate_with_status(
            proto::METHOD_ISSUE_RESTORE,
            "restore issue",
            params,
            format!("Restored {id_or_key}"),
            |app| {
                let _ = app.fetch_all_issues();
            },
        );
    }

    fn submit_comment_modal(&mut self, input: String) {
        let Some(issue) = self.selected_issue().cloned() else {
            self.cancel_modal();
            return;
        };
        if input.trim().is_empty() {
            self.set_status("Comment cannot be empty".into());
            return;
        }
        let params = proto::CommentAddParams {
            issue_id: issue.id.clone(),
            author_id: self.client.actor.id.clone(),
            body: input.trim().to_string(),
            idempotency_key: None,
        };
        self.modal = Modal::None;
        self.rpc_mutate_with_status(
            proto::METHOD_COMMENT_ADD,
            "add comment",
            params,
            format!("Comment added to {}", issue.issue_key),
            |app| app.refresh_selected_issue(),
        );
    }

    fn rpc_mutate<P: serde::Serialize>(
        &mut self,
        method: &str,
        op: &str,
        params: P,
        on_success: fn(&mut App),
    ) {
        self.rpc_mutate_with_status(method, op, params, String::new(), on_success);
    }

    fn rpc_mutate_with_status<P: serde::Serialize>(
        &mut self,
        method: &str,
        op: &str,
        params: P,
        success_msg: String,
        on_success: fn(&mut App),
    ) {
        if self.connection_lost && !self.try_reconnect_quiet() {
            return;
        }
        match serde_json::to_value(params) {
            Ok(value) => match self.client.call(method, Some(value)) {
                Ok(resp) => {
                    if let Some(err) = resp.error {
                        self.set_status(format!("{op} failed: {:?}", err));
                    } else {
                        if !success_msg.is_empty() {
                            self.set_status(success_msg);
                        }
                        on_success(self);
                    }
                }
                Err(e) => self.handle_client_error(op, e),
            },
            Err(e) => self.set_status(format!("Serialization error: {e}")),
        }
    }

    pub fn activity_feed_title(&self) -> String {
        let mut title = format!(
            " Activity Feed (global, {} loaded",
            self.detail_activities.len()
        );
        if self.has_more_activities() {
            title.push('+');
        }
        if self.activity_loading {
            title.push_str(", loading…");
        }
        title.push_str(") ");
        title
    }

    pub fn enter_activity_view(&mut self) {
        self.view = View::Activity;
        self.focus = FocusPane::Detail;
        self.activity_selected = 0;
        self.activity_next_cursor = None;
        match self.fetch_global_activities(true) {
            Ok(_) => {
                let more = if self.has_more_activities() {
                    " · ] load more"
                } else {
                    ""
                };
                self.set_status(format!(
                    "Activity feed (global) — {} events · j/k scroll{more}",
                    self.detail_activities.len()
                ));
            }
            Err(e) => self.handle_client_error("load activity feed", e),
        }
    }

    pub fn activity_issue_label(&self, issue_id: &Option<String>) -> String {
        issue_id
            .as_ref()
            .map(|id| {
                self.issues
                    .iter()
                    .find(|i| &i.id == id)
                    .map(|i| i.issue_key.clone())
                    .unwrap_or_else(|| abbreviate_actor_id(id))
            })
            .unwrap_or_else(|| "—".into())
    }

    pub fn fetch_issue_comments(&mut self, issue_id: &str) -> Result<()> {
        let params = proto::CommentListParams {
            issue_id: issue_id.to_string(),
            page: proto::PageRequest {
                limit: 50,
                cursor: None,
                sort: None,
                order: None,
                filter: None,
            },
        };
        let params_value = serde_json::to_value(params)?;
        let result: proto::PageResponse<proto::IssueComment> = self
            .client
            .call_typed(proto::METHOD_COMMENT_LIST, Some(params_value))?;
        self.detail_comments = result.items;
        Ok(())
    }

    /// Project scope for sidebar iterations/labels when a project filter is active.
    fn sidebar_project_scope(&self) -> Option<String> {
        if let Some(ref pid) = self.quick_filters.project_id {
            if self.projects.iter().any(|p| &p.id == pid) {
                return Some(pid.clone());
            }
        }
        None
    }

    pub fn fetch_iterations(&mut self) -> Result<()> {
        let params = proto::IterationListParams {
            project_id: self.sidebar_project_scope(),
            page: proto::PageRequest {
                limit: 200,
                cursor: None,
                sort: None,
                order: None,
                filter: None,
            },
        };
        let params_value = serde_json::to_value(params)?;
        let result: proto::PageResponse<proto::Iteration> = self
            .client
            .call_typed(proto::METHOD_ITERATION_LIST, Some(params_value))?;
        self.iterations = result.items;
        Ok(())
    }

    pub fn fetch_labels(&mut self) -> Result<()> {
        let params = proto::LabelListParams {
            project_id: self.sidebar_project_scope(),
            page: proto::PageRequest {
                limit: 200,
                cursor: None,
                sort: None,
                order: None,
                filter: None,
            },
        };
        let params_value = serde_json::to_value(params)?;
        let result: proto::PageResponse<proto::Label> = self
            .client
            .call_typed(proto::METHOD_LABEL_LIST, Some(params_value))?;
        self.labels = result.items;
        Ok(())
    }

    pub fn fetch_sidebar_metadata(&mut self) -> Result<()> {
        self.fetch_iterations()?;
        self.fetch_labels()?;
        Ok(())
    }

    pub fn fetch_actors(&mut self) -> Result<()> {
        let params = proto::AgentListParams {
            page: proto::PageRequest {
                limit: 200,
                cursor: None,
                sort: None,
                order: None,
                filter: None,
            },
        };
        let params_value = serde_json::to_value(params)?;
        let result: proto::PageResponse<proto::AgentResult> = self
            .client
            .call_typed(proto::METHOD_AGENT_LIST, Some(params_value))?;
        self.actors = result.items.into_iter().map(|a| (a.id, a.name)).collect();
        Ok(())
    }

    /// Display name for an actor id; falls back to a short id prefix.
    pub fn actor_display_name(&self, id: &str) -> String {
        self.actors
            .get(id)
            .cloned()
            .unwrap_or_else(|| abbreviate_actor_id(id))
    }

    #[allow(dead_code)]
    pub fn search_issues(&mut self, query: &str) -> Result<()> {
        self.loading = true;
        let params = proto::SearchIssuesParams {
            query: query.to_string(),
            page: proto::PageRequest {
                limit: 50,
                cursor: None,
                sort: None,
                order: None,
                filter: None,
            },
        };
        let params_value = serde_json::to_value(params)?;
        let result: proto::PageResponse<proto::SearchResult> = self
            .client
            .call_typed(proto::METHOD_SEARCH_ISSUES, Some(params_value))?;
        let search_items = result.items;
        self.issues = search_items.iter().map(|sr| sr.issue.clone()).collect();
        self.view = View::Search;
        self.search_query = query.to_string();
        self.loading = false;
        Ok(())
    }

    pub fn refresh(&mut self) {
        if self.connection_lost {
            if let Err(e) = self.reconnect() {
                self.set_status(format!("Reconnect failed: {e}"));
            }
            return;
        }
        self.refresh_data();
    }

    fn refresh_data(&mut self) {
        if let Err(e) = self.fetch_projects() {
            self.handle_client_error("load projects", e);
        }
        if let Err(e) = self.fetch_actors() {
            self.handle_client_error("load actors", e);
        }
        if let Err(e) = self.fetch_all_issues() {
            self.handle_client_error("load issues", e);
        }
        if let Err(e) = self.fetch_iterations() {
            self.handle_client_error("load iterations", e);
        }
        if let Err(e) = self.fetch_labels() {
            self.handle_client_error("load labels", e);
        }
        if self.view == View::Activity {
            if let Err(e) = self.fetch_global_activities(true) {
                self.handle_client_error("refresh activity feed", e);
            }
        } else if let Some(detail) = &self.detail_issue {
            let issue_id = detail.issue.id.clone();
            if let Err(e) = self.load_issue_detail(&issue_id) {
                self.handle_client_error("refresh issue detail", e);
            }
        }
        self.last_refresh = Instant::now();
    }

    pub fn reconnect(&mut self) -> Result<()> {
        crate::log::warn("reconnecting to daemon");
        let client = crate::client::connect(&self.socket_path, &self.token)?;
        let _ = client.subscribe(None)?;
        self.client = client;
        self.connection_lost = false;
        crate::log::info("reconnected to daemon");
        self.set_status("Reconnected to daemon".into());
        self.refresh_data();
        Ok(())
    }

    pub fn sidebar_entries(&self) -> Vec<SidebarEntry> {
        let mut items = Vec::new();
        items.push(SidebarEntry {
            label: "Projects".into(),
            kind: SidebarEntryKind::Header,
            id: None,
            header_count: self.projects.len(),
        });
        for p in &self.projects {
            items.push(SidebarEntry {
                label: format!("  {}", p.identifier),
                kind: SidebarEntryKind::Project,
                id: Some(p.id.clone()),
                header_count: 0,
            });
        }
        items.push(SidebarEntry {
            label: "Iterations".into(),
            kind: SidebarEntryKind::Header,
            id: None,
            header_count: self.iterations.len(),
        });
        for i in &self.iterations {
            items.push(SidebarEntry {
                label: format!("  {}", i.name),
                kind: SidebarEntryKind::Iteration,
                id: Some(i.id.clone()),
                header_count: 0,
            });
        }
        items.push(SidebarEntry {
            label: "Labels".into(),
            kind: SidebarEntryKind::Header,
            id: None,
            header_count: self.labels.len(),
        });
        for l in &self.labels {
            items.push(SidebarEntry {
                label: format!("  {}", l.name),
                kind: SidebarEntryKind::Label,
                id: Some(l.name.clone()),
                header_count: 0,
            });
        }
        items
    }

    /// Cross-project attribute filters cleared when entering project/iteration scope.
    fn clear_cross_project_filters(&mut self) {
        self.quick_filters.label_key = None;
    }

    pub fn has_active_filters(&self) -> bool {
        build_filter_from_quick(&self.quick_filters).is_some()
    }

    pub fn empty_issues_hint(&self) -> String {
        if let Some(summary) = self.filter_summary() {
            format!("No issues match ({summary}) — press f x to clear filters")
        } else {
            "No issues".into()
        }
    }

    fn filter_summary(&self) -> Option<String> {
        let mut parts = Vec::new();
        if let Some(ref pid) = self.quick_filters.project_id {
            let name = self
                .projects
                .iter()
                .find(|p| &p.id == pid)
                .map(|p| p.identifier.clone())
                .unwrap_or_else(|| pid[..8.min(pid.len())].to_string());
            parts.push(format!("project {name}"));
        }
        if let Some(ref iid) = self.quick_filters.iteration_id {
            let name = self
                .iterations
                .iter()
                .find(|i| &i.id == iid)
                .map(|i| i.name.clone())
                .unwrap_or_else(|| iid[..8.min(iid.len())].to_string());
            parts.push(format!("iteration {name}"));
        }
        if let Some(ref key) = self.quick_filters.label_key {
            parts.push(format!("label {key}"));
        }
        if let Some(ref state) = self.quick_filters.state {
            parts.push(format!("state {state}"));
        }
        if self.quick_filters.blocked == Some(true) {
            parts.push("blocked".into());
        }
        if let Some(ref aid) = self.quick_filters.assignee_id {
            parts.push(format!("assignee {}", self.actor_display_name(aid)));
        }
        if let Some(ref priority) = self.quick_filters.priority {
            parts.push(format!("priority {priority}"));
        }
        if self.quick_filters.due_soon {
            parts.push("due soon".into());
        }
        if self.quick_filters.overdue {
            parts.push("overdue".into());
        }
        if parts.is_empty() {
            None
        } else {
            Some(parts.join(", "))
        }
    }

    pub fn format_active_filters(&self) -> Option<String> {
        self.filter_summary()
            .map(|summary| format!("Filter: {summary}"))
    }

    pub fn view_list_title(&self) -> String {
        match self.view {
            View::AllIssues => "All Issues".into(),
            View::Project => self
                .quick_filters
                .project_id
                .as_ref()
                .and_then(|pid| self.projects.iter().find(|p| &p.id == pid))
                .map(|p| format!("Project: {}", p.identifier))
                .unwrap_or_else(|| "Project".into()),
            View::Iteration => self
                .quick_filters
                .iteration_id
                .as_ref()
                .and_then(|iid| self.iterations.iter().find(|i| &i.id == iid))
                .map(|i| format!("Iteration: {}", i.name))
                .unwrap_or_else(|| "Iteration".into()),
            View::Board => "Board".into(),
            View::Backlog => "Backlog".into(),
            View::Mine => "Mine".into(),
            View::Blocked => "Blocked".into(),
            View::Search => "Search".into(),
            View::Activity => "Activity".into(),
            View::Deleted => "Deleted".into(),
        }
    }

    /// Project for `g p`: active filter, sidebar selection, or first project.
    pub fn resolve_current_project_id(&self) -> Option<String> {
        if let Some(ref pid) = self.quick_filters.project_id {
            if self.projects.iter().any(|p| &p.id == pid) {
                return Some(pid.clone());
            }
        }
        if let Some(entry) = self.sidebar_entries().get(self.sidebar_selected) {
            match entry.kind {
                SidebarEntryKind::Project => return entry.id.clone(),
                SidebarEntryKind::Iteration => {
                    if let Some(ref iid) = entry.id {
                        if let Some(iter) = self.iterations.iter().find(|i| &i.id == iid) {
                            return Some(iter.project_id.clone());
                        }
                    }
                }
                _ => {}
            }
        }
        self.projects.first().map(|p| p.id.clone())
    }

    /// Iteration for `g i`: active filter, sidebar selection, in-date-range sprint, or first.
    pub fn resolve_current_iteration_id(&self) -> Option<String> {
        if let Some(ref iid) = self.quick_filters.iteration_id {
            if self.iterations.iter().any(|i| &i.id == iid) {
                return Some(iid.clone());
            }
        }
        if let Some(entry) = self.sidebar_entries().get(self.sidebar_selected) {
            if entry.kind == SidebarEntryKind::Iteration {
                return entry.id.clone();
            }
        }

        let project_id = self.resolve_current_project_id();
        let today = Utc::now().date_naive();
        let in_project =
            |i: &proto::Iteration| project_id.as_ref().is_none_or(|pid| i.project_id == *pid);

        if let Some(active) = self
            .iterations
            .iter()
            .filter(|i| in_project(i))
            .find(|i| iteration_contains_date(i, today))
        {
            return Some(active.id.clone());
        }
        if let Some(first) = self.iterations.iter().find(|i| in_project(i)) {
            return Some(first.id.clone());
        }
        self.iterations.first().map(|i| i.id.clone())
    }

    pub fn enter_project_view(&mut self) {
        let Some(project_id) = self.resolve_current_project_id() else {
            self.set_status("No projects — create via CLI".into());
            return;
        };
        let identifier = self
            .projects
            .iter()
            .find(|p| p.id == project_id)
            .map(|p| p.identifier.clone())
            .unwrap_or_else(|| "?".into());

        self.view = View::Project;
        self.quick_filters.state = None;
        self.quick_filters.assignee_id = None;
        self.quick_filters.blocked = None;
        self.quick_filters.iteration_id = None;
        self.clear_cross_project_filters();
        self.quick_filters.project_id = Some(project_id);
        self.set_status(format!("View: project {identifier}"));
        self.focus = FocusPane::IssueList;
        self.sync_sidebar_to_filters();
        self.apply_filter_and_refetch();
    }

    pub fn enter_iteration_view(&mut self) {
        let Some(iteration_id) = self.resolve_current_iteration_id() else {
            self.set_status("No iterations — create via CLI".into());
            return;
        };
        let (name, project_id) = self
            .iterations
            .iter()
            .find(|i| i.id == iteration_id)
            .map(|i| (i.name.clone(), Some(i.project_id.clone())))
            .unwrap_or_else(|| ("?".into(), None));

        self.view = View::Iteration;
        self.quick_filters.state = None;
        self.quick_filters.assignee_id = None;
        self.quick_filters.blocked = None;
        self.clear_cross_project_filters();
        self.quick_filters.iteration_id = Some(iteration_id);
        self.quick_filters.project_id = project_id;
        self.set_status(format!("View: iteration {name}"));
        self.focus = FocusPane::IssueList;
        self.sync_sidebar_to_filters();
        self.apply_filter_and_refetch();
    }

    fn sync_sidebar_to_filters(&mut self) {
        let entries = self.sidebar_entries();
        let idx = if let Some(ref pid) = self.quick_filters.project_id {
            entries.iter().position(|e| {
                e.kind == SidebarEntryKind::Project && e.id.as_deref() == Some(pid.as_str())
            })
        } else if let Some(ref iid) = self.quick_filters.iteration_id {
            entries.iter().position(|e| {
                e.kind == SidebarEntryKind::Iteration && e.id.as_deref() == Some(iid.as_str())
            })
        } else {
            None
        };
        if let Some(i) = idx {
            self.sidebar_selected = i;
        }
    }

    /// Apply filter from the currently selected sidebar row. Returns true if applied.
    pub fn apply_sidebar_selection(&mut self) -> bool {
        let entry = match self.sidebar_entries().get(self.sidebar_selected) {
            Some(e) => e.clone(),
            None => return false,
        };
        match entry.kind {
            SidebarEntryKind::Header => return false,
            SidebarEntryKind::Project => {
                self.clear_cross_project_filters();
                self.quick_filters.project_id = entry.id.clone();
                self.quick_filters.iteration_id = None;
                self.view = View::Project;
                let name = entry.label.trim();
                self.set_status(format!("Filter: project {name}"));
            }
            SidebarEntryKind::Iteration => {
                self.clear_cross_project_filters();
                self.quick_filters.iteration_id = entry.id.clone();
                if let Some(ref iid) = entry.id {
                    if let Some(iter) = self.iterations.iter().find(|i| &i.id == iid) {
                        self.quick_filters.project_id = Some(iter.project_id.clone());
                    }
                }
                self.view = View::Iteration;
                let name = entry.label.trim();
                self.set_status(format!("Filter: iteration {name}"));
            }
            SidebarEntryKind::Label => {
                self.quick_filters.label_key = entry.id.clone();
                let name = entry.label.trim();
                self.set_status(format!("Filter: label {name}"));
            }
        }
        self.apply_filter_and_refetch();
        self.focus = FocusPane::IssueList;
        true
    }

    pub fn apply_filter_and_refetch(&mut self) {
        self.selected_issue_idx = 0;
        if let Err(e) = self.fetch_sidebar_metadata() {
            self.handle_client_error("load sidebar", e);
        }
        match self.fetch_all_issues() {
            Ok(()) => {
                if !self.issues.is_empty() {
                    self.select_issue(0);
                } else {
                    self.detail_issue = None;
                    self.detail_activities.clear();
                    self.detail_comments.clear();
                    if self.has_active_filters() {
                        self.set_status(self.empty_issues_hint());
                    }
                }
            }
            Err(e) => self.handle_client_error("load issues", e),
        }
    }

    /// Return to the standard 3-pane All Issues layout (sidebar + list + detail).
    pub fn restore_all_issues_view(&mut self) {
        self.view = View::AllIssues;
        self.focus = FocusPane::IssueList;
    }

    pub fn reset_to_all_issues(&mut self, clear_filters: bool, status: &str) {
        if clear_filters {
            self.quick_filters = QuickFilter::default();
        }
        self.restore_all_issues_view();
        self.set_status(status.into());
        self.apply_filter_and_refetch();
    }

    pub fn cycle_label_filter(&mut self) {
        if self.labels.is_empty() {
            self.set_status("No labels — create via CLI".into());
            return;
        }
        let next_idx = match &self.quick_filters.label_key {
            Some(current) => self
                .labels
                .iter()
                .position(|l| l.name == *current)
                .map(|i| (i + 1) % self.labels.len())
                .unwrap_or(0),
            None => 0,
        };
        let label = &self.labels[next_idx];
        self.quick_filters.label_key = Some(label.name.clone());
        self.set_status(format!("Filter: label {}", label.name));
        self.apply_filter_and_refetch();
    }

    pub fn cycle_priority_filter(&mut self) {
        const PRIORITIES: &[&str] = &[
            proto::PRIORITY_URGENT,
            proto::PRIORITY_HIGH,
            proto::PRIORITY_MEDIUM,
            proto::PRIORITY_LOW,
            proto::PRIORITY_NONE,
        ];
        let next = match &self.quick_filters.priority {
            Some(current) => PRIORITIES
                .iter()
                .position(|p| *p == current.as_str())
                .map(|i| (i + 1) % PRIORITIES.len())
                .unwrap_or(0),
            None => 0,
        };
        let priority = PRIORITIES[next].to_string();
        self.quick_filters.priority = Some(priority.clone());
        self.set_status(format!("Filter: priority {priority}"));
        self.apply_filter_and_refetch();
    }

    pub fn select_issue(&mut self, idx: usize) {
        if idx >= self.issues.len() {
            return;
        }
        if self.connection_lost && !self.try_reconnect_quiet() {
            return;
        }
        self.selected_issue_idx = idx;
        self.reset_detail_scroll();
        let issue_id = self.issues[idx].id.clone();
        if let Err(e) = self.load_issue_detail(&issue_id) {
            self.handle_client_error("load issue detail", e);
        }
    }

    fn load_issue_detail(&mut self, issue_id: &str) -> Result<()> {
        self.fetch_issue_detail(issue_id)?;
        self.fetch_issue_activities(issue_id)?;
        self.fetch_issue_comments(issue_id)?;
        Ok(())
    }

    fn try_reconnect_quiet(&mut self) -> bool {
        self.reconnect().is_ok()
    }

    fn handle_client_error(&mut self, op: &str, err: anyhow::Error) {
        crate::log::error(format!("{op} failed: {err}"));
        if is_connection_error(&err) {
            self.connection_lost = true;
            self.set_status(format!(
                "Connection lost during {op} — press r to reconnect"
            ));
        } else if let Some(client_err) = err.downcast_ref::<crate::client::ClientError>() {
            let detail = client_err
                .data
                .as_ref()
                .map(|d| format!(" ({d})"))
                .unwrap_or_default();
            self.set_status(format!(
                "{op} failed: client error {}: {}{detail}",
                client_err.code, client_err.message
            ));
        } else {
            self.set_status(format!("{op} failed: {err}"));
        }
    }

    pub fn set_status(&mut self, msg: String) {
        self.status_message = Some((msg, Instant::now()));
    }

    pub fn add_notification_toast(&mut self, msg: String) {
        self.notifications.push(NotificationToast {
            message: msg,
            created_at: Instant::now(),
        });
        if self.notifications.len() > 5 {
            self.notifications.remove(0);
        }
    }

    pub fn handle_notification(&mut self, env: &NotificationEnvelope) {
        let method = &env.notification.method;
        crate::log::info(format!("notification {method}"));
        match method.as_str() {
            "issue.created"
            | "issue.updated"
            | "issue.state_changed"
            | "issue.deleted"
            | "issue.restored"
            | "dependency.added"
            | "dependency.removed"
            | "comment.added"
            | "comment.updated"
            | "comment.deleted" => {
                if self.connection_lost {
                    return;
                }
                if let Err(e) = self.fetch_all_issues() {
                    self.handle_client_error("refresh issues", e);
                    return;
                }
                if let Some(detail) = &self.detail_issue {
                    let issue_id = detail.issue.id.clone();
                    if let Err(e) = self.load_issue_detail(&issue_id) {
                        self.handle_client_error("refresh issue detail", e);
                    }
                }
                if let Some(params) = &env.notification.params {
                    if let Ok(ev) =
                        serde_json::from_value::<proto::IssueEventParams>(params.clone())
                    {
                        let toast = format!("{} updated {}", ev.actor_name, ev.issue_key);
                        self.add_notification_toast(toast);
                    }
                }
            }
            "subscription.lag" => {
                self.set_status("Subscription lag — re-fetched".into());
                if let Err(e) = self.fetch_all_issues() {
                    self.handle_client_error("refresh issues", e);
                }
            }
            "connection.closed" => {
                self.connection_lost = true;
                self.set_status("Connection to daemon lost — press r to reconnect".into());
            }
            _ => {}
        }
    }
}

fn abbreviate_actor_id(id: &str) -> String {
    if id.len() > 8 {
        id[..8].to_string()
    } else {
        id.to_string()
    }
}

fn is_connection_error(err: &anyhow::Error) -> bool {
    if let Some(ce) = err.downcast_ref::<ClientError>() {
        let msg = ce.message.to_lowercase();
        return msg.contains("connection closed")
            || msg.contains("timeout")
            || msg.contains("connection");
    }
    let msg = err.to_string().to_lowercase();
    msg.contains("connection closed") || msg.contains("timeout")
}

fn iteration_contains_date(iteration: &proto::Iteration, date: chrono::NaiveDate) -> bool {
    let start = chrono::NaiveDate::parse_from_str(&iteration.start_date, "%Y-%m-%d").ok();
    let end = chrono::NaiveDate::parse_from_str(&iteration.end_date, "%Y-%m-%d").ok();
    match (start, end) {
        (Some(s), Some(e)) => s <= date && date <= e,
        _ => false,
    }
}

fn next_issue_state(current: &str, reverse: bool, forbid_done_to_backlog: bool) -> &'static str {
    const ORDER: &[&str] = &[
        proto::STATE_BACKLOG,
        proto::STATE_TODO,
        proto::STATE_IN_PROGRESS,
        proto::STATE_REVIEW,
        proto::STATE_DONE,
    ];
    let idx = ORDER.iter().position(|s| *s == current).unwrap_or(1);
    if !reverse {
        let mut next_idx = (idx + 1) % ORDER.len();
        // Daemon forbids done→backlog by default; skip backlog and reopen via todo.
        if forbid_done_to_backlog
            && current == proto::STATE_DONE
            && ORDER[next_idx] == proto::STATE_BACKLOG
        {
            next_idx = (next_idx + 1) % ORDER.len();
        }
        ORDER[next_idx]
    } else {
        ORDER[(idx + ORDER.len() - 1) % ORDER.len()]
    }
}

fn format_state_update_error(err: &proto::RPCError, issue: &proto::Issue, target: &str) -> String {
    if err.code == proto::CODE_STATE_TRANSITION_INVALID {
        if issue.state == proto::STATE_DONE && target == proto::STATE_BACKLOG {
            return format!(
                "{}: cannot move done → backlog (policy). Press s to reopen via todo, or {{ to step left column-by-column",
                issue.issue_key
            );
        }
        return format!(
            "{}: invalid transition {} → {}",
            issue.issue_key, issue.state, target
        );
    }
    format!(
        "Failed to update {} state: {}",
        issue.issue_key, err.message
    )
}

fn build_filter_from_quick(qf: &QuickFilter) -> Option<proto::Filter> {
    if qf.state.is_none()
        && qf.assignee_id.is_none()
        && qf.label_key.is_none()
        && qf.priority.is_none()
        && qf.project_id.is_none()
        && qf.iteration_id.is_none()
        && qf.blocked.is_none()
        && !qf.due_soon
        && !qf.overdue
    {
        return None;
    }
    let (due_after, due_before) = due_date_bounds(qf);
    Some(proto::Filter {
        state: qf.state.clone(),
        assignee_id: qf.assignee_id.clone(),
        label_key: qf.label_key.clone(),
        priority: qf.priority.clone(),
        project_id: qf.project_id.clone(),
        iteration_id: qf.iteration_id.clone(),
        blocked_by: qf.blocked,
        due_before,
        due_after,
        ..proto::Filter::default()
    })
}

fn due_date_bounds(qf: &QuickFilter) -> (Option<String>, Option<String>) {
    let today = Utc::now().date_naive();
    if qf.overdue {
        return (None, Some(today.format("%Y-%m-%d").to_string()));
    }
    if qf.due_soon {
        let after = today - Duration::days(1);
        let before = today + Duration::days(8);
        return (
            Some(after.format("%Y-%m-%d").to_string()),
            Some(before.format("%Y-%m-%d").to_string()),
        );
    }
    (None, None)
}

/// Edge for "selected issue is blocked by blocker".
/// `blocking_issue_id` is the issue that must finish first.
pub fn blocked_by_edge(selected_issue_id: &str, blocker_issue_id: &str) -> (String, String) {
    (blocker_issue_id.to_string(), selected_issue_id.to_string())
}

/// Resolve an iteration ID or exact name within one project.
pub fn resolve_iteration_ref(
    iterations: &[proto::Iteration],
    project_id: &str,
    reference: &str,
) -> Result<String, String> {
    if let Some(iteration) = iterations
        .iter()
        .find(|iteration| iteration.id == reference)
    {
        if iteration.project_id != project_id {
            return Err(format!(
                "iteration {reference:?} does not belong to this issue's project"
            ));
        }
        return Ok(iteration.id.clone());
    }
    let matches: Vec<&proto::Iteration> = iterations
        .iter()
        .filter(|iteration| iteration.project_id == project_id && iteration.name == reference)
        .collect();
    match matches.as_slice() {
        [] => Err(format!("unknown iteration {reference:?}")),
        [iteration] => Ok(iteration.id.clone()),
        _ => Err(format!(
            "iteration name {reference:?} is ambiguous; use the iteration ID"
        )),
    }
}

#[cfg(test)]
mod blocked_by_tests {
    use super::blocked_by_edge;

    #[test]
    fn blocked_by_edge_points_from_blocker_to_selected() {
        let (blocking, blocked) = blocked_by_edge("selected", "blocker");
        assert_eq!(blocking, "blocker");
        assert_eq!(blocked, "selected");
    }

    fn iteration(id: &str, project: &str, name: &str) -> crate::proto::Iteration {
        crate::proto::Iteration {
            id: id.into(),
            project_id: project.into(),
            name: name.into(),
            start_date: "2026-01-01".into(),
            end_date: "2026-01-14".into(),
            version: 1,
            created_at: String::new(),
            updated_at: String::new(),
        }
    }

    #[test]
    fn resolve_iteration_ref_accepts_id_or_unique_name() {
        let iterations = vec![
            iteration("iter-1", "proj", "Sprint 1"),
            iteration("iter-2", "other", "Sprint 1"),
        ];
        assert_eq!(
            super::resolve_iteration_ref(&iterations, "proj", "iter-1").unwrap(),
            "iter-1"
        );
        assert_eq!(
            super::resolve_iteration_ref(&iterations, "proj", "Sprint 1").unwrap(),
            "iter-1"
        );
        assert!(super::resolve_iteration_ref(&iterations, "proj", "missing").is_err());
    }
}
