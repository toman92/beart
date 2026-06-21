pub mod input;
pub mod views;

use crate::app::{App, CommandPalette, FocusPane, View};
use crate::proto;
use ratatui::layout::{Constraint, Direction, Layout, Rect};
use ratatui::style::{Color, Modifier, Style};
use ratatui::text::{Line, Span};
use ratatui::widgets::{Block, Borders, Clear, List, ListItem, Paragraph, Wrap};
use ratatui::Frame;

pub fn render(frame: &mut Frame, app: &mut App) {
    let area = frame.area();
    let chunks = Layout::default()
        .direction(Direction::Vertical)
        .constraints([Constraint::Min(1), Constraint::Length(1)])
        .split(area);

    let main_area = chunks[0];
    let status_area = chunks[1];

    match app.view {
        View::Board => {
            views::render_board_view(frame, main_area, app);
        }
        View::Backlog | View::Mine | View::Blocked | View::Search | View::Activity => {
            let main_chunks = Layout::default()
                .direction(Direction::Horizontal)
                .constraints([Constraint::Length(28), Constraint::Min(1)])
                .split(main_area);

            render_sidebar(frame, main_chunks[0], app);

            match app.view {
                View::Backlog => views::render_backlog_view(frame, main_chunks[1], app),
                View::Mine => views::render_mine_view(frame, main_chunks[1], app),
                View::Blocked => views::render_blocked_view(frame, main_chunks[1], app),
                View::Search => views::render_search_view(frame, main_chunks[1], app),
                View::Activity => views::render_activity_view(frame, main_chunks[1], app),
                _ => unreachable!(),
            }
        }
        _ => {
            let main_chunks = Layout::default()
                .direction(Direction::Horizontal)
                .constraints([
                    Constraint::Length(28),
                    Constraint::Min(30),
                    Constraint::Min(40),
                ])
                .split(main_area);

            render_sidebar(frame, main_chunks[0], app);
            render_issue_list(frame, main_chunks[1], app);
            render_detail(frame, main_chunks[2], app);
        }
    }

    render_status_bar(frame, status_area, app);

    if app.command_palette.open {
        render_command_palette(frame, area, &app.command_palette);
    }
    if let Some(ref err) = app.error_message {
        render_error_overlay(frame, area, err);
    }
}

fn sidebar_items(app: &App) -> Vec<(String, String, usize)> {
    let mut items: Vec<(String, String, usize)> = Vec::new();
    items.push(("Projects".into(), String::new(), app.projects.len()));
    for p in &app.projects {
        items.push((format!("  {}", p.identifier), p.id.clone(), 0));
    }
    items.push(("Iterations".into(), String::new(), app.iterations.len()));
    for i in &app.iterations {
        items.push((format!("  {}", i.name), i.id.clone(), 0));
    }
    items.push(("Labels".into(), String::new(), app.labels.len()));
    for l in &app.labels {
        items.push((format!("  {}", l.name), l.id.clone(), 0));
    }
    items
}

fn render_sidebar(frame: &mut Frame, area: Rect, app: &mut App) {
    let items = sidebar_items(app);
    let list_items: Vec<ListItem> = items
        .iter()
        .enumerate()
        .map(|(i, (label, _id, count))| {
            let is_header = !label.starts_with("  ");
            let content = if is_header {
                let count_str = if *count > 0 {
                    format!(" ({})", count)
                } else {
                    String::new()
                };
                format!("{}{}", label, count_str)
            } else {
                label.clone()
            };
            let style = if app.sidebar_selected == i && app.focus == FocusPane::Sidebar {
                Style::default().bg(Color::DarkGray).fg(Color::White)
            } else if is_header {
                Style::default()
                    .fg(Color::Cyan)
                    .add_modifier(Modifier::BOLD)
            } else {
                Style::default().fg(Color::White)
            };
            ListItem::new(Line::from(Span::styled(content, style)))
        })
        .collect();

    let block = Block::default()
        .borders(Borders::ALL)
        .border_style(if app.focus == FocusPane::Sidebar {
            Style::default().fg(Color::Cyan)
        } else {
            Style::default().fg(Color::DarkGray)
        })
        .title("Nav");

    let list = List::new(list_items).block(block);
    app.sidebar_list_state
        .select(Some(app.sidebar_selected));
    frame.render_stateful_widget(list, area, &mut app.sidebar_list_state);
}

