// Package password provides argon2id hashing and verification for admin
// credentials. The encoded hash format is:
//
//	$argon2id$v=19$m=<memKiB>,t=<iterations>,p=<parallelism>$<saltB64>$<hashB64>
//
// Self-describing parameters let us re-tune the cost factors without
// schema migrations: an older hash will still verify, just slower than
// new ones, and the service can transparently re-hash on next successful
// login.
package password

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	saltBytes  = 16
	hashBytes  = 32
	version    = 0x13 // argon2id
	timeCost   = 2
	memKiB     = 64 * 1024 // 64 MiB
	threads    = 1
	encodedFmt = "$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s"
)

// ErrInvalidHash is returned by Verify when the stored value does not
// match the expected format. Callers should treat this identically to a
// failed verify (do not leak the distinction).
var ErrInvalidHash = errors.New("password: invalid encoded hash")

// Params is the cost-factor tuple. Override at construction time if your
// hardware requires different settings.
type Params struct {
	MemoryKiB   uint32
	Iterations  uint32
	Parallelism uint8
	SaltBytes   uint32
	HashBytes   uint32
}

// DefaultParams matches the constants above and is the production default.
func DefaultParams() Params {
	return Params{
		MemoryKiB:   memKiB,
		Iterations:  timeCost,
		Parallelism: threads,
		SaltBytes:   saltBytes,
		HashBytes:   hashBytes,
	}
}

// Hasher is the interface the auth service depends on. Tests can swap a
// fake in to keep tests fast and deterministic.
type Hasher interface {
	Hash(plain string) (string, error)
	Verify(plain, encoded string) error
}

type argon2Hasher struct{ p Params }

// New returns a Hasher using the given parameters.
func New(p Params) Hasher { return &argon2Hasher{p: p} }

// Hash returns the encoded form of `plain`. Salt is generated
// cryptographically per call.
func (h *argon2Hasher) Hash(plain string) (string, error) {
	salt := make([]byte, h.p.SaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("password: read salt: %w", err)
	}
	dk := argon2.IDKey([]byte(plain), salt, h.p.Iterations, h.p.MemoryKiB, h.p.Parallelism, h.p.HashBytes)
	return fmt.Sprintf(encodedFmt, version, h.p.MemoryKiB, h.p.Iterations, h.p.Parallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(dk),
	), nil
}

// Verify compares `plain` against `encoded`. The comparison is
// constant-time; an ill-formed `encoded` returns ErrInvalidHash.
func (h *argon2Hasher) Verify(plain, encoded string) error {
	memKiB, iter, par, salt, want, err := parse(encoded)
	if err != nil {
		return err
	}
	got := argon2.IDKey([]byte(plain), salt, iter, memKiB, par, uint32(len(want)))
	if subtle.ConstantTimeCompare(got, want) != 1 {
		return errors.New("password: mismatch")
	}
	return nil
}

func parse(encoded string) (memKiB uint32, iter uint32, par uint8, salt []byte, hash []byte, err error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 {
		return 0, 0, 0, nil, nil, ErrInvalidHash
	}
	// parts: ["", "argon2id", "v=19", "m=...,t=...,p=...", salt, hash]
	if parts[1] != "argon2id" {
		return 0, 0, 0, nil, nil, ErrInvalidHash
	}
	var v int
	if _, e := fmt.Sscanf(parts[2], "v=%d", &v); e != nil || v != version {
		return 0, 0, 0, nil, nil, ErrInvalidHash
	}
	var m, t uint32
	var p uint8
	if _, e := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); e != nil {
		return 0, 0, 0, nil, nil, ErrInvalidHash
	}
	salt, e1 := base64.RawStdEncoding.DecodeString(parts[4])
	if e1 != nil {
		return 0, 0, 0, nil, nil, ErrInvalidHash
	}
	hash, e2 := base64.RawStdEncoding.DecodeString(parts[5])
	if e2 != nil {
		return 0, 0, 0, nil, nil, ErrInvalidHash
	}
	return m, t, p, salt, hash, nil
}
