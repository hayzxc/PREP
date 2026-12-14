package password_test

import (
	"errors"
	"strings"
	"testing"

	"inventaris-kantor.local/internal/auth/password"
)

func TestHashAndVerify(t *testing.T) {
	encoded, err := password.Hash("rahasia-panjang")
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	if !strings.HasPrefix(encoded, "$argon2id$v=19$") || strings.Contains(encoded, "rahasia-panjang") {
		t.Fatalf("unexpected encoding %q", encoded)
	}
	other, err := password.Hash("rahasia-panjang")
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	if other == encoded {
		t.Fatal("hash is not salted")
	}
	ok, err := password.Verify("rahasia-panjang", encoded)
	if err != nil || !ok {
		t.Fatalf("Verify(correct) = %v, %v", ok, err)
	}
	ok, err = password.Verify("rahasia-lain", encoded)
	if err != nil || ok {
		t.Fatalf("Verify(wrong) = %v, %v", ok, err)
	}
}

func TestVerify_MalformedHash(t *testing.T) {
	for _, encoded := range []string{
		"",
		"!",
		"$argon2i$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaA",
		"$argon2id$v=19$m=99999999,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g",
		"$argon2id$v=19$m=65536,t=3,p=4$c2FsdA$aGFzaA",
	} {
		if _, err := password.Verify("x", encoded); !errors.Is(err, password.ErrMalformedHash) {
			t.Fatalf("Verify(%q) err = %v, want ErrMalformedHash", encoded, err)
		}
	}
}

func TestValidate(t *testing.T) {
	if err := password.Validate("1234567"); err == nil {
		t.Fatal("7 characters accepted")
	}
	if err := password.Validate(strings.Repeat("a", password.MaxLength+1)); err == nil {
		t.Fatal("too long accepted")
	}
	if err := password.Validate("12345678"); err != nil {
		t.Fatalf("8 characters rejected: %v", err)
	}
}
