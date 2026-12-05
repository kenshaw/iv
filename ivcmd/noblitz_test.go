//go:build !cgo || noblitz

package ivcmd

// withBlitz is false in a build with cgo off, or with the tag noblitz, which
// has no blitz decoder (D68).
const withBlitz = false
