// Copyright (C) 2026 martinsah
// SPDX-License-Identifier: GPL-3.0-only
// Author: martinsah
// Date: 2026-12-17

package db_test

import (
	"slices"
	"testing"

	"github.com/shirtbrotherlabs/LatentTone/internal/db"
	"github.com/shirtbrotherlabs/LatentTone/internal/dbtest"
)

// Recently added sorts every browse list by when its newest track was first
// catalogued, so an old album that gains a track moves back to the top.
func TestBrowseListsRecentlyAdded(t *testing.T) {
	catalog, _ := dbtest.Open(t)
	type song struct {
		artist, album, title string
		year                 int
		added                string // catalogued_at, mixed precision on purpose
	}
	songs := []song{
		{"Older", "Old Album", "Old 1", 1970, "2026-01-01T00:00:00.999999999Z"},
		{"Older", "Old Album", "Old 2", 1970, "2026-04-01T00:00:00Z"}, // late addition
		{"Middle", "Mid Album", "Mid 1", 1980, "2026-02-01T00:00:00.5Z"},
		{"Newer", "New Album", "New 1", 1990, "2026-03-01T00:00:00Z"},
		{"Newer", "New Album", "New 2", 1990, "2026-03-01T00:00:00.25Z"},
	}
	for _, s := range songs {
		id, err := catalog.UpsertTrack(db.TrackInput{
			Path: s.artist + "/" + s.album + "/" + s.title + ".flac", Title: s.title,
			Album: s.album, AlbumArtist: s.artist, Artists: []string{s.artist}, Format: "flac",
			Year: &s.year,
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := catalog.SQL.Exec(`UPDATE tracks SET catalogued_at = ? WHERE id = ?`, s.added, id); err != nil {
			t.Fatal(err)
		}
	}
	recent := db.BrowseOrder{Recent: true}

	albums, err := catalog.ListAlbums(10, recent)
	if err != nil {
		t.Fatal(err)
	}
	var albumTitles []string
	for _, a := range albums {
		albumTitles = append(albumTitles, a.Title)
	}
	if want := []string{"Old Album", "New Album", "Mid Album"}; !slices.Equal(albumTitles, want) {
		t.Errorf("albums = %v, want %v", albumTitles, want)
	}

	artists, err := catalog.ListArtistsBy(recent)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, a := range artists {
		names = append(names, a.Name)
	}
	if want := []string{"Older", "Newer", "Middle"}; !slices.Equal(names, want) {
		t.Errorf("artists = %v, want %v", names, want)
	}

	tracks, err := catalog.ListTracksFiltered(10, "", 0, recent)
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, tr := range tracks {
		titles = append(titles, tr.Title)
	}
	// Same second: album then track order; whole seconds beat fractions.
	if want := []string{"Old 2", "New 1", "New 2", "Mid 1", "Old 1"}; !slices.Equal(titles, want) {
		t.Errorf("tracks = %v, want %v", titles, want)
	}

	years, err := catalog.ListYearsBy(recent)
	if err != nil {
		t.Fatal(err)
	}
	var ys []int
	for _, y := range years {
		ys = append(ys, y.Year)
	}
	if want := []int{1970, 1990, 1980}; !slices.Equal(ys, want) {
		t.Errorf("years = %v, want %v", ys, want)
	}

	// The default order is unchanged: albums by title.
	byName, err := catalog.ListAlbums(10, db.BrowseOrder{})
	if err != nil {
		t.Fatal(err)
	}
	if byName[0].Title != "Mid Album" {
		t.Errorf("default album order starts with %q, want Mid Album", byName[0].Title)
	}
}
