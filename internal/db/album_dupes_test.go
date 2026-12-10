// Copyright (C) 2026 martinsah
// SPDX-License-Identifier: GPL-3.0-only
// Author: martinsah
// Date: 2026-07-20

package db_test

import (
	"database/sql"
	"testing"

	"github.com/shirtbrotherlabs/LatentTone/internal/db"
)

func TestMarkAlbumDuplicatesKeepsFlacOverMp3(t *testing.T) {
	ms := int64(200000)
	tracks := []db.Track{
		{
			ID: 1, Title: "Harder and Faster",
			DurationMS: sql.NullInt64{Int64: ms, Valid: true},
			Format:     sql.NullString{String: "mp3", Valid: true},
			BitrateKbps: sql.NullInt64{Int64: 320, Valid: true},
		},
		{
			ID: 2, Title: "Harder and Faster!",
			DurationMS: sql.NullInt64{Int64: ms, Valid: true},
			Format:     sql.NullString{String: "flac", Valid: true},
		},
		{
			ID: 3, Title: "Other Song",
			DurationMS: sql.NullInt64{Int64: ms, Valid: true},
			Format:     sql.NullString{String: "mp3", Valid: true},
			BitrateKbps: sql.NullInt64{Int64: 192, Valid: true},
		},
	}
	marks := db.MarkAlbumDuplicates(tracks)
	byID := map[int64]db.AlbumDuplicateMark{}
	for _, m := range marks {
		byID[m.TrackID] = m
	}
	if !byID[1].IsDuplicate || byID[1].PreferredID != 2 {
		t.Fatalf("mp3 should be duplicate of flac: %+v", byID[1])
	}
	if byID[2].IsDuplicate {
		t.Fatalf("flac should be keeper: %+v", byID[2])
	}
	if byID[3].IsDuplicate {
		t.Fatalf("unique track must not be marked: %+v", byID[3])
	}
	ids := db.PlayableAlbumTrackIDs(tracks)
	if len(ids) != 2 || ids[0] != 2 || ids[1] != 3 {
		t.Fatalf("playable ids %#v", ids)
	}
}

func dupTrack(id int64, title string, disc, num, ms int64, format string) db.Track {
	t := db.Track{
		ID: id, Title: title,
		DurationMS: sql.NullInt64{Int64: ms, Valid: ms > 0},
		Format:     sql.NullString{String: format, Valid: true},
	}
	if num > 0 {
		t.TrackNumber = sql.NullInt64{Int64: num, Valid: true}
	}
	if disc > 0 {
		t.DiscNumber = sql.NullInt64{Int64: disc, Valid: true}
	}
	return t
}

// Different masterings of one release (e.g. a FLAC repack and an MP3 rip) can
// differ by several seconds; matching disc+track+title still marks them.
func TestMarkAlbumDuplicatesSameSlotDifferentMastering(t *testing.T) {
	tracks := []db.Track{
		dupTrack(1, "Wild Honey Pie", 1, 5, 52906, "flac"),
		dupTrack(2, "Wild Honey Pie", 1, 5, 61152, "mp3"),
		dupTrack(3, "Ob‐La‐Di, Ob‐La‐Da", 1, 4, 188826, "flac"),
		dupTrack(4, "Ob‐La‐Di, Ob‐La‐Da", 1, 4, 188058, "mp3"),
		dupTrack(5, "Ob‐La‐Di, Ob‐La‐Da", 1, 4, 190908, "mp3"),
		dupTrack(6, "Birthday", 2, 1, 162000, "flac"),
	}
	ids := db.PlayableAlbumTrackIDs(tracks)
	want := []int64{1, 3, 6}
	if len(ids) != len(want) {
		t.Fatalf("playable %v want %v", ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("playable %v want %v", ids, want)
		}
	}
}

// Same title in a different slot with a clearly different length is a distinct
// recording (e.g. a deluxe edition's alternate take on another disc).
func TestMarkAlbumDuplicatesKeepsDifferentSlotVersions(t *testing.T) {
	tracks := []db.Track{
		dupTrack(1, "Taxman", 1, 1, 158000, "flac"),
		dupTrack(2, "Taxman", 2, 1, 171000, "flac"),
		dupTrack(3, "Taxman", 0, 0, 0, "mp3"), // no number, no duration: never matched
	}
	for _, m := range db.MarkAlbumDuplicates(tracks) {
		if m.IsDuplicate {
			t.Fatalf("unexpected duplicate %+v", m)
		}
	}
}
