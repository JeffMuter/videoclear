package tracker

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type DB struct {
	db *sql.DB
}

type Session struct {
	ID        int64
	Prompt    string
	CreatedAt time.Time
}

type VideoRecord struct {
	VideoID   string
	SessionID int64
	Title     string
	Channel   string
	Duration  string
	URL       string
	Status    string
	Score     float64
	Reason    string
	WatchedAt *time.Time
}

func New(dbPath string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return nil, fmt.Errorf("tracker db dir: %w", err)
	}

	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("tracker open: %w", err)
	}

	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("tracker migrate: %w", err)
	}

	return &DB{db: db}, nil
}

func migrate(db *sql.DB) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS sessions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			prompt TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);

		CREATE TABLE IF NOT EXISTS videos (
			video_id TEXT NOT NULL,
			session_id INTEGER NOT NULL,
			title TEXT NOT NULL,
			channel TEXT NOT NULL,
			duration TEXT NOT NULL,
			url TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'suggested',
			score REAL NOT NULL DEFAULT 0,
			reason TEXT NOT NULL DEFAULT '',
			watched_at DATETIME,
			PRIMARY KEY (video_id, session_id),
			FOREIGN KEY (session_id) REFERENCES sessions(id)
		);
	`)
	return err
}

func (d *DB) Close() error {
	return d.db.Close()
}

func (d *DB) CreateSession(prompt string) (*Session, error) {
	result, err := d.db.Exec("INSERT INTO sessions (prompt) VALUES (?)", prompt)
	if err != nil {
		return nil, err
	}

	id, _ := result.LastInsertId()
	return &Session{ID: id, Prompt: prompt, CreatedAt: time.Now()}, nil
}

func (d *DB) AddVideo(v VideoRecord) error {
	_, err := d.db.Exec(
		"INSERT OR REPLACE INTO videos (video_id, session_id, title, channel, duration, url, status, score, reason, watched_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		v.VideoID, v.SessionID, v.Title, v.Channel, v.Duration, v.URL, v.Status, v.Score, v.Reason, v.WatchedAt,
	)
	return err
}

func (d *DB) GetLastSession() (*Session, error) {
	row := d.db.QueryRow("SELECT id, prompt, created_at FROM sessions ORDER BY id DESC LIMIT 1")

	var s Session
	if err := row.Scan(&s.ID, &s.Prompt, &s.CreatedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &s, nil
}

func (d *DB) GetSessionVideos(sessionID int64) ([]VideoRecord, error) {
	rows, err := d.db.Query(
		"SELECT video_id, session_id, title, channel, duration, url, status, score, reason, watched_at FROM videos WHERE session_id = ? ORDER BY score DESC",
		sessionID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var videos []VideoRecord
	for rows.Next() {
		var v VideoRecord
		var watchedAt sql.NullTime
		if err := rows.Scan(&v.VideoID, &v.SessionID, &v.Title, &v.Channel, &v.Duration, &v.URL, &v.Status, &v.Score, &v.Reason, &watchedAt); err != nil {
			return nil, err
		}
		if watchedAt.Valid {
			v.WatchedAt = &watchedAt.Time
		}
		videos = append(videos, v)
	}
	return videos, nil
}

func (d *DB) MarkWatched(videoID string, sessionID int64) error {
	_, err := d.db.Exec(
		"UPDATE videos SET status = 'watched', watched_at = CURRENT_TIMESTAMP WHERE video_id = ? AND session_id = ?",
		videoID, sessionID,
	)
	return err
}

func (d *DB) MarkSkipped(videoID string, sessionID int64) error {
	_, err := d.db.Exec(
		"UPDATE videos SET status = 'skipped' WHERE video_id = ? AND session_id = ?",
		videoID, sessionID,
	)
	return err
}

func (d *DB) MarkSaved(videoID string, sessionID int64) error {
	_, err := d.db.Exec(
		"UPDATE videos SET status = 'saved' WHERE video_id = ? AND session_id = ?",
		videoID, sessionID,
	)
	return err
}

func (d *DB) GetWatchHistory() ([]VideoRecord, error) {
	rows, err := d.db.Query(
		"SELECT video_id, session_id, title, channel, duration, url, status, score, reason, watched_at FROM videos WHERE status = 'watched' ORDER BY watched_at DESC",
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var videos []VideoRecord
	for rows.Next() {
		var v VideoRecord
		var watchedAt sql.NullTime
		if err := rows.Scan(&v.VideoID, &v.SessionID, &v.Title, &v.Channel, &v.Duration, &v.URL, &v.Status, &v.Score, &v.Reason, &watchedAt); err != nil {
			return nil, err
		}
		if watchedAt.Valid {
			v.WatchedAt = &watchedAt.Time
		}
		videos = append(videos, v)
	}
	return videos, nil
}

func (d *DB) GetSuggestedUnreviewed(sessionID int64) ([]VideoRecord, error) {
	rows, err := d.db.Query(
		"SELECT video_id, session_id, title, channel, duration, url, status, score, reason, watched_at FROM videos WHERE session_id = ? AND status = 'suggested' ORDER BY score DESC",
		sessionID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var videos []VideoRecord
	for rows.Next() {
		var v VideoRecord
		var watchedAt sql.NullTime
		if err := rows.Scan(&v.VideoID, &v.SessionID, &v.Title, &v.Channel, &v.Duration, &v.URL, &v.Status, &v.Score, &v.Reason, &watchedAt); err != nil {
			return nil, err
		}
		if watchedAt.Valid {
			v.WatchedAt = &watchedAt.Time
		}
		videos = append(videos, v)
	}
	return videos, nil
}
