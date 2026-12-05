package ivcmd

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/kenshaw/colors"
	"github.com/kenshaw/iv/decoder"
	"github.com/kenshaw/iv/ivctx"
	"github.com/kenshaw/rasterm"
)

func TestTargets(t *testing.T) {
	dir := t.TempDir()
	// a directory holding renderable and unrenderable files
	for _, name := range []string{"b.png", "a.png", "notes.unknownext"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	empty := t.TempDir()
	file := filepath.Join(dir, "a.png")
	for _, test := range []struct {
		name    string
		args    []string
		exp     []Target
		wantErr bool
	}{
		{
			name: "file",
			args: []string{file},
			exp:  []Target{{Name: file}},
		},
		{
			name: "directory is sorted and filtered",
			args: []string{dir},
			exp: []Target{
				{Name: filepath.Join(dir, "a.png")},
				{Name: filepath.Join(dir, "b.png")},
			},
		},
		{
			name:    "empty directory",
			args:    []string{empty},
			wantErr: true,
		},
		{
			name: "data url",
			args: []string{"data:image/png;base64,AAAA"},
			exp:  []Target{{Name: "data:image/png;base64,AAAA", IsString: true}},
		},
		{
			name: "wifi code",
			args: []string{"WIFI:ssid"},
			exp:  []Target{{Name: "WIFI:ssid", IsString: true}},
		},
		{
			// the blitz-url decoder takes a url, so a build with no blitz
			// reads it as the name of a file, which is missing (D68)
			name:    "http url",
			args:    []string{"https://example.com/a.png"},
			exp:     []Target{{Name: "https://example.com/a.png", IsString: true}},
			wantErr: !withBlitz,
		},
		{
			name: "uri",
			args: []string{"mailto:someone@example.com"},
			exp:  []Target{{Name: "mailto:someone@example.com", IsString: true}},
		},
		{
			// a scheme with no authority, and not one the qr decoder knows
			name:    "unsupported",
			args:    []string{"nope:whatever"},
			wantErr: true,
		},
		{
			name:    "missing file",
			args:    []string{filepath.Join(dir, "nope.png")},
			wantErr: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, errs := Targets(t.Context(), test.args...)
			if test.wantErr {
				if len(errs) == 0 {
					t.Fatalf("expected an error, got targets %v", got)
				}
				return
			}
			if len(errs) != 0 {
				t.Fatalf("expected no errors, got: %v", errs)
			}
			if !slices.Equal(got, test.exp) {
				t.Errorf("expected %v, got %v", test.exp, got)
			}
		})
	}
}

// TestTargetsMissingFile checks that a file that does not exist, and that no
// string decoder claims, is reported as missing, and not as a format that
// is not supported.
func TestTargetsMissingFile(t *testing.T) {
	name := filepath.Join(t.TempDir(), "arial.ttf")
	_, errs := Targets(t.Context(), name)
	switch {
	case len(errs) != 1:
		t.Fatalf("expected 1 error, got %v", errs)
	case !errors.Is(errs[0], fs.ErrNotExist):
		t.Errorf("expected %v, got: %v", fs.ErrNotExist, errs[0])
	case errors.Is(errs[0], decoder.ErrNotSupported):
		t.Errorf("expected no %v, got: %v", decoder.ErrNotSupported, errs[0])
	}
	t.Log(errs[0])
}

func TestTargetsCollectsErrorsAndTargets(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "a.png")
	if err := os.WriteFile(good, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	targets, errs := Targets(t.Context(), good, "nope:whatever", good)
	if len(targets) != 2 {
		t.Errorf("expected 2 targets, got %d", len(targets))
	}
	if len(errs) != 1 {
		t.Errorf("expected 1 error, got %d", len(errs))
	}
}

func TestEncoderSelection(t *testing.T) {
	for _, test := range []struct {
		name    string
		args    *Args
		exp     string
		wantErr bool
	}{
		{"explicit name", &Args{Encoder: "png"}, "png", false},
		{"explicit name wins over out", &Args{Encoder: "png", Out: "x.jpg"}, "png", false},
		{"from out extension", &Args{Out: "x.jpg"}, "jpeg", false},
		{"from out webp extension", &Args{Out: "x.webp"}, "webp", false},
		{"unknown encoder", &Args{Encoder: "nope"}, "", true},
		{"unknown out extension", &Args{Out: "x.zzz"}, "", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			e, err := test.args.encoder()
			if test.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got %v", e)
				}
				return
			}
			if err != nil {
				t.Fatalf("expected no error, got: %v", err)
			}
			if e.Name != test.exp {
				t.Errorf("expected %q, got %q", test.exp, e.Name)
			}
		})
	}
}

// TestDetect checks that the protocol that TERM_GRAPHICS selects goes in the
// configuration, and that half blocks and none are no graphics, because iv
// does not draw an image as text (D1).
func TestDetect(t *testing.T) {
	// outside of tmux, so that rasterm does not ask tmux
	t.Setenv("TMUX", "")
	t.Setenv("TMUX_PANE", "")
	for _, test := range []struct {
		env string
		exp rasterm.Protocol
	}{
		{"kitty", rasterm.Kitty},
		{"iterm", rasterm.ITerm},
		{"sixel", rasterm.Sixel},
		{"halfblock", rasterm.None},
		{"none", rasterm.None},
	} {
		t.Run(test.env, func(t *testing.T) {
			t.Setenv("TERM_GRAPHICS", test.env)
			c := ivctx.New()
			err := new(Args).detect(t.Context(), c, new(bytes.Buffer))
			switch {
			case test.exp == rasterm.None && !errors.Is(err, rasterm.ErrTermGraphicsNotAvailable):
				t.Errorf("expected %v, got: %v", rasterm.ErrTermGraphicsNotAvailable, err)
			case test.exp != rasterm.None && err != nil:
				t.Fatalf("expected no error, got: %v", err)
			case c.Terminal.Protocol != test.exp:
				t.Errorf("expected %s, got %s", test.exp, c.Terminal.Protocol)
			}
		})
	}
}

