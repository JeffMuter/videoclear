# VideoClear

A terminal-based YouTube content curator that uses AI to find, filter, and track videos you'll actually want to watch — all in plain text, no thumbnails, no algorithmic noise.

## What It Does

VideoClear takes a natural language prompt like *"I'd like to explore videos on being a better writer"* and returns a curated, ranked list of YouTube videos tailored to that intent. It surfaces transcripts, runtimes, and relevance scores so you can decide what to watch before committing your time.

Then it remembers. Next time you open the app, it asks what you watched from your last batch — via a simple interactive form — and tracks your history so it can refine future suggestions.

This is not a chat app. You submit a form, the app does work, and you get results. Bubbletea drives the entire interaction — checkboxes, selections, and prompts. No conversational back-and-forth.

## Features

- **AI-Powered Search Decomposition** — Your prompt is broken into targeted YouTube search queries by an LLM, casting a wider net than a single keyword search.
- **Full Transcript Access** — Fetches video transcripts via `yt-dlp` so you can skim before watching. Falls back to AI-generated summaries if a transcript is unavailable. The AI also uses transcripts to rank relevance and estimate content density.
- **Time Commitment Display** — Every result shows duration upfront. No more 45-minute commitments disguised as "quick tips."
- **Text-Only Interface** — No thumbnails, no clickbait visuals. Titles, descriptions, transcripts, and metadata only.
- **Watch Tracking** — A follow-up form on subsequent runs: *"Here's what we suggested last week. Which did you watch?"* Select via checkboxes. Simple, not chatty.
- **Obsidian Integration** — Append videos into an Obsidian vault file you choose. The app reads the file before writing to respect any edits you've made. More like a "videos I'd like to watch" list than a task tracker.
- **Direct Download** — Optionally download any video directly from the results list using `yt-dlp`.
- **History & Preferences** — SQLite-backed tracking of watched, skipped, and saved videos so the AI can learn your preferences over time.

## Installation

```bash
go install github.com/emerald/videoclear@latest
```

Requires [yt-dlp](https://github.com/yt-dlp/yt-dlp) for transcript fetching and video downloads.

## Setup

Set the following environment variables:

```bash
export YOUTUBE_API_KEY="your-youtube-data-api-v3-key"
export OPENAI_API_KEY="your-openai-api-key"
```

Alternatively, store them in a `.env` file in the project root or `~/.videoclear/.env`.

The YouTube Data API v3 is used for search. This gives reliable, rate-limited results without scraping. The free tier allows ~100 searches/day.

## Usage

```
videoclear "I want to learn about productive procrastination"

videoclear --followup          # Review last session's suggestions
videoclear --obsidian ~/vault  # Set Obsidian vault path
videoclear --history           # View watch history
```

### First Run

1. VideoClear sends your prompt to an LLM which decomposes it into 5-8 YouTube search queries.
2. Each query is executed via the YouTube Data API v3. Results are deduplicated and filtered.
3. Transcripts are fetched for top candidates via `yt-dlp --write-auto-sub` and scored for relevance by the AI. If a transcript is unavailable, an AI-generated summary is used as a fallback.
4. A ranked list is displayed with title, channel, duration, relevance score, and a transcript excerpt.
5. You pick: watch (opens in browser), download, save to Obsidian, or skip.

### Follow-Up Runs

VideoClear remembers your last session. On `--followup` or your next prompt, it presents a bubbletea checkbox form:

```
┃ Last session: "being a better writer" — 8 videos suggested
┃
┃ ◻ How to Write Better — Struthless (12:34)
┃ ◻ The Art of Revision — Lucy Calkins (28:11)
┃ ◻ Stop Editing While You Write — Jenna Moreci (15:02)
┃ ☑ On Writing — Brandon Sanderson (1:02:44)
┃
┃ [Enter] Confirm selections
```

Selections are saved to SQLite and used to weight future recommendations.

## Architecture

```
videoclear/
├── cmd/                # CLI entry point (cobra)
├── internal/
│   ├── ai/             # LLM client, prompt decomposition, scoring
│   ├── youtube/        # YouTube Data API v3 search + yt-dlp transcripts
│   ├── tracker/        # SQLite watch history and session tracking
│   ├── obsidian/       # Vault file generation (append, read-before-write)
│   └── tui/            # Bubbletea models, lipgloss styles
├── main.go
└── go.mod
```

## Dependencies

| Library | Purpose |
|---------|---------|
| [bubbletea](https://github.com/charmbracelet/bubbletea) | TUI framework — forms, lists, navigation |
| [lipgloss](https://github.com/charmbracelet/lipgloss) | Terminal styling and layout |
| [bubbles](https://github.com/charmbracelet/bubbles) | Pre-built TUI components (checkbox, input, spinner) |
| [cobra](https://github.com/spf13/cobra) | CLI command structure |
| [google/go-youtube](https://github.com/nicholasgasior/youtube) | YouTube Data API v3 client |
| yt-dlp (external) | Transcript fetching (`--write-auto-sub`) and video downloads |
| [mattn/go-sqlite3](https://github.com/mattn/go-sqlite3) | SQLite driver for watch tracking |
| [joho/godotenv](https://github.com/joho/godotenv) | .env file loading |

## Transcript Strategy

1. **Primary:** `yt-dlp --write-auto-sub --skip-download` — fetches auto-generated or manual subtitles as VTT/SRT. Cached locally so we never refetch.
2. **Fallback:** If no transcript is available, the AI generates a summary from the video's title, description, and metadata. This is less precise but still useful for ranking.

## Configuration

Config stored at `~/.videoclear/config.json`:

```json
{
  "ai_model": "gpt-4o-mini",
  "obsidian_vault": "/home/user/notes",
  "obsidian_file": "Videos to Watch.md",
  "max_results": 15,
  "default_download_dir": "~/downloads"
}
```

API keys are loaded from environment variables, not stored in config.

## Obsidian Output Example

The app reads the target file before writing, so manual edits are preserved. New entries are appended under the appropriate heading:

```markdown
## Videos to Watch

### Writing
- [ ] [[How to Write Better — Struthless]] (12m) — [YouTube](https://youtube.com/watch?v=abc123)
- [x] [[On Writing — Brandon Sanderson]] (1h2m) — [YouTube](https://youtube.com/watch?v=xyz789)
  - Watched 2026-05-12
```

## License

MIT
