package main

import "testing"

func TestPasswordHashAndCheck(t *testing.T) {
	hash, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword("correct horse battery", hash) {
		t.Fatal("correct password should verify")
	}
	if CheckPassword("wrong password", hash) {
		t.Fatal("wrong password must not verify")
	}
	hash2, _ := HashPassword("correct horse battery")
	if hash == hash2 {
		t.Fatal("same password must produce different hashes (random salt)")
	}
}
