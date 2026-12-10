// Copyright (C) 2026 martinsah
// SPDX-License-Identifier: GPL-3.0-only
// Author: martinsah
// Date: 2026-12-10

package db

import (
	"sort"
	"strings"
)

// Album completeness classes, in artist-view display order.
const (
	AlbumComplete   = "complete"   // no gaps in track numbering (or no numbers to judge)
	AlbumIncomplete = "incomplete" // 3+ songs but missing numbered tracks or discs
	AlbumFragment   = "fragment"   // 1–2 distinct songs (singles, stray tracks)
)

// MaxFragmentSongs is the largest distinct-song count still treated as a fragment.
const MaxFragmentSongs = 2

// AlbumTrackSlot is the per-track input to ClassifyAlbum.
type AlbumTrackSlot struct {
	Disc  int64 // 0 or less → disc 1
	Track int64 // 0 or less → unnumbered
	Title string
}

// AlbumCompleteness summarizes how much of an album is present.
type AlbumCompleteness struct {
	Class string
	// Songs counts distinct normalized titles, so duplicate copies count once.
	Songs int
	// PresentTracks / ExpectedTracks count numbered slots across discs; expected
	// is the per-disc max track number summed (0 when nothing is numbered).
	PresentTracks  int
	ExpectedTracks int
}

// ClassifyAlbum infers completeness from track numbering. The catalog has no
// authoritative track list, so a disc is complete when every number from 1 to
// its highest present number exists, and an album is complete when every disc
// from 1 to its highest present disc is complete.
func ClassifyAlbum(slots []AlbumTrackSlot) AlbumCompleteness {
	titles := map[string]struct{}{}
	perDisc := map[int64]map[int64]struct{}{}
	var maxDisc int64
	for _, s := range slots {
		key := NormalizeTag(s.Title)
		if key == "" {
			key = strings.ToLower(strings.TrimSpace(s.Title))
		}
		titles[key] = struct{}{}
		if s.Track <= 0 {
			continue
		}
		disc := s.Disc
		if disc <= 0 {
			disc = 1
		}
		if perDisc[disc] == nil {
			perDisc[disc] = map[int64]struct{}{}
		}
		perDisc[disc][s.Track] = struct{}{}
		if disc > maxDisc {
			maxDisc = disc
		}
	}

	out := AlbumCompleteness{Songs: len(titles), Class: AlbumComplete}
	gaps := int64(len(perDisc)) < maxDisc // whole discs missing
	for _, nums := range perDisc {
		var maxNum int64
		for n := range nums {
			if n > maxNum {
				maxNum = n
			}
		}
		out.PresentTracks += len(nums)
		out.ExpectedTracks += int(maxNum)
		if int64(len(nums)) < maxNum {
			gaps = true
		}
	}

	switch {
	case out.Songs <= MaxFragmentSongs:
		out.Class = AlbumFragment
	case gaps:
		out.Class = AlbumIncomplete
	}
	return out
}

func albumClassRank(class string) int {
	switch class {
	case AlbumIncomplete:
		return 1
	case AlbumFragment:
		return 2
	default:
		return 0
	}
}

// SortAlbumsByCompleteness orders complete albums first, then incomplete, then
// fragments, preserving the existing (year, title) order within each group.
func SortAlbumsByCompleteness(albums []Album) {
	sort.SliceStable(albums, func(i, j int) bool {
		return albumClassRank(albums[i].Completeness.Class) < albumClassRank(albums[j].Completeness.Class)
	})
}

// annotateAlbumCompleteness fills Completeness for albums of one artist using a
// single query over their present tracks.
func (d *DB) annotateAlbumCompleteness(artistID int64, albums []Album) error {
	if len(albums) == 0 {
		return nil
	}
	rows, err := d.SQL.Query(`
SELECT t.album_id, COALESCE(t.disc_number, 1), COALESCE(t.track_number, 0), t.title
FROM tracks t
JOIN albums al ON al.id = t.album_id
WHERE al.artist_id = ? AND t.missing_at IS NULL`, artistID)
	if err != nil {
		return err
	}
	defer rows.Close()
	slots := map[int64][]AlbumTrackSlot{}
	for rows.Next() {
		var albumID int64
		var s AlbumTrackSlot
		if err := rows.Scan(&albumID, &s.Disc, &s.Track, &s.Title); err != nil {
			return err
		}
		slots[albumID] = append(slots[albumID], s)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range albums {
		albums[i].Completeness = ClassifyAlbum(slots[albums[i].ID])
	}
	return nil
}
