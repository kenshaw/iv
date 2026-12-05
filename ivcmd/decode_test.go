package ivcmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/kenshaw/iv/decoder"
	"github.com/kenshaw/iv/encoder"
	"github.com/kenshaw/iv/ivctx"
)

// TestDecodeFile decodes the test data through the full pipeline, checking
// that each file reaches the decoder it is supposed to and produces a usable
// image.
func TestDecodeFile(t *testing.T) {
	for _, test := range []struct {
		name string
		file string
		mime string
		dec  string // decoder the file must route to
		cmd  string // external command the decoder needs
	}{
		{"png", "png/rose.png", "image/png", "png", ""},
		{"bmp", "bmp/rose.bmp", "image/bmp", "bmp", ""},
		{"webp lossless", "webp/rose-lossless.webp", "image/webp", "webp", ""},
		{"webp lossy", "webp/rose-lossy.webp", "image/webp", "webp", ""},
		{"jpeg", "jpeg/precision.jpg", "image/jpeg", "jpeg", ""},
		{"jpeg cmyk", "jpeg/rose-cmyk.jpg", "image/jpeg", "jpeg", ""},
		{"jpeg with metadata", "jpeg/sunrise.jpg", "image/jpeg", "jpeg", ""},
		{"png with metadata", "png/sunrise.png", "image/png", "png", ""},
		{"webp with metadata", "webp/sunrise.webp", "image/webp", "webp", ""},
		{"avif with metadata", "avif/sunrise.avif", "image/avif", "avif", ""},
		{"jxl with metadata", "jxl/sunrise.jxl", "image/jxl", "jxl", ""},
		{"jpeg cmyk with profile", "jpeg/rose-cmyk-icc.jpg", "image/jpeg", "jpeg", ""},
		{"gif", "gif/tux.gif", "image/gif", "gif", ""},
		{"gif animated", "gif/animated.gif", "image/gif", "gif", ""},
		{"tiff uncompressed", "tiff/tux-uncompressed.tiff", "image/tiff", "tiff", ""},
		{"tiff deflate", "tiff/tux-deflate.tiff", "image/tiff", "tiff", ""},
		{"tiff deflate predictor", "tiff/test-deflate-predictor.tiff", "image/tiff", "tiff", ""},
		// libmagic spells it greymap, and reports an ico under the name iana
		// registered rather than the one browsers use
		{"netpbm pbm", "netpbm/test.pbm", "image/x-portable-bitmap", "netpbm", ""},
		{"netpbm pgm", "netpbm/test.pgm", "image/x-portable-greymap", "netpbm", ""},
		{"netpbm ppm", "netpbm/tux.ppm", "image/x-portable-pixmap", "netpbm", ""},
		{"netpbm pam", "netpbm/tux.pam", "image/x-portable-arbitrarymap", "netpbm", ""},
		{"netpbm pbm plain", "netpbm/test-plain.pbm", "image/x-portable-bitmap", "netpbm", ""},
		{"netpbm pgm plain", "netpbm/test-plain.pgm", "image/x-portable-graymap", "netpbm", ""},
		{"netpbm ppm plain", "netpbm/tux-plain.ppm", "image/x-portable-pixmap", "netpbm", ""},
		{"svg", "okage/rect.svg", "image/svg+xml", "okage", ""},
		{"svg choropleth", "okage/choropleth.svg", "image/svg+xml", "okage", ""},
		{"svgz", "okage/rect.svgz", "application/gzip", "okage", ""},
		{"ico", "ico/1.ico", "image/vnd.microsoft.icon", "ico", ""},
		{"ico multi", "ico/Mathijssen-Tuxlets-Test-Dummy-Tux.ico", "image/vnd.microsoft.icon", "ico", ""},
		{"icns", "icns/test.icns", "image/x-icns", "icns", ""},
		{"dot", "zuzu/booktest_sqlite3.dot", "text/vnd.graphviz", "zuzu", ""},
		// the first 512 bytes are comments, so the content does not say DOT,
		// and libmagic reads the file as html. The extension decides
		{"dot after comments", "zuzu/psg.gv", "text/html", "zuzu", ""},
		{"ttf", "fontimg/Ubuntu-R.ttf", "font/ttf", "fontimg", ""},
		{"woff", "fontimg/NotoMono-Regular.woff", "font/woff", "fontimg", ""},
		{"woff2", "fontimg/NotoMono-Regular.woff2", "font/woff2", "fontimg", ""},
		{"woff2 collection", "fontimg/IBMPlexSans.woff2", "font/woff2", "fontimg", ""},
		// libmagic gives image/heic to a heif file too
		{"heic", "heic/cyberpunk.heic", "image/heic", "heic", ""},
		{"heic dome", "heic/dome.heic", "image/heic", "heic", ""},
		{"heif", "heic/sample1.heif", "image/heic", "heic", ""},
		{"heic alpha", "heic/alpha.heic", "image/heic", "heic", ""},
		{"heic 4:4:4", "heic/chroma444.heic", "image/heic", "heic", ""},
		{"heic grid alpha", "heic/grid_alpha.heic", "image/heic", "heic", ""},
		{"heic 10-bit", "heic/main10.heic", "image/heic", "heic", ""},
		{"avif", "avif/precision.avif", "image/avif", "avif", ""},
		{"avif alpha", "avif/alpha-444.avif", "image/avif", "avif", ""},
		{"avif bt2020", "avif/bt2020-422.avif", "image/avif", "avif", ""},
		{"avif grid", "avif/grid-2x2.avif", "image/avif", "avif", ""},
		{"avif rotated", "avif/irot3-imir1.avif", "image/avif", "avif", ""},
		{"avif 12-bit gray", "avif/mono-12.avif", "image/avif", "avif", ""},
		{"avif 10-bit", "avif/yuv420-10.avif", "image/avif", "avif", ""},
		{"jxl", "jxl/precision.jxl", "image/jxl", "jxl", ""},
		{"jxl gray", "jxl/dct_gray.jxl", "image/jxl", "jxl", ""},
		{"jxl squeeze", "jxl/rgb_squeeze.jxl", "image/jxl", "jxl", ""},
		{"jxl p3", "jxl/xyb_p3.jxl", "image/jxl", "jxl", ""},
		{"jp2", "jpeg2000/rose.jp2", "image/jp2", "jpeg2000", ""},
		{"jp2 gray", "jpeg2000/8bit_GRAY_DWT.jp2", "image/jp2", "jpeg2000", ""},
		{"j2k", "jpeg2000/rose.j2k", "image/x-jp2-codestream", "jpeg2000", ""},
		{"exr", "exr/sample.exr", "image/x-exr", "exr", ""},
		{"exr tiled", "exr/tiled.exr", "image/x-exr", "exr", ""},
		{"exr float dwab", "exr/grad_float_dwab.exr", "image/x-exr", "exr", ""},
		{"exr half piz", "exr/noise_half_piz.exr", "image/x-exr", "exr", ""},
		{"exr b44", "exr/mixed_b44.exr", "image/x-exr", "exr", ""},
		{"radiance hdr", "hdr/rose.hdr", "image/vnd.radiance", "hdr", ""},
		// libmagic does not know a pfm, so the extension decides
		{"pfm", "hdr/rose.pfm", "application/octet-stream", "hdr", ""},
		{"matlab v5", "matlab/testdouble_7.4_GLNX86.mat", "application/x-matlab-data", "matlab", ""},
		{"matlab v5 image", "matlab/rose-v5.mat", "application/x-matlab-data", "matlab", ""},
		// libmagic does not know a file of libvips, so the extension decides
		{"vips", "vipsfile/rose.v", "application/octet-stream", "vipsfile", ""},
		{"pdf", "ivy/file-sample_150kB.pdf", "application/pdf", "ivy-pdf", ""},
		{"pdf encrypted", "ivy/file-sample_150kB.enc.pdf", "application/pdf", "ivy-pdf", ""},
		// libmagic does not recognize this one at all, so it routes on its
		// extension -- which is what generic types are for
		{"xps", "ivy/example.xps", "application/octet-stream", "ivy-xps", ""},
		{"xps zip", "ivy/xps-document-example.xps", "application/zip", "ivy-xps", ""},
		{"epub", "ivy/sample.epub", "application/epub+zip", "ivy-epub", ""},
		{"mobi", "ivy/sample.mobi", "application/x-mobipocket-ebook", "ivy-mobi", ""},
		{"azw3", "ivy/sample.azw3", "application/x-mobipocket-ebook", "ivy-mobi", ""},
		// libmagic reads an fb2 as plain xml, so the extension decides
		{"fb2", "ivy/sample.fb2", "text/xml", "ivy-fb2", ""},
		{"psd", "ivy/alpha.psd", "image/vnd.adobe.photoshop", "ivy-psd", ""},
		{"psd cmyk", "ivy/cmyk.psd", "image/vnd.adobe.photoshop", "ivy-psd", ""},
		{"psd 16-bit", "ivy/deep16.psd", "image/vnd.adobe.photoshop", "ivy-psd", ""},
		{"windows pe", "winres/go-winres.exe", "application/vnd.microsoft.portable-executable", "winres", ""},
		// libmagic types plain text by what it looks like, and this document
		// looks like c to it. text/x- is generic, so the extension decides
		{"markdown", "blitz/sample.md", "text/x-c", "blitz", ""},
		{"html", "blitz/sample.html", "text/html", "blitz", ""},
		{"markdown that starts with html", "blitz/html-fragments.md", "text/html", "blitz", ""},
		{"tag mp3", "tag/silent.mp3", "audio/mpeg", "tag", ""},
		{"tag flac", "tag/silent.flac", "audio/flac", "tag", ""},
		{"tag m4a", "tag/silent.m4a", "audio/x-m4a", "tag", ""},
		{"tag ogg", "tag/silent.ogg", "audio/ogg", "tag", ""},
		{"tag aac", "tag/silent.aac", "audio/x-hx-aac-adts", "tag", ""},
		{"vcard", "vcard/john-doe.vcf", "text/vcard", "vcard", ""},
		{"vcard folded", "vcard/folded.vcf", "text/vcard", "vcard", ""},
		{"docx", "ivy/file-sample_100kB.docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "ivy-docx", ""},
		{"doc", "ivy/file-sample_100kB.doc", "application/x-ole-storage", "ivy-msdoc", ""},
		{"odt", "ivy/file-sample_100kB.odt", "application/vnd.oasis.opendocument.text", "ivy-odf", ""},
		{"rtf", "ivy/file-sample_100kB.rtf", "text/rtf", "ivy-rtf", ""},
		{"xls", "ivy/file_example_XLS_50.xls", "application/vnd.ms-excel", "ivy-msxls", ""},
		{"xlsx", "ivy/file_example_XLSX_50.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "ivy-xlsx", ""},
		{"ods", "ivy/file_example_ODS_100.ods", "application/vnd.oasis.opendocument.spreadsheet", "ivy-odf", ""},
		{"odp", "ivy/file_example_ODP_200kB.odp", "application/vnd.oasis.opendocument.presentation", "ivy-odf", ""},
		{"ppt", "ivy/file_example_PPT_250kB.ppt", "application/x-ole-storage", "ivy-msppt", ""},
		{"latex", "ivy/article.tex", "text/x-tex", "ivy-latex", ""},
		// libmagic gives text/plain to plain tex, so the extension decides
		{"plain tex", "ivy/plain.tex", "text/plain", "ivy-latex", ""},
		{"mermaid", "zuzu/gantt.mmd", "text/vnd.mermaid", "zuzu", ""},
		{"mermaid flowchart", "zuzu/flowchart.mmd", "text/vnd.mermaid", "zuzu", ""},
		// a diagram with front matter routes on its extension
		{"mermaid front matter", "zuzu/sankey.mmd", "text/plain", "zuzu", ""},
		// libmagic takes the math in the labels for tex, and the extension
		// decides
		{"mermaid math", "zuzu/flowchart-math.mmd", "text/x-tex", "zuzu", ""},
		{"mermaid sequence math", "zuzu/sequence-math.mmd", "text/vnd.mermaid", "zuzu", ""},
		// a vega spec routes on the end of its name, and reads its data from
		// a directory under it
		{"vega", "zuzu/sales.vg.json", "application/vnd.vega+json", "zuzu", ""},
		{"vega lite", "zuzu/sales.vl.json", "application/vnd.vegalite+json", "zuzu", ""},
		{"video", "ffmpeg/sample_960x540.mp4", "video/mp4", "ffmpeg", "ffmpeg"},
		{"cbz", "archives/science-preview.cbz", "application/zip", "archives", ""},
		{"cbr", "archives/science-preview.cbr", "application/vnd.rar", "archives", ""},
		{"cbt", "archives/science-preview.cbt", "application/x-tar", "archives", ""},
		{"lottie", "lottie/rocket.json", "video/lottie+json", "lottie", ""},
		{"lottie lot", "lottie/star.lot", "video/lottie+json", "lottie", ""},
		{"dotlottie", "lottie/fire.lottie", "application/zip", "lottie", ""},
		{"binwalk", "binwalk/icon.afdesign", "application/octet-stream", "binwalk", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			pathName := filepath.Join("..", "testdata", filepath.FromSlash(test.file))
			if _, err := os.Stat(pathName); err != nil {
				t.Fatalf("no test data: %v", err)
			}
			ctx := testContext(t)
			if strings.Contains(test.file, ".enc.") {
				// without this the decoder prompts, and a test has no
				// terminal to prompt at
				ivctx.Get(ctx).Password = encPassword
			}
			// the mime type must be detected before any decoder runs
			f, err := os.Open(pathName)
			if err != nil {
				t.Fatalf("expected no error, got: %v", err)
			}
			defer f.Close()
			mime, err := decoder.Detect(ivctx.WithPathName(ctx, pathName), f)
			if err != nil {
				t.Fatalf("expected no error, got: %v", err)
			}
			if mime != test.mime {
				t.Errorf("expected mime %q, got %q", test.mime, mime)
			}
			// routing is iv's own work: check the file reaches the decoder
			// it is supposed to, not merely that something decoded it
			matched := decoder.Match(ctx, mime, ivctx.FileExt(pathName))
			var names []string
			for _, d := range matched {
				names = append(names, d.Name)
			}
			if test.dec == "blitz" && !withBlitz {
				// a build with no blitz has no decoder for the file (D68)
				if len(matched) != 0 {
					t.Errorf("expected no decoder, got %v", names)
				}
				if _, _, err := decoder.DecodeFile(ctx, pathName); !errors.Is(err, decoder.ErrNotSupported) {
					t.Errorf("expected %v, got: %v", decoder.ErrNotSupported, err)
				}
				return
			}
			if len(matched) == 0 || matched[0].Name != test.dec {
				t.Errorf("expected the %s decoder, got %v", test.dec, names)
			}
			// detection and routing are iv's own work and always run; only
			// the decode needs the external tool
			if reason, ok := untestedFiles[runtime.GOOS][test.file]; ok {
				t.Skipf("%s is not decoded on %s: %s", test.file, runtime.GOOS, reason)
			}
			if test.cmd != "" {
				requireTool(t, test.cmd)
			}
			img, _, err := decoder.DecodeFile(ctx, pathName)
			if err != nil {
				t.Fatalf("expected no error, got: %v", err)
			}
			assertImage(t, img)
		})
	}
}

// StringExt is the extension of the files in testdata/strings. Each holds a
// single command line argument that iv accepts in place of a file -- a data:
// URL, a WIFI: code -- with a trailing newline so they stay ordinary text
// files.
const StringExt = ".iv_test_string"

// TestDecodeString decodes every string in testdata/strings. The expectations
// are keyed by file name and checked for completeness, so a string added
// without being described here fails rather than going quietly untested.
func TestDecodeString(t *testing.T) {
	// A zero in size means the dimension is not checked: a rendered web page
	// is only as tall as whatever the site served that minute, and the width
	// is the one part of it iv decides.
	exp := map[string]struct {
		mime string
		size image.Point
	}{
		// a QR code is built outright, so it has no mime type of its own. The
		// size follows from the length of the uri, and uris of about the same
		// length give the same size
		"wifi":      {"", image.Pt(370, 370)},
		"mailto":    {"", image.Pt(410, 410)},
		"tel":       {"", image.Pt(290, 290)},
		"sms":       {"", image.Pt(370, 370)},
		"geo":       {"", image.Pt(370, 370)},
		"xmpp":      {"", image.Pt(410, 410)},
		"sip":       {"", image.Pt(370, 370)},
		"matrix":    {"", image.Pt(410, 410)},
		"magnet":    {"", image.Pt(450, 450)},
		"ftp":       {"", image.Pt(370, 370)},
		"bitcoin":   {"", image.Pt(450, 450)},
		"ethereum":  {"", image.Pt(450, 450)},
		"lightning": {"", image.Pt(650, 650)},
		"otpauth":   {"", image.Pt(530, 530)},
		"dpp":       {"", image.Pt(570, 570)},
		// any scheme with an authority, not just the ones named above
		"ssh":                 {"", image.Pt(370, 370)},
		"data-svg-base64":     {"image/svg+xml", image.Pt(100, 100)},
		"data-svg-urlencoded": {"image/svg+xml", image.Pt(64, 64)},
		"data-png-base64":     {"image/png", image.Pt(1, 1)},
	}
	dir := filepath.Join("..", "testdata", "strings")
	names, err := filepath.Glob(filepath.Join(dir, "*"+StringExt))
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if len(names) == 0 {
		t.Fatalf("no %s files in %s", StringExt, dir)
	}
	seen := make(map[string]bool, len(names))
	for _, pathName := range names {
		name := strings.TrimSuffix(filepath.Base(pathName), StringExt)
		seen[name] = true
		t.Run(name, func(t *testing.T) {
			want, ok := exp[name]
			if !ok {
				t.Fatalf("%s is not described in the test table", filepath.Base(pathName))
			}
			s, err := readString(pathName)
			if err != nil {
				t.Fatalf("expected no error, got: %v", err)
			}
			img, mime, err := decoder.DecodeString(testContext(t), s)
			if err != nil {
				t.Fatalf("expected no error, got: %v", err)
			}
			if mime != want.mime {
				t.Errorf("expected mime %q, got %q", want.mime, mime)
			}
			got := img.Bounds().Size()
			if want.size.X != 0 && got.X != want.size.X {
				t.Errorf("expected width %d, got %d", want.size.X, got.X)
			}
			switch {
			case want.size.Y != 0 && got.Y != want.size.Y:
				t.Errorf("expected height %d, got %d", want.size.Y, got.Y)
			case want.size.Y == 0 && got.Y <= 0:
				t.Errorf("expected a positive height, got %d", got.Y)
			}
		})
	}
	for name := range exp {
		if !seen[name] {
			t.Errorf("%s%s is described but missing from %s", name, StringExt, dir)
		}
	}
}

// TestDecodeURL checks the two things that blitz-url does with a url, against
// a server on this machine, so that the test needs no network: it renders a
// page, against the url that the page was served from after a redirect, and
// it hands an image that a url names back to the pipeline.
func TestDecodeURL(t *testing.T) {
	dir := filepath.Join("..", "testdata")
	page, err := os.ReadFile(filepath.Join(dir, "blitz", "sample.html"))
	if err != nil {
		t.Fatal(err)
	}
	icon, err := os.ReadFile(filepath.Join(dir, "ico", "1.ico"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/page/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	})
	mux.Handle("/moved", http.RedirectHandler("/page/", http.StatusFound))
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/vnd.microsoft.icon")
		_, _ = w.Write(icon)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	for _, test := range []struct {
		name  string
		path  string
		mime  string
		width int
	}{
		// a page that blitz renders is handed back as an image, so like a
		// QR code it arrives without a mime type
		{"page", "/page/", "", pageWidth},
		{"redirect", "/moved", "", pageWidth},
		// a url naming an image is still that image: it is not rendered as
		// a page, but handed back to the pipeline, and the mime type says so
		{"image", "/favicon.ico", "image/vnd.microsoft.icon", 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			img, mime, err := decoder.DecodeString(testContext(t), srv.URL+test.path)
			if !withBlitz {
				// a build with no blitz opens no url (D68)
				if !errors.Is(err, decoder.ErrNotSupported) {
					t.Errorf("expected %v, got: %v", decoder.ErrNotSupported, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("expected no error, got: %v", err)
			}
			if mime != test.mime {
				t.Errorf("expected mime %q, got %q", test.mime, mime)
			}
			if got := img.Bounds().Dx(); test.width != 0 && got != test.width {
				t.Errorf("expected width %d, got %d", test.width, got)
			}
		})
	}
}

func TestDecodeStringUnsupported(t *testing.T) {
	for _, s := range []string{
		"not a url at all",
		// a scheme with nothing to say it was meant as a uri: no authority,
		// and not one of the schemes the qr decoder knows by name
		"nope:whatever",
		"C:\\Users\\someone\\photo.png",
		"",
	} {
		if _, _, err := decoder.DecodeString(testContext(t), s); !errors.Is(err, decoder.ErrNotSupported) {
			t.Errorf("%q: expected ErrNotSupported, got: %v", s, err)
		}
	}
}

// readString reads a string argument from a testdata/strings file. The
// trailing newline is not part of the argument.
func readString(pathName string) (string, error) {
	buf, err := os.ReadFile(pathName)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(buf), "\r\n"), nil
}

// TestDecodeTagCard checks that every audio container renders to the card the
// tag decoder draws -- an svg the decoder hands back to the pipeline, which
// okage rasterizes, so this covers the round trip through mime detection as
// well. That the card carries the right cover art is checked in the tag
// package, which can read the svg before it is rasterized.
// encPassword opens testdata/ivy/file-sample_150kB.enc.pdf.
const encPassword = "password"

const (
	cardWidth  = 1000
	cardHeight = 448
	// pageWidth is the width blitz renders a document at: its viewport width
	// times its scale.
	pageWidth = 2400
)

func TestDecodeTagCard(t *testing.T) {
	for _, name := range []string{
		"silent.mp3",
		"silent.flac",
		"silent.m4a",
		"silent.ogg",
		"silent.aac",
	} {
		t.Run(name, func(t *testing.T) {
			pathName := filepath.Join("..", "testdata", "tag", name)
			if _, err := os.Stat(pathName); err != nil {
				t.Fatalf("no test data: %v", err)
			}
			got, mime, err := decoder.DecodeFile(testContext(t), pathName)
			if err != nil {
				t.Fatalf("expected no error, got: %v", err)
			}
			// the pipeline reports the mime of the card, not the container
			if mime != "image/svg+xml" {
				t.Errorf("expected mime %q, got %q", "image/svg+xml", mime)
			}
			if exp := image.Pt(cardWidth, cardHeight); got.Bounds().Size() != exp {
				t.Errorf("expected card %v, got %v", exp, got.Bounds().Size())
			}
		})
	}
}

// sameImage reports whether two images have the same bounds and pixels.
func sameImage(got, want image.Image) error {
	gb, wb := got.Bounds(), want.Bounds()
	if gb.Size() != wb.Size() {
		return fmt.Errorf("expected size %v, got %v", wb.Size(), gb.Size())
	}
	for y := range wb.Dy() {
		for x := range wb.Dx() {
			g, w := got.At(gb.Min.X+x, gb.Min.Y+y), want.At(wb.Min.X+x, wb.Min.Y+y)
			gr, gg, gbl, ga := g.RGBA()
			wr, wg, wbl, wa := w.RGBA()
			if gr != wr || gg != wg || gbl != wbl || ga != wa {
				return fmt.Errorf("pixel (%d,%d): expected %v, got %v", x, y, w, g)
			}
		}
	}
	return nil
}

// TestDecodeIcnsResolutions checks that every resolution in a multi
// resolution icns is decoded, and that the page selects between them.
func TestDecodeIcnsResolutions(t *testing.T) {
	pathName := filepath.Join("..", "testdata", "icns", "test.icns")
	// the entries an icns holds, largest first -- 512 and 256 appear twice,
	// once as a size and once as the @2x variant of the size below it
	exp := []int{1024, 512, 512, 256, 256, 128, 64, 32}
	for i, size := range exp {
		page := uint(i + 1)
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			c := ivctx.New()
			c.Page = page
			img, mime, err := decoder.DecodeFile(ivctx.WithConfig(context.Background(), c), pathName)
			if err != nil {
				t.Fatalf("expected no error, got: %v", err)
			}
			if mime != "image/x-icns" {
				t.Errorf("expected mime %q, got %q", "image/x-icns", mime)
			}
			if got, want := img.Bounds().Size(), (image.Point{X: size, Y: size}); got != want {
				t.Errorf("page %d: expected %v, got %v", page, want, got)
			}
		})
	}
	// no page, and a page past the end, both give the first entry
	for _, page := range []uint{0, uint(len(exp)) + 1} {
		c := ivctx.New()
		c.Page = page
		img, _, err := decoder.DecodeFile(ivctx.WithConfig(context.Background(), c), pathName)
		if err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		if got := img.Bounds().Dx(); got != exp[0] {
			t.Errorf("page %d: expected %d, got %d", page, exp[0], got)
		}
	}
}

