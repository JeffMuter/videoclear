package cmd

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"

	"github.com/emerald/videoclear/internal/ai"
	"github.com/emerald/videoclear/internal/obsidian"
	"github.com/emerald/videoclear/internal/tui"
	"github.com/emerald/videoclear/internal/tracker"
	"github.com/emerald/videoclear/internal/youtube"
	"github.com/joho/godotenv"
	"github.com/spf13/cobra"
	tea "github.com/charmbracelet/bubbletea"
)

var (
	followupFlag  bool
	historyFlag   bool
	obsidianVault string
	obsidianFile  string
	maxResults    int
	downloadDir   string
)

var rootCmd = &cobra.Command{
	Use:   "videoclear [prompt]",
	Short: "AI-curated YouTube video suggestions in your terminal",
	Long:  "VideoClear takes a content interest prompt, searches YouTube via AI-decomposed queries, scores results by relevance, and tracks what you watch over time.",
	Args:  cobra.MaximumNArgs(1),
	RunE:  run,
}

func init() {
	rootCmd.Flags().BoolVarP(&followupFlag, "followup", "f", false, "review last session's suggestions and mark watched")
	rootCmd.Flags().BoolVarP(&historyFlag, "history", "H", false, "view watch history")
	rootCmd.Flags().StringVar(&obsidianVault, "obsidian", "", "Obsidian vault path")
	rootCmd.Flags().StringVar(&obsidianFile, "obsidian-file", "Videos to Watch.md", "Obsidian file name")
	rootCmd.Flags().IntVar(&maxResults, "max", 15, "max results per search session")
	rootCmd.Flags().StringVar(&downloadDir, "download-dir", "~/downloads", "directory for video downloads")
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func run(cmd *cobra.Command, args []string) error {
	homeDir, _ := os.UserHomeDir()
	envPaths := []string{".env", filepath.Join(homeDir, ".videoclear", ".env")}
	for _, p := range envPaths {
		godotenv.Load(p)
	}

	ytKey := os.Getenv("YOUTUBE_API_KEY")
	anthropicKey := os.Getenv("ANTHROPIC_API_KEY")

	if ytKey == "" {
		return fmt.Errorf("YOUTUBE_API_KEY not set. Add it to .env or your environment")
	}
	if anthropicKey == "" {
		return fmt.Errorf("ANTHROPIC_API_KEY not set. Add it to .env or your environment")
	}

	dbPath := filepath.Join(homeDir, ".videoclear", "videoclear.db")
	db, err := tracker.New(dbPath)
	if err != nil {
		return fmt.Errorf("database init: %w", err)
	}
	defer db.Close()

	if historyFlag {
		return runHistory(db)
	}

	if followupFlag {
		return runFollowup(db, obsidianVault, obsidianFile)
	}

	if len(args) == 0 {
		return fmt.Errorf("provide a content interest prompt, e.g. videoclear \"I want to learn about productive procrastination\"")
	}

	prompt := args[0]
	return runSearch(prompt, ytKey, anthropicKey, db, maxResults)
}

func runSearch(prompt, ytKey, anthropicKey string, db *tracker.DB, maxResults int) error {
	aiClient := ai.NewClient(anthropicKey)
	searchClient := youtube.NewSearchClient(ytKey)
	homeDir, _ := os.UserHomeDir()
	transcriptFetcher := youtube.NewTranscriptFetcher(filepath.Join(homeDir, ".videoclear", "transcripts"))

	ctx := context.Background()

	fmt.Println(tui.SpinnerStyle.Render("◉ Decomposing your prompt into search queries..."))
	queries, err := aiClient.DecomposePrompt(ctx, prompt)
	if err != nil {
		return fmt.Errorf("decompose: %w", err)
	}

	fmt.Println(tui.SpinnerStyle.Render(fmt.Sprintf("◉ Searching YouTube with %d queries...", len(queries))))
	candidates, err := searchClient.Search(ctx, queries, maxResults)
	if err != nil {
		return fmt.Errorf("search: %w", err)
	}

	if len(candidates) == 0 {
		return fmt.Errorf("no videos found for your prompt")
	}

	var ids []string
	for _, c := range candidates {
		ids = append(ids, c.ID)
	}

	fmt.Println(tui.SpinnerStyle.Render(fmt.Sprintf("◉ Fetching transcripts for %d videos...", len(ids))))
	transcripts := transcriptFetcher.FetchMultiple(ctx, ids)

	fmt.Println(tui.SpinnerStyle.Render("◉ Scoring videos for relevance..."))
	scored, err := aiClient.ScoreVideos(ctx, prompt, candidates, transcripts)
	if err != nil {
		return fmt.Errorf("score: %w", err)
	}

	// Sort by relevance score descending and truncate to maxResults
	sort.Slice(scored, func(i, j int) bool {
		return scored[i].RelevanceScore > scored[j].RelevanceScore
	})
	if len(scored) > maxResults {
		scored = scored[:maxResults]
	}

	session, err := db.CreateSession(prompt)
	if err != nil {
		return fmt.Errorf("session create: %w", err)
	}

	for _, v := range scored {
		db.AddVideo(tracker.VideoRecord{
			VideoID:   v.ID,
			SessionID: session.ID,
			Title:     v.Title,
			Channel:   v.Channel,
			Duration:  v.Duration,
			URL:       v.URL,
			Status:    "suggested",
			Score:     v.RelevanceScore,
			Reason:    v.Reason,
		})
	}

	model := tui.NewSearchModel(prompt)
	model.Videos = scored
	model.Transcripts = transcripts
	model.State = tui.StateResults

	p := tea.NewProgram(model, tea.WithAltScreen())
	finalModel, err := p.Run()
	if err != nil {
		return fmt.Errorf("tui: %w", err)
	}

	if sm, ok := finalModel.(tui.SearchModel); ok {
		handlePostSearch(sm, db, session.ID, obsidianVault, obsidianFile)
	}

	return nil
}

func runFollowup(db *tracker.DB, vaultPath, fileName string) error {
	session, err := db.GetLastSession()
	if err != nil {
		return fmt.Errorf("get session: %w", err)
	}
	if session == nil {
		return fmt.Errorf("no previous session found. Run a search first")
	}

	videos, err := db.GetSuggestedUnreviewed(session.ID)
	if err != nil {
		return fmt.Errorf("get videos: %w", err)
	}

	if len(videos) == 0 {
		return fmt.Errorf("no unreviewed videos from last session")
	}

	model := tui.NewFollowupModel(session, videos)
	p := tea.NewProgram(model)
	finalModel, err := p.Run()
	if err != nil {
		return fmt.Errorf("tui: %w", err)
	}

	if fm, ok := finalModel.(tui.FollowupModel); ok {
		for _, id := range fm.GetWatchedIDs() {
			db.MarkWatched(id, session.ID)
		}
		for _, id := range fm.GetSkippedIDs() {
			db.MarkSkipped(id, session.ID)
		}

		if vaultPath != "" {
			allVideos, _ := db.GetSessionVideos(session.ID)
			vault := obsidian.NewVault(vaultPath, fileName)
			vault.UpdateWatchStatus(allVideos)
		}
	}

	return nil
}

func runHistory(db *tracker.DB) error {
	videos, err := db.GetWatchHistory()
	if err != nil {
		return fmt.Errorf("get history: %w", err)
	}

	model := tui.NewHistoryModel(videos)
	p := tea.NewProgram(model)
	_, err = p.Run()
	return err
}

func handlePostSearch(sm tui.SearchModel, db *tracker.DB, sessionID int64, vaultPath, fileName string) {
	for {
		fmt.Println()
		fmt.Println(tui.TitleStyle.Render("Actions:"))
		fmt.Println(tui.HelpStyle.Render("  [w] open in browser  [d] download  [o] save to obsidian  [n] next video  [q] done"))
		fmt.Print(tui.PromptStyle.Render("  ▸ "))

		var choice string
		fmt.Scanln(&choice)

		switch choice {
		case "w":
			video := sm.GetSelectedVideo()
			if video != nil {
				exec.Command("xdg-open", video.URL).Start()
			}
		case "d":
			video := sm.GetSelectedVideo()
			if video != nil {
				dir := downloadDir
				if dir == "~/downloads" {
					home, _ := os.UserHomeDir()
					dir = filepath.Join(home, "downloads")
				}
				fmt.Println(tui.SpinnerStyle.Render("Downloading..."))
				cmd := exec.Command("yt-dlp", "-o", filepath.Join(dir, "%(title)s.%(ext)s"), video.URL)
				cmd.Run()
				fmt.Println(tui.SuccessStyle.Render("Downloaded!"))
			}
		case "o":
			if vaultPath == "" {
				fmt.Println(tui.ErrorStyle.Render("Set --obsidian flag to use Obsidian integration"))
				continue
			}
			video := sm.GetSelectedVideo()
			if video != nil {
				vault := obsidian.NewVault(vaultPath, fileName)
				vault.AppendVideos([]tracker.VideoRecord{
					{
						VideoID:   video.ID,
						SessionID: sessionID,
						Title:     video.Title,
						Channel:   video.Channel,
						Duration:  video.Duration,
						URL:       video.URL,
						Status:    "saved",
						Score:     video.RelevanceScore,
						Reason:    video.Reason,
					},
				})
				db.MarkSaved(video.ID, sessionID)
				fmt.Println(tui.SuccessStyle.Render("Saved to Obsidian!"))
			}
		case "n":
			return
		case "q":
			return
		default:
			fmt.Println(tui.ErrorStyle.Render("Unknown option"))
		}
	}
}
