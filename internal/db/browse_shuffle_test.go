// Copyright (C) 2026 martinsah
// SPDX-License-Identifier: GPL-3.0-only
// Author: martinsah
// Date: 2026-12-10

package db_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/shirtbrotherlabs/LatentTone/internal/db"
	"github.com/shirtbrotherlabs/LatentTone/internal/dbtest"
)

func TestBrowseListsShuffleBySeed(t *testing.T) {
	catalog, _ := dbtest.Open(t)
	const n = 30
	for i := 0; i < n; i++ {
		album := fmt.Sprintf("Album %02d", i)
		if _, err := catalog.UpsertTrack(db.TrackInput{
			Path: fmt.Sprintf("Art/%s/01 Song.flac", album), Title: fmt.Sprintf("Song %02d", i),
			Album: album, AlbumArtist: "Art", Artists: []string{"Art"}, Format: "flac",
		}); err != nil {
			t.Fatal(err)
		}
	}

	albumTitles := func(seed int64, limit int) []string {
		t.Helper()
		albums, err := catalog.ListAlbums(limit, db.BrowseOrder{ShuffleSeed: seed})
		if err != nil {
			t.Fatal(err)
		}
		out := make([]string, len(albums))
		for i, al := range albums {
			out[i] = al.Title
		}
		return out
	}
	trackTitles := func(seed int64, limit int) []string {
		t.Helper()
		tracks, err := catalog.ListTracksFiltered(limit, "", 0, db.BrowseOrder{ShuffleSeed: seed})
		if err != nil {
			t.Fatal(err)
		}
		out := make([]string, len(tracks))
		for i, tr := range tracks {
			out[i] = tr.Title
		}
		return out
	}

	for name, list := range map[string]func(int64, int) []string{"albums": albumTitles, "tracks": trackTitles} {
		sorted := list(0, n)
		if !slices.IsSorted(sorted) || len(sorted) != n {
			t.Fatalf("%s: seed 0 should list all %d by title, got %v", name, n, sorted)
		}
		a, b := list(42, n), list(42, n)
		if !slices.Equal(a, b) {
			t.Fatalf("%s: same seed gave different orders:\n%v\n%v", name, a, b)
		}
		if slices.Equal(a, sorted) {
			t.Fatalf("%s: seeded order should not be title order: %v", name, a)
		}
		got := slices.Clone(a)
		slices.Sort(got)
		if !slices.Equal(got, sorted) {
			t.Fatalf("%s: shuffle changed membership: %v", name, a)
		}
		if slices.Equal(a, list(7, n)) {
			t.Fatalf("%s: different seeds gave the same order", name)
		}
		// A limited shuffle samples beyond the first titles alphabetically.
		if sample := list(42, 5); slices.Equal(sample, sorted[:5]) {
			t.Fatalf("%s: limited shuffle returned the first titles: %v", name, sample)
		}
	}
}
