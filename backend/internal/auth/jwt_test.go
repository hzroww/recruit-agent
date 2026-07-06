package auth

import "testing"

func TestHashAndCheckPassword(t *testing.T) {
	hash, err := HashPassword("my-secret")
	if err != nil {
		t.Fatal(err)
	}
	if hash == "my-secret" {
		t.Fatal("password was not hashed")
	}
	if !CheckPassword(hash, "my-secret") {
		t.Fatal("CheckPassword should return true for correct password")
	}
	if CheckPassword(hash, "wrong") {
		t.Fatal("CheckPassword should return false for wrong password")
	}
}

func TestGenerateAndParseToken(t *testing.T) {
	token, err := GenerateToken(42)
	if err != nil {
		t.Fatal(err)
	}
	userID, err := ParseToken(token)
	if err != nil {
		t.Fatal(err)
	}
	if userID != 42 {
		t.Fatalf("expected userID 42, got %d", userID)
	}
}

func TestParseToken_Invalid(t *testing.T) {
	_, err := ParseToken("not.a.token")
	if err == nil {
		t.Fatal("expected error for invalid token")
	}
}
