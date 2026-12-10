// Copyright (C) 2026 martinsah
// SPDX-License-Identifier: GPL-3.0-only
// Author: martinsah
// Date: 2026-12-10

package db_test

import (
	"fmt"
	"testing"

	"github.com/shirtbrotherlabs/LatentTone/internal/db"
	"github.com/shirtbrotherlabs/LatentTone/internal/dbtest"
)

func slots(disc int64, nums ...int64) []db.AlbumTrackSlot {
	out := make([]db.AlbumTrackSlot, 0, len(nums))
	for _, n := range nums {
		out = append(out, db.AlbumTrackSlot{Disc: disc, Track: n, Title: fmt.Sprintf("Song %d-%d", disc, n)})
	}
	return out
}

func TestClassifyAlbum(t *testing.T) {
	dupCopies := append(slots(1, 1, 2, 3), slots(1, 1, 2, 3)...) // same titles twice

	cases := []struct {
		name          string
		in            []db.AlbumTrackSlot
		class         string
		songs         int
		present, want int
	}{
		{"full two-disc", append(slots(1, 1, 2, 3, 4), slots(2, 1, 2, 3)...), db.AlbumComplete, 7, 7, 7},
		{"duplicate copies count once", dupCopies, db.AlbumComplete, 3, 3, 3},
		{"gap on a disc", slots(1, 1, 2, 3, 5, 6), db.AlbumIncomplete, 5, 5, 6},
		{"missing disc 1", append(slots(2, 1, 2, 3), slots(3, 1, 2)...), db.AlbumIncomplete, 5, 5, 5},
		{"single track", slots(1, 2), db.AlbumFragment, 1, 1, 2},
		{"two tracks", slots(1, 1, 27), db.AlbumFragment, 2, 2, 27},
		{"unnumbered", []db.AlbumTrackSlot{{Title: "A"}, {Title: "B"}, {Title: "C"}}, db.AlbumComplete, 3, 0, 0},
		{"empty", nil, db.AlbumFragment, 0, 0, 0},
	}
	for _, c := range cases {
		got := db.ClassifyAlbum(c.in)
		if got.Class != c.class || got.Songs != c.songs || got.PresentTracks != c.present || got.ExpectedTracks != c.want {
			t.Errorf("%s: got %+v want class=%s songs=%d present=%d expected=%d",
				c.name, got, c.class, c.songs, c.present, c.want)
		}
	}
}

func TestListAlbumsByArtistOrdersByCompleteness(t *testing.T) {
	catalog, _ := dbtest.Open(t)
	add := func(album string, year, disc, num int, title string) {
		t.Helper()
		y, d, n := year, disc, num
		if _, err := catalog.UpsertTrack(db.TrackInput{
			Path: fmt.Sprintf("Art/%s/%d-%02d %s.flac", album, disc, num, title), Title: title,
			Album: album, AlbumArtist: "Art", Artists: []string{"Art"}, Format: "flac",
			AlbumYear: &y, DiscNumber: &d, TrackNumber: &n,
		}); err != nil {
			t.Fatal(err)
		}
	}
	// Oldest album is a 1-track fragment; middle one has a gap; newest is complete.
	add("Greatest", 1960, 1, 2, "Hit")
	add("Gappy", 1965, 1, 1, "One")
	add("Gappy", 1965, 1, 2, "Two")
	add("Gappy", 1965, 1, 4, "Four")
	add("Full", 1970, 1, 1, "Alpha")
	add("Full", 1970, 1, 2, "Beta")
	add("Full", 1970, 1, 3, "Gamma")
	add("Older Full", 1962, 1, 1, "Uno")
	add("Older Full", 1962, 1, 2, "Dos")
	add("Older Full", 1962, 1, 3, "Tres")

	artists, err := catalog.ListArtists()
	if err != nil || len(artists) != 1 {
		t.Fatalf("artists %v %v", artists, err)
	}
	albums, err := catalog.ListAlbumsByArtist(artists[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, al := range albums {
		got = append(got, al.Title+":"+al.Completeness.Class)
	}
	want := []string{"Older Full:complete", "Full:complete", "Gappy:incomplete", "Greatest:fragment"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("order %v want %v", got, want)
	}
	if c := albums[2].Completeness; c.PresentTracks != 3 || c.ExpectedTracks != 4 {
		t.Fatalf("gappy counts %+v", c)
	}
}
