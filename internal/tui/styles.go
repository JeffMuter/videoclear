package tui

import "github.com/charmbracelet/lipgloss"

var (
	TitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#7C3AED")).
			MarginBottom(1)

	SubtitleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#A78BFA")).
			MarginBottom(1)

	VideoTitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#E2E8F0"))

	ChannelStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#94A3B8"))

	DurationStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#F59E0B"))

	ScoreStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#10B981"))

	ReasonStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#64748B")).
			MarginLeft(4)

	URLStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#3B82F6")).
			Underline(true)

	CheckboxStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#7C3AED"))

	SelectedStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#22C55E"))

	HelpStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#64748B"))

	BorderStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#4C1D95")).
			Padding(1, 2)

	ErrorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#EF4444"))

	SuccessStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#22C55E"))

	SpinnerStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#7C3AED"))

	TranscriptStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#94A3B8")).
			MarginLeft(4)

	PromptStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#C084FC")).
			Bold(true)
)
