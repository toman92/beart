#![allow(dead_code)]

use serde::{Deserialize, Deserializer, Serialize};
use serde_json::Value;
use std::io::{self, Read, Write};

/// Go encodes nil slices as JSON null; treat null like an empty array.
fn vec_from_null<'de, D, T>(deserializer: D) -> Result<Vec<T>, D::Error>
where
    D: Deserializer<'de>,
    T: Deserialize<'de>,
{
    Option::<Vec<T>>::deserialize(deserializer).map(|v| v.unwrap_or_default())
}

fn default_empty_vec<T>() -> Vec<T> {
    Vec::new()
}

pub const CODE_PARSE_ERROR: i32 = -32700;
pub const CODE_INVALID_REQUEST: i32 = -32701;
pub const CODE_METHOD_NOT_FOUND: i32 = -32702;
pub const CODE_INVALID_PARAMS: i32 = -32703;

pub const CODE_INTERNAL: i32 = -32000;
pub const CODE_CAPABILITY_DENIED: i32 = -32001;
pub const CODE_NOT_FOUND: i32 = -32002;
pub const CODE_VALIDATION: i32 = -32003;
pub const CODE_CYCLE_DETECTED: i32 = -32004;
pub const CODE_BLOCKER_PENDING: i32 = -32005;
pub const CODE_STATE_TRANSITION_INVALID: i32 = -32006;
pub const CODE_CONFLICT: i32 = -32007;
pub const CODE_AUDIT_TAMPER: i32 = -32008;
pub const CODE_RATE_LIMITED: i32 = -32009;
pub const CODE_PROTOCOL_VERSION: i32 = -32010;
pub const CODE_DEPENDENCY_DEPTH: i32 = -32011;

pub const METHOD_SESSION_HELLO: &str = "session.hello";
pub const METHOD_SESSION_BYE: &str = "session.bye";
pub const METHOD_SESSION_PING: &str = "session.ping";
pub const METHOD_DAEMON_STATUS: &str = "daemon.status";
pub const METHOD_SUBSCRIBE: &str = "subscribe";
pub const METHOD_UNSUBSCRIBE: &str = "unsubscribe";
pub const METHOD_PROJECT_CREATE: &str = "project.create";
pub const METHOD_PROJECT_GET: &str = "project.get";
pub const METHOD_PROJECT_LIST: &str = "project.list";
pub const METHOD_PROJECT_UPDATE: &str = "project.update";
pub const METHOD_PROJECT_DELETE: &str = "project.delete";
pub const METHOD_PROJECT_RESTORE: &str = "project.restore";
pub const METHOD_ITERATION_CREATE: &str = "iteration.create";
pub const METHOD_ITERATION_GET: &str = "iteration.get";
pub const METHOD_ITERATION_LIST: &str = "iteration.list";
pub const METHOD_ITERATION_UPDATE: &str = "iteration.update";
pub const METHOD_ITERATION_DELETE: &str = "iteration.delete";
pub const METHOD_LABEL_CREATE: &str = "label.create";
pub const METHOD_LABEL_GET: &str = "label.get";
pub const METHOD_LABEL_LIST: &str = "label.list";
pub const METHOD_LABEL_UPDATE: &str = "label.update";
pub const METHOD_LABEL_DELETE: &str = "label.delete";
pub const METHOD_LABEL_ASSIGN: &str = "label.assign";
pub const METHOD_LABEL_UNASSIGN: &str = "label.unassign";
pub const METHOD_ISSUE_CREATE: &str = "issue.create";
pub const METHOD_ISSUE_GET: &str = "issue.get";
pub const METHOD_ISSUE_GET_TREE: &str = "issue.get_tree";
pub const METHOD_ISSUE_LIST: &str = "issue.list";
pub const METHOD_ISSUE_UPDATE: &str = "issue.update";
pub const METHOD_ISSUE_UPDATE_STATE: &str = "issue.update_state";
pub const METHOD_ISSUE_DELETE: &str = "issue.delete";
pub const METHOD_ISSUE_RESTORE: &str = "issue.restore";
pub const METHOD_ISSUE_REPARENT: &str = "issue.reparent";
pub const METHOD_ISSUE_SET_ASSIGNEE: &str = "issue.set_assignee";
pub const METHOD_ISSUE_SET_PRIORITY: &str = "issue.set_priority";
pub const METHOD_ISSUE_SET_DUE: &str = "issue.set_due";
pub const METHOD_ISSUE_CHANGE_ITERATION: &str = "issue.change_iteration";
pub const METHOD_DEPENDENCY_ADD: &str = "dependency.add";
pub const METHOD_DEPENDENCY_REMOVE: &str = "dependency.remove";
pub const METHOD_DEPENDENCY_LIST: &str = "dependency.list";
pub const METHOD_COMMENT_ADD: &str = "comment.add";
pub const METHOD_COMMENT_UPDATE: &str = "comment.update";
pub const METHOD_COMMENT_DELETE: &str = "comment.delete";
pub const METHOD_COMMENT_LIST: &str = "comment.list";
pub const METHOD_COMMENT_GET: &str = "comment.get";
pub const METHOD_SEARCH_ISSUES: &str = "search.issues";
pub const METHOD_AUDIT_VERIFY: &str = "audit.verify";
pub const METHOD_AUDIT_LIST_ACTIVITIES: &str = "audit.list_activities";
pub const METHOD_AGENT_ADD: &str = "agent.add";
pub const METHOD_AGENT_LIST: &str = "agent.list";
pub const METHOD_AGENT_REVOKE: &str = "agent.revoke";
pub const METHOD_AGENT_UPDATE: &str = "agent.update";

