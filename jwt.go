package main

// A small JWT (HS256) implementation using only the standard library.

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const jwtIssuer = "todoapi"

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrExpiredToken = errors.New("token expired")
)

// URL-safe base64 without "=" padding: the encoding JWT uses.
var b64 = base64.RawURLEncoding

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

// Claims is the payload: facts about the token.
type Claims struct {
	Subject   int64  `json:"sub"` // who the token is about (user id)
	Issuer    string `json:"iss"` // who created it
	IssuedAt  int64  `json:"iat"` // unix seconds
	ExpiresAt int64  `json:"exp"` // unix seconds
}

func hmacSHA256(secret []byte, data string) []byte {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(data))
	return m.Sum(nil)
}

// SignToken builds   header.payload.signature
func SignToken(secret []byte, userID int64, ttl time.Duration, now time.Time) (string, error) {
	header, err := json.Marshal(jwtHeader{Alg: "HS256", Typ: "JWT"})
	if err != nil {
		return "", err
	}
	payload, err := json.Marshal(Claims{
		Subject:   userID,
		Issuer:    jwtIssuer,
		IssuedAt:  now.Unix(),
		ExpiresAt: now.Add(ttl).Unix(),
	})
	if err != nil {
		return "", err
	}
	signingInput := b64.EncodeToString(header) + "." + b64.EncodeToString(payload)
	signature := b64.EncodeToString(hmacSHA256(secret, signingInput))
	return signingInput + "." + signature, nil
}

// VerifyToken checks the token and returns its claims if (and only if) it is trustworthy.
func VerifyToken(secret []byte, token string, now time.Time) (Claims, error) {
	var claims Claims

	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return claims, ErrInvalidToken
	}

	// 1. The header must say HS256. This blocks the "alg: none" attack.
	headerBytes, err := b64.DecodeString(parts[0])
	if err != nil {
		return claims, ErrInvalidToken
	}
	var header jwtHeader
	if err := json.Unmarshal(headerBytes, &header); err != nil || header.Alg != "HS256" {
		return claims, ErrInvalidToken
	}

	// 2. The signature must match. Recompute it ourselves and compare in constant time.
	gotSig, err := b64.DecodeString(parts[2])
	if err != nil {
		return claims, ErrInvalidToken
	}
	wantSig := hmacSHA256(secret, parts[0]+"."+parts[1])
	if !hmac.Equal(gotSig, wantSig) {
		return claims, ErrInvalidToken
	}

	// 3. Only now is it safe to read the payload.
	payloadBytes, err := b64.DecodeString(parts[1])
	if err != nil {
		return claims, ErrInvalidToken
	}
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return Claims{}, ErrInvalidToken
	}

	// 4. Check the claims themselves.
	if claims.Issuer != jwtIssuer || claims.Subject <= 0 {
		return Claims{}, ErrInvalidToken
	}
	if now.Unix() >= claims.ExpiresAt {
		return Claims{}, ErrExpiredToken
	}
	return claims, nil
}
