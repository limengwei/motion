package main

import "testing"

func TestParseSeconds(t *testing.T) {
	if v, err := parseSeconds("3.024000"); err != nil || v != 3.024 {
		t.Fatalf("parse: %v %v", v, err)
	}
	if v, err := parseSeconds(" 1.5 \n"); err != nil || v != 1.5 {
		t.Fatalf("parse with space: %v %v", v, err)
	}
	if _, err := parseSeconds("bad"); err == nil {
		t.Fatal("accepted invalid duration")
	}
}
