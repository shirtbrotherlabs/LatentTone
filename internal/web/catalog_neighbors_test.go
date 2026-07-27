// Copyright (C) 2026 martinsah
// SPDX-License-Identifier: GPL-3.0-only
// Author: martinsah
// Date: 2026-07-21

package web_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/shirtbrotherlabs/LatentTone/internal/config"
	"github.com/shirtbrotherlabs/LatentTone/internal/db"
	"github.com/shirtbrotherlabs/LatentTone/internal/dbtest"
	"github.com/shirtbrotherlabs/LatentTone/internal/meta"
	"github.com/shirtbrotherlabs/LatentTone/internal/web"
)

func setupNeighborsAPI(t *testing.T) (http.Handler, *db.DB) {
	t.Helper()
	dir := t.TempDir()
	catalog, dsn := dbtest.Open(t)
	cfg := &config.Config{
		LibraryRoot: dir,
		DatabaseDSN: dsn,
		ListenAddr:  ":0",
		AuthMode:    "authenticated",
		HLSRoot:     filepath.Join(dir, "hls"),
	}
	mcfg := &meta.Config{LibraryRoot: dir, DatabaseDSN: cfg.DatabaseDSN}
	srv, err := web.New(cfg, mcfg, catalog, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return srv.Handler(), catalog
}

func TestCatalogTrackNeighborsMissingTrack(t *testing.T) {
	h, _ := setupNeighborsAPI(t)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/catalog/tracks/99999/neighbors", nil)
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("status %d body %s", rr.Code, rr.Body.String())
	}
}

func TestCatalogTrackNeighborsNoVector(t *testing.T) {
	h, catalog := setupNeighborsAPI(t)
	id, err := catalog.UpsertTrack(db.TrackInput{
		Path: "x/no-vec.mp3", Title: "Bare", Album: "A", AlbumArtist: "Art",
		Artists: []string{"Art"}, Format: "mp3", FileMtime: 1, FileSize: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/catalog/tracks/"+strconv.FormatInt(id, 10)+"/neighbors", nil)
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rr.Code, rr.Body.String())
	}
	var body struct {
		SeedID    int64            `json:"seed_id"`
		Neighbors []map[string]any `json:"neighbors"`
		Reason    string           `json:"reason"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.SeedID != id {
		t.Fatalf("seed_id %d want %d", body.SeedID, id)
	}
	if len(body.Neighbors) != 0 {
		t.Fatalf("want empty neighbors, got %#v", body.Neighbors)
	}
	if body.Reason == "" {
		t.Fatal("expected reason when embedding missing")
	}
}

func TestCatalogTrackNeighborsWithEmbeddings(t *testing.T) {
	h, catalog := setupNeighborsAPI(t)
	mk := func(path, title string, vec []float32) int64 {
		t.Helper()
		id, err := catalog.UpsertTrack(db.TrackInput{
			Path: path, Title: title, Album: "A", AlbumArtist: "Art",
			Artists: []string{"Art"}, Format: "mp3", FileMtime: 1, FileSize: 10,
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
	seed := mk("n/seed.mp3", "Seed", []float32{1, 0, 0})
	near := mk("n/near.mp3", "Near", []float32{0.99, 0.1, 0})
	_ = mk("n/far.mp3", "Far", []float32{0, 1, 0})

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/catalog/tracks/"+strconv.FormatInt(seed, 10)+"/neighbors?k=4", nil)
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rr.Code, rr.Body.String())
	}
	var body struct {
		SeedID    int64 `json:"seed_id"`
		Neighbors []struct {
			ID    int64   `json:"id"`
			Title string  `json:"title"`
			Score float64 `json:"score"`
		} `json:"neighbors"`
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Reason != "" {
		t.Fatalf("unexpected reason %q", body.Reason)
	}
	if body.SeedID != seed || len(body.Neighbors) == 0 {
		t.Fatalf("unexpected response %#v", body)
	}
	if body.Neighbors[0].ID != near {
		t.Fatalf("top neighbor want Near id=%d got %#v", near, body.Neighbors)
	}
	if body.Neighbors[0].Score <= 0 {
		t.Fatalf("expected positive score, got %v", body.Neighbors[0].Score)
	}
}
