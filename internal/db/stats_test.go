// Copyright (C) 2026 martinsah
// SPDX-License-Identifier: GPL-3.0-only
// Author: martinsah
// Date: 2026-07-21

package db_test

import (
	"testing"

	"github.com/shirtbrotherlabs/LatentTone/internal/db"
	"github.com/shirtbrotherlabs/LatentTone/internal/dbtest"
)

func TestGetUsageStats(t *testing.T) {
	d, _ := dbtest.Open(t)

	alice, err := d.CreateUser("alice", "hash")
	if err != nil {
		t.Fatal(err)
	}
	bob, err := d.CreateUser("bob", "hash")
	if err != nil {
		t.Fatal(err)
	}

	msA := int64(180_000)
	msB := int64(240_000)
	id1, err := d.UpsertTrack(db.TrackInput{
		Path: "A/Album/01.mp3", FileMtime: 1, FileSize: 10,
		Title: "Song One", Album: "Album", AlbumArtist: "Artist A",
		Artists: []string{"Artist A"}, Format: "mp3", DurationMS: &msA,
	})
	if err != nil {
		t.Fatal(err)
	}
	id2, err := d.UpsertTrack(db.TrackInput{
		Path: "A/Album/02.mp3", FileMtime: 1, FileSize: 11,
		Title: "Song Two", Album: "Album", AlbumArtist: "Artist A",
		Artists: []string{"Artist A"}, Format: "mp3", DurationMS: &msB,
	})
	if err != nil {
		t.Fatal(err)
	}
	id3, err := d.UpsertTrack(db.TrackInput{
		Path: "B/Other/01.mp3", FileMtime: 1, FileSize: 12,
		Title: "Other", Album: "Other Album", AlbumArtist: "Artist B",
		Artists: []string{"Artist B"}, Format: "mp3", DurationMS: &msA,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Alice: 3 plays of track 1 (no listened_ms → estimate duration), 1 play of track 2 with listened_ms.
	for i := 0; i < 3; i++ {
		if _, err := d.InsertPlaybackEvent(alice.ID, id1, ""); err != nil {
			t.Fatal(err)
		}
	}
	ev, err := d.InsertPlaybackEvent(alice.ID, id2, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.FinishPlaybackEvent(ev, 90_000, true, false, nil); err != nil {
		t.Fatal(err)
	}

	// Bob: 2 plays of track 3, one skipped.
	for i := 0; i < 2; i++ {
		eid, err := d.InsertPlaybackEvent(bob.ID, id3, "")
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			sw := int64(5000)
			if err := d.FinishPlaybackEvent(eid, 5000, false, true, &sw); err != nil {
				t.Fatal(err)
			}
		}
	}

	stats, err := d.GetUsageStats(alice.ID)
	if err != nil {
		t.Fatal(err)
	}

	if stats.Me.Plays != 4 {
		t.Fatalf("me plays: got %d want 4", stats.Me.Plays)
	}
	if stats.Me.Tracks != 2 {
		t.Fatalf("me tracks: got %d want 2", stats.Me.Tracks)
	}
	// 3×180000 estimated + 90000 finished
	wantListen := int64(3*180_000 + 90_000)
	if stats.Me.ListenMSEstimated != wantListen {
		t.Fatalf("me listen_ms: got %d want %d", stats.Me.ListenMSEstimated, wantListen)
	}
	if len(stats.Me.TopTracks) < 1 || stats.Me.TopTracks[0].ID != id1 || stats.Me.TopTracks[0].Plays != 3 {
		t.Fatalf("me top track: %+v", stats.Me.TopTracks)
	}
	if len(stats.Me.TopArtists) < 1 || stats.Me.TopArtists[0].Name != "Artist A" {
		t.Fatalf("me top artists: %+v", stats.Me.TopArtists)
	}
	if len(stats.Me.ByHour) != 24 || len(stats.Me.ByWeekday) != 7 {
		t.Fatalf("me buckets hour=%d weekday=%d", len(stats.Me.ByHour), len(stats.Me.ByWeekday))
	}
	var hourSum int64
	for _, b := range stats.Me.ByHour {
		hourSum += b.Plays
	}
	if hourSum != 4 {
		t.Fatalf("me by_hour sum: got %d want 4", hourSum)
	}

	if stats.Library.Plays != 6 {
		t.Fatalf("library plays: got %d want 6", stats.Library.Plays)
	}
	if stats.Library.Tracks != 3 {
		t.Fatalf("library tracks: got %d want 3", stats.Library.Tracks)
	}
	if stats.Library.Skipped != 1 {
		t.Fatalf("library skipped: got %d want 1", stats.Library.Skipped)
	}
	if len(stats.Library.RecentTracks) != 3 {
		t.Fatalf("library recent: got %d want 3", len(stats.Library.RecentTracks))
	}
}
