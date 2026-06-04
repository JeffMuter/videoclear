package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/emerald/videoclear/internal/tracker"
)

type FollowupModel struct {
	Session *tracker.Session
	Videos  []tracker.VideoRecord
	Checked map[int]bool
	Cursor  int
	Width   int
	Height  int
}

func NewFollowupModel(session *tracker.Session, videos []tracker.VideoRecord) FollowupModel {
	checked := make(map[int]bool)
	return FollowupModel{
		Session: session,
		Videos:  videos,
		Checked: checked,
	}
}

func (m FollowupModel) Init() tea.Cmd {
	return nil
}

func (m FollowupModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.Width = msg.Width
		m.Height = msg.Height

	case tea.KeyMsg:
		switch {
		case key.Matches(msg, key.NewBinding(key.WithKeys("q", "ctrl+c"))):
			return m, tea.Quit
		case key.Matches(msg, key.NewBinding(key.WithKeys("up", "k"))):
			if m.Cursor > 0 {
				m.Cursor--
			}
		case key.Matches(msg, key.NewBinding(key.WithKeys("down", "j"))):
			if m.Cursor < len(m.Videos)-1 {
				m.Cursor++
			}
		case key.Matches(msg, key.NewBinding(key.WithKeys(" "))):
			m.Checked[m.Cursor] = !m.Checked[m.Cursor]
		case key.Matches(msg, key.NewBinding(key.WithKeys("enter"))):
			return m, tea.Quit
		}
	}

	return m, nil
}

func (m FollowupModel) View() string {
	var sb strings.Builder

	header := TitleStyle.Render("VideoClear — Follow Up") + "\n"
	sb.WriteString(header)

	if m.Session != nil {
		sb.WriteString(SubtitleStyle.Render(fmt.Sprintf("Last session: \"%s\" — %d videos suggested", m.Session.Prompt, len(m.Videos))) + "\n\n")
	}

	sb.WriteString(PromptStyle.Render("Which videos did you watch?") + "\n\n")

	for i, v := range m.Videos {
		checkbox := "◻"
		if m.Checked[i] {
			checkbox = "☑"
		}

		cursor := " "
		if i == m.Cursor {
			cursor = "▸"
		}

		line := fmt.Sprintf("%s %s %s — %s %s",
			cursor,
			CheckboxStyle.Render(checkbox),
			VideoTitleStyle.Render(v.Title),
			ChannelStyle.Render(v.Channel),
			DurationStyle.Render(v.Duration),
		)

		sb.WriteString(line + "\n")
	}

	sb.WriteString("\n" + HelpStyle.Render("space toggle • ↑/k↓/j navigate • enter confirm • q quit"))

	return sb.String()
}

func (m FollowupModel) GetWatchedIDs() []string {
	var ids []string
	for i, v := range m.Videos {
		if m.Checked[i] {
			ids = append(ids, v.VideoID)
		}
	}
	return ids
}

func (m FollowupModel) GetSkippedIDs() []string {
	var ids []string
	for i, v := range m.Videos {
		if !m.Checked[i] {
			ids = append(ids, v.VideoID)
		}
	}
	return ids
}
