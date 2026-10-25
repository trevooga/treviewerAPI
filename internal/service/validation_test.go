package service

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateUsername(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"  Alice_01 ", "alice_01", false},
		{"ab", "", true},
		{"имя", "", true},
		{strings.Repeat("a", 33), "", true},
	}

	for _, tc := range cases {
		got, err := validateUsername(tc.in)
		if (err != nil) != tc.wantErr {
			t.Fatalf("validateUsername(%q) err = %v, wantErr %v", tc.in, err, tc.wantErr)
		}
		if err != nil && !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("validateUsername(%q) err = %v, want ErrInvalidInput", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("validateUsername(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestValidateDisplayName(t *testing.T) {
	if got, err := validateDisplayName("  Макс  "); err != nil || got != "Макс" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := validateDisplayName("   "); err == nil {
		t.Fatal("expected error for empty name")
	}
	if _, err := validateDisplayName(strings.Repeat("я", maxDisplayNameLen+1)); err == nil {
		t.Fatal("expected error for long name")
	}
}

func TestValidatePassword(t *testing.T) {
	if err := validatePassword("short"); err == nil {
		t.Fatal("expected error for short password")
	}
	if err := validatePassword(strings.Repeat("a", maxPasswordBytes+1)); err == nil {
		t.Fatal("expected error for long password")
	}
	if err := validatePassword("correct horse"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateComment(t *testing.T) {
	if got, err := validateComment("  отличный фильм "); err != nil || got != "отличный фильм" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := validateComment(""); err == nil {
		t.Fatal("expected error for empty comment")
	}
	if _, err := validateComment(strings.Repeat("ё", maxCommentLen)); err != nil {
		t.Fatalf("comment of max length must pass: %v", err)
	}
	if _, err := validateComment(strings.Repeat("ё", maxCommentLen+1)); err == nil {
		t.Fatal("expected error for long comment")
	}
}

func TestValidateProfilePic(t *testing.T) {
	if _, err := validateProfilePic(" "); err == nil {
		t.Fatal("expected error for empty path")
	}
	if got, err := validateProfilePic(" /pics/1.png "); err != nil || got != "/pics/1.png" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestValidateMark(t *testing.T) {
	for _, m := range []int{0, 11, -1} {
		if err := validateMark(m); err == nil {
			t.Fatalf("mark %d must be rejected", m)
		}
	}
	for _, m := range []int{1, 5, 10} {
		if err := validateMark(m); err != nil {
			t.Fatalf("mark %d must pass: %v", m, err)
		}
	}
}

func TestValidateIDs(t *testing.T) {
	if err := validateIDs(1, 2, 3); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := validateIDs(1, 0); err == nil {
		t.Fatal("expected error for zero id")
	}
}

func TestNormalizePage(t *testing.T) {
	cases := []struct{ limit, offset, wantLimit, wantOffset int }{
		{0, -5, defaultLimit, 0},
		{maxLimit + 1, 10, maxLimit, 10},
		{15, 30, 15, 30},
	}
	for _, tc := range cases {
		l, o := normalizePage(tc.limit, tc.offset)
		if l != tc.wantLimit || o != tc.wantOffset {
			t.Fatalf("normalizePage(%d, %d) = %d, %d", tc.limit, tc.offset, l, o)
		}
	}
}
