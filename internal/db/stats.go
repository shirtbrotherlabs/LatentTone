// Copyright (C) 2026 martinsah
// SPDX-License-Identifier: GPL-3.0-only
// Author: martinsah
// Date: 2026-07-21

package db

import (
	"database/sql"
	"fmt"
)

// UsageStatsTrack is a ranked or recent track row for usage stats.
type UsageStatsTrack struct {
	ID         int64
	Title      string
	Artist     string
	Album      string
	AlbumID    sql.NullInt64
	ArtistID   sql.NullInt64
	DurationMS sql.NullInt64
	CoverPath  sql.NullString
	Plays      int64
}

// UsageStatsNamed is a ranked artist or album.
type UsageStatsNamed struct {
	ID        int64
	Name      string
	Artist    string // album rows only (album artist)
	CoverPath sql.NullString
	Plays     int64
}

// UsageStatsBucket is plays for an hour (0–23) or weekday (0=Sun … 6=Sat).
type UsageStatsBucket struct {
	Bucket int
	Plays  int64
}

// UsageStatsScope is one aggregate slice (personal or library-wide).
type UsageStatsScope struct {
	Plays             int64
	Tracks            int64
	ListenMSEstimated int64
	Skipped           int64
	SkipRate          float64 // skipped / plays when plays > 0
	TopTracks         []UsageStatsTrack
	TopArtists        []UsageStatsNamed
	TopAlbums         []UsageStatsNamed
	ByHour            []UsageStatsBucket
	ByWeekday         []UsageStatsBucket
	RecentTracks      []UsageStatsTrack
}

// UsageStats is personal ("me") plus library-wide aggregates.
type UsageStats struct {
	Me      UsageStatsScope
	Library UsageStatsScope
}

const (
	usageStatsTopLimit    = 100
	usageStatsNamedLimit  = 25
	usageStatsRecentLimit = 20
)

// GetUsageStats returns listening aggregates for userID (me) and all users (library).
func (d *DB) GetUsageStats(userID int64) (*UsageStats, error) {
	me, err := d.usageStatsScope(userID)
	if err != nil {
		return nil, fmt.Errorf("me stats: %w", err)
	}
	lib, err := d.usageStatsScope(0)
	if err != nil {
		return nil, fmt.Errorf("library stats: %w", err)
	}
	return &UsageStats{Me: *me, Library: *lib}, nil
}

// usageStatsScope aggregates playback_events. userID > 0 scopes to that user; 0 = all users.
func (d *DB) usageStatsScope(userID int64) (*UsageStatsScope, error) {
	out := &UsageStatsScope{
		TopTracks:    []UsageStatsTrack{},
		TopArtists:   []UsageStatsNamed{},
		TopAlbums:    []UsageStatsNamed{},
		ByHour:       []UsageStatsBucket{},
		ByWeekday:    []UsageStatsBucket{},
		RecentTracks: []UsageStatsTrack{},
	}
	where, args := playbackUserWhere(userID)

	totalsQ := `
SELECT
  COUNT(*),
  COUNT(DISTINCT pe.track_id),
  COALESCE(SUM(
    CASE
      WHEN pe.listened_ms IS NOT NULL AND pe.listened_ms > 0 THEN pe.listened_ms
      ELSE COALESCE(t.duration_ms, 0)
    END
  ), 0),
  COALESCE(SUM(CASE WHEN pe.skipped <> 0 THEN 1 ELSE 0 END), 0)
FROM playback_events pe
LEFT JOIN tracks t ON t.id = pe.track_id
` + where
	if err := d.SQL.QueryRow(totalsQ, args...).Scan(
		&out.Plays, &out.Tracks, &out.ListenMSEstimated, &out.Skipped,
	); err != nil {
		return nil, err
	}
	if out.Plays > 0 {
		out.SkipRate = float64(out.Skipped) / float64(out.Plays)
	}

	var err error
	if out.TopTracks, err = d.usageTopTracks(userID, usageStatsTopLimit); err != nil {
		return nil, err
	}
	if out.TopArtists, err = d.usageTopArtists(userID, usageStatsNamedLimit); err != nil {
		return nil, err
	}
	if out.TopAlbums, err = d.usageTopAlbums(userID, usageStatsNamedLimit); err != nil {
		return nil, err
	}
	if out.ByHour, err = d.usageByHour(userID); err != nil {
		return nil, err
	}
	if out.ByWeekday, err = d.usageByWeekday(userID); err != nil {
		return nil, err
	}
	if out.RecentTracks, err = d.usageRecentTracks(userID, usageStatsRecentLimit); err != nil {
		return nil, err
	}
	return out, nil
}

func playbackUserWhere(userID int64) (string, []any) {
	if userID > 0 {
		return "WHERE pe.user_id = ?", []any{userID}
	}
	return "", nil
}

func (d *DB) usageTopTracks(userID int64, limit int) ([]UsageStatsTrack, error) {
	where, args := playbackUserWhere(userID)
	q := `
SELECT t.id, t.title, COALESCE(a.name, ''), COALESCE(al.title, ''),
       t.album_id, al.artist_id, t.duration_ms, al.cover_path, COUNT(*) AS plays
FROM playback_events pe
INNER JOIN tracks t ON t.id = pe.track_id
LEFT JOIN albums al ON al.id = t.album_id
LEFT JOIN artists a ON a.id = al.artist_id
` + where + `
GROUP BY t.id, t.title, a.name, al.title, t.album_id, al.artist_id, t.duration_ms, al.cover_path
ORDER BY plays DESC, t.title ASC
LIMIT ?`
	args = append(args, limit)
	rows, err := d.SQL.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanUsageTracks(rows)
}

