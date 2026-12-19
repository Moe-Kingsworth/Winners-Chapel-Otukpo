package auth

import "testing"

func TestHashAndCheckPassword(t *testing.T) {
	if _, err := HashPassword("short"); err == nil {
		t.Fatal("expected short password to be rejected")
	}
	hash, err := HashPassword("correct-horse-battery")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	if hash == "correct-horse-battery" {
		t.Fatal("password hash must not equal plaintext")
	}
	if !CheckPassword(hash, "correct-horse-battery") {
		t.Fatal("expected password to verify")
	}
	if CheckPassword(hash, "wrong-password") {
		t.Fatal("wrong password must not verify")
	}
}

func TestTokensAndHashes(t *testing.T) {
	a, err := NewToken(32)
	if err != nil {
		t.Fatalf("new token: %v", err)
	}
	b, err := NewToken(32)
	if err != nil {
		t.Fatalf("new token: %v", err)
	}
	if a == b || len(a) < 32 {
		t.Fatalf("tokens should be long and unique: %q %q", a, b)
	}
	if HashToken(a) != HashToken(a) || len(HashToken(a)) != 64 {
		t.Fatal("session token hash should be deterministic sha256 hex")
	}
	if HashToken(a) == HashToken(b) {
		t.Fatal("different tokens should hash differently")
	}
	if !ConstantTimeEqual("abc", "abc") || ConstantTimeEqual("abc", "abd") || ConstantTimeEqual("abc", "abcd") {
		t.Fatal("constant time comparison failed")
	}
}

func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"Technical Unit – Media":        "technical-unit-media",
		"  Ushering Unit  ":             "ushering-unit",
		"Crowd Control Unit (CCU)":      "crowd-control-unit-ccu",
		"Winners' Satellite Fellowship": "winners-satellite-fellowship",
	}
	for input, want := range cases {
		if got := Slugify(input); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", input, got, want)
		}
	}
}
