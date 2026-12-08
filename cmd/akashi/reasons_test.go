package main

import (
	"slices"
	"testing"
)

func TestTopReasonsListsTheMostFrequentFirst(t *testing.T) {
	got := topReasons(map[string]int{"b": 2, "a": 2, "c": 5, "d": 1}, 3)
	want := []string{
		"incomplete: 5 event(s): c",
		"incomplete: 2 event(s): a",
		"incomplete: 2 event(s): b",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("topReasons = %q, want %q", got, want)
	}
}
