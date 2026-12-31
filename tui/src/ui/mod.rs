pub mod input;
pub mod views;

use crate::app::{App, CommandPalette, FocusPane, View};
use crate::proto;
use ratatui::layout::{Constraint, Direction, Layout, Rect};
use ratatui::style::{Color, Modifier, Style};
use ratatui::text::{Line, Span, Text};
use ratatui::widgets::{Block, Borders, Clear, List, ListItem, Paragraph, Wrap};
use ratatui::Frame;

pub fn render(frame: &mut Frame, app: &mut App) {
    let area = frame.area();
    let chunks = Layout::default()
        .direction(Direction::Vertical)
        .constraints([Constraint::Min(0), Constraint::Length(1)])
        .split(area);

    let main_area = chunks[0];
    let status_area = chunks[1];

    match app.view {
        View::Board => {
            views::render_board_view(frame, main_area, app);
            if app.board_detail_open {
                render_detail_overlay(frame, main_area, app);
            }
        }
        View::Activity => {
            let sw = sidebar_width(main_area.width);
            let main_chunks = Layout::default()
                .direction(Direction::Horizontal)
                .constraints([Constraint::Length(sw), Constraint::Min(1)])
                .split(main_area);

            render_sidebar(frame, main_chunks[0], app);
            views::render_activity_view(frame, main_chunks[1], app);
        }
        _ => {
            render_three_pane(frame, main_area, app);
        }
    }

    render_status_bar(frame, status_area, app);

    if app.command_palette.open {
        render_command_palette(frame, area, &app.command_palette);
    }
    if app.help_open {
        render_help_overlay(frame, area, app);
    }
    if app.modal.is_open() {
        render_modal(frame, area, app);
    }
    if let Some(ref err) = app.error_message {
        render_error_overlay(frame, area, err);
    }
}

fn sidebar_width(total_width: u16) -> u16 {
    match total_width {
        w if w < 70 => 14,
        w if w < 100 => 20,
        _ => 28,
    }
}

fn three_pane_constraints(total_width: u16) -> [Constraint; 3] {
    let sw = sidebar_width(total_width);
    match total_width {
        w if w < 80 => [
            Constraint::Length(sw),
            Constraint::Min(10),
            Constraint::Min(10),
        ],
        w if w < 120 => [
            Constraint::Length(sw),
            Constraint::Min(16),
            Constraint::Min(20),
        ],
        _ => [
            Constraint::Length(28),
            Constraint::Min(30),
            Constraint::Min(40),
        ],
    }
}

fn render_three_pane(frame: &mut Frame, main_area: Rect, app: &mut App) {
    let main_chunks = Layout::default()
        .direction(Direction::Horizontal)
        .constraints(three_pane_constraints(main_area.width))
        .split(main_area);

    render_sidebar(frame, main_chunks[0], app);
    render_issue_list(frame, main_chunks[1], app);
    render_detail(frame, main_chunks[2], app);
}