fn state_glyph(state: &str) -> &str {
    match state {
        proto::STATE_BACKLOG => "○",
        proto::STATE_TODO => "·",
        proto::STATE_IN_PROGRESS => "▶",
        proto::STATE_REVIEW => "✎",
        proto::STATE_DONE => "✓",
        _ => "?",
    }
}

fn state_color(state: &str) -> Color {
    match state {
        proto::STATE_BACKLOG => Color::DarkGray,
        proto::STATE_TODO => Color::Blue,
        proto::STATE_IN_PROGRESS => Color::Yellow,
        proto::STATE_REVIEW => Color::Magenta,
        proto::STATE_DONE => Color::Green,
        _ => Color::White,
    }
}

fn priority_glyph(priority: &str) -> &str {
    match priority {
        proto::PRIORITY_URGENT => "🔥",
        proto::PRIORITY_HIGH => "▲",
        proto::PRIORITY_MEDIUM => "◆",
        proto::PRIORITY_LOW => "▼",
        _ => " ",
    }
}

fn priority_color(priority: &str) -> Color {
    match priority {
        proto::PRIORITY_URGENT => Color::Red,
        proto::PRIORITY_HIGH => Color::LightRed,
        proto::PRIORITY_MEDIUM => Color::Yellow,
        proto::PRIORITY_LOW => Color::DarkGray,
        _ => Color::White,
    }
}

fn render_issue_list(frame: &mut Frame, area: Rect, app: &mut App) {
    let view_name = match app.view {
        View::AllIssues => "All Issues",
        View::Project => "Project",
        View::Iteration => "Iteration",
        View::Board => "Board",
        View::Backlog => "Backlog",
        View::Mine => "Mine",
        View::Blocked => "Blocked",
        View::Search => "Search",
        View::Activity => "Activity",
    };

    let title = if app.loading {
        format!(" {} (loading...)", view_name)
    } else {
        format!(" {} ({})", view_name, app.issues.len())
    };

    let list_items: Vec<ListItem> = app
        .issues
        .iter()
        .enumerate()
        .map(|(i, issue)| {
            let glyph = state_glyph(&issue.state);
            let p_glyph = priority_glyph(&issue.priority);
            let assignee = issue
                .assignee_id
                .as_ref()
                .map(|a| format!("@{}", abbreviate_actor(a)))
                .unwrap_or_default();
            let due = issue
                .due_date
                .as_ref()
                .map(|d| format!(" {}", d))
                .unwrap_or_default();

            let is_selected = i == app.selected_issue_idx;
            let bg = if is_selected {
                Color::DarkGray
            } else {
                Color::Reset
            };

            let line = Line::from(vec![
                Span::styled(
                    format!(" {:<9}", issue.issue_key),
                    Style::default().fg(Color::Cyan),
                ),
                Span::styled(
                    format!(" {}", glyph),
                    Style::default().fg(state_color(&issue.state)),
                ),
                Span::styled(
                    format!(" {}", p_glyph),
                    Style::default().fg(priority_color(&issue.priority)),
                ),
                Span::raw(format!(" {}", &issue.title)),
                Span::styled(
                    assignee,
                    Style::default().fg(Color::Yellow),
                ),
                Span::styled(
                    due,
                    Style::default().fg(Color::DarkGray),
                ),
            ]);

            let style = Style::default().bg(bg);
            ListItem::new(line).style(style)
        })
        .collect();

    let block = Block::default()
        .borders(Borders::ALL)
        .border_style(if app.focus == FocusPane::IssueList {
            Style::default().fg(Color::Cyan)
        } else {
            Style::default().fg(Color::DarkGray)
        })
        .title(title);

    let list = List::new(list_items).block(block);
    app.issue_list_state
        .select(Some(app.selected_issue_idx));
    frame.render_stateful_widget(list, area, &mut app.issue_list_state);
}

fn abbreviate_actor(id: &str) -> &str {
    if id.len() > 8 {
        &id[..8]
    } else {
        id
    }
}

