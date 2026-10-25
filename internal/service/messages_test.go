package service

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"cinema-api/internal/repository"
)

func b64(n int) string {
	return base64.StdEncoding.EncodeToString(make([]byte, n))
}

func TestValidateCiphertext(t *testing.T) {
	if err := validateCiphertext(b64(64), b64(12)); err != nil {
		t.Fatalf("valid payload rejected: %v", err)
	}
	cases := []struct{ ct, iv string }{
		{"not base64!", b64(12)},
		{b64(16), b64(12)},
		{b64(maxCiphertextBytes + 1), b64(12)},
		{b64(64), b64(16)},
		{b64(64), ""},
	}
	for _, tc := range cases {
		if err := validateCiphertext(tc.ct, tc.iv); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("ct=%d iv=%q must be rejected, got %v", len(tc.ct), tc.iv, err)
		}
	}
}

func TestValidateKeyBundle(t *testing.T) {
	good := repository.KeyBundle{
		PublicKey: b64(65), WrappedKey: b64(200), Salt: b64(16), IV: b64(12), Iterations: 600_000,
	}
	if err := validateKeyBundle(good); err != nil {
		t.Fatalf("valid bundle rejected: %v", err)
	}

	weak := good
	weak.Iterations = 1000
	if err := validateKeyBundle(weak); err == nil {
		t.Fatal("weak KDF iterations must be rejected")
	}

	huge := good
	huge.PublicKey = strings.Repeat("A", maxPublicKeyLen+4)
	if err := validateKeyBundle(huge); err == nil {
		t.Fatal("oversized public key must be rejected")
	}
}

func TestEscapeLike(t *testing.T) {
	if got := escapeLike(`50%_off\`); got != `50\%\_off\\` {
		t.Fatalf("escapeLike = %q", got)
	}
}