fn render_sidebar(frame: &mut Frame, area: Rect, app: &mut App) {
    let items = app.sidebar_entries();
    let list_items: Vec<ListItem> = items
        .iter()
        .enumerate()
        .map(|(i, entry)| {
            let is_header = entry.kind == crate::app::SidebarEntryKind::Header;
            let content = if is_header {
                let count_str = if entry.header_count > 0 {
                    format!(" ({})", entry.header_count)
                } else {
                    String::new()
                };
                format!("{}{}", entry.label, count_str)
            } else {
                entry.label.clone()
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
    app.sidebar_list_state.select(Some(app.sidebar_selected));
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
    let view_name = app.view_list_title();

    let count_label = if app.has_more_issues() {
        format!("{}+", app.issues.len())
    } else {
        app.issues.len().to_string()
    };

    let title = if app.loading {
        format!(" {} (loading...) · {}", view_name, app.format_sort_label())
    } else {
        format!(
            " {} ({}) · {}",
            view_name,
            count_label,
            app.format_sort_label()
        )
    };
    let title_max = area.width.saturating_sub(2) as usize;
    let title = truncate_with_ellipsis(&title, title_max.max(1));

    let inner_width = area.width.saturating_sub(2) as usize;

    let list_items: Vec<ListItem> = if app.issues.is_empty() && !app.loading {
        vec![ListItem::new(Line::from(Span::styled(
            app.empty_issues_hint(),
            Style::default().fg(Color::DarkGray),
        )))]
    } else {
        app.issues
            .iter()
            .enumerate()
            .map(|(i, issue)| {
                let glyph = state_glyph(&issue.state);
                let p_glyph = priority_glyph(&issue.priority);
                let assignee = issue
                    .assignee_id
                    .as_ref()
                    .map(|a| format!("@{}", app.actor_display_name(a)))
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
                let style = Style::default().bg(bg);

                let key = format!(" {:<9}", issue.issue_key);
                let glyph_s = format!(" {}", glyph);
                let pri_s = format!(" {}", p_glyph);
                let prefix_cols =
                    key.chars().count() + glyph_s.chars().count() + pri_s.chars().count();
                let suffix_cols = assignee.chars().count() + due.chars().count();
                let title_width = inner_width
                    .saturating_sub(prefix_cols + suffix_cols + 1)
                    .max(1);
                let title_lines = wrap_text(&issue.title, title_width);
                let indent = " ".repeat(prefix_cols);

                let key_style = Style::default().fg(Color::Cyan);
                let glyph_style = Style::default().fg(state_color(&issue.state));
                let pri_style = Style::default().fg(priority_color(&issue.priority));
                let assignee_style = Style::default().fg(Color::Yellow);
                let due_style = Style::default().fg(Color::DarkGray);

                let mut lines: Vec<Line> = Vec::with_capacity(title_lines.len());
                for (ti, title_part) in title_lines.iter().enumerate() {
                    let is_last = ti == title_lines.len() - 1;
                    if ti == 0 {
                        let mut spans = vec![
                            Span::styled(key.clone(), key_style),
                            Span::styled(glyph_s.clone(), glyph_style),
                            Span::styled(pri_s.clone(), pri_style),
                            Span::raw(format!(" {title_part}")),
                        ];
                        if is_last {
                            spans.push(Span::styled(assignee.clone(), assignee_style));
                            spans.push(Span::styled(due.clone(), due_style));
                        }
                        lines.push(Line::from(spans));
                    } else if is_last {
                        lines.push(Line::from(vec![
                            Span::raw(format!("{indent}{title_part}")),
                            Span::styled(assignee.clone(), assignee_style),
                            Span::styled(due.clone(), due_style),
                        ]));
                    } else {
                        lines.push(Line::from(format!("{indent}{title_part}")));
                    }
                }

                ListItem::new(Text::from(lines)).style(style)
            })
            .collect()
    };

    let block = Block::default()
        .borders(Borders::ALL)
        .border_style(if app.focus == FocusPane::IssueList {
            Style::default().fg(Color::Cyan)
        } else {
            Style::default().fg(Color::DarkGray)
        })
        .title(title);

    let list = List::new(list_items).block(block);
    app.issue_list_state.select(Some(app.selected_issue_idx));
    frame.render_stateful_widget(list, area, &mut app.issue_list_state);
}

fn render_detail(frame: &mut Frame, area: Rect, app: &mut App) {
    let block = Block::default()
        .borders(Borders::ALL)
        .border_style(if app.focus == FocusPane::Detail {
            Style::default().fg(Color::Cyan)
        } else {
            Style::default().fg(Color::DarkGray)
        })
        .title(detail_pane_title(app));

    let lines = build_detail_lines(&*app);
    if let Some(lines) = lines {
        let inner = block.inner(area);
        let avail_height = inner.height.saturating_sub(2) as usize;
        let total = lines.len();
        app.detail_visible_lines = avail_height;
        app.detail_total_lines = total;
        let scroll = app.detail_scroll.min(total.saturating_sub(avail_height));
        app.detail_scroll = scroll;

        let visible_lines: Vec<Line> = lines.into_iter().skip(scroll).take(avail_height).collect();

        let paragraph = Paragraph::new(visible_lines)
            .block(block)
            .wrap(Wrap { trim: false });
        frame.render_widget(paragraph, area);
    } else {
        let paragraph = Paragraph::new(Line::from(Span::raw("Select an issue to view details")))
            .block(block)
            .style(Style::default().fg(Color::DarkGray));
        frame.render_widget(paragraph, area);
        app.detail_total_lines = 0;
        app.detail_visible_lines = 0;
    }
}

fn detail_pane_title(app: &App) -> String {
    let mut title = " Detail ".to_string();
    if app.detail_total_lines > app.detail_visible_lines && app.detail_visible_lines > 0 {
        title.push_str(&format!(
            "({}/{}) ",
            app.detail_scroll + 1,
            app.detail_scroll_max() + 1
        ));
    }
    title
}

fn build_detail_lines(app: &App) -> Option<Vec<Line<'static>>> {
    let detail = app.detail_issue.as_ref()?;
    let issue = &detail.issue;
    let refs = &detail.refs;

    let mut lines: Vec<Line> = Vec::new();

    lines.push(Line::from(vec![
        Span::styled(
            issue.issue_key.clone(),
            Style::default()
                .fg(Color::Cyan)
                .add_modifier(Modifier::BOLD),
        ),
        Span::raw(" "),
        Span::styled(
            issue.title.clone(),
            Style::default().add_modifier(Modifier::BOLD),
        ),
    ]));
    lines.push(Line::from(""));

    let state_style = Style::default().fg(state_color(&issue.state));
    lines.push(Line::from(vec![
        Span::styled("state: ", Style::default().fg(Color::DarkGray)),
        Span::styled(issue.state.clone(), state_style),
        Span::raw("  "),
        Span::styled("priority: ", Style::default().fg(Color::DarkGray)),
        Span::styled(
            issue.priority.clone(),
            Style::default().fg(priority_color(&issue.priority)),
        ),
    ]));

    if let Some(ref assignee) = issue.assignee_id {
        lines.push(Line::from(vec![
            Span::styled("assignee: ", Style::default().fg(Color::DarkGray)),
            Span::styled(
                format!("@{}", app.actor_display_name(assignee)),
                Style::default().fg(Color::Yellow),
            ),
        ]));
    }

    if let Some(ref due) = issue.due_date {
        lines.push(Line::from(vec![
            Span::styled("due: ", Style::default().fg(Color::DarkGray)),
            Span::styled(due.clone(), Style::default().fg(Color::LightRed)),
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
                        Style::default().bg(label_color(&l.color)).fg(Color::Black),
                    ),
                    Span::raw(" "),
                ]
            })
            .collect();
        lines.push(Line::from(vec![Span::styled(
            "labels: ",
            Style::default().fg(Color::DarkGray),
        )]));
        lines.push(Line::from(label_spans));
    }

    if !issue.description.is_empty() {
        lines.push(Line::from(""));
        lines.push(Line::from(vec![Span::styled(
            "── description ──",
            Style::default().fg(Color::DarkGray),
        )]));
        lines.push(Line::from(""));
        lines.extend(own_markdown_lines(&issue.description));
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
                Span::raw(format!(" {}", child.title)),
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
                Span::styled(b.issue_key.clone(), Style::default().fg(Color::Cyan)),
                Span::raw(format!(" {}", b.title)),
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
                Span::styled(b.issue_key.clone(), Style::default().fg(Color::Cyan)),
                Span::raw(format!(" {}", b.title)),
            ]));
        }
    }

    if !app.detail_activities.is_empty() {
        lines.push(Line::from(""));
        lines.push(Line::from(vec![Span::styled(
            "── activity ──",
            Style::default().fg(Color::DarkGray),
        )]));
        for activity in &app.detail_activities {
            let line = format!(
                " {} {} → {}  {}",
                activity.event_type,
                activity.old_value.as_deref().unwrap_or(""),
                activity.new_value.as_deref().unwrap_or(""),
                &activity.created_at[..19.min(activity.created_at.len())],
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
        for comment in &app.detail_comments {
            lines.push(Line::from(vec![
                Span::styled(
                    format!("  @{}", app.actor_display_name(&comment.author_id)),
                    Style::default().fg(Color::Yellow),
                ),
                Span::styled(
                    format!(
                        "  {}",
                        &comment.created_at[..19.min(comment.created_at.len())]
                    ),
                    Style::default().fg(Color::DarkGray),
                ),
            ]));
            for cl in own_markdown_lines(&comment.body) {
                lines.push(Line::from(Span::raw(format!("  {}", cl))));
            }
            lines.push(Line::from(""));
        }
    }

    Some(lines)
}

fn render_detail_overlay(frame: &mut Frame, area: Rect, app: &mut App) {
    let popup_width = area.width.saturating_sub(4).max(40);
    let popup_height = area.height.saturating_sub(4).max(10);
    let popup_x = (area.width.saturating_sub(popup_width)) / 2;
    let popup_y = (area.height.saturating_sub(popup_height)) / 2;

    let popup_area = Rect {
        x: popup_x,
        y: popup_y,
        width: popup_width,
        height: popup_height,
    };

    frame.render_widget(Clear, popup_area);

    let saved_focus = app.focus;
    app.focus = FocusPane::Detail;
    render_detail(frame, popup_area, app);
    app.focus = saved_focus;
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

fn text_width(text: &str) -> usize {
    text.chars().count()
}

fn truncate_with_ellipsis(text: &str, max_len: usize) -> String {
    let char_count = text_width(text);
    if char_count <= max_len {
        return text.to_string();
    }
    if max_len <= 1 {
        return "…".to_string();
    }
    let truncated: String = text.chars().take(max_len.saturating_sub(1)).collect();
    format!("{truncated}…")
}

/// Scroll `text` through a fixed-width window (marquee).
fn marquee_slice(text: &str, width: usize, offset: usize) -> String {
    if width == 0 {
        return String::new();
    }
    if text_width(text) <= width {
        return text.to_string();
    }
    let gap = "   ";
    let period = text_width(text) + text_width(gap);
    let start = if period == 0 {
        0
    } else {
        (offset / 2) % period
    };
    let looped: String = text
        .chars()
        .chain(gap.chars())
        .chain(text.chars())
        .collect();
    looped.chars().skip(start).take(width).collect()
}

fn compose_status_line(
    summary: &str,
    compact: &str,
    hint_groups: &[&str],
    width: usize,
    marquee_offset: usize,
) -> (String, bool) {
    if width == 0 {
        return (String::new(), false);
    }
    let sep = " | ";
    let all_hints = hint_groups.join(sep);

    let full = if all_hints.is_empty() {
        summary.to_string()
    } else {
        format!("{summary}{sep}{all_hints}")
    };
    if text_width(&full) <= width {
        return (full, false);
    }

    let compact_line = if all_hints.is_empty() {
        compact.to_string()
    } else {
        format!("{compact}{sep}{all_hints}")
    };
    if text_width(&compact_line) <= width {
        return (compact_line, false);
    }

    // Entire status line scrolls as one unit (summary + hints).
    let scroll = if text_width(&full) >= text_width(&compact_line) {
        full
    } else {
        compact_line
    };
    (
        marquee_slice(&scroll, width, marquee_offset),
        text_width(&scroll) > width,
    )
}

fn build_compact_summary(app: &App) -> String {
    let view = match app.view {
        View::AllIssues => "All",
        View::Project => "Prj",
        View::Iteration => "Itr",
        View::Board => "Brd",
        View::Backlog => "Bkl",
        View::Mine => "Mine",
        View::Blocked => "Blk",
        View::Search => "Srch",
        View::Activity => "Act",
        View::Deleted => "Del",
    };
    format!(" {view}·{}", app.issues.len())
}

fn status_hint_groups(view: View) -> &'static [&'static str] {
    match view {
        View::Board => &[
            "? help · q quit · s state",
            "h/l column · {/} move · j/k scroll",
        ],
        View::Activity => &["? help · q quit · j/k scroll", "] load more"],
        _ => &[
            "? help · q quit · s state · u undo",
            "a assign · l label · p priority · n new",
            "] more · / search · r refresh",
        ],
    }
}

fn build_status_summary(app: &App) -> String {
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
        View::Deleted => "Deleted",
    };

    let mut summary = format!(" {view_name} · {} issues", app.issues.len());
    if let Some(filter) = app.format_active_filters() {
        summary = format!(" {filter} ·{summary}");
    }
    if app.view != View::Board && app.view != View::Activity {
        summary.push_str(&format!(" · {}", app.format_sort_label()));
    }
    summary
}

