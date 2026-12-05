// Package pdf supplies a pdf encoder for iv.
//
// A document that ivy opens, such as a docx or a pdf, writes its own pages
// through the PDF writer of ivy, with their text as text and their paths and
// their images as vectors (D55). The encoder puts any other image on a page
// with the PDF writer of okage, which ivy writes with, and keeps the pixels
// of the image as they are (D67). The page is the size of the image, or
// --pdf-page with a margin of --pdf-margin.
//
// See: https://github.com/xo/okage
package pdf

import (
	"context"
	"fmt"
	"image"
	"image/draw"
	"io"
	"strings"

	"github.com/kenshaw/iv/encoder"
	"github.com/kenshaw/iv/ivctx"
	"github.com/kenshaw/iv/ivimg"
	"github.com/xo/okage/path"
	"github.com/xo/okage/pdf"
)

func init() {
	encoder.Register(
		"pdf",
		encoder.Desc("Portable Document Format"),
		encoder.Source(source),
		encoder.Encoder(encode),
	)
}

// Writer is an image that writes itself as a pdf, such as a document that
// ivy opens.
type Writer interface {
	WritePDF(ctx context.Context, w io.Writer) error
}

// source writes img as a pdf when img writes itself as one. A document is
// paper, so it is not scaled to the display, and it has its own background.
func source(ctx context.Context, w io.Writer, img image.Image) (bool, error) {
	pw, ok := img.(Writer)
	if !ok {
		return false, nil
	}
	if err := pw.WritePDF(ctx, w); err != nil {
		return true, fmt.Errorf("pdf encode: %w", err)
	}
	return true, nil
}

// pageSize is the size of a page, in points.
type pageSize struct {
	w, h float64
}

// pageSizes are the page geometries the encoder accepts, by name. The zero
// value is the default: one page the size of the image, which is what a
// picture wants and what a rendered document wants when it is short.
var pageSizes = map[string]pageSize{
	"fit":    {},
	"a4":     {595.276, 841.890},
	"letter": {612, 792},
}

// PageSizes returns the page geometry names, for error messages.
func PageSizes() []string {
	return []string{"fit", "a4", "letter"}
}

// ptPerPx is the size of a pixel of the image on a page, in points. A pixel
// is 1/96 of an inch, the pixel of css, and a point is 1/72 of an inch.
const ptPerPx = 72.0 / 96.0

// strip is one page of the pdf: the rows of the image that it holds, the
// size of the page, and the rectangle of the page that the rows fill. The
// origin of a page is its top left corner, and y goes down.
type strip struct {
	src  image.Rectangle
	page pageSize
	x, y float64
	w, h float64
}

// layout cuts an image of size into the pages of page, with a margin of
// margin points. With the zero page, it gives one page the size of the
// image. With a named page, the image fills the width of the page inside the
// margin, and each page holds as many rows as fit. The cut goes through the
// image wherever a page ends.
func layout(size image.Point, page pageSize, margin float64) ([]strip, error) {
	if page == (pageSize{}) {
		w, h := float64(size.X)*ptPerPx, float64(size.Y)*ptPerPx
		return []strip{{
			src:  image.Rectangle{Max: size},
			page: pageSize{w, h},
			w:    w,
			h:    h,
		}}, nil
	}
	cw, ch := page.w-2*margin, page.h-2*margin
	if cw <= 0 || ch <= 0 {
		return nil, fmt.Errorf("margin %gpt leaves no room on a page of %gx%gpt", margin, page.w, page.h)
	}
	scale := cw / float64(size.X)
	rows := max(int(ch/scale), 1)
	var strips []strip
	for y := 0; y < size.Y; y += rows {
		h := min(rows, size.Y-y)
		strips = append(strips, strip{
			src:  image.Rect(0, y, size.X, y+h),
			page: page,
			x:    margin,
			y:    margin,
			w:    cw,
			h:    float64(h) * scale,
		})
	}
	return strips, nil
}

// encode writes the image as a pdf.
func encode(ctx context.Context, w io.Writer, img image.Image) error {
	c := ivctx.Get(ctx)
	page, ok := pageSizes[strings.ToLower(strings.TrimSpace(c.PDFPage))]
	if !ok {
		return fmt.Errorf("pdf encode: unknown page size %q (available: %s)", c.PDFPage, strings.Join(PageSizes(), ", "))
	}
	rgba := toRGBA(img)
	size := rgba.Bounds().Size()
	if size.X <= 0 || size.Y <= 0 {
		return fmt.Errorf("pdf encode: empty image %v", size)
	}
	strips, err := layout(size, page, float64(c.PDFMargin))
	if err != nil {
		return fmt.Errorf("pdf encode: %w", err)
	}
	ivctx.Logf(ctx, "pdf encode: %v on %d page(s) of %gx%gpt", size, len(strips), strips[0].page.w, strips[0].page.h)
	doc := pdf.NewDocument()
	for i, s := range strips {
		if err := drawStrip(doc, rgba, s); err != nil {
			return fmt.Errorf("pdf encode: page %d: %w", i+1, err)
		}
	}
	if err := doc.Finish(w); err != nil {
		return fmt.Errorf("pdf encode: %w", err)
	}
	return nil
}

// drawStrip adds the page of s to doc, and draws the rows of img that s
// holds on it. The pdf holds the pixels as they are, and a reader does not
// smooth them when it scales the page, so a QR code keeps its sharp edges.
func drawStrip(doc *pdf.Document, img *image.RGBA, s strip) error {
	settings, ok := pdf.PageSettingsFromWH(float32(s.page.w), float32(s.page.h))
	if !ok {
		return fmt.Errorf("invalid page size %gx%gpt", s.page.w, s.page.h)
	}
	size, ok := path.SizeFromWH(float32(s.w), float32(s.h))
	if !ok {
		return fmt.Errorf("invalid image size %gx%gpt", s.w, s.h)
	}
	pi, err := pdf.ImageFromImage(img.SubImage(s.src), false)
	if err != nil {
		return err
	}
	p := doc.StartPage(settings)
	sf := p.Surface()
	sf.PushTransform(path.TransformFromTranslate(float32(s.x), float32(s.y)))
	sf.DrawImage(pi, size)
	sf.Pop()
	sf.Finish()
	p.Finish()
	return nil
}

// toRGBA returns the image as a [image.RGBA], converting only when it is not
// one already -- every decoder that renders rather than decodes hands one
// back, so the common path copies nothing.
func toRGBA(img image.Image) *image.RGBA {
	img = ivimg.Unwrap(img)
	if rgba, ok := img.(*image.RGBA); ok && rgba.Rect.Min == (image.Point{}) {
		return rgba
	}
	b := img.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
	return rgba
}