fn render_detail(frame: &mut Frame, area: Rect, app: &App) {
    let block = Block::default()
        .borders(Borders::ALL)
        .border_style(if app.focus == FocusPane::Detail {
            Style::default().fg(Color::Cyan)
        } else {
            Style::default().fg(Color::DarkGray)
        })
        .title(" Detail ");

    if let Some(ref detail) = app.detail_issue {
        let issue = &detail.issue;
        let refs = &detail.refs;

        let mut lines: Vec<Line> = Vec::new();

        lines.push(Line::from(vec![
            Span::styled(&issue.issue_key, Style::default().fg(Color::Cyan).add_modifier(Modifier::BOLD)),
            Span::raw(" "),
            Span::styled(
                &issue.title,
                Style::default().add_modifier(Modifier::BOLD),
            ),
        ]));
        lines.push(Line::from(""));

        let state_style = Style::default().fg(state_color(&issue.state));
        lines.push(Line::from(vec![
            Span::styled("state: ", Style::default().fg(Color::DarkGray)),
            Span::styled(&issue.state, state_style),
            Span::raw("  "),
            Span::styled("priority: ", Style::default().fg(Color::DarkGray)),
            Span::styled(
                &issue.priority,
                Style::default().fg(priority_color(&issue.priority)),
            ),
        ]));

        if let Some(ref assignee) = issue.assignee_id {
            lines.push(Line::from(vec![
                Span::styled("assignee: ", Style::default().fg(Color::DarkGray)),
                Span::styled(
                    format!("@{}", abbreviate_actor(assignee)),
                    Style::default().fg(Color::Yellow),
                ),
            ]));
        }

        if let Some(ref due) = issue.due_date {
            lines.push(Line::from(vec![
                Span::styled("due: ", Style::default().fg(Color::DarkGray)),
                Span::styled(due, Style::default().fg(Color::LightRed)),
            ]));
        }

        if !refs.labels.is_empty() {
            let label_spans: Vec<Span> = refs
                .labels
                .iter()
                .flat_map(|l| {
                    vec![
                        Span::styled(
                            format!(" {} ", l.name),
                            Style::default()
                                .bg(label_color(&l.color))
                                .fg(Color::Black),
                        ),
                        Span::raw(" "),
                    ]
                })
                .collect();
            lines.push(Line::from(vec![
                Span::styled("labels: ", Style::default().fg(Color::DarkGray)),
            ]));
            lines.push(Line::from(label_spans));
        }

        if !issue.description.is_empty() {
            lines.push(Line::from(""));
            lines.push(Line::from(vec![Span::styled(
                "── description ──",
                Style::default().fg(Color::DarkGray),
            )]));
            lines.push(Line::from(""));
            let desc_lines = render_markdown(&issue.description);
            lines.extend(desc_lines);
        }

        if refs.child_count > 0 {
            lines.push(Line::from(""));
            lines.push(Line::from(vec![Span::styled(
                format!("── sub-tasks ({}) ──", refs.child_count),
                Style::default().fg(Color::DarkGray),
            )]));
            for child in &refs.children {
                let c_glyph = state_glyph(&child.state);
                lines.push(Line::from(vec![
                    Span::raw("  "),
                    Span::styled(
                        format!("{} {}", c_glyph, child.issue_key),
                        Style::default().fg(Color::Cyan),
                    ),
                    Span::raw(format!(" {}", &child.title)),
                ]));
            }
        }

        if !refs.blocked_by.is_empty() {
            lines.push(Line::from(""));
            lines.push(Line::from(vec![Span::styled(
                "── blocked by ──",
                Style::default().fg(Color::Red),
            )]));
            for b in &refs.blocked_by {
                lines.push(Line::from(vec![
                    Span::raw("  "),
                    Span::styled(
                        &b.issue_key,
                        Style::default().fg(Color::Cyan),
                    ),
                    Span::raw(format!(" {}", &b.title)),
                ]));
            }
        }

        if !refs.blocking.is_empty() {
            lines.push(Line::from(""));
            lines.push(Line::from(vec![Span::styled(
                "── blocking ──",
                Style::default().fg(Color::Yellow),
            )]));
            for b in &refs.blocking {
                lines.push(Line::from(vec![
                    Span::raw("  "),
                    Span::styled(
                        &b.issue_key,
                        Style::default().fg(Color::Cyan),
                    ),
                    Span::raw(format!(" {}", &b.title)),
                ]));
            }
        }

        if !app.detail_activities.is_empty() {
            lines.push(Line::from(""));
            lines.push(Line::from(vec![Span::styled(
                "── activity ──",
                Style::default().fg(Color::DarkGray),
            )]));
            for activity in app.detail_activities.iter().take(8) {
                let line = format!(
                    " {} {} → {}  {}",
                    activity.event_type,
                    activity.old_value.as_deref().unwrap_or(""),
                    activity.new_value.as_deref().unwrap_or(""),
                    &activity.created_at[..19],
                );
                lines.push(Line::from(Span::raw(format!("  {}", line.trim()))));
            }
        }

        if !app.detail_comments.is_empty() {
            lines.push(Line::from(""));
            lines.push(Line::from(vec![Span::styled(
                "── comments ──",
                Style::default().fg(Color::DarkGray),
            )]));
            for comment in app.detail_comments.iter().take(5) {
                lines.push(Line::from(vec![
                    Span::styled(
                        format!("  @{}", abbreviate_actor(&comment.author_id)),
                        Style::default().fg(Color::Yellow),
                    ),
                    Span::styled(
                        format!("  {}", &comment.created_at[..19]),
                        Style::default().fg(Color::DarkGray),
                    ),
                ]));
                for cl in render_markdown(&comment.body) {
                    lines.push(Line::from(Span::raw(format!("  {}", cl))));
                }
                lines.push(Line::from(""));
            }
        }

        let inner = block.inner(area);
        let avail_height = inner.height.saturating_sub(2) as usize;
        let visible_lines: Vec<Line> = lines.into_iter().take(avail_height).collect();

        let paragraph = Paragraph::new(visible_lines)
            .block(block)
            .wrap(Wrap { trim: false });
        frame.render_widget(paragraph, area);
    } else {
        let paragraph = Paragraph::new(Line::from(Span::raw(
            "Select an issue to view details",
        )))
        .block(block)
        .style(Style::default().fg(Color::DarkGray));
        frame.render_widget(paragraph, area);
    }
}

