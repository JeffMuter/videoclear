package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/emerald/videoclear/internal/ai"
)

type SearchState int

const (
	StateDecomposing SearchState = iota
	StateSearching
	StateFetchingTranscripts
	StateScoring
	StateResults
	StateVideoDetail
	StateDone
)

type SearchModel struct {
	State       SearchState
	Prompt      string
	Queries     []ai.SearchQuery
	Videos      []ai.ScoredVideo
	Transcripts map[string]string
	Cursor      int
	viewport    viewport.Model
	ready       bool
	Err         error
	Width       int
	Height      int
}

func NewSearchModel(prompt string) SearchModel {
	return SearchModel{
		Prompt: prompt,
	}
}

func (m SearchModel) Init() tea.Cmd {
	return nil
}

func (m SearchModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.Width = msg.Width
		m.Height = msg.Height
		if !m.ready {
			m.viewport = viewport.New(msg.Width-4, msg.Height-8)
			m.viewport.Style = BorderStyle
			m.ready = true
		} else {
			m.viewport.Width = msg.Width - 4
			m.viewport.Height = msg.Height - 8
		}
		return m, nil

	case tea.KeyMsg:
		switch {
		case key.Matches(msg, key.NewBinding(key.WithKeys("q", "ctrl+c"))):
			return m, tea.Quit
		case key.Matches(msg, key.NewBinding(key.WithKeys("up", "k"))):
			if m.State == StateResults && m.Cursor > 0 {
				m.Cursor--
				m.viewport.SetContent(m.renderResults())
			}
		case key.Matches(msg, key.NewBinding(key.WithKeys("down", "j"))):
			if m.State == StateResults && m.Cursor < len(m.Videos)-1 {
				m.Cursor++
				m.viewport.SetContent(m.renderResults())
			}
		case key.Matches(msg, key.NewBinding(key.WithKeys("enter"))):
			if m.State == StateResults {
				m.State = StateVideoDetail
				m.viewport.SetContent(m.renderVideoDetail())
			}
		case key.Matches(msg, key.NewBinding(key.WithKeys("esc"))):
			if m.State == StateVideoDetail {
				m.State = StateResults
				m.viewport.SetContent(m.renderResults())
			}
		}

	case decomposeMsg:
		if msg.err != nil {
			m.Err = msg.err
			m.State = StateDone
			return m, tea.Quit
		}
		m.Queries = msg.queries
		m.State = StateSearching
		return m, nil

	case searchDoneMsg:
		if msg.err != nil {
			m.Err = msg.err
			m.State = StateDone
			return m, tea.Quit
		}
		m.State = StateFetchingTranscripts
		return m, nil

	case transcriptsDoneMsg:
		if msg.err != nil {
			m.Transcripts = make(map[string]string)
		} else {
			m.Transcripts = msg.transcripts
		}
		m.State = StateScoring
		return m, nil

	case scoreDoneMsg:
		if msg.err != nil {
			m.Err = msg.err
			m.State = StateDone
			return m, tea.Quit
		}
		m.Videos = msg.videos
		m.State = StateResults
		m.Cursor = 0
		if m.ready {
			m.viewport.SetContent(m.renderResults())
		}
		return m, nil
	}

	if m.ready {
		var cmd tea.Cmd
		m.viewport, cmd = m.viewport.Update(msg)
		return m, cmd
	}

	return m, nil
}

func (m SearchModel) View() string {
	if !m.ready {
		return TitleStyle.Render("VideoClear") + "\n" + m.stateText()
	}

	header := TitleStyle.Render("VideoClear") + " " + SubtitleStyle.Render(fmt.Sprintf("→ %s", m.Prompt))

	switch m.State {
	case StateResults, StateVideoDetail:
		return header + "\n" + m.viewport.View() + "\n" + HelpStyle.Render("↑/k↓/j navigate • enter select • esc back • q quit")
	default:
		return header + "\n" + m.stateText()
	}
}

func (m SearchModel) stateText() string {
	switch m.State {
	case StateDecomposing:
		return SpinnerStyle.Render("◉ Decomposing your prompt into search queries...")
	case StateSearching:
		return SpinnerStyle.Render("◉ Searching YouTube...")
	case StateFetchingTranscripts:
		return SpinnerStyle.Render("◉ Fetching transcripts...")
	case StateScoring:
		return SpinnerStyle.Render("◉ Scoring videos for relevance...")
	case StateDone:
		if m.Err != nil {
			return ErrorStyle.Render(fmt.Sprintf("Error: %v", m.Err))
		}
		return SuccessStyle.Render("Done!")
	default:
		return ""
	}
}

func (m SearchModel) renderResults() string {
	var sb strings.Builder

	for i, v := range m.Videos {
		cursor := " "
		if i == m.Cursor {
			cursor = "▸"
		}

		title := VideoTitleStyle.Render(fmt.Sprintf("%s %s", cursor, v.Title))
		channel := ChannelStyle.Render(v.Channel)
		duration := DurationStyle.Render(v.Duration)
		score := ScoreStyle.Render(fmt.Sprintf("%.0f%%", v.RelevanceScore*100))
		reason := ReasonStyle.Render(v.Reason)
		url := URLStyle.Render(v.URL)

		sb.WriteString(fmt.Sprintf("%s %s %s %s\n", title, channel, duration, score))
		sb.WriteString(fmt.Sprintf("  %s\n", reason))
		sb.WriteString(fmt.Sprintf("  %s\n\n", url))
	}

	return sb.String()
}

func (m SearchModel) renderVideoDetail() string {
	if m.Cursor >= len(m.Videos) {
		return ""
	}

	v := m.Videos[m.Cursor]

	var sb strings.Builder

	sb.WriteString(VideoTitleStyle.Render(v.Title) + "\n\n")
	sb.WriteString(fmt.Sprintf("%s %s %s\n",
		ChannelStyle.Render(v.Channel),
		DurationStyle.Render(v.Duration),
		ScoreStyle.Render(fmt.Sprintf("%.0f%% relevance", v.RelevanceScore*100)),
	))
	sb.WriteString(ReasonStyle.Render(v.Reason) + "\n\n")
	sb.WriteString(URLStyle.Render(v.URL) + "\n\n")

	if transcript, ok := m.Transcripts[v.ID]; ok && transcript != "" {
		sb.WriteString(SubtitleStyle.Render("Transcript excerpt:") + "\n")
		excerpt := transcript
		if len(excerpt) > 1000 {
			excerpt = excerpt[:1000] + "..."
		}
		sb.WriteString(TranscriptStyle.Render(excerpt) + "\n")
	} else if v.Description != "" {
		sb.WriteString(SubtitleStyle.Render("Description:") + "\n")
		desc := v.Description
		if len(desc) > 500 {
			desc = desc[:500] + "..."
		}
		sb.WriteString(TranscriptStyle.Render(desc) + "\n")
	}

	sb.WriteString("\n" + HelpStyle.Render("esc back • q quit"))

	return sb.String()
}

func (m SearchModel) GetSelectedVideo() *ai.ScoredVideo {
	if m.Cursor >= 0 && m.Cursor < len(m.Videos) {
		return &m.Videos[m.Cursor]
	}
	return nil
}

func (m SearchModel) GetAllVideos() []ai.ScoredVideo {
	return m.Videos
}

type decomposeMsg struct {
	queries []ai.SearchQuery
	err     error
}

type searchDoneMsg struct {
	videos []ai.VideoCandidate
	err    error
}

type transcriptsDoneMsg struct {
	transcripts map[string]string
	err         error
}

type scoreDoneMsg struct {
	videos []ai.ScoredVideo
	err    error
}
