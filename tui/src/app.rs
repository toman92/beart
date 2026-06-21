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
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum FocusPane {
    Sidebar,
    IssueList,
    Detail,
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
    pub label_id: Option<String>,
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
    pub quick_filters: QuickFilter,
    pub command_palette: CommandPalette,
    pub help_open: bool,
    pub help_scroll: usize,
    /// Body lines visible in help overlay (updated each frame); used to clamp scroll.
    pub help_visible_lines: usize,
    pub notifications: Vec<NotificationToast>,
    pub status_message: Option<(String, Instant)>,
    pub search_query: String,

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
            quick_filters: QuickFilter::default(),
            command_palette: cmd_palette,
            help_open: false,
            help_scroll: 0,
            help_visible_lines: 0,
            notifications: Vec::new(),
            status_message: None,
            search_query: String::new(),

            last_refresh: Instant::now(),
            loading: false,
            error_message: None,
        }
    }

    pub fn fetch_projects(&mut self) -> Result<()> {
        let result: proto::PageResponse<proto::Project> = self
            .client
            .call_typed(proto::METHOD_PROJECT_LIST, None)?;
        self.projects = result.items;
        Ok(())
    }

    pub fn fetch_all_issues(&mut self) -> Result<()> {
        self.loading = true;
        let filter = build_filter_from_quick(&self.quick_filters);
        let params = proto::IssueListParams {
            page: proto::PageRequest {
                limit: 100,
                cursor: None,
                sort: Some("created_at".into()),
                order: Some("desc".into()),
                filter,
            },
        };
        let params_value = serde_json::to_value(params)?;
        let result: proto::PageResponse<proto::Issue> = self
            .client
            .call_typed(proto::METHOD_ISSUE_LIST, Some(params_value))?;
        self.issues = result.items;
        self.pagination = if result.next_cursor.is_empty() {
            None
        } else {
            Some(result.next_cursor)
        };
        if self.selected_issue_idx >= self.issues.len() {
            self.selected_issue_idx = self.issues.len().saturating_sub(1);
        }
        self.loading = false;
        if self.detail_issue.is_none() && !self.issues.is_empty() {
            let idx = self.selected_issue_idx;
            self.select_issue(idx);
        }
        Ok(())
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
            self.activity_list_state = ListState::default().with_selected(Some(self.activity_selected));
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
        self.activity_list_state.select(Some(self.activity_selected));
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

    pub fn fetch_iterations(&mut self) -> Result<()> {
        let params = proto::IterationListParams {
            project_id: None,
            page: proto::PageRequest {
                limit: 50,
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
        let result: proto::PageResponse<proto::Label> = self
            .client
            .call_typed(proto::METHOD_LABEL_LIST, None)?;
        self.labels = result.items;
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
        self.actors = result
            .items
            .into_iter()
            .map(|a| (a.id, a.name))
            .collect();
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
        let client = crate::client::connect(&self.socket_path, &self.token)?;
        let _ = client.subscribe(None)?;
        self.client = client;
        self.connection_lost = false;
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
                id: Some(l.id.clone()),
                header_count: 0,
            });
        }
        items
    }

    pub fn format_active_filters(&self) -> Option<String> {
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
        if let Some(ref lid) = self.quick_filters.label_id {
            let name = self
                .labels
                .iter()
                .find(|l| &l.id == lid)
                .map(|l| l.name.clone())
                .unwrap_or_else(|| lid[..8.min(lid.len())].to_string());
            parts.push(format!("label {name}"));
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
            Some(format!("Filter: {}", parts.join(", ")))
        }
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
        let in_project = |i: &proto::Iteration| {
            project_id
                .as_ref()
                .is_none_or(|pid| i.project_id == *pid)
        };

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
                self.quick_filters.project_id = entry.id.clone();
                self.quick_filters.iteration_id = None;
                self.view = View::Project;
                let name = entry.label.trim();
                self.set_status(format!("Filter: project {name}"));
            }
            SidebarEntryKind::Iteration => {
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
                self.quick_filters.label_id = entry.id.clone();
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
        match self.fetch_all_issues() {
            Ok(()) => {
                if !self.issues.is_empty() {
                    self.select_issue(0);
                } else {
                    self.detail_issue = None;
                    self.detail_activities.clear();
                    self.detail_comments.clear();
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
        let next_idx = match &self.quick_filters.label_id {
            Some(current) => self
                .labels
                .iter()
                .position(|l| l.id == *current)
                .map(|i| (i + 1) % self.labels.len())
                .unwrap_or(0),
            None => 0,
        };
        let label = &self.labels[next_idx];
        self.quick_filters.label_id = Some(label.id.clone());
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
        match method.as_str() {
            "issue.created" | "issue.updated" | "issue.state_changed" | "issue.deleted"
            | "issue.restored" | "dependency.added" | "dependency.removed" | "comment.added"
            | "comment.updated" | "comment.deleted" => {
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

fn build_filter_from_quick(qf: &QuickFilter) -> Option<proto::Filter> {
    if qf.state.is_none()
        && qf.assignee_id.is_none()
        && qf.label_id.is_none()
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
        label_id: qf.label_id.clone(),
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
