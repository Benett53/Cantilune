package main

import (
	"math/rand"
	"strings"
	"testing"
	"time"
)

// Straightforward versions of matchGenre and containsGenre that compare every
// possible word sequence. The optimized versions must give the same results.
func matchGenreReference(name, wanted string) genreQuality {
	nw := normalizeGenre(wanted)
	words := genreWords(name)
	if nw == "" || len(words) == 0 {
		return noMatch
	}
	if joinGenreWords(words) == nw {
		return exactGenre
	}
	for k := 1; k < len(words); k++ {
		if len(strings.Join(words[:k], "")) >= 2 && joinGenreWords(words[k:]) == nw {
			return subGenre
		}
	}
	return noMatch
}

func containsGenreReference(name, excluded string) bool {
	nx := normalizeGenre(excluded)
	words := genreWords(name)
	if nx == "" {
		return false
	}
	for i := range words {
		for j := i + 1; j <= len(words); j++ {
			if joinGenreWords(words[i:j]) == nx {
				return true
			}
		}
	}
	return false
}

func TestGenreMatchingEqualsReference(t *testing.T) {
	// Short words, spelling variants and aliases, so that random names match often.
	parts := []string{"a", "k", "n", "b", "d", "r", "&", "pop", "rock", "hip", "hop", "rap", "lo", "fi", "drum", "bass",
		"dnb", "rnb", "electronica", "electronic", "world", "music", "klassik", "classical", "film", "musik", "filmmusik", "soundtracks", "soundtrack", "é"}
	rng := rand.New(rand.NewSource(1))
	name := func(maxWords int) string {
		words := make([]string, 1+rng.Intn(maxWords))
		for i := range words {
			words[i] = parts[rng.Intn(len(parts))]
		}
		return strings.Join(words, []string{" ", "-", ""}[rng.Intn(3)])
	}
	matches, contained := 0, 0
	for i := 0; i < 200000; i++ {
		n, w := name(6), name(3)
		want := matchGenreReference(n, w)
		if got := matchGenre(n, w); got != want {
			t.Fatalf("matchGenre(%q, %q) = %d, want %d", n, w, got, want)
		}
		if want == subGenre {
			matches++
		}
		in := containsGenreReference(n, w)
		if got := containsGenre(n, w); got != in {
			t.Fatalf("containsGenre(%q, %q) = %v, want %v", n, w, got, in)
		}
		if in {
			contained++
		}
	}
	if matches < 1000 || contained < 1000 {
		t.Errorf("too few matches to be meaningful: %d sub-genres, %d contained", matches, contained)
	}
}

// A broken tag with a very long text must not stall a run. Comparing every word
// sequence would take minutes here.
func TestVeryLongGenreNames(t *testing.T) {
	long := strings.Repeat("a ", 20000)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if matchGenre(long+"Rock", "Rock") != subGenre || matchGenre(long, "Rock") != noMatch {
			t.Error("wrong match for a long name")
		}
		if !containsGenre(long+"Rock "+long, "Rock") || containsGenre(long, "Rock") {
			t.Error("wrong result for an excluded genre in a long name")
		}
		// both names long
		if matchGenre(long+"b", long+"c") != noMatch || containsGenre(long+"b", long+"c") {
			t.Error("different long names match")
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("matching a long genre name takes too long")
	}
}
