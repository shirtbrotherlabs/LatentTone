// Copyright (C) 2026 martinsah
// SPDX-License-Identifier: GPL-3.0-only
// Author: martinsah
// Date: 2026-07-21

package web

import (
	"net/http"

	"github.com/shirtbrotherlabs/LatentTone/internal/auth"
	"github.com/shirtbrotherlabs/LatentTone/internal/db"
)

// handleMeStats serves GET /api/v1/me/stats — personal + library listening aggregates.
func (s *Server) handleMeStats(w http.ResponseWriter, r *http.Request) {
	auth.RequireUser(s.getMeStats)(w, r)
}

func (s *Server) getMeStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	u := auth.UserFrom(r.Context())
	if u == nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "unauthorized"})
		return
	}
	stats, err := s.DB.GetUsageStats(u.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"me":      usageStatsScopeJSON(&stats.Me),
		"library": usageStatsScopeJSON(&stats.Library),
	})
}

func usageStatsScopeJSON(scope *db.UsageStatsScope) map[string]any {
	return map[string]any{
		"plays":               scope.Plays,
		"tracks":              scope.Tracks,
		"listen_ms_estimated": scope.ListenMSEstimated,
		"skipped":             scope.Skipped,
		"skip_rate":           scope.SkipRate,
		"top_tracks":          usageStatsTracksJSON(scope.TopTracks),
		"top_artists":         usageStatsNamedJSON(scope.TopArtists, false),
		"top_albums":          usageStatsNamedJSON(scope.TopAlbums, true),
		"by_hour":             usageStatsBucketsJSON(scope.ByHour, "hour"),
		"by_weekday":          usageStatsBucketsJSON(scope.ByWeekday, "weekday"),
		"recent_tracks":       usageStatsTracksJSON(scope.RecentTracks),
	}
}

func usageStatsTracksJSON(rows []db.UsageStatsTrack) []map[string]any {
	out := make([]map[string]any, 0, len(rows))
	for i := range rows {
		tr := &rows[i]
		m := map[string]any{
			"id":         tr.ID,
			"title":      tr.Title,
			"artist":     tr.Artist,
			"album":      tr.Album,
			"plays":      tr.Plays,
			"play_count": tr.Plays,
		}
		if tr.AlbumID.Valid {
			m["album_id"] = tr.AlbumID.Int64
		}
		if tr.ArtistID.Valid {
			m["artist_id"] = tr.ArtistID.Int64
		}
		if tr.DurationMS.Valid {
			m["duration_ms"] = tr.DurationMS.Int64
		}
		if tr.CoverPath.Valid && tr.CoverPath.String != "" {
			m["cover_url"] = "/covers/" + tr.CoverPath.String
		}
		out = append(out, m)
	}
	return out
}

func usageStatsNamedJSON(rows []db.UsageStatsNamed, includeArtist bool) []map[string]any {
	out := make([]map[string]any, 0, len(rows))
	for i := range rows {
		n := &rows[i]
		m := map[string]any{
			"id":    n.ID,
			"name":  n.Name,
			"plays": n.Plays,
		}
		if includeArtist && n.Artist != "" {
			m["artist"] = n.Artist
		}
		if n.CoverPath.Valid && n.CoverPath.String != "" {
			m["cover_url"] = "/covers/" + n.CoverPath.String
		}
		out = append(out, m)
	}
	return out
}

func usageStatsBucketsJSON(rows []db.UsageStatsBucket, key string) []map[string]any {
	out := make([]map[string]any, 0, len(rows))
	for i := range rows {
		out = append(out, map[string]any{
			key:     rows[i].Bucket,
			"plays": rows[i].Plays,
		})
	}
	return out
}