func TestConfig(t *testing.T) {
	bg := colors.New(5, 6, 7, 8)
	args := &Args{
		Verbose:   true,
		Page:      3,
		Bg:        &bg,
		ForceMime: "image/png",
		ZuzuData:  "charts",
	}
	var buf bytes.Buffer
	c := args.Config(&buf)
	switch {
	case c.Page != 3:
		t.Errorf("expected page 3, got %d", c.Page)
	case c.Bg != &bg:
		t.Error("expected the colors to carry over")
	case c.ForceMime != "image/png":
		t.Errorf("expected the forced mime to carry over, got %q", c.ForceMime)
	case c.ZuzuData != "charts":
		t.Errorf("expected the zuzu data directory to carry over, got %q", c.ZuzuData)
	}
	c.Logger("hello %s", "world")
	if got := buf.String(); got != "hello world\n" {
		t.Errorf("expected the verbose logger to write to stderr, got %q", got)
	}
	// without verbose, the logger discards
	buf.Reset()
	args.Verbose = false
	args.Config(&buf).Logger("hello")
	if buf.Len() != 0 {
		t.Errorf("expected no output without verbose, got %q", buf.String())
	}
}

func TestExecList(t *testing.T) {
	var buf bytes.Buffer
	args := &Args{List: true}
	if err := args.Exec(context.Background(), &buf, &buf, nil); err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	out := buf.String()
	for _, s := range []string{"decoders:", "encoders:", "extensions:", "png", "rasterm"} {
		if !strings.Contains(out, s) {
			t.Errorf("expected the listing to mention %q", s)
		}
	}
}

func TestExecNoTargets(t *testing.T) {
	var buf bytes.Buffer
	args := &Args{Encoder: "png"}
	if err := args.Exec(context.Background(), &buf, &buf, nil); err == nil {
		t.Fatal("expected an error")
	}
}

func TestExecOutRequiresSingleTarget(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.png", "b.png"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	args := &Args{Out: filepath.Join(dir, "out.png"), Quiet: true}
	err := args.Exec(context.Background(), &buf, &buf, []string{dir})
	if err == nil || !strings.Contains(err.Error(), "exactly one target") {
		t.Fatalf("expected a single target error, got: %v", err)
	}
}

func TestExecWritesOutputFile(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.png")
	var stdout, stderr bytes.Buffer
	args := &Args{Out: out, Quiet: true}
	if err := args.Exec(context.Background(), &stdout, &stderr, []string{"../testdata/png/rose.png"}); err != nil {
		t.Fatalf("expected no error, got: %v (%s)", err, stderr.String())
	}
	fi, err := os.Stat(out)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if fi.Size() == 0 {
		t.Error("expected a non-empty output file")
	}
	if stdout.Len() != 0 {
		t.Errorf("expected nothing on stdout when writing to a file, got %q", stdout.String())
	}
}

// TestExecWritesDocumentAsPDF checks that a document written to a pdf keeps
// every page, and is not one image of the page shown (D55).
func TestExecWritesDocumentAsPDF(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.pdf")
	var stdout, stderr bytes.Buffer
	args := &Args{Out: out, Quiet: true}
	if err := args.Exec(context.Background(), &stdout, &stderr, []string{"../testdata/ivy/file-sample_100kB.docx"}); err != nil {
		t.Fatalf("expected no error, got: %v (%s)", err, stderr.String())
	}
	buf, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if n := len(regexp.MustCompile(`/Type\s*/Page[^s]`).FindAll(buf, -1)); n != 4 {
		t.Errorf("expected 4 pages, got %d", n)
	}
}

func TestExecReportsRenderErrors(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.png")
	if err := os.WriteFile(bad, []byte("not a png"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	// no decoder claims the forced mime type
	args := &Args{Encoder: "png", Quiet: true, ForceMime: "application/x-not-supported"}
	err := args.Exec(context.Background(), &stdout, &stderr, []string{bad})
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(stderr.String(), "bad.png") {
		t.Errorf("expected the failing target to be named on stderr, got %q", stderr.String())
	}
}

func TestDecoderRegistryIsPopulated(t *testing.T) {
	// importing ivcmd must register the full decoder and encoder sets
	for _, name := range []string{"png", "jpeg", "heic", "avif", "okage", "qr", "data"} {
		if _, ok := decoder.Get(name); !ok {
			t.Errorf("expected the %q decoder to be registered", name)
		}
	}
	// a build with cgo off, or with the tag noblitz, has no blitz (D68)
	for _, name := range []string{"blitz", "blitz-url"} {
		if _, ok := decoder.Get(name); ok != withBlitz {
			t.Errorf("expected the %q decoder to be registered: %t, got %t", name, withBlitz, ok)
		}
	}
	if !errors.Is(func() error { _, _, err := decoder.DecodeString(context.Background(), "nope:whatever"); return err }(), decoder.ErrNotSupported) {
		t.Error("expected an unsupported string to be reported as such")
	}
}
