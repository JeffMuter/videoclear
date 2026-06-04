package obsidian

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/emerald/videoclear/internal/tracker"
)

type Vault struct {
	vaultPath string
	fileName  string
}

func NewVault(vaultPath, fileName string) *Vault {
	return &Vault{
		vaultPath: vaultPath,
		fileName:  fileName,
	}
}

func (v *Vault) FilePath() string {
	return filepath.Join(v.vaultPath, v.fileName)
}

func (v *Vault) AppendVideos(videos []tracker.VideoRecord) error {
	filePath := v.FilePath()

	var existing string
	if data, err := os.ReadFile(filePath); err == nil {
		existing = string(data)
	}

	var sb strings.Builder

	if existing == "" {
		sb.WriteString("# Videos to Watch\n\n")
	} else if !strings.HasSuffix(existing, "\n") {
		sb.WriteString("\n")
	}

	currentDate := time.Now().Format("January 2, 2006")
	sb.WriteString(fmt.Sprintf("## Added %s\n\n", currentDate))

	for _, video := range videos {
		checkbox := "[ ]"
		if video.Status == "watched" {
			checkbox = "[x]"
		}

		title := strings.ReplaceAll(video.Title, "|", "-")
		channel := strings.ReplaceAll(video.Channel, "|", "-")

		sb.WriteString(fmt.Sprintf("- %s [[%s — %s]] (%s) — [YouTube](%s)\n",
			checkbox,
			title,
			channel,
			video.Duration,
			video.URL,
		))

		if video.Status == "watched" && video.WatchedAt != nil {
			sb.WriteString(fmt.Sprintf("  - Watched %s\n", video.WatchedAt.Format("2006-01-02")))
		}

		if video.Reason != "" {
			sb.WriteString(fmt.Sprintf("  - %s\n", video.Reason))
		}
	}

	sb.WriteString("\n")

	if err := os.MkdirAll(v.vaultPath, 0755); err != nil {
		return fmt.Errorf("obsidian vault dir: %w", err)
	}

	f, err := os.OpenFile(filePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("obsidian open: %w", err)
	}
	defer f.Close()

	_, err = f.WriteString(sb.String())
	return err
}

func (v *Vault) UpdateWatchStatus(videos []tracker.VideoRecord) error {
	filePath := v.FilePath()

	data, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("obsidian read: %w", err)
	}

	content := string(data)

	for _, video := range videos {
		if video.Status != "watched" {
			continue
		}

		oldLine := fmt.Sprintf("- [ ] [[%s — %s]]", video.Title, video.Channel)
		newLine := fmt.Sprintf("- [x] [[%s — %s]]", video.Title, video.Channel)
		content = strings.Replace(content, oldLine, newLine, 1)

		if video.WatchedAt != nil {
			watchLine := fmt.Sprintf("  - Watched %s\n", video.WatchedAt.Format("2006-01-02"))
			if !strings.Contains(content, watchLine) {
				marker := fmt.Sprintf("- [x] [[%s — %s]]", video.Title, video.Channel)
				content = strings.Replace(content, marker, marker+"\n"+watchLine, 1)
			}
		}
	}

	return os.WriteFile(filePath, []byte(content), 0644)
}
