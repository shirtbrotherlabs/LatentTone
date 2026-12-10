// Copyright (C) 2026 martinsah
// SPDX-License-Identifier: GPL-3.0-only
// Author: martinsah
// Date: 2026-12-10

package scan

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/bogem/id3v2/v2"
)

// writeMP3WithArt writes a tag-only MP3 carrying one front-cover APIC frame.
func writeMP3WithArt(t *testing.T, path string, art []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	tag, err := id3v2.Open(path, id3v2.Options{Parse: false})
	if err != nil {
		t.Fatal(err)
	}
	defer tag.Close()
	tag.AddAttachedPicture(id3v2.PictureFrame{
		Encoding:    id3v2.EncodingUTF8,
		MimeType:    "image/jpeg",
		PictureType: id3v2.PTFrontCover,
		Picture:     art,
	})
	if err := tag.Save(); err != nil {
		t.Fatal(err)
	}
}

func TestAlbumCoverKey(t *testing.T) {
	cases := []struct {
		albumArtist string
		artists     []string
		album       string
		want        string
	}{
		{"The Beatles", nil, "Help!", "the beatles\x00help!"},
		{"", []string{"The Beatles", "Billy Preston"}, "Let It Be", "the beatles\x00let it be"},
		{"  THE BEATLES ", nil, " help! ", "the beatles\x00help!"},
		{"The Beatles", nil, "", ""},
	}
	for _, c := range cases {
		if got := AlbumCoverKey(c.albumArtist, c.artists, c.album); got != c.want {
			t.Errorf("AlbumCoverKey(%q,%q,%q)=%q want %q", c.albumArtist, c.artists, c.album, got, c.want)
		}
	}
}

// A folder holding loose tracks from several albums must yield one cached
// cover per album, not reuse whichever track was extracted first.
func TestEnsureEmbeddedCoverSharedFolderPerAlbum(t *testing.T) {
	lib := t.TempDir()
	cache := t.TempDir()
	dir := filepath.Join(lib, "The Beatles")

	helpArt := []byte("\xff\xd8help-cover")
	whiteArt := []byte("\xff\xd8white-album-cover")
	help1 := filepath.Join(dir, "01-help.mp3")
	help2 := filepath.Join(dir, "02-the_night_before.mp3")
	white := filepath.Join(dir, "101-back_in_the_ussr.mp3")
	writeMP3WithArt(t, help1, helpArt)
	writeMP3WithArt(t, help2, []byte("\xff\xd8help-cover-variant"))
	writeMP3WithArt(t, white, whiteArt)

	helpKey := AlbumCoverKey("The Beatles", nil, "Help!")
	whiteKey := AlbumCoverKey("The Beatles", nil, "The Beatles")

	gotHelp := EnsureEmbeddedCover(help1, dir, lib, cache, helpKey)
	gotWhite := EnsureEmbeddedCover(white, dir, lib, cache, whiteKey)
	if gotHelp == "" || gotWhite == "" {
		t.Fatalf("expected covers, got help=%q white=%q", gotHelp, gotWhite)
	}
	if gotHelp == gotWhite {
		t.Fatalf("albums in a shared folder share cover path %q", gotHelp)
	}
	for rel, want := range map[string][]byte{gotHelp: helpArt, gotWhite: whiteArt} {
		if filepath.Dir(filepath.FromSlash(rel)) != "The Beatles" {
			t.Errorf("cover %q not under the album folder", rel)
		}
		data, err := os.ReadFile(filepath.Join(cache, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data, want) {
			t.Errorf("cover %q has %q want %q", rel, data, want)
		}
	}

	// Later tracks of the same album reuse the first extraction.
	if again := EnsureEmbeddedCover(help2, dir, lib, cache, helpKey); again != gotHelp {
		t.Fatalf("same album got %q want reuse of %q", again, gotHelp)
	}

	// No album tag: one cover for the whole folder (legacy layout).
	if legacy := EnsureEmbeddedCover(help1, dir, lib, cache, ""); legacy != "The Beatles/cover.jpg" {
		t.Fatalf("empty key cover %q", legacy)
	}
}

func TestEnsureEmbeddedCoverNoArt(t *testing.T) {
	lib := t.TempDir()
	dir := filepath.Join(lib, "A")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "x.mp3")
	if err := os.WriteFile(p, []byte("not really audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := EnsureEmbeddedCover(p, dir, lib, t.TempDir(), "a\x00b"); got != "" {
		t.Fatalf("want no cover, got %q", got)
	}
}
