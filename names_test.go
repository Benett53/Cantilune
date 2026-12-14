package main

import (
	"fmt"
	"testing"
	"time"
	"unicode"

	"cantilune/catalog"
)

// Updating from a version with the former default names must rename the
// existing playlists in place and keep their IDs, learned preferences and the
// prefix the user has saved.
func TestUpdateFromOldDefaultNames(t *testing.T) {
	cat := mustCatalog(t)
	cases := []struct {
		name        string
		prefix      *string // saved setting; nil = never saved
		language    string
		gym, waking string
	}{
		{"no saved prefix", nil, catalog.LanguageEnglish, "Gym Hardstyle", "Waking Up Upbeat"},
		{"saved former default", ptr("🎧"), catalog.LanguageEnglish, "🎧 Gym Hardstyle", "🎧 Waking Up Upbeat"},
		{"own prefix", ptr("[CL]"), catalog.LanguageEnglish, "[CL] Gym Hardstyle", "[CL] Waking Up Upbeat"},
		{"German", nil, catalog.LanguageGerman, "Gym Hardstyle", "Aufwachen Fröhlich"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeServer()
			f.addSongs("Hardstyle", 90, func(i int, s *song) { s.BPM = 150 })
			f.addSongs("Pop", 90, nil)
			yesterday := testNow.Add(-24 * time.Hour)
			old := func(id, name, comment string, songs ...string) *fakePlaylist {
				return &fakePlaylist{playlist: playlist{ID: id, Name: name, Owner: "admin", Comment: comment, Created: yesterday}, public: true, songIDs: songs}
			}
			f.playlists = []*fakePlaylist{
				old("gym", "🎧 Gym Hardstyle ⚡", "Created by Cantilune · Gym · Hardstyle ⚡ · Balanced · #cl:gym:00000001", "hardstyle-1", "hardstyle-9"),
				old("waking", "🎧 Waking Up Good Mood ☀️", "#cl:aufwachen:00000002", "pop-1"),
				old("archive", "🎧 Gym Hardstyle ⚡ (2026-09-13)", "Archived by Cantilune · #cla:gym:2026-09-13"),
				old("mine", "Gym Hardstyle", "my own list"),
			}
			useFake(t, f)
			// Yesterday's run generated songs 1 and 2; the user swapped 2 for 9.
			f.kv[generatedPrefix+"gym:admin"] = joinIDs([]string{playlistIDLine + "gym", "hardstyle-1", "hardstyle-2"})
			f.kv[feedbackPrefix+"gym:admin:hardstyle-3"] = []byte("-")

			cfg := onlyEnabled(cat, map[string]string{"gym": "Hardstyle ⚡", "aufwachen": "Good Mood ☀️"})
			cfg[catalog.KeyArchiveDays] = "7"
			cfg[catalog.KeyLanguage] = tc.language
			if tc.prefix != nil {
				cfg[catalog.KeyPrefix] = *tc.prefix
			}
			// The first start after an update runs in startup mode.
			if err := newGenerator(cat, loadSettings(mapConfig(cfg), cat), true).run(); err != nil {
				t.Fatal(err)
			}

			names := map[string]string{}
			archives := 0
			for _, p := range f.playlists {
				if _, _, ok := parseArchiveMarker(p.Comment); ok {
					archives++
					continue
				}
				names[p.ID] = p.Name
			}
			want := map[string]string{"gym": tc.gym, "waking": tc.waking, "mine": "Gym Hardstyle"}
			if fmt.Sprint(names) != fmt.Sprint(want) {
				t.Errorf("playlists = %v, want %v", names, want)
			}
			// The former archive plus one copy of the previous songs per playlist.
			if archives != 3 {
				t.Errorf("%d archives, want 3", archives)
			}
			for id, value := range map[string]string{"hardstyle-2": "-", "hardstyle-9": "+", "hardstyle-3": "-"} {
				if got := string(f.kv[feedbackPrefix+"gym:admin:"+id]); got != value {
					t.Errorf("feedback for %s = %q, want %q", id, got, value)
				}
			}
			for _, p := range f.playlists {
				if p.ID != "gym" {
					continue
				}
				for _, id := range p.songIDs {
					if id == "hardstyle-2" || id == "hardstyle-3" {
						t.Errorf("removed song %s was selected", id)
					}
				}
			}
		})
	}
}

func ptr(s string) *string { return &s }

// Default names carry no emoji, in either language.
func TestDefaultNamesHaveNoEmoji(t *testing.T) {
	cat := mustCatalog(t)
	for _, language := range catalog.Languages {
		for _, s := range cat.Situations {
			for _, p := range s.Presets {
				name := s.DisplayName(language) + " " + p.DisplayName(language)
				for _, r := range name {
					if unicode.Is(unicode.So, r) {
						t.Errorf("%s: emoji in %q", s.ID, name)
					}
				}
			}
		}
	}
}
