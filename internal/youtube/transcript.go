package youtube

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type TranscriptFetcher struct {
	cacheDir string
}

func NewTranscriptFetcher(cacheDir string) *TranscriptFetcher {
	return &TranscriptFetcher{cacheDir: cacheDir}
}

func (tf *TranscriptFetcher) Fetch(ctx context.Context, videoID string) (string, error) {
	cachePath := filepath.Join(tf.cacheDir, videoID+".txt")

	if cached, err := os.ReadFile(cachePath); err == nil && len(cached) > 0 {
		return string(cached), nil
	}

	url := fmt.Sprintf("https://www.youtube.com/watch?v=%s", videoID)

	tmpDir, err := os.MkdirTemp("", "videoclear-")
	if err != nil {
		return "", fmt.Errorf("transcript tmpdir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	cmd := exec.CommandContext(ctx, "yt-dlp",
		"--write-auto-sub",
		"--write-sub",
		"--sub-lang", "en",
		"--skip-download",
		"--convert-subs", "srt",
		"-o", filepath.Join(tmpDir, "video"),
		url,
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("yt-dlp transcript: %w (%s)", err, string(output))
	}

	matches, _ := filepath.Glob(filepath.Join(tmpDir, "*.srt"))
	if len(matches) == 0 {
		matches, _ = filepath.Glob(filepath.Join(tmpDir, "*.vtt"))
	}

	if len(matches) == 0 {
		return "", fmt.Errorf("no subtitle file found for %s", videoID)
	}

	subtitleBytes, err := os.ReadFile(matches[0])
	if err != nil {
		return "", fmt.Errorf("read subtitle: %w", err)
	}

	transcript := cleanSubtitle(string(subtitleBytes))

	if err := os.MkdirAll(tf.cacheDir, 0755); err == nil {
		os.WriteFile(cachePath, []byte(transcript), 0644)
	}

	return transcript, nil
}

func (tf *TranscriptFetcher) FetchMultiple(ctx context.Context, videoIDs []string) map[string]string {
	results := make(map[string]string)

	for _, id := range videoIDs {
		transcript, err := tf.Fetch(ctx, id)
		if err != nil {
			results[id] = ""
			continue
		}
		results[id] = transcript
	}

	return results
}

func cleanSubtitle(raw string) string {
	var lines []string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if isTimestampLine(line) {
			continue
		}
		if isSequenceNumber(line) {
			continue
		}
		if strings.HasPrefix(line, "WEBVTT") {
			continue
		}
		if strings.HasPrefix(line, "Kind:") {
			continue
		}
		if strings.HasPrefix(line, "Language:") {
			continue
		}
		if strings.HasPrefix(line, "NOTE") {
			continue
		}
		line = stripHTMLTags(line)
		if line != "" {
			lines = append(lines, line)
		}
	}

	transcript := strings.Join(lines, " ")

	if len(transcript) > 8000 {
		transcript = transcript[:8000] + "..."
	}

	return transcript
}

func isTimestampLine(line string) bool {
	return strings.Contains(line, "-->") ||
		(strings.Contains(line, ":") && strings.Contains(line, ",") && len(line) < 40) ||
		(strings.Contains(line, ":") && strings.Contains(line, ".") && len(line) < 40)
}

func isSequenceNumber(line string) bool {
	for _, c := range line {
		if c < '0' || c > '9' {
			return false
		}
	}
	return len(line) > 0 && len(line) < 6
}

func stripHTMLTags(s string) string {
	var result strings.Builder
	inTag := false
	for _, c := range s {
		if c == '<' {
			inTag = true
			continue
		}
		if c == '>' {
			inTag = false
			continue
		}
		if !inTag {
			result.WriteRune(c)
		}
	}
	return strings.TrimSpace(result.String())
}
