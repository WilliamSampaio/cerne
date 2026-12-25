package main

import (
	"reflect"
	"testing"
)

func TestPagingDefaultsBoundsAndContinuation(t *testing.T) {
	if _, err := parsePage(0, ""); err != nil {
		t.Fatal(err)
	}
	for _, limit := range []int{-1, 501} {
		if _, err := parsePage(limit, ""); err == nil {
			t.Errorf("limit %d accepted", limit)
		}
	}
	for _, token := range []string{"invalid", "@@"} {
		if _, err := parsePage(2, token); err == nil {
			t.Errorf("cursor %q accepted", token)
		}
	}
	p, err := parsePage(2, "")
	if err != nil {
		t.Fatal(err)
	}
	items, next := pageSlice([]string{"a", "b", "c"}, p)
	if !reflect.DeepEqual(items, []string{"a", "b"}) || next == "" {
		t.Fatalf("page = %v %q", items, next)
	}
	p, err = parsePage(2, next)
	if err != nil {
		t.Fatal(err)
	}
	items, next = pageSlice([]string{"a", "b", "c"}, p)
	if !reflect.DeepEqual(items, []string{"c"}) || next != "" {
		t.Fatalf("page 2 = %v %q", items, next)
	}
	empty, next := pageSlice([]string{}, p)
	if empty == nil || len(empty) != 0 || next != "" {
		t.Fatalf("empty = %v %q", empty, next)
	}
}
