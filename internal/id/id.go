// Package id generates sortable, URL-safe identifiers (ULID layout: 48-bit
// millisecond timestamp followed by 80 random bits, Crockford base32).
package id

import (
	"crypto/rand"
	"sync"
	"time"
)

const alphabet = "0123456789abcdefghjkmnpqrstvwxyz"

var (
	mu       sync.Mutex
	lastMs   uint64
	lastRand [10]byte
)

// New returns a new identifier. Identifiers created in the same millisecond
// are strictly increasing.
func New() string {
	return newAt(time.Now())
}

func newAt(now time.Time) string {
	mu.Lock()
	defer mu.Unlock()
	ms := uint64(now.UnixMilli())
	if ms == lastMs {
		// increment the random part to keep monotonic order
		for i := len(lastRand) - 1; i >= 0; i-- {
			lastRand[i]++
			if lastRand[i] != 0 {
				break
			}
		}
	} else {
		lastMs = ms
		if _, err := rand.Read(lastRand[:]); err != nil {
			panic(err)
		}
	}
	var raw [16]byte
	for i := 0; i < 6; i++ {
		raw[i] = byte(ms >> (40 - 8*i))
	}
	copy(raw[6:], lastRand[:])
	return encode(raw)
}

func encode(raw [16]byte) string {
	// 128 bits -> 26 base32 characters.
	var out [26]byte
	var acc uint64
	bits := 0
	index := 0
	// Leading 2 bits pad so the total is 130 bits.
	acc = 0
	bits = 2
	for _, b := range raw {
		acc = acc<<8 | uint64(b)
		bits += 8
		for bits >= 5 {
			bits -= 5
			out[index] = alphabet[(acc>>uint(bits))&31]
			index++
		}
	}
	return string(out[:index])
}