// TestDecodeComicArchive decodes the same two page comic from each archive
// format. Nothing but the extension distinguishes a cbz from any other zip,
// so routing is checked as well as the decode.
func TestDecodeComicArchive(t *testing.T) {
	// the archives all hold the same two pages
	sizes := []image.Point{{X: 400, Y: 605}, {X: 400, Y: 604}}
	formats := []struct {
		file string
		mime string
	}{
		{"science-preview.cbz", "application/zip"},
		{"science-preview.cbr", "application/vnd.rar"},
		{"science-preview.cbt", "application/x-tar"},
	}
	ctx := testContext(t)
	for _, f := range formats {
		matched := decoder.Match(ctx, f.mime, ivctx.FileExt(f.file))
		if len(matched) == 0 || matched[0].Name != "archives" {
			var got []string
			for _, d := range matched {
				got = append(got, d.Name)
			}
			t.Errorf("%s: expected the archives decoder, got %v", f.file, got)
		}
	}
	// pages[page][format]
	pages := make([][]image.Image, len(sizes))
	for page := range sizes {
		pages[page] = make([]image.Image, len(formats))
		for i, f := range formats {
			pathName := filepath.Join("..", "testdata", "archives", f.file)
			if _, err := os.Stat(pathName); err != nil {
				t.Fatalf("no test data: %v", err)
			}
			c := ivctx.New()
			c.Page = uint(page + 1)
			img, _, err := decoder.DecodeFile(ivctx.WithConfig(context.Background(), c), pathName)
			if err != nil {
				t.Fatalf("%s page %d: expected no error, got: %v", f.file, page+1, err)
			}
			if got := img.Bounds().Size(); got != sizes[page] {
				t.Errorf("%s page %d: expected size %v, got %v", f.file, page+1, sizes[page], got)
			}
			pages[page][i] = img
		}
	}
	// the three formats hold the same images, so each page must come out
	// identical whichever container it was read from
	for page := range pages {
		for i := 1; i < len(formats); i++ {
			if err := sameImage(pages[page][i], pages[page][0]); err != nil {
				t.Errorf("page %d: %s differs from %s: %v", page+1, formats[i].file, formats[0].file, err)
			}
		}
	}
	// and the pages themselves must differ, or the page was never applied
	if err := sameImage(pages[1][0], pages[0][0]); err == nil {
		t.Error("expected the two pages to differ; page selection may not be applied")
	}
	// a page past the end falls back to the first
	c := ivctx.New()
	c.Page = uint(len(sizes)) + 1
	img, _, err := decoder.DecodeFile(ivctx.WithConfig(context.Background(), c),
		filepath.Join("..", "testdata", "archives", "science-preview.cbz"))
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if got := img.Bounds().Size(); got != sizes[0] {
		t.Errorf("expected size %v, got %v", sizes[0], got)
	}
}

