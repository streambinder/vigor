package service

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
)

// ErrInvalidPassword reports a password outside the policy.
var ErrInvalidPassword = errors.New("invalid password")

const (
	passwordMinChars = 12
	passwordMaxChars = 128

	// Argon2id parameters at the OWASP minimum.
	argonMemoryKiB  = 19 * 1024
	argonIterations = 2
	argonLanes      = 1
	argonSaltBytes  = 16
	argonKeyBytes   = 32
)

// hashSlots bounds concurrent password hash work. Each Argon2id
// run allocates argonMemoryKiB, so the cap bounds total memory
// under a login flood.
var hashSlots = make(chan struct{}, 4)

// hashCompareCount counts comparisons for the enumeration tests.
// It never gates behavior.
var hashCompareCount atomic.Int64

func validatePassword(email, password string) error {
	n := utf8.RuneCountInString(password)
	if n < passwordMinChars || n > passwordMaxChars {
		return ErrInvalidPassword
	}
	local, _, _ := strings.Cut(email, "@")
	if local != "" && strings.EqualFold(password, local) {
		return ErrInvalidPassword
	}
	return nil
}

func hashPassword(password string) (string, error) {
	hashSlots <- struct{}{}
	defer func() { <-hashSlots }()

	salt := make([]byte, argonSaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, argonIterations, argonMemoryKiB, argonLanes, argonKeyBytes)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemoryKiB, argonIterations, argonLanes,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key)), nil
}

// verifyPassword checks a password against a stored hash. It
// reports whether the hash is a legacy bcrypt hash that a
// successful login must rewrite.
func verifyPassword(storedHash, password string) (ok bool, legacy bool) {
	hashCompareCount.Add(1)
	hashSlots <- struct{}{}
	defer func() { <-hashSlots }()

	if strings.HasPrefix(storedHash, "$argon2id$") {
		return verifyArgon2id(storedHash, password), false
	}
	if strings.HasPrefix(storedHash, "$2") {
		return bcrypt.CompareHashAndPassword([]byte(storedHash), []byte(password)) == nil, true
	}
	// An unrecognized hash shape still burns one comparison, so
	// timing does not separate it from a real check.
	_ = argon2.IDKey([]byte(password), make([]byte, argonSaltBytes),
		argonIterations, argonMemoryKiB, argonLanes, argonKeyBytes)
	return false, false
}

// dummyPasswordCompare burns one Argon2id comparison for login
// paths without a real hash, so timing stays uniform.
func dummyPasswordCompare(password string) {
	hashCompareCount.Add(1)
	hashSlots <- struct{}{}
	defer func() { <-hashSlots }()
	key := argon2.IDKey([]byte(password), make([]byte, argonSaltBytes),
		argonIterations, argonMemoryKiB, argonLanes, argonKeyBytes)
	_ = subtle.ConstantTimeCompare(key, make([]byte, argonKeyBytes))
}

func verifyArgon2id(storedHash, password string) bool {
	parts := strings.Split(storedHash, "$")
	// ["", "argon2id", "v=19", "m=...,t=...,p=...", salt, key]
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false
	}
	params := map[string]uint64{}
	for _, kv := range strings.Split(parts[3], ",") {
		k, v, found := strings.Cut(kv, "=")
		if !found {
			return false
		}
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil {
			return false
		}
		params[k] = n
	}
	memory, hasM := params["m"]
	iterations, hasT := params["t"]
	lanes, hasP := params["p"]
	if !hasM || !hasT || !hasP || memory == 0 || iterations == 0 || lanes == 0 || lanes > 255 {
		return false
	}
	// Bound stored parameters so a corrupt row cannot allocate
	// unbounded memory at login.
	if memory > 256*1024 || iterations > 10 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) == 0 || len(want) > 64 {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, uint32(iterations),
		uint32(memory), uint8(lanes), uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}
