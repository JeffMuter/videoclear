package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/liushuangls/go-anthropic"
)

type Client struct {
	api *anthropic.Client
}

func NewClient(apiKey string) *Client {
	return &Client{
		api: anthropic.NewClient(apiKey),
	}
}

type SearchQuery struct {
	Query   string  `json:"query"`
	Purpose string  `json:"purpose"`
	Weight  float64 `json:"weight"`
}

func (c *Client) DecomposePrompt(ctx context.Context, userPrompt string) ([]SearchQuery, error) {
	system := `You are a YouTube search strategist. Given a user's content interest prompt, break it down into 5-8 targeted YouTube search queries that will surface the most relevant and diverse video content.

For each query, explain its purpose and assign a weight (0.0-1.0) indicating how important it is relative to the others. Higher weight = more central to the user's intent.

Respond with valid JSON only, no markdown:
{
  "queries": [
    {"query": "search terms", "purpose": "why this query", "weight": 0.9}
  ]
}

Be specific. Use phrases a human would actually type into YouTube. Vary the angle — tutorials, discussions, reviews, deep dives, etc.`

	resp, err := c.api.CreateMessages(ctx, anthropic.MessagesRequest{
		Model: "claude-haiku-4-5",
		MaxTokens: 1024,
		System: system,
		Messages: []anthropic.Message{
			anthropic.NewUserTextMessage(fmt.Sprintf("My content interest: %s", userPrompt)),
		},
	})
	if err != nil {
		return nil, fmt.Errorf("ai decomposition: %w", err)
	}

	var result struct {
		Queries []SearchQuery `json:"queries"`
	}

	content := resp.Content[0].Text
	if err := json.Unmarshal([]byte(extractJSON(content)), &result); err != nil {
		return nil, fmt.Errorf("ai response parse: %w (raw: %s)", err, content)
	}

	return result.Queries, nil
}

type VideoCandidate struct {
	ID          string
	Title       string
	Channel     string
	Description string
	Duration    string
	URL         string
}

type ScoredVideo struct {
	VideoCandidate
	RelevanceScore float64 `json:"relevance_score"`
	Reason         string  `json:"reason"`
}

func (c *Client) ScoreVideos(ctx context.Context, userPrompt string, videos []VideoCandidate, transcripts map[string]string) ([]ScoredVideo, error) {
	const batchSize = 10

	videoMap := make(map[string]VideoCandidate)
	for _, v := range videos {
		videoMap[v.ID] = v
	}

	var allScored []ScoredVideo

	for i := 0; i < len(videos); i += batchSize {
		end := i + batchSize
		if end > len(videos) {
			end = len(videos)
		}
		batch := videos[i:end]

		batchScored, err := c.scoreBatch(ctx, userPrompt, batch, transcripts)
		if err != nil {
			return nil, err
		}

		allScored = append(allScored, batchScored...)
	}

	return allScored, nil
}

func (c *Client) scoreBatch(ctx context.Context, userPrompt string, videos []VideoCandidate, transcripts map[string]string) ([]ScoredVideo, error) {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("User's interest: %s\n\nVideos to score:\n\n", userPrompt))

	for i, v := range videos {
		sb.WriteString(fmt.Sprintf("[%d] ID: %s\n", i, v.ID))
		sb.WriteString(fmt.Sprintf("Title: %s\n", v.Title))
		sb.WriteString(fmt.Sprintf("Channel: %s\n", v.Channel))
		sb.WriteString(fmt.Sprintf("Duration: %s\n", v.Duration))
		if transcript, ok := transcripts[v.ID]; ok && transcript != "" {
			sb.WriteString(fmt.Sprintf("Transcript excerpt: %s\n", transcriptExcerpt(transcript, 1200)))
		}
		if v.Description != "" {
			desc := v.Description
			if len(desc) > 300 {
				desc = desc[:300] + "..."
			}
			sb.WriteString(fmt.Sprintf("Description: %s\n", desc))
		}
		sb.WriteString("\n")
	}

	system := `You are a video content curator. Score each video for relevance to the user's interest on a 0.0-1.0 scale. Consider:
- Topic relevance
- Content quality signals (channel reputation, description detail)
- Time efficiency (shorter, denser content often better)
- Transcript alignment with the user's interest when available

Respond with valid JSON only, no markdown:
{
  "scored": [
    {"id": "video_id", "relevance_score": 0.85, "reason": "brief reason"}
  ]
}`

	resp, err := c.api.CreateMessages(ctx, anthropic.MessagesRequest{
		Model: "claude-haiku-4-5",
		MaxTokens: 4096,
		System: system,
		Messages: []anthropic.Message{
			anthropic.NewUserTextMessage(sb.String()),
		},
	})
	if err != nil {
		return nil, fmt.Errorf("ai scoring: %w", err)
	}

	var result struct {
		Scored []struct {
			ID              string  `json:"id"`
			RelevanceScore  float64 `json:"relevance_score"`
			Reason          string  `json:"reason"`
		} `json:"scored"`
	}

	content := resp.Content[0].Text
	if err := json.Unmarshal([]byte(extractJSON(content)), &result); err != nil {
		return nil, fmt.Errorf("ai score parse: %w (raw: %s)", err, content)
	}

	videoMap := make(map[string]VideoCandidate)
	for _, v := range videos {
		videoMap[v.ID] = v
	}

	var scored []ScoredVideo
	for _, s := range result.Scored {
		if v, ok := videoMap[s.ID]; ok {
			scored = append(scored, ScoredVideo{
				VideoCandidate: v,
				RelevanceScore: s.RelevanceScore,
				Reason:         s.Reason,
			})
		}
	}

	return scored, nil
}

func (c *Client) SummarizeVideo(ctx context.Context, v VideoCandidate) (string, error) {
	system := `You are a video content summarizer. Given a video's title, channel, and description, provide a brief 2-3 sentence summary of what the viewer can expect to learn or experience. Be specific, not generic.`

	input := fmt.Sprintf("Title: %s\nChannel: %s\nDescription: %s", v.Title, v.Channel, v.Description)

	resp, err := c.api.CreateMessages(ctx, anthropic.MessagesRequest{
		Model: "claude-haiku-4-5",
		MaxTokens: 256,
		System: system,
		Messages: []anthropic.Message{
			anthropic.NewUserTextMessage(input),
		},
	})
	if err != nil {
		return "", fmt.Errorf("ai summarize: %w", err)
	}

	return resp.Content[0].Text, nil
}

func extractJSON(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```json")
		s = strings.TrimPrefix(s, "```")
		s = strings.TrimSuffix(s, "```")
		s = strings.TrimSpace(s)
	}
	return s
}

func transcriptExcerpt(t string, budget int) string {
	if len(t) <= budget {
		return t
	}
	half := budget / 2
	return t[:half] + "\n...[middle omitted]...\n" + t[len(t)-half:]
}