// TestDecodeMarkdownPages checks that a document taller than the display is
// cut into pages of the display height, that --page selects one, and that a
// document is one page when nothing sets a display size.
func TestDecodeMarkdownPages(t *testing.T) {
	pathName := filepath.Join("..", "testdata", "blitz", "sample.md")
	if !withBlitz {
		// a build with no blitz has no decoder for Markdown (D68)
		if _, _, err := decoder.DecodeFile(testContext(t), pathName); !errors.Is(err, decoder.ErrNotSupported) {
			t.Errorf("expected %v, got: %v", decoder.ErrNotSupported, err)
		}
		return
	}
	decode := func(width, height, page uint) image.Image {
		t.Helper()
		c := ivctx.New()
		c.Width, c.Height, c.Page = width, height, page
		img, _, err := decoder.DecodeFile(ivctx.WithConfig(context.Background(), c), pathName)
		if err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		return img
	}
	whole := decode(0, 0, 0)
	if got := whole.Bounds().Size(); got.X != pageWidth || got.Y <= 1200 {
		t.Fatalf("expected a document %d wide and more than 1200 tall, got %v", pageWidth, got)
	}
	// at a display of 1200x600, the width fits at half the size, so a page
	// is 1200 rows of the image
	first, second := decode(1200, 600, 1), decode(1200, 600, 2)
	if got, exp := first.Bounds().Size(), image.Pt(pageWidth, 1200); got != exp {
		t.Errorf("page 1: expected %v, got %v", exp, got)
	}
	if got, exp := second.Bounds().Size(), image.Pt(pageWidth, whole.Bounds().Dy()-1200); got != exp {
		t.Errorf("page 2: expected %v, got %v", exp, got)
	}
	if err := sameImage(first, second); err == nil {
		t.Error("expected the two pages to differ")
	}
	// a display that holds the document leaves it whole
	if got, exp := decode(1200, 2000, 1).Bounds().Size(), whole.Bounds().Size(); got != exp {
		t.Errorf("expected the whole document at %v, got %v", exp, got)
	}
}

