package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/emerald/videoclear/internal/tracker"
)

type historyState int

const (
	stateHistoryView historyState = iota
)

type HistoryModel struct {
	videos []tracker.VideoRecord
	width  int
	height int
}

func NewHistoryModel(videos []tracker.VideoRecord) HistoryModel {
	return HistoryModel{videos: videos}
}

func (m HistoryModel) Init() tea.Cmd {
	return nil
}

func (m HistoryModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

	case tea.KeyMsg:
		switch {
		case key.Matches(msg, key.NewBinding(key.WithKeys("q", "ctrl+c", "esc"))):
			return m, tea.Quit
		}
	}

	return m, nil
}

func (m HistoryModel) View() string {
	var sb strings.Builder

	sb.WriteString(TitleStyle.Render("VideoClear — Watch History") + "\n\n")

	if len(m.videos) == 0 {
		sb.WriteString(HelpStyle.Render("No videos watched yet."))
		return sb.String()
	}

	for _, v := range m.videos {
		watchedAt := ""
		if v.WatchedAt != nil {
			watchedAt = v.WatchedAt.Format("2006-01-02")
		}

		sb.WriteString(fmt.Sprintf("%s %s %s %s\n",
			VideoTitleStyle.Render(v.Title),
			ChannelStyle.Render(v.Channel),
			DurationStyle.Render(v.Duration),
			SelectedStyle.Render(watchedAt),
		))
		sb.WriteString(fmt.Sprintf("  %s\n\n", URLStyle.Render(v.URL)))
	}

	sb.WriteString(HelpStyle.Render("q/esc quit"))

	return sb.String()
}