func (d *DB) usageRecentTracks(userID int64, limit int) ([]UsageStatsTrack, error) {
	where, args := playbackUserWhere(userID)
	// Distinct tracks by most recent play; subquery keeps one row per track.
	q := `
SELECT t.id, t.title, COALESCE(a.name, ''), COALESCE(al.title, ''),
       t.album_id, al.artist_id, t.duration_ms, al.cover_path, pe_agg.plays
FROM (
  SELECT pe.track_id, MAX(pe.started_at) AS last_at, COUNT(*) AS plays
  FROM playback_events pe
  ` + where + `
  GROUP BY pe.track_id
) pe_agg
INNER JOIN tracks t ON t.id = pe_agg.track_id
LEFT JOIN albums al ON al.id = t.album_id
LEFT JOIN artists a ON a.id = al.artist_id
ORDER BY pe_agg.last_at DESC
LIMIT ?`
	args = append(args, limit)
	rows, err := d.SQL.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanUsageTracks(rows)
}

func scanUsageTracks(rows *sql.Rows) ([]UsageStatsTrack, error) {
	out := make([]UsageStatsTrack, 0)
	for rows.Next() {
		var tr UsageStatsTrack
		if err := rows.Scan(
			&tr.ID, &tr.Title, &tr.Artist, &tr.Album,
			&tr.AlbumID, &tr.ArtistID, &tr.DurationMS, &tr.CoverPath, &tr.Plays,
		); err != nil {
			return nil, err
		}
		out = append(out, tr)
	}
	return out, rows.Err()
}

func (d *DB) usageTopArtists(userID int64, limit int) ([]UsageStatsNamed, error) {
	where, args := playbackUserWhere(userID)
	q := `
SELECT a.id, a.name, '',
       (SELECT al2.cover_path FROM albums al2
        WHERE al2.artist_id = a.id AND al2.cover_path IS NOT NULL AND al2.cover_path <> ''
        ORDER BY al2.year, al2.title LIMIT 1),
       COUNT(*) AS plays
FROM playback_events pe
INNER JOIN tracks t ON t.id = pe.track_id
INNER JOIN albums al ON al.id = t.album_id
INNER JOIN artists a ON a.id = al.artist_id
` + where + `
GROUP BY a.id, a.name
ORDER BY plays DESC, a.name ASC
LIMIT ?`
	args = append(args, limit)
	return d.scanUsageNamed(q, args)
}

func (d *DB) usageTopAlbums(userID int64, limit int) ([]UsageStatsNamed, error) {
	where, args := playbackUserWhere(userID)
	q := `
SELECT al.id, al.title, COALESCE(a.name, ''), al.cover_path, COUNT(*) AS plays
FROM playback_events pe
INNER JOIN tracks t ON t.id = pe.track_id
INNER JOIN albums al ON al.id = t.album_id
LEFT JOIN artists a ON a.id = al.artist_id
` + where + `
GROUP BY al.id, al.title, a.name, al.cover_path
ORDER BY plays DESC, al.title ASC
LIMIT ?`
	args = append(args, limit)
	return d.scanUsageNamed(q, args)
}

func (d *DB) scanUsageNamed(q string, args []any) ([]UsageStatsNamed, error) {
	rows, err := d.SQL.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]UsageStatsNamed, 0)
	for rows.Next() {
		var n UsageStatsNamed
		if err := rows.Scan(&n.ID, &n.Name, &n.Artist, &n.CoverPath, &n.Plays); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// started_at is RFC3339Nano text; parse the first 19 chars as UTC datetime.
const playbackStartedExpr = `CAST(REPLACE(LEFT(pe.started_at, 19), 'T', ' ') AS DATETIME)`

func (d *DB) usageByHour(userID int64) ([]UsageStatsBucket, error) {
	where, args := playbackUserWhere(userID)
	q := `
SELECT HOUR(` + playbackStartedExpr + `) AS hr, COUNT(*) AS plays
FROM playback_events pe
` + where + `
GROUP BY hr
ORDER BY hr`
	return d.scanUsageBuckets(q, args, 24)
}

func (d *DB) usageByWeekday(userID int64) ([]UsageStatsBucket, error) {
	where, args := playbackUserWhere(userID)
	// MySQL DAYOFWEEK: 1=Sunday … 7=Saturday → normalize to 0–6.
	q := `
SELECT (DAYOFWEEK(` + playbackStartedExpr + `) - 1) AS wd, COUNT(*) AS plays
FROM playback_events pe
` + where + `
GROUP BY wd
ORDER BY wd`
	return d.scanUsageBuckets(q, args, 7)
}

func (d *DB) scanUsageBuckets(q string, args []any, size int) ([]UsageStatsBucket, error) {
	rows, err := d.SQL.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := make([]int64, size)
	for rows.Next() {
		var bucket int
		var plays int64
		if err := rows.Scan(&bucket, &plays); err != nil {
			return nil, err
		}
		if bucket >= 0 && bucket < size {
			counts[bucket] = plays
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]UsageStatsBucket, size)
	for i := 0; i < size; i++ {
		out[i] = UsageStatsBucket{Bucket: i, Plays: counts[i]}
	}
	return out, nil
}