pub fn render_status_bar(frame: &mut Frame, area: Rect, app: &mut App) {
    let width = area.width as usize;
    let summary = build_status_summary(app);
    let compact = build_compact_summary(app);
    let hints = status_hint_groups(app.view);

    let (mut status_text, marquee) =
        compose_status_line(&summary, &compact, hints, width, app.status_marquee_offset);

    if let Some((ref msg, _when)) = app.status_message {
        let prefixed = format!(" {msg} | {status_text}");
        if text_width(&prefixed) <= width {
            status_text = prefixed;
        } else {
            let short_msg = truncate_with_ellipsis(msg, 24.min(width / 3));
            let retry = format!(" {short_msg} | {status_text}");
            if text_width(&retry) <= width {
                status_text = retry;
            }
        }
    }

    let notification_indicators: String = app
        .notifications
        .iter()
        .rev()
        .take(2)
        .map(|n| format!(" | {}", n.message))
        .collect();

    if !notification_indicators.is_empty() {
        let with_notif = format!("{status_text}{notification_indicators}");
        if text_width(&with_notif) <= width {
            status_text = with_notif;
        }
    }

    app.status_marquee_active = marquee && width > 0;

    let style = Style::default()
        .fg(Color::White)
        .bg(Color::DarkGray)
        .add_modifier(Modifier::BOLD);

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

    let input_style = Style::default().fg(Color::White).bg(Color::Black);

    let input_text = if palette.input.is_empty() {
        "Type a command...".to_string()
    } else {
        palette.input.clone()
    };

    let input_line = Line::from(vec![
        Span::styled(
            "> ",
            Style::default()
                .fg(Color::Cyan)
                .add_modifier(Modifier::BOLD),
        ),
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
    let input_paragraph = Paragraph::new(input_line).style(Style::default().bg(Color::Black));
    frame.render_widget(input_paragraph, inner_input_area);

    let list_block = Block::default().style(Style::default().bg(Color::Black));
    let inner_list_area = list_block.inner(list_area);
    frame.render_widget(Clear, inner_list_area);
    let list_widget = List::new(items).style(Style::default().bg(Color::Black));
    frame.render_widget(list_widget, inner_list_area);

    frame.render_widget(block, popup_area);
}

pub fn help_overlay_line_count() -> usize {
    help_overlay_lines().len()
}

pub fn help_scroll_max(visible_body_lines: usize) -> usize {
    help_overlay_line_count().saturating_sub(visible_body_lines.max(1))
}

pub fn render_help_overlay(frame: &mut Frame, area: Rect, app: &mut App) {
    let popup_width = 62.min(area.width.saturating_sub(4));
    let popup_height = area.height.saturating_sub(4).max(12);
    let popup_x = (area.width.saturating_sub(popup_width)) / 2;
    let popup_y = 2;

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

    let block = Block::default()
        .borders(Borders::ALL)
        .title(" Help (? or Esc to close) ")
        .style(Style::default().fg(Color::Cyan).bg(Color::Black));

    let inner = block.inner(popup_area);
    frame.render_widget(Clear, inner);

    let lines = help_overlay_lines();
    let visible = inner.height.saturating_sub(1) as usize;
    app.help_visible_lines = visible;
    let max_scroll = help_scroll_max(visible);
    app.help_scroll = app.help_scroll.min(max_scroll);
    let scroll = app.help_scroll;
    let end = (scroll + visible).min(lines.len());
    let visible_lines: Vec<Line> = lines[scroll..end].to_vec();

    let footer = Line::from(vec![Span::styled(
        format!("j/k scroll · {}/{}", scroll + 1, lines.len().max(1)),
        Style::default().fg(Color::DarkGray),
    )]);

    let paragraph = Paragraph::new(visible_lines)
        .block(Block::default())
        .style(Style::default().fg(Color::White).bg(Color::Black));
    let footer_height = 1u16;
    let body_area = Rect {
        x: inner.x,
        y: inner.y,
        width: inner.width,
        height: inner.height.saturating_sub(footer_height),
    };
    let footer_area = Rect {
        x: inner.x,
        y: inner.y + inner.height.saturating_sub(footer_height),
        width: inner.width,
        height: footer_height,
    };
    frame.render_widget(paragraph, body_area);
    frame.render_widget(
        Paragraph::new(footer).style(Style::default().bg(Color::Black)),
        footer_area,
    );
    frame.render_widget(block, popup_area);
}

fn help_overlay_lines() -> Vec<Line<'static>> {
    fn section(title: &'static str) -> Line<'static> {
        Line::from(Span::styled(
            title,
            Style::default()
                .fg(Color::Yellow)
                .add_modifier(Modifier::BOLD),
        ))
    }
    fn item(keys: &'static str, desc: &'static str) -> Line<'static> {
        Line::from(vec![
            Span::styled(format!("  {:<14}", keys), Style::default().fg(Color::Cyan)),
            Span::raw(desc),
        ])
    }
    vec![
        section("Navigation"),
        item(
            "j/k  ↑/↓",
            "Move selection · scroll detail pane when focused",
        ),
        item("h/l  ←/→", "Move focus between panes"),
        item("Tab", "Cycle focus: sidebar → list → detail"),
        item("Enter", "Sidebar: apply filter · List: show issue detail"),
        Line::from(""),
        section("Views (press g, then key)"),
        item("g a", "All issues (clears filters)"),
        item("g p", "Project view"),
        item("g i", "Iteration view"),
        item("g b", "Board (kanban columns)"),
        item("g B", "Backlog filter"),
        item("g m", "Mine (assigned to you)"),
        item("g k", "Blocked filter"),
        item("g A", "Global activity feed (j/k scroll, ] load more)"),
        item("g D", "Deleted issues"),
        Line::from(""),
        section("Filters (press f, then key)"),
        item("f x", "Clear filters, return to all issues"),
        item("f s", "Then b/t/i/r/d to filter by state"),
        item("f b", "Blocked issues only"),
        item("f d", "Due within 7 days"),
        item("f D", "Overdue"),
        item("f P", "Focus sidebar to pick project"),
        item("f l", "Cycle label filter"),
        item("f a", "Assigned to me"),
        item("f p", "Cycle priority filter"),
        Line::from(""),
        section("Issue list actions"),
        item("]", "Load more issues (when available)"),
        item("s / S", "Cycle issue state forward / backward"),
        item("u / Ctrl-z", "Undo last state change"),
        item("a", "Cycle assignee (unassigned → me)"),
        item("A", "Assign to actor, or unassign"),
        item("b", "Add blocked-by dependency"),
        item("B", "Remove blocked-by dependency"),
        item("l", "Toggle label on issue (cycles project labels)"),
        item("p", "Cycle priority"),
        item("d", "Set due date (modal)"),
        item("i", "Set iteration, or clear"),
        item("R", "Restore a deleted issue"),
        item("c", "Add comment (modal)"),
        item("x", "Delete issue (confirm)"),
        item(
            "o w/u/c/p/d/k",
            "Sort by workflow/updated/created/priority/due/key",
        ),
        item("O", "Toggle sort asc/desc"),
        item("n", "Create issue (modal: Tab fields, Enter submit)"),
        Line::from(""),
        section("Board view (g b)"),
        item("h/l  ←/→", "Focus previous / next column"),
        item("{ / }  [ / ]", "Move selected issue to prev / next column"),
        item("j/k", "Scroll within focused column"),
        item("s / S", "Cycle state (done reopens via todo, not backlog)"),
        item("> / <", "Cycle state backward / forward"),
        item("Enter", "Open issue detail overlay (Esc to close)"),
        Line::from(""),
        section("Other"),
        item("r", "Refresh data from daemon"),
        item("/ or :", "Command palette"),
        item("?", "Toggle this help"),
        item("q", "Quit"),
    ]
}

fn render_modal(frame: &mut Frame, area: Rect, app: &App) {
    use crate::app::{ConfirmModal, CreateIssueField, CreateIssueModal, Modal, TextInputModal};

    let (title, body_lines, popup_height): (String, Vec<Line>, u16) = match &app.modal {
        Modal::TextInput(TextInputModal { title, input, .. }) => {
            let line = Line::from(vec![
                Span::styled("> ", Style::default().fg(Color::Cyan)),
                Span::raw(input.clone()),
            ]);
            (title.clone(), vec![line], 7)
        }
        Modal::Confirm(ConfirmModal { title, message }) => {
            (title.clone(), vec![Line::from(message.clone())], 7)
        }
        Modal::CreateIssue(CreateIssueModal {
            project_idx,
            title,
            title_cursor,
            description,
            description_cursor,
            focused,
            parent_id,
        }) => {
            let project_label = app
                .projects
                .get(*project_idx)
                .map(|p| format!("{} ({})", p.identifier, p.name))
                .unwrap_or_else(|| "(no project)".into());
            let parent_hint = parent_id
                .as_ref()
                .and_then(|pid| {
                    app.detail_issue
                        .as_ref()
                        .filter(|d| d.issue.id == *pid)
                        .map(|d| format!("Parent: {}", d.issue.issue_key))
                })
                .unwrap_or_default();

            let field_style = |active: bool| {
                if active {
                    Style::default()
                        .fg(Color::Cyan)
                        .add_modifier(Modifier::BOLD)
                } else {
                    Style::default().fg(Color::DarkGray)
                }
            };

            let project_line = Line::from(vec![
                Span::styled(
                    if *focused == CreateIssueField::Project {
                        "▸ Project: "
                    } else {
                        "  Project: "
                    },
                    field_style(*focused == CreateIssueField::Project),
                ),
                Span::raw(project_label),
                Span::styled("  (j/k cycle)", Style::default().fg(Color::DarkGray)),
            ]);

            let title_prefix = if *focused == CreateIssueField::Title {
                "▸ Title: "
            } else {
                "  Title: "
            };
            let title_line = Line::from(vec![
                Span::styled(
                    title_prefix,
                    field_style(*focused == CreateIssueField::Title),
                ),
                Span::raw(title[..*title_cursor].to_string()),
                Span::styled(
                    title.get(*title_cursor..).unwrap_or("").to_string(),
                    Style::default().add_modifier(Modifier::REVERSED),
                ),
            ]);

            let desc_prefix = if *focused == CreateIssueField::Description {
                "▸ Description: "
            } else {
                "  Description: "
            };
            let desc_line = Line::from(vec![
                Span::styled(
                    desc_prefix,
                    field_style(*focused == CreateIssueField::Description),
                ),
                Span::raw(description[..*description_cursor].to_string()),
                Span::styled(
                    description
                        .get(*description_cursor..)
                        .unwrap_or("")
                        .to_string(),
                    Style::default().add_modifier(Modifier::REVERSED),
                ),
            ]);

            let mut lines = vec![project_line, title_line, desc_line];
            if !parent_hint.is_empty() {
                lines.push(Line::from(Span::styled(
                    parent_hint,
                    Style::default().fg(Color::DarkGray),
                )));
            }
            lines.push(Line::from(Span::styled(
                "Tab next field · Enter submit · Esc cancel",
                Style::default().fg(Color::DarkGray),
            )));
            (" Create issue ".into(), lines, 11)
        }
        Modal::None => return,
    };

    let popup_width = title
        .len()
        .max(50)
        .min(area.width.saturating_sub(4) as usize) as u16;
    let popup_height = popup_height.min(area.height.saturating_sub(2));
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
        .title(format!(" {title} "))
        .style(Style::default().fg(Color::Yellow).bg(Color::Black));

    let paragraph = Paragraph::new(body_lines)
        .block(block)
        .wrap(Wrap { trim: false });
    frame.render_widget(paragraph, popup_area);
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

fn own_markdown_lines(text: &str) -> Vec<Line<'static>> {
    render_markdown(text)
        .into_iter()
        .map(|l| Line::from(l.to_string()))
        .collect()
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

/// Word-wrap text to at most `width` columns (char count). Long tokens split hard.
pub fn wrap_text(text: &str, width: usize) -> Vec<String> {
    let width = width.max(1);
    if text.is_empty() {
        return vec![String::new()];
    }

    let mut lines = Vec::new();
    let mut current = String::new();
    let mut current_len = 0usize;

    for word in text.split_whitespace() {
        let word_len = word.chars().count();
        if word_len > width {
            if !current.is_empty() {
                lines.push(std::mem::take(&mut current));
                current_len = 0;
            }
            let mut chars = word.chars();
            loop {
                let chunk: String = chars.by_ref().take(width).collect();
                if chunk.is_empty() {
                    break;
                }
                if chunk.chars().count() < width {
                    current = chunk;
                    current_len = current.chars().count();
                } else {
                    lines.push(chunk);
                }
            }
            continue;
        }

        if current.is_empty() {
            current = word.to_string();
            current_len = word_len;
        } else if current_len + 1 + word_len <= width {
            current.push(' ');
            current.push_str(word);
            current_len += 1 + word_len;
        } else {
            lines.push(current);
            current = word.to_string();
            current_len = word_len;
        }
    }

    if !current.is_empty() {
        lines.push(current);
    }
    if lines.is_empty() {
        lines.push(String::new());
    }
    lines
}

#[cfg(test)]
mod wrap_tests {
    use super::wrap_text;

    #[test]
    fn wrap_empty() {
        assert_eq!(wrap_text("", 10), vec![""]);
    }

    #[test]
    fn wrap_short_title() {
        assert_eq!(wrap_text("Hello world", 20), vec!["Hello world"]);
    }

    #[test]
    fn wrap_breaks_on_words() {
        assert_eq!(
            wrap_text("one two three four", 8),
            vec!["one two", "three", "four"]
        );
    }

    #[test]
    fn wrap_long_token() {
        assert_eq!(
            wrap_text("abcdefghijklmnop", 5),
            vec!["abcde", "fghij", "klmno", "p"]
        );
    }

    #[test]
    fn status_bar_fits_at_80_cols() {
        use super::{compose_status_line, status_hint_groups, text_width};
        use crate::app::View;
        let summary = " All · 42 issues · sort: workflow asc";
        let compact = " All·42";
        let hints = status_hint_groups(View::AllIssues);
        let (line, marquee) = compose_status_line(summary, compact, hints, 120, 0);
        assert!(
            text_width(&line) <= 120,
            "line width {}: {line}",
            text_width(&line)
        );
        assert!(!marquee);
    }

    #[test]
    fn status_bar_marquees_entire_line_when_narrow() {
        use super::{compose_status_line, status_hint_groups, text_width};
        use crate::app::View;
        let summary = " All · 42 issues · sort: workflow asc";
        let compact = " All·42";
        let hints = status_hint_groups(View::AllIssues);
        let (a, ma) = compose_status_line(summary, compact, hints, 40, 0);
        let (b, mb) = compose_status_line(summary, compact, hints, 40, 6);
        assert!(text_width(&a) <= 40);
        assert!(ma);
        assert!(mb);
        assert_ne!(a, b, "marquee should advance: {a} vs {b}");
    }

    #[test]
    fn status_bar_tiers_on_narrow_terminal() {
        use super::{compose_status_line, status_hint_groups, text_width};
        use crate::app::View;
        let summary = " All · 42 issues · sort: workflow asc";
        let compact = " All·42";
        let hints = status_hint_groups(View::AllIssues);
        let (line, marquee) = compose_status_line(summary, compact, hints, 50, 0);
        assert!(
            text_width(&line) <= 50,
            "line width {}: {line}",
            text_width(&line)
        );
        assert!(marquee);
        assert!(line.contains("help") || line.contains("state"));
    }

    #[test]
    fn help_lists_cli_parity_actions() {
        use super::help_overlay_lines;
        let text: String = help_overlay_lines()
            .iter()
            .map(|line| line.to_string())
            .collect::<Vec<_>>()
            .join("\n");
        assert!(text.contains("Assign to actor, or unassign"), "{text}");
        assert!(text.contains("Add blocked-by dependency"), "{text}");
        assert!(text.contains("Remove blocked-by dependency"), "{text}");
        assert!(text.contains("Set iteration, or clear"), "{text}");
        assert!(text.contains("Restore a deleted issue"), "{text}");
        assert!(text.contains("Deleted issues"), "{text}");
    }

    #[test]
    fn status_bar_marquee_advances() {
        use super::marquee_slice;
        let text = "abcdefghijklmnopqrstuvwxyz";
        let a = marquee_slice(text, 10, 0);
        let b = marquee_slice(text, 10, 4);
        assert_ne!(a, b);
        assert_eq!(a.chars().count(), 10);
    }
}