// TestRoundTrip decodes an image and re-encodes it with every registered
// encoder, checking the output is non-empty and, where the format can be read
// back, that it decodes to the same size.
func TestRoundTrip(t *testing.T) {
	ctx := testContext(t)
	img, _, err := decoder.DecodeFile(ctx, filepath.Join("..", "testdata", "png", "rose.png"))
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	for _, e := range encoder.All() {
		if e.Term {
			continue
		}
		t.Run(e.Name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := e.Encode(ctx, &buf, img); err != nil {
				t.Fatalf("expected no error, got: %v", err)
			}
			if buf.Len() == 0 {
				t.Fatal("expected non-empty output")
			}
			out, _, err := decoder.Decode(ctx, "", e.Ext, bytes.NewReader(buf.Bytes()))
			switch {
			case err != nil:
				t.Fatalf("expected the encoded image to decode, got: %v", err)
			}
			got, exp := out.Bounds().Size(), img.Bounds().Size()
			if e.Ext == "pdf" {
				// a pdf carries a page, not a raster: what comes back is
				// whatever the reader rasterized it at, so the shape is what
				// survives the trip rather than the pixel count
				if a, b := aspect(got), aspect(exp); math.Abs(a-b) > 0.01*b {
					t.Errorf("expected aspect %.4f, got %.4f (%v from %v)", b, a, got, exp)
				}
				return
			}
			if got != exp {
				t.Errorf("expected size %v, got %v", exp, got)
			}
		})
	}
}