fn label_color(color: &str) -> Color {
    match color.to_lowercase().as_str() {
        "red" => Color::Red,
        "blue" => Color::Blue,
        "green" => Color::Green,
        "yellow" => Color::Yellow,
        "magenta" => Color::Magenta,
        "cyan" => Color::Cyan,
        "orange" => Color::LightRed,
        "purple" => Color::Magenta,
        _ => Color::DarkGray,
    }
}

pub fn render_status_bar(frame: &mut Frame, area: Rect, app: &App) {
    let view_name = match app.view {
        View::AllIssues => "All",
        View::Project => "Project",
        View::Iteration => "Iteration",
        View::Board => "Board",
        View::Backlog => "Backlog",
        View::Mine => "Mine",
        View::Blocked => "Blocked",
        View::Search => "Search",
        View::Activity => "Activity",
    };

    let mut status_text = format!(
        " {} · {} issues | [n]ew [s]tate [/]search [r]efresh [q]uit",
        view_name,
        app.issues.len()
    );

    if let Some((ref msg, _when)) = app.status_message {
        status_text = format!(" {} | {}", msg, status_text);
    }

    let style = Style::default()
        .fg(Color::White)
        .bg(Color::DarkGray)
        .add_modifier(Modifier::BOLD);

    let notification_indicators: String = app
        .notifications
        .iter()
        .rev()
        .take(2)
        .map(|n| format!(" | {}", n.message))
        .collect();

    if !notification_indicators.is_empty() {
        status_text.push_str(&notification_indicators);
    }

    let paragraph = Paragraph::new(Line::from(Span::styled(status_text, style)));
    frame.render_widget(paragraph, area);
}

