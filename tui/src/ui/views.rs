use crate::app::{App, FocusPane};
use crate::proto;
use crate::ui;
use ratatui::layout::{Constraint, Direction, Layout};
use ratatui::style::{Color, Style};
use ratatui::text::{Line, Span, Text};
use ratatui::widgets::{Block, Borders, List, ListItem, Paragraph};
use ratatui::Frame;

pub fn render_board_view(frame: &mut Frame, area: ratatui::layout::Rect, app: &mut App) {
    let states = [
        proto::STATE_BACKLOG,
        proto::STATE_TODO,
        proto::STATE_IN_PROGRESS,
        proto::STATE_REVIEW,
        proto::STATE_DONE,
    ];

    let col_widths: [Constraint; 5] = [
        Constraint::Ratio(1, 5),
        Constraint::Ratio(1, 5),
        Constraint::Ratio(1, 5),
        Constraint::Ratio(1, 5),
        Constraint::Ratio(1, 5),
    ];

    let columns = Layout::default()
        .direction(Direction::Horizontal)
        .constraints(col_widths)
        .split(area);

    for (i, state) in states.iter().enumerate() {
        let col_issues: Vec<&proto::Issue> = app
            .issues
            .iter()
            .filter(|issue| issue.state.as_str() == *state)
            .collect();

        let block = Block::default()
            .borders(Borders::ALL)
            .title(format!(
                " {} ({})",
                ui::state_glyph(state),
                col_issues.len()
            ));

        let inner_width = columns[i].width.saturating_sub(2) as usize;

        let list_items: Vec<ListItem> = col_issues
            .iter()
            .map(|issue| {
                let p_glyph = ui::priority_glyph(&issue.priority);
                let key = format!("{} {} ", issue.issue_key, p_glyph);
                let prefix_cols = key.chars().count();
                let title_width = inner_width.saturating_sub(prefix_cols).max(1);
                let title_lines = ui::wrap_text(&issue.title, title_width);
                let indent = " ".repeat(prefix_cols);

                let mut lines: Vec<Line> = Vec::with_capacity(title_lines.len());
                for (ti, part) in title_lines.iter().enumerate() {
                    if ti == 0 {
                        lines.push(Line::from(vec![
                            Span::styled(key.clone(), Style::default().fg(Color::Cyan)),
                            Span::raw(part.clone()),
                        ]));
                    } else {
                        lines.push(Line::from(format!("{indent}{part}")));
                    }
                }
                ListItem::new(Text::from(lines))
            })
            .collect();

        let list = List::new(list_items).block(block);
        frame.render_widget(list, columns[i]);
    }
}

pub fn render_activity_view(frame: &mut Frame, area: ratatui::layout::Rect, app: &mut App) {
    let title = format!(
        " Activity Feed (global, {} events) ",
        app.detail_activities.len()
    );
    let block = Block::default()
        .borders(Borders::ALL)
        .border_style(if app.focus == FocusPane::Detail {
            Style::default().fg(Color::Cyan)
        } else {
            Style::default().fg(Color::DarkGray)
        })
        .title(title);

    if app.detail_activities.is_empty() {
        let paragraph = Paragraph::new(Line::from(Span::styled(
            "No activity yet",
            Style::default().fg(Color::DarkGray),
        )))
        .block(block);
        frame.render_widget(paragraph, area);
        return;
    }

    let list_items: Vec<ListItem> = app
        .detail_activities
        .iter()
        .enumerate()
        .map(|(i, a)| {
            let issue_key = app.activity_issue_label(&a.issue_id);
            let actor = app.actor_display_name(&a.actor_id);
            let field = if a.field_changed.is_empty() {
                String::new()
            } else {
                format!(" · {}", a.field_changed)
            };
            let timestamp = a.created_at.get(..19).unwrap_or(&a.created_at);
            let line = Line::from(vec![
                Span::styled(timestamp, Style::default().fg(Color::DarkGray)),
                Span::raw(" "),
                Span::styled(format!("[{issue_key}]"), Style::default().fg(Color::Cyan)),
                Span::raw(" "),
                Span::styled(actor, Style::default().fg(Color::Yellow)),
                Span::raw(format!(" {}{}", a.event_type, field)),
            ]);
            let bg = if i == app.activity_selected && app.focus == FocusPane::Detail {
                Color::DarkGray
            } else {
                Color::Reset
            };
            ListItem::new(line).style(Style::default().bg(bg))
        })
        .collect();

    app.activity_list_state
        .select(Some(app.activity_selected));
    let list = List::new(list_items).block(block);
    frame.render_stateful_widget(list, area, &mut app.activity_list_state);
}
