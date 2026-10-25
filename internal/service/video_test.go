package service

import "testing"

func TestVideoServiceGetPlayerURL(t *testing.T) {
	cases := []struct {
		base string
		want string
	}{
		{"https://kinodivbox.github.io/iframe", "https://kinodivbox.github.io/iframe?id=258687"},
		{"https://kinodivbox.github.io/iframe/", "https://kinodivbox.github.io/iframe?id=258687"},
	}

	for _, tc := range cases {
		got := NewVideoService(tc.base).GetPlayerURL(258687)
		if got != tc.want {
			t.Fatalf("GetPlayerURL with base %q = %q, want %q", tc.base, got, tc.want)
		}
	}
}
