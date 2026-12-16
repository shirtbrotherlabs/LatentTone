// Copyright (C) 2026 martinsah
// SPDX-License-Identifier: GPL-3.0-only
// Author: martinsah
// Date: 2026-12-15

package session_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/shirtbrotherlabs/LatentTone/internal/affinity"
	"github.com/shirtbrotherlabs/LatentTone/internal/db"
	"github.com/shirtbrotherlabs/LatentTone/internal/dbtest"
	"github.com/shirtbrotherlabs/LatentTone/internal/session"
)

type continueFixture struct {
	catalog *db.DB
	user    int64
	album   []int64 // album tracks in play order; the middle one has no vector
	others  []int64 // non-album tracks the fake ANN returns
	worker  *session.Worker
}

func newContinueFixture(t *testing.T) continueFixture {
	t.Helper()
	catalog, _ := dbtest.Open(t)
	u, err := catalog.CreateUser("albumcontinue", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.EnsureVectorRows("test", `{}`); err != nil {
		t.Fatal(err)
	}
	mk := func(album, title string, vec []float32) int64 {
		t.Helper()
		id, err := catalog.UpsertTrack(db.TrackInput{
			Path: album + "/" + title + ".flac", Title: title, Album: album,
			AlbumArtist: album + " Artist", Artists: []string{album + " Artist"}, Format: "flac",
		})
		if err != nil {
			t.Fatal(err)
		}
		if vec != nil {
			if _, err := catalog.EnsureVectorRows("test", `{}`); err != nil {
				t.Fatal(err)
			}
			if err := catalog.MarkVectorReady(id, "test", `{}`, vec, 1, ""); err != nil {
				t.Fatal(err)
			}
		}
		return id
	}
	f := continueFixture{catalog: catalog, user: u.ID}
	f.album = []int64{
		mk("Aja", "Black Cow", []float32{1, 0, 0}),
		mk("Aja", "Aja", nil),
		mk("Aja", "Deacon Blues", []float32{0, 1, 0}),
	}
	for _, title := range []string{"One", "Two", "Three", "Four", "Five"} {
		f.others = append(f.others, mk("Other", title, []float32{0, 0, 1}))
	}

	prefs := db.DefaultRadioPrefs(u.ID)
	prefs.QueryJitter = false
	prefs.RadioBridge = false
	if _, err := catalog.UpsertRadioPrefs(prefs); err != nil {
		t.Fatal(err)
	}

	f.worker = session.NewWorker(catalog, nil, 8, 4)
	f.worker.VectorNeighbors = func(ctx context.Context, query []float32, excludeTrackID int64, k int) ([]affinity.Neighbor, error) {
		out := make([]affinity.Neighbor, 0, len(f.others)+len(f.album))
		// Offer the album tracks too: radio must not replay them.
		for _, id := range append(append([]int64(nil), f.album...), f.others...) {
			out = append(out, affinity.Neighbor{TrackID: id, Score: 0.9})
		}
		return out, nil
	}
	f.worker.Neighbors = func(ctx context.Context, seedTrackID int64, k int) ([]affinity.Neighbor, error) {
		return f.worker.VectorNeighbors(ctx, nil, seedTrackID, k)
	}
	return f
}

// waitQueue polls until the session queue is non-empty (radio refill is async).
func waitQueue(t *testing.T, w *session.Worker, live *session.Live) session.StatusDTO {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		st := w.ToStatus(live)
		if len(st.Queue) > 0 {
			return st
		}
		if time.Now().After(deadline) {
			t.Fatalf("radio queue never filled: %#v", st)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestAlbumContinuesAsRadio(t *testing.T) {
	f := newContinueFixture(t)
	ctx := context.Background()
	live, err := f.worker.CreateAlbum(ctx, f.user, f.album, true)
	if err != nil {
		t.Fatal(err)
	}
	st := f.worker.ToStatus(live)
	if st.Kind != db.SessionKindAlbum || !st.ContinueRadio || len(st.Queue) != 2 {
		t.Fatalf("start: kind=%q continue=%v queue=%d", st.Kind, st.ContinueRadio, len(st.Queue))
	}

	if err := f.worker.Advance(ctx, live); err != nil {
		t.Fatal(err)
	}
	if st = f.worker.ToStatus(live); st.Kind != db.SessionKindAlbum {
		t.Fatalf("mid-album kind %q", st.Kind)
	}

	// Last album track starts → the session becomes radio seeded from the album
	// tracks that have vectors, and queues non-album tracks behind it.
	if err := f.worker.Advance(ctx, live); err != nil {
		t.Fatal(err)
	}
	st = waitQueue(t, f.worker, live)
	if st.NowPlaying == nil || st.NowPlaying.TrackID != f.album[2] {
		t.Fatalf("now playing %#v want last album track", st.NowPlaying)
	}
	if st.Kind != db.SessionKindRadio || st.ContinueRadio {
		t.Fatalf("after last track starts: kind=%q continue=%v", st.Kind, st.ContinueRadio)
	}
	if want := []int64{f.album[0], f.album[2]}; !slices.Equal(st.SeedTrackIDs, want) {
		t.Fatalf("seeds %v want %v", st.SeedTrackIDs, want)
	}
	for _, q := range st.Queue {
		if slices.Contains(f.album, q.TrackID) {
			t.Fatalf("radio queued album track %d: %#v", q.TrackID, st.Queue)
		}
	}

	row, err := f.catalog.GetListeningSession(live.ID)
	if err != nil || row == nil {
		t.Fatalf("row %v %v", row, err)
	}
	if row.Kind != db.SessionKindRadio || row.ContinueRadio {
		t.Fatalf("persisted kind=%q continue=%v", row.Kind, row.ContinueRadio)
	}

	// Album over: playback continues into the station.
	if err := f.worker.Advance(ctx, live); err != nil {
		t.Fatal(err)
	}
	st = f.worker.ToStatus(live)
	if st.Status != db.SessionStatusPlaying || st.NowPlaying == nil || !slices.Contains(f.others, st.NowPlaying.TrackID) {
		t.Fatalf("after album: status=%s now=%#v", st.Status, st.NowPlaying)
	}
}

func TestAlbumWithoutContinueStops(t *testing.T) {
	f := newContinueFixture(t)
	ctx := context.Background()
	live, err := f.worker.CreateAlbum(ctx, f.user, f.album, false)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		_ = f.worker.Advance(ctx, live)
	}
	st := f.worker.ToStatus(live)
	if st.Status != db.SessionStatusStopped || st.Kind != db.SessionKindAlbum {
		t.Fatalf("want stopped album, got status=%s kind=%q", st.Status, st.Kind)
	}
}

func TestSingleTrackAlbumContinuesImmediately(t *testing.T) {
	f := newContinueFixture(t)
	live, err := f.worker.CreateAlbum(context.Background(), f.user, f.album[:1], true)
	if err != nil {
		t.Fatal(err)
	}
	st := f.worker.ToStatus(live)
	if st.Kind != db.SessionKindRadio || len(st.Queue) == 0 {
		t.Fatalf("one-track album should start as radio with a queue: kind=%q queue=%d", st.Kind, len(st.Queue))
	}
	if !slices.Equal(st.SeedTrackIDs, f.album[:1]) {
		t.Fatalf("seeds %v", st.SeedTrackIDs)
	}
}

func TestRadioPrefsAlbumContinueRoundTrip(t *testing.T) {
	catalog, _ := dbtest.Open(t)
	u, err := catalog.CreateUser("prefsticky", "hash")
	if err != nil {
		t.Fatal(err)
	}
	p, err := catalog.GetRadioPrefs(u.ID)
	if err != nil || p.AlbumContinueRadio {
		t.Fatalf("default should be off: %+v %v", p, err)
	}
	p.AlbumContinueRadio = true
	if p, err = catalog.UpsertRadioPrefs(p); err != nil || !p.AlbumContinueRadio {
		t.Fatalf("upsert: %+v %v", p, err)
	}
	if p, err = catalog.GetRadioPrefs(u.ID); err != nil || !p.AlbumContinueRadio {
		t.Fatalf("reload: %+v %v", p, err)
	}
}
