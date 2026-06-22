use crate::app::{App, FocusPane, BOARD_COLUMN_COUNT};
use crate::ui;
use ratatui::layout::{Constraint, Direction, Layout};
use ratatui::style::{Color, Modifier, Style};
use ratatui::text::{Line, Span, Text};
use ratatui::widgets::{Block, Borders, List, ListItem, Paragraph};
use ratatui::Frame;

pub fn render_board_view(frame: &mut Frame, area: ratatui::layout::Rect, app: &mut App) {
    let states = App::board_states();

    let col_widths: [Constraint; BOARD_COLUMN_COUNT] =
        [Constraint::Ratio(1, 5); BOARD_COLUMN_COUNT];

    let columns = Layout::default()
        .direction(Direction::Horizontal)
        .constraints(col_widths)
        .split(area);

    for (i, state) in states.iter().enumerate() {
        let indices = app.board_issue_indices(i);
        let focused = app.focus == FocusPane::Board && app.board_column == i;

        let block = Block::default()
            .borders(Borders::ALL)
            .border_style(if focused {
                Style::default().fg(Color::Cyan)
            } else {
                Style::default().fg(Color::DarkGray)
            })
            .title(format!(
                " {} ({}){}",
                ui::state_glyph(state),
                indices.len(),
                if focused { " ◀" } else { "" }
            ));

        let inner_width = columns[i].width.saturating_sub(2) as usize;

        if indices.is_empty() {
            let paragraph = Paragraph::new(Line::from(Span::styled(
                " (empty)",
                Style::default().fg(Color::DarkGray),
            )))
            .block(block);
            frame.render_widget(paragraph, columns[i]);
            continue;
        }

        let list_items: Vec<ListItem> = indices
            .iter()
            .enumerate()
            .map(|(row, &global_idx)| {
                let issue = &app.issues[global_idx];
                let p_glyph = ui::priority_glyph(&issue.priority);
                let key = format!("{} {} ", issue.issue_key, p_glyph);
                let prefix_cols = key.chars().count();
                let title_width = inner_width.saturating_sub(prefix_cols).max(1);
                let title_lines = ui::wrap_text(&issue.title, title_width);
                let indent = " ".repeat(prefix_cols);

                let selected = focused && app.board_selected[i] == row;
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
                let style = if selected {
                    Style::default()
                        .bg(Color::DarkGray)
                        .add_modifier(Modifier::BOLD)
                } else {
                    Style::default()
                };
                ListItem::new(Text::from(lines)).style(style)
            })
            .collect();

        app.board_list_states[i].select(Some(app.board_selected[i]));
        let list = List::new(list_items).block(block);
        frame.render_stateful_widget(list, columns[i], &mut app.board_list_states[i]);
    }
}

pub fn render_activity_view(frame: &mut Frame, area: ratatui::layout::Rect, app: &mut App) {
    let title = app.activity_feed_title();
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
