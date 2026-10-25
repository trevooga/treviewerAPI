package handler

import "testing"

func TestParseMovieSort(t *testing.T) {
	cases := []struct {
		in        string
		wantField string
		wantType  int
		wantErr   bool
	}{
		{"", "", 0, false},
		{"rating_desc", "rating.kp", -1, false},
		{"rating_asc", "rating.kp", 1, false},
		{"year_desc", "year", -1, false},
		{"year_asc", "year", 1, false},
		{"votes_desc", "votes.kp", -1, false},
		{"name", "", 0, true},
	}

	for _, tc := range cases {
		field, typ, err := parseMovieSort(tc.in)
		if (err != nil) != tc.wantErr {
			t.Fatalf("parseMovieSort(%q) err = %v", tc.in, err)
		}
		if field != tc.wantField || int(typ) != tc.wantType {
			t.Fatalf("parseMovieSort(%q) = %q, %d", tc.in, field, typ)
		}
	}
}

func TestIsValidMovieType(t *testing.T) {
	for _, v := range []string{"movie", "tv-series", "cartoon", "animated-series", "anime"} {
		if !isValidMovieType(v) {
			t.Fatalf("%q must be valid", v)
		}
	}
	if isValidMovieType("podcast") {
		t.Fatal("podcast must be invalid")
	}
}

func TestParsePositiveInt(t *testing.T) {
	if v, err := parsePositiveInt("", 7); err != nil || v != 7 {
		t.Fatalf("default: %d, %v", v, err)
	}
	if v, err := parsePositiveInt("3", 7); err != nil || v != 3 {
		t.Fatalf("value: %d, %v", v, err)
	}
	for _, bad := range []string{"abc", "0", "-1"} {
		if _, err := parsePositiveInt(bad, 7); err == nil {
			t.Fatalf("%q must be rejected", bad)
		}
	}
}
