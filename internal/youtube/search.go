package youtube

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/emerald/videoclear/internal/ai"
)

type SearchClient struct {
	apiKey     string
	httpClient *http.Client
}

func NewSearchClient(apiKey string) *SearchClient {
	return &SearchClient{
		apiKey: apiKey,
		httpClient: &http.Client{Timeout: 15 * time.Second},
	}
}

type searchResponse struct {
	Items []searchItem `json:"items"`
	NextPageToken string `json:"nextPageToken"`
}

type searchItem struct {
	ID      searchID   `json:"id"`
	Snippet searchSnippet `json:"snippet"`
}

type searchID struct {
	VideoID string `json:"videoId"`
	Kind    string `json:"kind"`
}

type searchSnippet struct {
	Title       string    `json:"title"`
	ChannelTitle string   `json:"channelTitle"`
	Description string    `json:"description"`
	PublishedAt string    `json:"publishedAt"`
}

type videoDetailsResponse struct {
	Items []videoDetailsItem `json:"items"`
}

type videoDetailsItem struct {
	ID      string         `json:"id"`
	ContentDetails videoContentDetails `json:"contentDetails"`
	Snippet searchSnippet `json:"snippet"`
}

type videoContentDetails struct {
	Duration string `json:"duration"`
}

func (sc *SearchClient) Search(ctx context.Context, queries []ai.SearchQuery, maxResults int) ([]ai.VideoCandidate, error) {
	seen := make(map[string]bool)
	var allResults []ai.VideoCandidate

	for _, q := range queries {
		count := int(float64(maxResults) * q.Weight)
		if count < 3 {
			count = 3
		}

		results, err := sc.searchQuery(ctx, q.Query, count)
		if err != nil {
			continue
		}

		for _, r := range results {
			if !seen[r.ID] {
				seen[r.ID] = true
				allResults = append(allResults, r)
			}
		}
	}

	sort.Slice(allResults, func(i, j int) bool {
		return allResults[i].Title < allResults[j].Title
	})

	// Prefilter to cap candidates before scoring
	const candidatePoolCap = 25
	if len(allResults) > candidatePoolCap {
		allResults = prefilterCandidates(allResults, candidatePoolCap)
	}

	return allResults, nil
}

func (sc *SearchClient) searchQuery(ctx context.Context, query string, maxResults int) ([]ai.VideoCandidate, error) {
	u := fmt.Sprintf("https://www.googleapis.com/youtube/v3/search?part=snippet&type=video&maxResults=%d&q=%s&key=%s",
		maxResults,
		url.QueryEscape(query),
		url.QueryEscape(sc.apiKey),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}

	resp, err := sc.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("youtube search: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		var errBody map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&errBody)
		return nil, fmt.Errorf("youtube search status %d: %v", resp.StatusCode, errBody)
	}

	var sr searchResponse
	if err := json.NewDecoder(resp.Body).Decode(&sr); err != nil {
		return nil, fmt.Errorf("youtube search decode: %w", err)
	}

	var videoIDs []string
	for _, item := range sr.Items {
		if item.ID.Kind == "youtube#video" && item.ID.VideoID != "" {
			videoIDs = append(videoIDs, item.ID.VideoID)
		}
	}

	if len(videoIDs) == 0 {
		return nil, nil
	}

	details, err := sc.getVideoDetails(ctx, videoIDs)
	if err != nil {
		return nil, fmt.Errorf("youtube details: %w", err)
	}

	var candidates []ai.VideoCandidate
	for id, d := range details {
		duration := parseISO8601(d.ContentDetails.Duration)
		// Skip shorts (< 60s)
		if isShort(duration) {
			continue
		}
		candidates = append(candidates, ai.VideoCandidate{
			ID:          id,
			Title:       d.Snippet.Title,
			Channel:     d.Snippet.ChannelTitle,
			Description: d.Snippet.Description,
			Duration:    duration,
			URL:         fmt.Sprintf("https://www.youtube.com/watch?v=%s", id),
		})
	}

	return candidates, nil
}

func (sc *SearchClient) getVideoDetails(ctx context.Context, videoIDs []string) (map[string]videoDetailsItem, error) {
	ids := strings.Join(videoIDs, ",")
	u := fmt.Sprintf("https://www.googleapis.com/youtube/v3/videos?part=snippet,contentDetails&id=%s&key=%s",
		ids,
		url.QueryEscape(sc.apiKey),
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}

	resp, err := sc.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("youtube details status %d", resp.StatusCode)
	}

	var vdr videoDetailsResponse
	if err := json.NewDecoder(resp.Body).Decode(&vdr); err != nil {
		return nil, err
	}

	result := make(map[string]videoDetailsItem)
	for _, item := range vdr.Items {
		result[item.ID] = item
	}

	return result, nil
}

func parseISO8601(d string) string {
	d = strings.TrimPrefix(d, "PT")

	var hours, minutes, seconds int

	if hIdx := strings.Index(d, "H"); hIdx != -1 {
		fmt.Sscanf(d[:hIdx], "%d", &hours)
		d = d[hIdx+1:]
	}

	if mIdx := strings.Index(d, "M"); mIdx != -1 {
		fmt.Sscanf(d[:mIdx], "%d", &minutes)
		d = d[mIdx+1:]
	}

	if sIdx := strings.Index(d, "S"); sIdx != -1 {
		fmt.Sscanf(d[:sIdx], "%d", &seconds)
	}

	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, seconds)
	}
	return fmt.Sprintf("%d:%02d", minutes, seconds)
}

func prefilterCandidates(candidates []ai.VideoCandidate, cap int) []ai.VideoCandidate {
	filtered := candidates

	// Prefer one video per channel if over cap
	if len(filtered) > cap {
		filtered = deduplicateByChannel(filtered)
	}

	// If still over cap, take first N (already sorted by title from caller)
	if len(filtered) > cap {
		filtered = filtered[:cap]
	}

	return filtered
}

func isShort(duration string) bool {
	// Parse duration like "0:45" or "1:30" or "1:05:30"
	parts := strings.Split(duration, ":")
	if len(parts) == 2 {
		var minutes, seconds int
		fmt.Sscanf(duration, "%d:%d", &minutes, &seconds)
		return minutes == 0 && seconds < 60
	}
	// If 3 parts (hours:min:sec), not a short
	return false
}

func deduplicateByChannel(candidates []ai.VideoCandidate) []ai.VideoCandidate {
	seen := make(map[string]bool)
	var result []ai.VideoCandidate
	for _, c := range candidates {
		if !seen[c.Channel] {
			seen[c.Channel] = true
			result = append(result, c)
		}
	}
	return result
}
