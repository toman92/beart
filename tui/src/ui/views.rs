use crate::app::App;
use crate::proto;
use crate::ui;
use ratatui::layout::{Constraint, Direction, Layout};
use ratatui::style::{Color, Style};
use ratatui::text::{Line, Span};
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

        let list_items: Vec<ListItem> = col_issues
            .iter()
            .map(|issue| {
                let p_glyph = ui::priority_glyph(&issue.priority);
                let line = Line::from(vec![
                    Span::styled(
                        &issue.issue_key,
                        Style::default().fg(Color::Cyan),
                    ),
                    Span::raw(format!(" {}", p_glyph)),
                    Span::raw(format!(" {}", &issue.title)),
                ]);
                ListItem::new(line)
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

pub fn render_backlog_view(frame: &mut Frame, area: ratatui::layout::Rect, app: &mut App) {
    let block = Block::default()
        .borders(Borders::ALL)
        .title(format!(" Backlog ({})", app.issues.len()));

    let list_items: Vec<ListItem> = app
        .issues
        .iter()
        .map(|issue| {
            let p_glyph = ui::priority_glyph(&issue.priority);
            let line = Line::from(vec![
                Span::styled(
                    &issue.issue_key,
                    Style::default().fg(Color::Cyan),
                ),
                Span::raw(format!(" {} {}", p_glyph, &issue.title)),
            ]);
            ListItem::new(line)
        })
        .collect();

    let list = List::new(list_items).block(block);
    frame.render_widget(list, area);
}

pub fn render_mine_view(frame: &mut Frame, area: ratatui::layout::Rect, app: &mut App) {
    let block = Block::default()
        .borders(Borders::ALL)
        .title(format!(" Mine ({})", app.issues.len()));

    let list_items: Vec<ListItem> = app
        .issues
        .iter()
        .map(|issue| {
            let glyph = ui::state_glyph(&issue.state);
            let p_glyph = ui::priority_glyph(&issue.priority);
            let line = Line::from(vec![
                Span::styled(
                    &issue.issue_key,
                    Style::default().fg(Color::Cyan),
                ),
                Span::styled(
                    format!(" {}", glyph),
                    Style::default().fg(ui::state_color(&issue.state)),
                ),
                Span::raw(format!(" {} {}", p_glyph, &issue.title)),
            ]);
            ListItem::new(line)
        })
        .collect();

    let list = List::new(list_items).block(block);
    frame.render_widget(list, area);
}

pub fn render_blocked_view(frame: &mut Frame, area: ratatui::layout::Rect, app: &mut App) {
    let block = Block::default()
        .borders(Borders::ALL)
        .title(format!(" Blocked ({})", app.issues.len()));

    let list_items: Vec<ListItem> = app
        .issues
        .iter()
        .map(|issue| {
            let glyph = ui::state_glyph(&issue.state);
            let p_glyph = ui::priority_glyph(&issue.priority);
            let line = Line::from(vec![
                Span::styled(
                    &issue.issue_key,
                    Style::default().fg(Color::Cyan),
                ),
                Span::styled(
                    format!(" {}", glyph),
                    Style::default().fg(ui::state_color(&issue.state)),
                ),
                Span::raw(format!(" {} {}", p_glyph, &issue.title)),
            ]);
            ListItem::new(line)
        })
        .collect();

    let list = List::new(list_items).block(block);
    frame.render_widget(list, area);
}

pub fn render_search_view(frame: &mut Frame, area: ratatui::layout::Rect, app: &mut App) {
    let block = Block::default()
        .borders(Borders::ALL)
        .title(format!(" Search: \"{}\" ({})", app.search_query, app.issues.len()));

    let list_items: Vec<ListItem> = app
        .issues
        .iter()
        .map(|issue| {
            let glyph = ui::state_glyph(&issue.state);
            let line = Line::from(vec![
                Span::styled(
                    &issue.issue_key,
                    Style::default().fg(Color::Cyan),
                ),
                Span::styled(
                    format!(" {}", glyph),
                    Style::default().fg(ui::state_color(&issue.state)),
                ),
                Span::raw(format!(" {}", &issue.title)),
            ]);
            ListItem::new(line)
        })
        .collect();

    let list = List::new(list_items).block(block);
    frame.render_widget(list, area);
}

fn abbreviate(s: &str, max: usize) -> &str {
    if s.len() > max {
        &s[..max]
    } else {
        s
    }
}