pub fn render_command_palette(frame: &mut Frame, area: Rect, palette: &CommandPalette) {
    let popup_width = 60.min(area.width.saturating_sub(4));
    let popup_height = 20.min(area.height.saturating_sub(4));
    let popup_x = (area.width.saturating_sub(popup_width)) / 2;
    let popup_y = (area.height.saturating_sub(popup_height)) / 3;

    let popup_area = Rect {
        x: popup_x,
        y: popup_y,
        width: popup_width,
        height: popup_height,
    };

    let clear_area = Rect {
        x: popup_area.x.saturating_sub(1),
        y: popup_area.y.saturating_sub(1),
        width: popup_area.width.saturating_add(2),
        height: popup_area.height.saturating_add(2),
    };

    frame.render_widget(Clear, clear_area);

    let input_style = Style::default()
        .fg(Color::White)
        .bg(Color::Black);

    let input_text = if palette.input.is_empty() {
        "Type a command...".to_string()
    } else {
        palette.input.clone()
    };

    let input_line = Line::from(vec![
        Span::styled("> ", Style::default().fg(Color::Cyan).add_modifier(Modifier::BOLD)),
        Span::styled(input_text, input_style),
    ]);

    let mut items: Vec<ListItem> = palette
        .matches
        .iter()
        .enumerate()
        .map(|(i, m)| {
            if i == palette.selected {
                ListItem::new(Line::from(Span::styled(
                    format!("  {}", m.label),
                    Style::default()
                        .fg(Color::Black)
                        .bg(Color::Cyan)
                        .add_modifier(Modifier::BOLD),
                )))
            } else {
                ListItem::new(Line::from(Span::styled(
                    format!("  {}", m.label),
                    Style::default().fg(Color::White),
                )))
            }
        })
        .collect();

    if items.is_empty() {
        items.push(ListItem::new(Line::from(Span::styled(
            "  No matching commands",
            Style::default().fg(Color::DarkGray),
        ))));
    }

    let input_area = Rect {
        x: popup_area.x,
        y: popup_area.y,
        width: popup_area.width,
        height: 3,
    };
    let list_area = Rect {
        x: popup_area.x,
        y: popup_area.y + 3,
        width: popup_area.width,
        height: popup_area.height.saturating_sub(3),
    };

    let block = Block::default()
        .borders(Borders::ALL)
        .title(" Command Palette ")
        .style(Style::default().fg(Color::Cyan).bg(Color::Black));

    let inner_input_area = block.inner(input_area);
    frame.render_widget(Clear, inner_input_area);
    let input_paragraph =
        Paragraph::new(input_line).style(Style::default().bg(Color::Black));
    frame.render_widget(input_paragraph, inner_input_area);

    let list_block = Block::default()
        .style(Style::default().bg(Color::Black));
    let inner_list_area = list_block.inner(list_area);
    frame.render_widget(Clear, inner_list_area);
    let list_widget = List::new(items).style(Style::default().bg(Color::Black));
    frame.render_widget(list_widget, inner_list_area);

    frame.render_widget(block, popup_area);
}

fn render_error_overlay(frame: &mut Frame, area: Rect, msg: &str) {
    let popup_width = 50.min(area.width.saturating_sub(4));
    let popup_height = 5;
    let popup_x = (area.width.saturating_sub(popup_width)) / 2;
    let popup_y = area.height / 2;

    let popup_area = Rect {
        x: popup_x,
        y: popup_y,
        width: popup_width,
        height: popup_height,
    };

    frame.render_widget(Clear, popup_area);

    let block = Block::default()
        .borders(Borders::ALL)
        .title(" Error ")
        .style(Style::default().fg(Color::Red));

    let paragraph = Paragraph::new(Line::from(Span::styled(
        msg,
        Style::default().fg(Color::White),
    )))
    .block(block);

    frame.render_widget(paragraph, popup_area);
}

pub fn render_markdown<'a>(text: &'a str) -> Vec<Line<'a>> {
    let mut lines: Vec<Line> = Vec::new();
    let mut in_code_block = false;

    for line in text.lines() {
        if line.starts_with("```") {
            in_code_block = !in_code_block;
            if in_code_block {
                lines.push(Line::from(Span::styled(
                    "  ┌─ code ──────────────────",
                    Style::default().fg(Color::DarkGray),
                )));
            } else {
                lines.push(Line::from(Span::styled(
                    "  └──────────────────────────",
                    Style::default().fg(Color::DarkGray),
                )));
            }
            continue;
        }

        if in_code_block {
            lines.push(Line::from(Span::styled(
                format!("  {}", line),
                Style::default().fg(Color::Green),
            )));
            continue;
        }

        if let Some(content) = line.strip_prefix("### ") {
            lines.push(Line::from(Span::styled(
                content,
                Style::default()
                    .fg(Color::Cyan)
                    .add_modifier(Modifier::BOLD),
            )));
        } else if let Some(content) = line.strip_prefix("## ") {
            lines.push(Line::from(Span::styled(
                content,
                Style::default()
                    .fg(Color::Cyan)
                    .add_modifier(Modifier::BOLD),
            )));
        } else if let Some(content) = line.strip_prefix("# ") {
            lines.push(Line::from(Span::styled(
                content,
                Style::default()
                    .fg(Color::Cyan)
                    .add_modifier(Modifier::BOLD),
            )));
        } else if line.starts_with("- ") || line.starts_with("* ") {
            lines.push(Line::from(Span::styled(
                format!("  • {}", &line[2..]),
                Style::default().fg(Color::White),
            )));
        } else if line.trim().is_empty() {
            lines.push(Line::from(""));
        } else {
            lines.push(Line::from(Span::raw(line)));
        }
    }

    lines
}