// aspect returns the width over height of a size.
func aspect(p image.Point) float64 {
	return float64(p.X) / float64(p.Y)
}

// untested names the commands that CI does not install on an operating
// system, with the reason. A test that needs one of them skips on that
// system, and a missing command fails the test on any other (D27).
var untested = map[string]map[string]string{}

// untestedFiles names the test files that CI does not decode on an operating
// system, with the reason. The test of one of them still checks its mime type
// and its decoder, and skips the decode on that system (D34).
var untestedFiles = map[string]map[string]string{}

// requireTool fails the test when the command is not usable, unless
// [untested] names it for this operating system.
func requireTool(t *testing.T, name string) {
	t.Helper()
	err := usable(name)
	if err == nil {
		return
	}
	if reason, ok := untested[runtime.GOOS][name]; ok {
		t.Skipf("%s is not tested on %s: %s", name, runtime.GOOS, reason)
	}
	t.Fatalf("%s is needed by this test: %v", name, err)
}

// usable reports whether an external command the decoders shell out to can
// actually be used.
func usable(name string) error {
	if _, err := exec.LookPath(name); err != nil {
		return fmt.Errorf("%s not in path", name)
	}
	return nil
}

// testContext returns a context wired to the test log.
func testContext(t *testing.T) context.Context {
	t.Helper()
	c := ivctx.New()
	c.Logger = func(s string, v ...any) {
		t.Logf(s, v...)
	}
	return ivctx.WithConfig(context.Background(), c)
}

