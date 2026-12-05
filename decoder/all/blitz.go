//go:build cgo && !noblitz

package all

import (
	// registers the blitz decoder. blitz is cgo code, so a build with cgo off,
	// or with the tag noblitz, has no decoder for Markdown, HTML or a web
	// page (D68)
	_ "github.com/kenshaw/iv/decoder/blitz"
)
