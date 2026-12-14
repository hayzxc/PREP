package password

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"

	"inventaris-kantor.local/internal/platform"
)

const (
	memoryKiB   uint32 = 64 * 1024
	iterations  uint32 = 3
	parallelism uint8  = 4
	saltLen            = 16
	keyLen      uint32 = 32

	MinLength = 8
	MaxLength = 128

	maxMemoryKiB   = 1024 * 1024
	maxIterations  = 16
	maxParallelism = 16
)

var ErrMalformedHash = errors.New("password: malformed hash")

func Hash(plain string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	key := argon2.IDKey([]byte(plain), salt, iterations, memoryKiB, parallelism, keyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, memoryKiB, iterations, parallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key)), nil
}

func Verify(plain, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, ErrMalformedHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, ErrMalformedHash
	}
	var memory, iters uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iters, &threads); err != nil {
		return false, ErrMalformedHash
	}
	if memory == 0 || memory > maxMemoryKiB || iters == 0 || iters > maxIterations || threads == 0 || threads > maxParallelism {
		return false, ErrMalformedHash
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < saltLen {
		return false, ErrMalformedHash
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) != int(keyLen) {
		return false, ErrMalformedHash
	}
	got := argon2.IDKey([]byte(plain), salt, iters, memory, threads, keyLen)
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

func Validate(plain string) error {
	n := utf8.RuneCountInString(plain)
	if n < MinLength {
		return platform.Validation(fmt.Sprintf("Password minimal %d karakter.", MinLength))
	}
	if n > MaxLength {
		return platform.Validation(fmt.Sprintf("Password maksimal %d karakter.", MaxLength))
	}
	return nil
}
