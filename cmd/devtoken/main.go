// Command devtoken prints a signed access token for local development, so
// the API can be called without a real Supabase project. It signs with
// SUPABASE_JWT_SECRET, the same secret the API verifies with.
//
//	go run ./cmd/devtoken                # fixed demo user
//	go run ./cmd/devtoken -user <uuid>   # another user
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func main() {
	user := flag.String("user", "00000000-0000-0000-0000-000000000001", "user ID (UUID) to put in the token")
	ttl := flag.Duration("ttl", 24*time.Hour, "how long the token is valid")
	flag.Parse()

	secret := os.Getenv("SUPABASE_JWT_SECRET")
	if secret == "" {
		fail("SUPABASE_JWT_SECRET is not set")
	}
	if _, err := uuid.Parse(*user); err != nil {
		fail("-user must be a UUID")
	}

	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   *user,
		Audience:  jwt.ClaimStrings{"authenticated"},
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(*ttl)),
	}).SignedString([]byte(secret))
	if err != nil {
		fail(err.Error())
	}
	fmt.Println(token)
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "devtoken:", msg)
	os.Exit(1)
}
