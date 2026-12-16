// Copyright (C) 2026 martinsah
// SPDX-License-Identifier: GPL-3.0-only
// Author: martinsah
// Date: 2026-07-28

package session_test

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shirtbrotherlabs/LatentTone/internal/affinity"
	"github.com/shirtbrotherlabs/LatentTone/internal/db"
	"github.com/shirtbrotherlabs/LatentTone/internal/dbtest"
	"github.com/shirtbrotherlabs/LatentTone/internal/session"
)

func TestAddSeedGrowsListAndRejects(t *testing.T) {
	catalog, _ := dbtest.Open(t)
	u, err := catalog.CreateUser("multiseed", "hash")
	if err != nil {
		t.Fatal(err)
	}
	mk := func(path, title string, vec []float32) int64 {
		t.Helper()
		id, err := catalog.UpsertTrack(db.TrackInput{
			Path: path, Title: title, Album: "A", AlbumArtist: "Art",
			Artists: []string{"Art"}, Format: "flac",
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := catalog.EnsureVectorRows("test", `{}`); err != nil {
			t.Fatal(err)
		}
		if err := catalog.MarkVectorReady(id, "test", `{}`, vec, 1, ""); err != nil {
			t.Fatal(err)
		}
		return id
	}
	seed1 := mk("a/s1.flac", "S1", []float32{1, 0, 0})
	seed2 := mk("a/s2.flac", "S2", []float32{0, 1, 0})
	noVec, err := catalog.UpsertTrack(db.TrackInput{
		Path: "a/novec.flac", Title: "NoVec", Album: "A", AlbumArtist: "Art",
		Artists: []string{"Art"}, Format: "flac",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Disable query jitter so VectorNeighbors is reached only via the multi-seed
	// centroid path (single-seed jitter would otherwise call it at Create time
	// with a perturbed seed1 vector).
	prefs := db.DefaultRadioPrefs(u.ID)
	prefs.QueryJitter = false
	if _, err := catalog.UpsertRadioPrefs(prefs); err != nil {
		t.Fatal(err)
	}

	w := session.NewWorker(catalog, nil, 8, 4)
	// Refill runs on a background goroutine; hand queries back to the test
	// goroutine rather than calling t.Fatal from there.
	queries := make(chan []float32, 16)
	w.VectorNeighbors = func(ctx context.Context, query []float32, excludeTrackID int64, k int) ([]affinity.Neighbor, error) {
		select {
		case queries <- append([]float32(nil), query...):
		default:
		}
		return []affinity.Neighbor{{TrackID: seed2, Score: 0.5}}, nil
	}
	w.Neighbors = func(ctx context.Context, seedTrackID int64, k int) ([]affinity.Neighbor, error) {
		return nil, errors.New("single-seed path: no neighbors in test")
	}

	live, err := w.Create(context.Background(), u.ID, seed1)
	if err != nil {
		t.Fatal(err)
	}
	st := w.ToStatus(live)
	if len(st.SeedTrackIDs) != 1 || st.SeedTrackIDs[0] != seed1 {
		t.Fatalf("seeds %#v", st.SeedTrackIDs)
	}

	if err := w.AddSeed(context.Background(), live, seed2); err != nil {
		t.Fatal(err)
	}
	st = w.ToStatus(live)
	if len(st.SeedTrackIDs) != 2 {
		t.Fatalf("want 2 seeds, got %#v", st.SeedTrackIDs)
	}
	if st.SeedTrackID != seed1 {
		t.Fatalf("primary seed %d want %d", st.SeedTrackID, seed1)
	}

	// The async refill after AddSeed must query from the centroid of
	// (1,0,0) and (0,1,0), i.e. the normalized diagonal.
	select {
	case q := <-queries:
		if len(q) != 3 {
			t.Fatalf("query dim %d", len(q))
		}
		if q[0] <= 0 || q[1] <= 0 || q[2] != 0 {
			t.Fatalf("expected diagonal centroid, got %#v", q)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("expected VectorNeighbors centroid refill after AddSeed")
	}
	if live2, err := w.Get(live.ID, u.ID); err != nil || live2 == nil {
		t.Fatalf("get after AddSeed: %v", err)
	}

	if err := w.AddSeed(context.Background(), live, seed2); !errors.Is(err, session.ErrSeedDuplicate) {
		t.Fatalf("duplicate: %v", err)
	}
	if err := w.AddSeed(context.Background(), live, noVec); !errors.Is(err, session.ErrSeedNoEmbedding) {
		t.Fatalf("no embedding: %v", err)
	}

	// Cap at 8.
	for i := 0; i < session.MaxSessionSeeds-2; i++ {
		id := mk(
			fmt.Sprintf("a/extra-%d.flac", i),
			fmt.Sprintf("E%d", i),
			[]float32{float32(i + 1), 1, 0},
		)
		if err := w.AddSeed(context.Background(), live, id); err != nil {
			t.Fatalf("extra %d: %v", i, err)
		}
	}
	extra := mk("a/ninth.flac", "Ninth", []float32{0, 0, 1})
	if err := w.AddSeed(context.Background(), live, extra); !errors.Is(err, session.ErrSeedCap) {
		t.Fatalf("cap: %v seeds=%v", err, w.ToStatus(live).SeedTrackIDs)
	}

	album, err := w.CreateAlbum(context.Background(), u.ID, []int64{seed1, seed2}, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.AddSeed(context.Background(), album, seed2); !errors.Is(err, session.ErrNotRadio) {
		t.Fatalf("album: %v", err)
	}
}

func TestMultiSeedRefillUsesCentroid(t *testing.T) {
	catalog, _ := dbtest.Open(t)
	u, err := catalog.CreateUser("centroid", "hash")
	if err != nil {
		t.Fatal(err)
	}
	mk := func(path string, vec []float32) int64 {
		t.Helper()
		id, err := catalog.UpsertTrack(db.TrackInput{
			Path: path, Title: path, Album: "A", AlbumArtist: "Art",
			Artists: []string{"Art"}, Format: "flac",
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := catalog.EnsureVectorRows("test", `{}`); err != nil {
			t.Fatal(err)
		}
		if err := catalog.MarkVectorReady(id, "test", `{}`, vec, 1, ""); err != nil {
			t.Fatal(err)
		}
		return id
	}
	s1 := mk("c/1.flac", []float32{1, 0})
	s2 := mk("c/2.flac", []float32{0, 1})
	near := mk("c/near.flac", []float32{0.7, 0.7})

	// Jitter off: VectorNeighbors is then reachable only via the centroid path.
	prefs := db.DefaultRadioPrefs(u.ID)
	prefs.QueryJitter = false
	if _, err := catalog.UpsertRadioPrefs(prefs); err != nil {
		t.Fatal(err)
	}

	w := session.NewWorker(catalog, nil, 8, 4)
	var vectorCalls atomic.Int32
	w.VectorNeighbors = func(ctx context.Context, query []float32, excludeTrackID int64, k int) ([]affinity.Neighbor, error) {
		vectorCalls.Add(1)
		return []affinity.Neighbor{{TrackID: near, Score: 0.99}}, nil
	}
	w.Neighbors = func(ctx context.Context, seedTrackID int64, k int) ([]affinity.Neighbor, error) {
		return nil, errors.New("single-seed path: no neighbors in test")
	}

	live, err := w.Create(context.Background(), u.ID, s1)
	if err != nil {
		t.Fatal(err)
	}
	if n := vectorCalls.Load(); n != 0 {
		t.Fatalf("single-seed create should not use VectorNeighbors with jitter off, got %d calls", n)
	}
	if err := w.AddSeed(context.Background(), live, s2); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && vectorCalls.Load() == 0 {
		time.Sleep(20 * time.Millisecond)
	}
	if vectorCalls.Load() == 0 {
		t.Fatal("expected VectorNeighbors centroid refill after AddSeed")
	}
}
