# VideoClear Improvement Plan

## Problem Summary

Running `videoclear "best tedx talks of 2025"` produced 48-55 candidates, all
sent into a single AI scoring call. The model's JSON output gets truncated
mid-response (`unexpected end of JSON input`). Beyond the technical error, the
UX issue is that reviewing ~50 videos by hand defeats the purpose of an
"AI-curated" tool.

### Root causes

1. **Candidate explosion**: `--max 15` is applied *per query* in
   `internal/youtube/search.go:69`. With 8 decomposed queries we generate up to
   120 candidates, deduped to ~50. That's both the user-facing list size AND
   the AI's scoring input.
2. **Naive transcript truncation**: `internal/ai/client.go:91-94` takes the
   first 2000 chars of each transcript. For long videos that's just the intro
   (sponsor reads, "hi everyone, welcome back"), missing the actual substance
   and conclusion.
3. **No output bound on scoring**: The AI is asked to score every candidate, so
   even with `MaxTokens: 8192` it can still overflow on dense responses, and
   most of those scores are wasted (user only wants the top results).
4. **No length-aware handling**: A 20-min talk and a 7-min talk are treated
   identically. We can be smarter about how much transcript to send per video
   based on its length.

---

## Proposed changes

### 1. Separate "search breadth" from "results shown"

Introduce a clearer mental model with two values:

- **Candidate pool** (internal): how many videos we gather before scoring.
  Hard-cap around 25-30 to keep scoring tractable.
- **Final results** (`--max`, user-facing): how many scored videos we display.
  Default 15. This is what the user actually reviews.

Implementation:

- Treat `--max` as the *final results count* (top-N by score after scoring).
- Add a separate constant (or `--pool` flag, hidden/advanced) for the
  pre-scoring cap, default ~25.
- In `youtube.Search`, after dedup, prefilter the candidate list down to the
  cap before returning. Prefilter heuristics:
  - Drop YouTube Shorts (`Duration < 60s`) unless explicitly requested.
  - Prefer one video per channel (avoid 5 talks from same channel dominating).
  - Light keyword overlap with the user prompt (cheap, no AI call).
  - If still over the cap, keep the highest-weighted-query results first.

### 2. Smart transcript excerpting

Replace the blunt `transcript[:2000]` with a helper that returns intro + outro:

```go
func transcriptExcerpt(t string, budget int) string {
    if len(t) <= budget { return t }
    half := budget / 2
    return t[:half] + "\n...[middle omitted]...\n" + t[len(t)-half:]
}
```

Adjust budget by duration tier:

| Duration       | Transcript budget | Rationale                                 |
|----------------|------------------|--------------------------------------------|
| < 5 min        | full transcript  | Already short, send whole thing            |
| 5-15 min       | ~1200 chars (intro+outro split) | Catches hook + takeaway        |
| 15-30 min      | ~1800 chars      | More middle context worth omitting         |
| > 30 min       | ~2400 chars      | Longest budget, but still bounded          |

The intro typically establishes topic + speaker credibility; the outro
typically contains the conclusion/takeaway. The boring middle (examples,
anecdotes) is the most compressible part.

Touch points:
- `internal/ai/client.go:81-104` (ScoreVideos prompt builder).
- Also update `internal/tui/search.go:219-225` to use the same helper (currently
  takes a flat first-1000-chars excerpt for the detail view, which is fine but
  could share the same logic for consistency).

### 3. Cap and trim the scoring output

- Keep `MaxTokens` at 4096 (down from 8192) once input is capped at ~25 videos.
  4096 tokens is plenty for 25 scoring entries.
- After scoring, sort by `RelevanceScore` desc and slice to `maxResults` before
  passing to the TUI and DB. The DB currently stores every scored video; we
  should only persist the top N the user actually sees (or store all but only
  display top N — leaning toward "only persist what's shown" to keep history
  clean).

Touch points:
- `cmd/root.go:125-147`: after `ScoreVideos`, sort + truncate before
  `db.AddVideo` loop and `model.Videos = scored`.

### 4. Defensive JSON handling (belt-and-suspenders)

Even with the input capped, a truncated response shouldn't lose all work.
Options (pick one):

- **Salvage partial JSON**: detect unterminated arrays and try to parse the
  valid prefix. Hacky but pragmatic.
- **Retry with fewer videos**: on parse error, split candidates in half and
  score in two passes, then merge.
- **Streaming / chunked scoring**: do scoring in batches of 10 from the start.
  Simpler, predictable token usage, costs slightly more in fixed prompt
  overhead. **Recommended** — also gives us nice incremental progress.

Touch points:
- `internal/ai/client.go:81-161`: refactor `ScoreVideos` to loop in batches.

### 5. Nice-to-haves (out of scope for first pass)

- Show a "scored X of Y candidates" line in the spinner output.
- Surface the candidate pool size as a flag for power users.
- Add a `--no-shorts` / `--include-shorts` flag.
- Cache scoring results per (prompt, video_id) so re-runs are cheap.

---

## Implementation order

1. **Transcript excerpt helper** (`internal/ai/client.go`) — small, isolated,
   immediate token savings.
2. **Batched scoring** (`internal/ai/client.go`) — fixes the truncation bug
   robustly regardless of candidate count.
3. **Candidate prefilter + cap** (`internal/youtube/search.go`) — reduces work
   upstream so batching stays fast.
4. **Top-N truncation after scoring** (`cmd/root.go`) — cleans up what the
   user and DB see.
5. **Duration-tiered transcript budget** (`internal/ai/client.go`) — polish,
   only worth doing after the above land.

Each step is independently testable with the same example prompt
(`"best tedx talks of 2025"`).

---

## Open questions

- Should the prefilter prefer official channels (e.g. `TED`) over `TEDx`
  uploads for queries containing "ted"? Probably not — too brittle, the AI
  scoring already handles this signal well.
- Do we want to persist the *unfiltered* candidate list to the DB for
  debugging, or only the final scored top-N? Leaning toward top-N only.
- Should `--max` default move from 15 to 10? 15 already feels like a lot to
  review. Worth a separate discussion.
