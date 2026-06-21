use crate::app::App;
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
    let block = Block::default()
        .borders(Borders::ALL)
        .title(" Activity Feed ");

    let lines: Vec<Line> = app
        .detail_activities
        .iter()
        .map(|a| {
            let event_desc = format!(
                "{} {} {} {}",
                &a.created_at[..19],
                abbreviate(&a.actor_id, 8),
                a.event_type,
                a.field_changed
            );
            Line::from(Span::styled(event_desc, Style::default().fg(Color::White)))
        })
        .collect();

    let paragraph = Paragraph::new(lines).block(block);
    frame.render_widget(paragraph, area);
}

fn abbreviate(s: &str, max: usize) -> &str {
    if s.len() > max {
        &s[..max]
    } else {
        s
    }
}
