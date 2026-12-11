package main

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var testSecret = []byte("0123456789abcdef0123456789abcdef")

func TestJWTRoundTrip(t *testing.T) {
	now := time.Now()
	token, err := SignToken(testSecret, 42, time.Minute, now)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := VerifyToken(testSecret, token, now)
	if err != nil || claims.Subject != 42 {
		t.Fatalf("got %+v, %v", claims, err)
	}
}

func TestJWTExpired(t *testing.T) {
	now := time.Now()
	token, _ := SignToken(testSecret, 1, time.Minute, now)
	_, err := VerifyToken(testSecret, token, now.Add(2*time.Minute))
	if !errors.Is(err, ErrExpiredToken) {
		t.Fatalf("want ErrExpiredToken, got %v", err)
	}
}

func TestJWTTamperedPayload(t *testing.T) {
	now := time.Now()
	token, _ := SignToken(testSecret, 1, time.Minute, now)
	forged, _ := SignToken(testSecret, 999, time.Minute, now) // pretend to be user 999

	// original header + forged payload + original signature
	bad := strings.Split(token, ".")[0] + "." + strings.Split(forged, ".")[1] + "." + strings.Split(token, ".")[2]
	if _, err := VerifyToken(testSecret, bad, now); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("want ErrInvalidToken, got %v", err)
	}
}

func TestJWTWrongSecret(t *testing.T) {
	now := time.Now()
	token, _ := SignToken(testSecret, 1, time.Minute, now)
	if _, err := VerifyToken([]byte("a-completely-different-secret-key!!"), token, now); err == nil {
		t.Fatal("token signed with another secret must be rejected")
	}
}

func TestJWTAlgNone(t *testing.T) {
	now := time.Now()
	token, _ := SignToken(testSecret, 1, time.Minute, now)
	header := b64.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	none := header + "." + strings.Split(token, ".")[1] + "."
	if _, err := VerifyToken(testSecret, none, now); err == nil {
		t.Fatal("alg=none must be rejected")
	}
}