// assertImage fails the test when the image is missing or empty.
func assertImage(t *testing.T, img image.Image) {
	t.Helper()
	if img == nil {
		t.Fatal("expected an image")
	}
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		t.Fatalf("expected a non-empty image, got %v", b)
	}
}

// TestDecodeAnimation checks that each animated format plays all of its
// frames with --animate, and that --page selects one of them (D61). The
// first four files are the same six frames.
func TestDecodeAnimation(t *testing.T) {
	tests := []struct {
		file   string
		frames int
	}{
		{"gif/animated.gif", 6},
		{"png/animated.png", 6},
		{"webp/animated.webp", 6},
		{"jxl/animated.jxl", 6},
		{"webp/anim-dispose.webp", 5},
		{"avif/anim.avif", 5},
	}
	for _, test := range tests {
		t.Run(test.file, func(t *testing.T) {
			pathName := filepath.Join("..", "testdata", filepath.FromSlash(test.file))
			ctx := testContext(t)
			ivctx.Get(ctx).Animate = true
			res, _, err := decoder.DecodeAnimFile(ctx, pathName)
			if err != nil {
				t.Fatalf("expected no error, got: %v", err)
			}
			if res.Count != test.frames {
				t.Errorf("expected %d frames, got %d", test.frames, res.Count)
			}
			n := 0
			for _, err := range res.Frames(ctx) {
				if err != nil {
					t.Fatalf("expected no error, got: %v", err)
				}
				n++
			}
			if n != test.frames {
				t.Errorf("expected %d frames played, got %d", test.frames, n)
			}
			// the second frame differs from the first
			first, second := decodePage(t, pathName, 1), decodePage(t, pathName, 2)
			if err := sameImage(first, second); err == nil {
				t.Error("expected frame 2 to differ from frame 1")
			}
		})
	}
}

// decodePage decodes the page of the file.
func decodePage(t *testing.T, pathName string, page uint) image.Image {
	t.Helper()
	ctx := testContext(t)
	ivctx.Get(ctx).Page = page
	img, _, err := decoder.DecodeFile(ctx, pathName)
	if err != nil {
		t.Fatalf("page %d: expected no error, got: %v", page, err)
	}
	return img
}