pub const STATE_BACKLOG: &str = "backlog";
pub const STATE_TODO: &str = "todo";
pub const STATE_IN_PROGRESS: &str = "in_progress";
pub const STATE_REVIEW: &str = "review";
pub const STATE_DONE: &str = "done";

pub const PRIORITY_URGENT: &str = "urgent";
pub const PRIORITY_HIGH: &str = "high";
pub const PRIORITY_MEDIUM: &str = "medium";
pub const PRIORITY_LOW: &str = "low";
pub const PRIORITY_NONE: &str = "none";

pub const AUTO_COMPLETE_REVIEW: &str = "review";
pub const AUTO_COMPLETE_DONE: &str = "done";
pub const AUTO_COMPLETE_OFF: &str = "off";

pub const MAX_FRAME_SIZE: u32 = 4 * 1024 * 1024;
pub const FRAME_LEN_BYTES: usize = 4;
pub const DEFAULT_PROTOCOL_VERSION: i32 = 1;

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct RPCError {
    pub code: i32,
    pub message: String,
    pub data: Option<Value>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Request {
    pub jsonrpc: String,
    pub method: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub params: Option<Value>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub id: Option<Value>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Response {
    pub jsonrpc: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub result: Option<Value>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<RPCError>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub id: Option<Value>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Notification {
    pub jsonrpc: String,
    pub method: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub params: Option<Value>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Issue {
    pub id: String,
    pub project_id: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub iteration_id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub parent_id: Option<String>,
    pub sequence_number: i32,
    pub issue_key: String,
    pub title: String,
    #[serde(default)]
    pub description: String,
    pub state: String,
    #[serde(default)]
    pub priority: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub assignee_id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub due_date: Option<String>,
    #[serde(default)]
    pub version: i32,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub deleted_at: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub deleted_by: Option<String>,
    pub created_at: String,
    pub updated_at: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Project {
    pub id: String,
    pub name: String,
    pub identifier: String,
    #[serde(default)]
    pub description: String,
    #[serde(default)]
    pub auto_complete_parent: String,
    #[serde(default)]
    pub auto_reopen_parent: bool,
    #[serde(default)]
    pub version: i32,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub deleted_at: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub deleted_by: Option<String>,
    pub created_at: String,
    pub updated_at: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Iteration {
    pub id: String,
    pub project_id: String,
    pub name: String,
    pub start_date: String,
    pub end_date: String,
    #[serde(default)]
    pub version: i32,
    pub created_at: String,
    pub updated_at: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Label {
    pub id: String,
    pub project_id: String,
    pub name: String,
    #[serde(default)]
    pub color: String,
    #[serde(default)]
    pub version: i32,
    pub created_at: String,
    pub updated_at: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IssueComment {
    pub id: String,
    pub issue_id: String,
    pub author_id: String,
    pub body: String,
    #[serde(default)]
    pub version: i32,
    pub created_at: String,
    pub updated_at: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Activity {
    pub id: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub issue_id: Option<String>,
    pub actor_id: String,
    pub scope: String,
    pub event_type: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub field_changed: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub old_value: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub new_value: Option<String>,
    pub created_at: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub prev_hash: Option<String>,
    pub current_hash: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IssueDependency {
    pub blocking_issue_id: String,
    pub blocked_issue_id: String,
    pub created_at: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IssueLabel {
    pub issue_id: String,
    pub label_id: String,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq)]
#[serde(rename_all = "snake_case")]
pub enum ActorKind {
    User,
    Agent,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct CapabilitySet {
    #[serde(default)]
    pub allow: Vec<String>,
    #[serde(default)]
    pub deny: Vec<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Actor {
    pub id: String,
    pub name: String,
    pub kind: ActorKind,
    pub capabilities: CapabilitySet,
    #[serde(default)]
    pub enabled: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ClientInfo {
    pub name: String,
    pub version: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct SessionHelloParams {
    pub protocol_version: i32,
    pub client: ClientInfo,
    pub token: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ServerInfo {
    pub name: String,
    pub version: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct SessionReadyResult {
    pub protocol_version: i32,
    pub server: ServerInfo,
    pub actor: Actor,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct PageRequest {
    #[serde(default = "default_limit")]
    pub limit: i32,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cursor: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub sort: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub order: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub filter: Option<Filter>,
}

fn default_limit() -> i32 {
    50
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
pub struct Filter {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub project_id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub state: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub assignee_id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub label_id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub label_key: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub priority: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub iteration_id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub parent_id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub due_before: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub due_after: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub has_parent: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub has_children: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub blocked_by: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub blocking: Option<bool>,
    #[serde(default)]
    pub deleted: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(bound(serialize = "T: Serialize", deserialize = "T: Deserialize<'de>"))]
pub struct PageResponse<T> {
    #[serde(default = "default_empty_vec", deserialize_with = "vec_from_null")]
    pub items: Vec<T>,
    #[serde(default)]
    pub next_cursor: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct SubscribeFilter {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub project_id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub event_types: Option<Vec<String>>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct SubscribeParams {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub filter: Option<SubscribeFilter>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct SubscriptionResult {
    pub subscription_id: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct LagNotification {
    pub dropped_count: i32,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IssueEventParams {
    pub issue_id: String,
    pub issue_key: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub changed: Vec<String>,
    pub actor_id: String,
    pub actor_name: String,
    pub version: i32,
    pub at: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct DependencyEventParams {
    pub issue_id: String,
    pub issue_key: String,
    pub blocking_id: String,
    pub blocking_key: String,
    pub blocked_id: String,
    pub blocked_key: String,
    pub actor_id: String,
    pub actor_name: String,
    pub at: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct CommentEventParams {
    pub comment_id: String,
    pub issue_id: String,
    pub issue_key: String,
    pub actor_id: String,
    pub actor_name: String,
    pub at: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct SystemEventParams {
    pub event_type: String,
    pub actor_id: String,
    pub actor_name: String,
    pub at: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IssueCreateParams {
    pub project_id: String,
    pub title: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub state: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub priority: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub parent_id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub iteration_id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub assignee_id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub due_date: Option<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub labels: Vec<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub idempotency_key: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IssueUpdateParams {
    pub issue_id: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub title: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub priority: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub assignee_id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub due_date: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub iteration_id: Option<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub labels: Vec<String>,
    #[serde(default)]
    pub expected_version: i32,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub idempotency_key: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IssueUpdateStateParams {
    pub issue_id: String,
    pub state: String,
    #[serde(default)]
    pub expected_version: i32,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub idempotency_key: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IssueGetParams {
    pub issue_id: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IssueGetTreeParams {
    pub issue_id: String,
    #[serde(default)]
    pub depth: i32,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IssueListParams {
    #[serde(flatten)]
    pub page: PageRequest,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IssueDeleteParams {
    pub issue_id: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub idempotency_key: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IssueReparentParams {
    pub issue_id: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub parent_id: Option<String>,
    #[serde(default)]
    pub expected_version: i32,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub idempotency_key: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IssueSetAssigneeParams {
    pub issue_id: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub actor_id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub idempotency_key: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IssueSetPriorityParams {
    pub issue_id: String,
    pub priority: String,
    #[serde(default)]
    pub expected_version: i32,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub idempotency_key: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IssueSetDueParams {
    pub issue_id: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub due_date: Option<String>,
    #[serde(default)]
    pub expected_version: i32,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub idempotency_key: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IssueChangeIterationParams {
    pub issue_id: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub iteration_id: Option<String>,
    #[serde(default)]
    pub expected_version: i32,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub idempotency_key: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IssueRestoreParams {
    pub issue_id: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IssueRefs {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub parent: Option<Box<Issue>>,
    #[serde(
        default = "default_empty_vec",
        deserialize_with = "vec_from_null",
        skip_serializing_if = "Vec::is_empty"
    )]
    pub children: Vec<Issue>,
    #[serde(default)]
    pub child_count: i32,
    #[serde(
        default = "default_empty_vec",
        deserialize_with = "vec_from_null",
        skip_serializing_if = "Vec::is_empty"
    )]
    pub blocking: Vec<Issue>,
    #[serde(
        default = "default_empty_vec",
        deserialize_with = "vec_from_null",
        skip_serializing_if = "Vec::is_empty"
    )]
    pub blocked_by: Vec<Issue>,
    #[serde(
        default = "default_empty_vec",
        deserialize_with = "vec_from_null",
        skip_serializing_if = "Vec::is_empty"
    )]
    pub labels: Vec<Label>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IssueGetResult {
    pub issue: Issue,
    pub refs: IssueRefs,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IssueTreeResult {
    pub issue: Issue,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub children: Vec<IssueTreeResult>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IssueUpdateStateResult {
    pub id: String,
    pub state: String,
    pub version: i32,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ProjectCreateParams {
    pub name: String,
    pub identifier: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub auto_complete_parent: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub auto_reopen_parent: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub idempotency_key: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ProjectUpdateParams {
    pub project_id: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub name: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub auto_complete_parent: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub auto_reopen_parent: Option<bool>,
    #[serde(default)]
    pub expected_version: i32,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub idempotency_key: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ProjectGetParams {
    pub project_id: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ProjectListParams {
    #[serde(flatten)]
    pub page: PageRequest,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ProjectDeleteParams {
    pub project_id: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub idempotency_key: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ProjectRestoreParams {
    pub project_id: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IterationCreateParams {
    pub project_id: String,
    pub name: String,
    pub start_date: String,
    pub end_date: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub idempotency_key: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IterationUpdateParams {
    pub iteration_id: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub name: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub start_date: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub end_date: Option<String>,
    #[serde(default)]
    pub expected_version: i32,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub idempotency_key: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IterationListParams {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub project_id: Option<String>,
    #[serde(flatten)]
    pub page: PageRequest,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IterationGetParams {
    pub iteration_id: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct IterationDeleteParams {
    pub iteration_id: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub idempotency_key: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct LabelCreateParams {
    pub project_id: String,
    pub name: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub color: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub idempotency_key: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct LabelUpdateParams {
    pub label_id: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub name: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub color: Option<String>,
    #[serde(default)]
    pub expected_version: i32,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub idempotency_key: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct LabelAssignParams {
    pub issue_id: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub label_ids: Vec<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub label_names: Vec<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct LabelUnassignParams {
    pub issue_id: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub label_ids: Vec<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub label_names: Vec<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct LabelListParams {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub project_id: Option<String>,
    #[serde(flatten)]
    pub page: PageRequest,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct LabelGetParams {
    pub label_id: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct LabelDeleteParams {
    pub label_id: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub idempotency_key: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct CommentAddParams {
    pub issue_id: String,
    pub author_id: String,
    pub body: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub idempotency_key: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct CommentUpdateParams {
    pub comment_id: String,
    pub body: String,
    #[serde(default)]
    pub expected_version: i32,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub idempotency_key: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct CommentDeleteParams {
    pub comment_id: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub idempotency_key: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct CommentListParams {
    pub issue_id: String,
    #[serde(flatten)]
    pub page: PageRequest,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct CommentGetParams {
    pub comment_id: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct DependencyAddParams {
    pub blocking_issue_id: String,
    pub blocked_issue_id: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub idempotency_key: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct DependencyRemoveParams {
    pub blocking_issue_id: String,
    pub blocked_issue_id: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub idempotency_key: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct DependencyListParams {
    pub issue_id: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct DependencyListResult {
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub blocking: Vec<Issue>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub blocked_by: Vec<Issue>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct SearchIssuesParams {
    pub query: String,
    #[serde(flatten)]
    pub page: PageRequest,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct SearchResult {
    pub issue: Issue,
    #[serde(default)]
    pub snippet: String,
    pub rank: f64,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct AuditVerifyResult {
    pub ok: bool,
    pub verified_count: i32,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub first_broken_activity_id: Option<String>,
    #[serde(default)]
    pub broken_count: i32,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub affected_issue_ids: Vec<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct AuditListActivitiesParams {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub issue_id: Option<String>,
    #[serde(flatten)]
    pub page: PageRequest,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct AgentAddParams {
    pub name: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub capabilities: Option<CapabilitySet>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct AgentRevokeParams {
    pub id: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct AgentListParams {
    #[serde(flatten)]
    pub page: PageRequest,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct AgentUpdateParams {
    pub id: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub name: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub capabilities: Option<CapabilitySet>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct AgentResult {
    pub id: String,
    pub name: String,
    pub kind: ActorKind,
    pub enabled: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct AgentAddResult {
    pub id: String,
    pub name: String,
    pub kind: ActorKind,
    pub enabled: bool,
    pub token: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct BackupInfo {
    pub at: String,
    pub ok: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct DaemonStatusResult {
    pub version: String,
    pub uptime_seconds: i64,
    pub conn_count: i32,
    pub db_size_bytes: i64,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub last_backup: Option<BackupInfo>,
    pub schema_version: i32,
    pub chain_status: String,
    pub protocol_version_range: [i32; 2],
}

pub fn read_frame<R: Read>(reader: &mut R) -> io::Result<Vec<u8>> {
    let mut len_buf = [0u8; FRAME_LEN_BYTES];
    reader.read_exact(&mut len_buf)?;
    let length = u32::from_be_bytes(len_buf);
    if length == 0 {
        return Ok(Vec::new());
    }
    if length > MAX_FRAME_SIZE {
        return Err(io::Error::new(
            io::ErrorKind::InvalidData,
            "frame exceeds maximum size",
        ));
    }
    let mut buf = vec![0u8; length as usize];
    reader.read_exact(&mut buf)?;
    Ok(buf)
}

pub fn write_frame<W: Write>(writer: &mut W, data: &[u8]) -> io::Result<()> {
    if data.len() > MAX_FRAME_SIZE as usize {
        return Err(io::Error::new(
            io::ErrorKind::InvalidData,
            "frame exceeds maximum size",
        ));
    }
    let len_buf = (data.len() as u32).to_be_bytes();
    writer.write_all(&len_buf)?;
    if !data.is_empty() {
        writer.write_all(data)?;
    }
    writer.flush()?;
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_issue_round_trip() {
        let issue = Issue {
            id: "0194f1a0-1234-7abc-def0-123456789abc".into(),
            project_id: "proj-1".into(),
            iteration_id: Some("iter-1".into()),
            parent_id: None,
            sequence_number: 42,
            issue_key: "ENG-42".into(),
            title: "Fix login bug".into(),
            description: "The session expires prematurely".into(),
            state: STATE_IN_PROGRESS.into(),
            priority: PRIORITY_HIGH.into(),
            assignee_id: Some("actor-1".into()),
            due_date: Some("2026-07-01".into()),
            version: 3,
            deleted_at: None,
            deleted_by: None,
            created_at: "2026-06-20T19:21:54.123Z".into(),
            updated_at: "2026-06-20T20:00:00.000Z".into(),
        };
        let json = serde_json::to_string(&issue).unwrap();
        let deserialized: Issue = serde_json::from_str(&json).unwrap();
        assert_eq!(deserialized.id, issue.id);
        assert_eq!(deserialized.issue_key, issue.issue_key);
        assert_eq!(deserialized.title, issue.title);
        assert_eq!(deserialized.state, issue.state);
        assert_eq!(deserialized.priority, issue.priority);
    }

    #[test]
    fn test_page_response_null_items() {
        let json = r#"{"items":null,"next_cursor":""}"#;
        let resp: PageResponse<Issue> = serde_json::from_str(json).unwrap();
        assert!(resp.items.is_empty());
    }

    #[test]
    fn test_issue_refs_null_arrays() {
        let json =
            r#"{"child_count":0,"children":null,"blocking":null,"blocked_by":null,"labels":null}"#;
        let refs: IssueRefs = serde_json::from_str(json).unwrap();
        assert!(refs.children.is_empty());
        assert!(refs.labels.is_empty());
    }

    #[test]
    fn test_page_response_round_trip() {
        let resp = PageResponse {
            items: vec![Issue {
                id: "1".into(),
                project_id: "p1".into(),
                iteration_id: None,
                parent_id: None,
                sequence_number: 1,
                issue_key: "ENG-1".into(),
                title: "First".into(),
                description: String::new(),
                state: STATE_BACKLOG.into(),
                priority: PRIORITY_NONE.into(),
                assignee_id: None,
                due_date: None,
                version: 1,
                deleted_at: None,
                deleted_by: None,
                created_at: "now".into(),
                updated_at: "now".into(),
            }],
            next_cursor: "cursor-abc".into(),
        };
        let json = serde_json::to_string(&resp).unwrap();
        let deserialized: PageResponse<Issue> = serde_json::from_str(&json).unwrap();
        assert_eq!(deserialized.items.len(), 1);
        assert_eq!(deserialized.next_cursor, "cursor-abc");
    }

    #[test]
    fn test_session_hello_round_trip() {
        let params = SessionHelloParams {
            protocol_version: 1,
            client: ClientInfo {
                name: "beart-tui".into(),
                version: "0.1.0".into(),
            },
            token: "bt_test_token".into(),
        };
        let json = serde_json::to_string(&params).unwrap();
        let deserialized: SessionHelloParams = serde_json::from_str(&json).unwrap();
        assert_eq!(deserialized.protocol_version, 1);
        assert_eq!(deserialized.client.name, "beart-tui");
    }

    #[test]
    fn test_session_ready_round_trip() {
        let result = SessionReadyResult {
            protocol_version: 1,
            server: ServerInfo {
                name: "beartd".into(),
                version: "0.1.0".into(),
            },
            actor: Actor {
                id: "actor-1".into(),
                name: "toman92".into(),
                kind: ActorKind::User,
                capabilities: CapabilitySet {
                    allow: vec!["*".into()],
                    deny: vec![],
                },
                enabled: true,
            },
        };
        let json = serde_json::to_string(&result).unwrap();
        let deserialized: SessionReadyResult = serde_json::from_str(&json).unwrap();
        assert_eq!(deserialized.actor.name, "toman92");
        assert_eq!(deserialized.actor.kind, ActorKind::User);
    }

    #[test]
    fn test_rpc_error_deserialize() {
        let json = r#"{"code":-32003,"message":"validation error","data":{"field":"title","reason":"too long"}}"#;
        let err: RPCError = serde_json::from_str(json).unwrap();
        assert_eq!(err.code, CODE_VALIDATION);
        assert_eq!(err.message, "validation error");
        assert!(err.data.is_some());
    }

    #[test]
    fn test_frame_round_trip() {
        let mut buf: Vec<u8> = Vec::new();
        let data = b"hello world";
        write_frame(&mut buf, data).unwrap();
        let read_back = read_frame(&mut &buf[..]).unwrap();
        assert_eq!(read_back, data);
    }

    #[test]
    fn test_empty_frame() {
        let mut buf: Vec<u8> = Vec::new();
        write_frame(&mut buf, b"").unwrap();
        let read_back = read_frame(&mut &buf[..]).unwrap();
        assert!(read_back.is_empty());
    }

    #[test]
    fn test_frame_too_large() {
        let large = vec![0u8; (MAX_FRAME_SIZE + 1) as usize];
        let result = write_frame(&mut Vec::new(), &large);
        assert!(result.is_err());
    }

    #[test]
    fn test_notification_round_trip() {
        let json = r#"{"jsonrpc":"2.0","method":"issue.updated","params":{"issue_id":"abc","issue_key":"ENG-1","actor_id":"bot","actor_name":"devbot","version":2,"at":"2026-06-20T19:21:54.123Z"}}"#;
        let notif: Notification = serde_json::from_str(json).unwrap();
        assert_eq!(notif.method, "issue.updated");
        let params: IssueEventParams = serde_json::from_value(notif.params.unwrap()).unwrap();
        assert_eq!(params.issue_id, "abc");
        assert_eq!(params.actor_name, "devbot");
    }

    #[test]
    fn test_request_response_round_trip() {
        let req = Request {
            jsonrpc: "2.0".into(),
            method: METHOD_SESSION_HELLO.into(),
            params: Some(serde_json::json!({
                "protocol_version": 1,
                "client": {"name": "test", "version": "0.1.0"},
                "token": "bt_test"
            })),
            id: Some(serde_json::json!(1)),
        };
        let json = serde_json::to_string(&req).unwrap();
        let deserialized: Request = serde_json::from_str(&json).unwrap();
        assert_eq!(deserialized.method, METHOD_SESSION_HELLO);
        assert_eq!(deserialized.id, Some(serde_json::json!(1)));
    }

    #[test]
    fn test_response_with_error() {
        let json = r#"{"jsonrpc":"2.0","error":{"code":-32001,"message":"capability denied","data":{"method":"issue.delete","actor_id":"bot-1"}},"id":1}"#;
        let resp: Response = serde_json::from_str(json).unwrap();
        assert_eq!(resp.result, None);
        let err = resp.error.unwrap();
        assert_eq!(err.code, CODE_CAPABILITY_DENIED);
    }
}
