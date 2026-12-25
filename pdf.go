package invoiceapi

import (
	"bytes"
	"compress/zlib"
	"embed"
	"fmt"
	"image"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/math/fixed"
)

const (
	pageWidth, pageHeight = 595.28, 841.89 // A4 in points
	black, grey           = "0.13 g", "0.4 g"
)

//go:embed fonts/*.ttf
var fontFiles embed.FS

// face [Private]: one font.
type face struct{ *font.Face }

// loadFaces [Private]: Latin, Khmer, then the fonts of the app.
func loadFaces(weight string, more [][]byte) ([]*face, error) {
	var files [][]byte
	for _, name := range []string{"latin", "khmer"} {
		data, err := fontFiles.ReadFile("fonts/" + name + "-" + weight + ".ttf")
		if err != nil {
			return nil, err
		}
		files = append(files, data)
	}
	var faces []*face
	for i, data := range append(files, more...) {
		f, err := font.ParseTTF(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("invoice-api: font %d: %w", i-1, err)
		}
		faces = append(faces, &face{f})
	}
	return faces, nil
}

// letter [Private]: a drawn shape and the text it stands for, so the PDF can be searched and copied.
type letter struct {
	face *face
	id   font.GID
	text string
	wide int // of the whole group, 1000 = the size of the font
}

// placed [Private]: a letter in a line, in points.
type placed struct {
	letter
	x, y, advance float64
	start         bool // the line can break before it
	space         bool
}

// line [Private]: a shaped text.
type line struct {
	size   float64
	width  float64
	glyphs []placed
}

// drawing [Private]: the pages of one file.
type drawing struct {
	pages  []*bytes.Buffer
	at     int
	shaper shaping.HarfbuzzShaper
	names  map[letter]int
	used   []letter
	images []image.Image
}

// newDrawing [Private]: a file without pages.
func newDrawing() *drawing { return &drawing{names: map[letter]int{}} }

// page [Private]: starts a new page.
func (d *drawing) page() {
	d.pages = append(d.pages, &bytes.Buffer{})
	d.at = len(d.pages) - 1
}

// room [Private]: starts a new page when height does not fit; head writes on top of it.
func (d *drawing) room(y, height float64, head func(y float64) float64) float64 {
	if y-height >= bottom {
		return y
	}
	d.page()
	y = pageHeight - 60
	if head != nil {
		y = head(y)
	}
	return y
}

// shape [Private]: turns a text into placed letters.
func (d *drawing) shape(faces []*face, size float64, text string) line {
	runes := []rune(clean(text))
	out := line{size: size}
	for from := 0; from < len(runes); {
		f := faceOf(faces, runes[from])
		to := from + 1
		for to < len(runes) && (unicode.Is(unicode.M, runes[to]) || unicode.Is(unicode.Cf, runes[to]) || faceOf(faces, runes[to]) == f) {
			to++
		}
		script := language.Latin
		for _, r := range runes[from:to] {
			if s := language.LookupScript(r); s != language.Common && s != language.Inherited {
				script = s
				break
			}
		}
		shaped := d.shaper.Shape(shaping.Input{Text: runes, RunStart: from, RunEnd: to, Direction: di.DirectionLTR, Face: f.Face, Size: fixed.I(1000), Script: script, Language: language.NewLanguage("km")})
		last, first := -1, 0
		for _, g := range shaped.Glyphs {
			points := func(v fixed.Int26_6) float64 { return float64(v) / 64 / 1000 * size }
			p := placed{letter: letter{face: f, id: g.GlyphID}, x: out.width + points(g.XOffset), y: points(g.YOffset), advance: points(g.Advance)}
			if at := g.TextIndex(); at != last { // the first shape of a group carries its text
				last, first = at, len(out.glyphs)
				p.text = string(runes[at:min(at+g.RunesCount(), len(runes))])
				p.start, p.space = true, strings.TrimSpace(p.text) == ""
			}
			out.glyphs = append(out.glyphs, p)
			// Readers put a space after a letter that is narrower than its place.
			out.glyphs[first].wide += g.Advance.Round()
			out.width += p.advance
		}
		from = to
	}
	return out
}

// clean [Private]: control letters become spaces.
func clean(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(text, "?"))
}

// faceOf [Private]: the first font with the letter.
func faceOf(faces []*face, r rune) *face {
	for _, f := range faces {
		if _, ok := f.NominalGlyph(r); ok {
			return f
		}
	}
	return faces[0]
}

// wrap [Private]: cuts a text into lines, at a space when there is one.
func (d *drawing) wrap(faces []*face, size float64, text string, width float64) []line {
	var out []line
	for _, part := range strings.Split(text, "\n") {
		all := d.shape(faces, size, part)
		start, space, begin := 0, -1, 0.0
		cut := func(to int) {
			l := line{size: size}
			for _, g := range all.glyphs[start:to] {
				g.x -= begin
				l.glyphs = append(l.glyphs, g)
				l.width += g.advance
			}
			out, start, space = append(out, l), to, -1
			begin += l.width
		}
		x, group := 0.0, 0
		for i, g := range all.glyphs {
			if g.start {
				group = i
			}
			if g.space {
				space = i + 1
			}
			x += g.advance
			if x-begin > width && !g.space {
				if to := max(space, start); to > start && space > 0 {
					cut(to)
				} else if group > start {
					cut(group)
				}
			}
		}
		cut(len(all.glyphs))
	}
	return out
}

// text [Private]: writes one line; end = x is the right side.
func (d *drawing) text(faces []*face, size float64, text string, x, y float64, color string, end bool) {
	l := d.shape(faces, size, text)
	if end {
		x -= l.width
	}
	d.line(l, x, y, color)
}

// line [Private]: writes a shaped line.
func (d *drawing) line(l line, x, y float64, color string) {
	page := d.pages[d.at]
	fmt.Fprintf(page, "BT %s\n", color)
	font := -1
	for _, g := range l.glyphs {
		n, known := d.names[g.letter]
		if !known {
			n = len(d.used)
			d.names[g.letter] = n
			d.used = append(d.used, g.letter)
		}
		if n/fontSize != font {
			font = n / fontSize
			fmt.Fprintf(page, "/F%d %.2f Tf ", font, l.size)
		}
		fmt.Fprintf(page, "1 0 0 1 %.3f %.3f Tm <%02x> Tj\n", x+g.x, y+g.y, n%fontSize)
	}
	page.WriteString("ET\n")
}

// rule [Private]: draws a thin line.
func (d *drawing) rule(from, to, y float64) {
	fmt.Fprintf(d.pages[d.at], "0.75 G 0.6 w %.2f %.2f m %.2f %.2f l S\n", from, y, to, y)
}

// image [Private]: draws a picture.
func (d *drawing) image(picture image.Image, x, y, width, height float64) {
	fmt.Fprintf(d.pages[d.at], "q %.2f 0 0 %.2f %.2f %.2f cm /I%d Do Q\n", width, height, x, y, len(d.images))
	d.images = append(d.images, picture)
}

const fontSize = 256 // letters in one PDF font

// file [Private]: writes the PDF.
func (d *drawing) file(title string) ([]byte, error) {
	out := &writer{}
	out.WriteString("%PDF-1.5\n%\xe2\xe3\xcf\xd3\n")
	catalog, pages, info, resources := out.next(), out.next(), out.next(), out.next()

	var names strings.Builder
	names.WriteString("<< /Font <<")
	for i := 0; i*fontSize < len(d.used); i++ {
		id, err := out.font(d.used[i*fontSize : min((i+1)*fontSize, len(d.used))])
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&names, " /F%d %d 0 R", i, id)
	}
	names.WriteString(" >> /XObject <<")
	for i, picture := range d.images {
		fmt.Fprintf(&names, " /I%d %d 0 R", i, out.picture(picture))
	}
	names.WriteString(" >> >>")
	out.object(resources, names.String())

	var kids strings.Builder
	for _, page := range d.pages {
		content := out.stream("", page.Bytes())
		id := out.next()
		out.object(id, fmt.Sprintf("<< /Type /Page /Parent %d 0 R /Contents %d 0 R >>", pages, content))
		fmt.Fprintf(&kids, "%d 0 R ", id)
	}
	out.object(pages, fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] /MediaBox [0 0 %.2f %.2f] /Resources %d 0 R >>", len(d.pages), kids.String(), pageWidth, pageHeight, resources))
	out.object(info, "<< /Title <FEFF"+hex16(clean(title))+"> >>")
	out.object(catalog, fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", pages))

	start := out.Len()
	fmt.Fprintf(out, "xref\n0 %d\n0000000000 65535 f \n", len(out.places)+1)
	for _, place := range out.places {
		fmt.Fprintf(out, "%010d 00000 n \n", place)
	}
	fmt.Fprintf(out, "trailer << /Size %d /Root %d 0 R /Info %d 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(out.places)+1, catalog, info, start)
	return out.Bytes(), nil
}

// writer [Private]: PDF objects and their places.
type writer struct {
	bytes.Buffer
	places []int
}

// next [Private]: reserves an object number.
func (w *writer) next() int {
	w.places = append(w.places, 0)
	return len(w.places)
}

// object [Private]: writes an object.
func (w *writer) object(id int, body string) {
	w.places[id-1] = w.Len()
	fmt.Fprintf(w, "%d 0 obj\n%s\nendobj\n", id, body)
}

// stream [Private]: writes packed data and returns its number.
func (w *writer) stream(fields string, data []byte) int {
	var packed bytes.Buffer
	z := zlib.NewWriter(&packed)
	_, _ = z.Write(data) // a buffer never fails
	_ = z.Close()
	id := w.next()
	w.object(id, fmt.Sprintf("<< %s /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream", fields, packed.Len(), packed.Bytes()))
	return id
}

// hex16 [Private]: text as UTF-16 in hex.
func hex16(text string) string {
	var b strings.Builder
	for _, unit := range utf16.Encode([]rune(text)) {
		fmt.Fprintf(&b, "%04X", unit)
	}
	return b.String()
}

// font [Private]: writes up to 256 letters as a font of drawings, so every script works in every reader.
func (w *writer) font(letters []letter) (int, error) {
	var shapes, codes, widths, texts strings.Builder
	for i, l := range letters {
		scale := 1000 / float64(l.face.Upem())
		var path bytes.Buffer
		fmt.Fprintf(&path, "%d 0 d0\n", l.wide)
		outline, ok := l.face.GlyphData(l.id).(font.GlyphOutline)
		if !ok {
			return 0, fmt.Errorf("invoice-api: the letter %q has no outline, use another font", l.text)
		}
		outlinePath(&path, outline, scale)
		fmt.Fprintf(&shapes, "/g%d %d 0 R ", i, w.stream("", path.Bytes()))
		fmt.Fprintf(&codes, "/g%d ", i)
		fmt.Fprintf(&widths, "%d ", l.wide)
		if i%100 == 0 { // 100 at most in one block
			if i > 0 {
				texts.WriteString("endbfchar\n")
			}
			fmt.Fprintf(&texts, "%d beginbfchar\n", min(100, len(letters)-i))
		}
		fmt.Fprintf(&texts, "<%02x> <%s>\n", i, hex16(l.text))
	}
	unicode := w.stream("", []byte("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n/CMapName /A def\n/CMapType 2 def\n1 begincodespacerange\n<00> <ff>\nendcodespacerange\n"+texts.String()+"endbfchar\nendcmap\nend\nend\n"))
	id := w.next()
	w.object(id, fmt.Sprintf("<< /Type /Font /Subtype /Type3 /FontBBox [0 0 0 0] /FontMatrix [0.001 0 0 0.001 0 0] /CharProcs << %s>> /Encoding << /Type /Encoding /Differences [0 %s] >> /FirstChar 0 /LastChar %d /Widths [%s] /Resources << >> /ToUnicode %d 0 R >>",
		shapes.String(), codes.String(), len(letters)-1, widths.String(), unicode))
	return id, nil
}

// outlinePath [Private]: writes the outline of a letter as PDF curves.
func outlinePath(path *bytes.Buffer, outline font.GlyphOutline, scale float64) {
	var x, y float64
	to := func(p opentype.SegmentPoint) (float64, float64) { return float64(p.X) * scale, float64(p.Y) * scale }
	for i, s := range outline.Segments {
		ax, ay := to(s.Args[0])
		switch s.Op {
		case opentype.SegmentOpMoveTo:
			if i > 0 {
				path.WriteString("h\n")
			}
			fmt.Fprintf(path, "%.2f %.2f m\n", ax, ay)
			x, y = ax, ay
		case opentype.SegmentOpLineTo:
			fmt.Fprintf(path, "%.2f %.2f l\n", ax, ay)
			x, y = ax, ay
		case opentype.SegmentOpQuadTo: // PDF only has curves with two handles
			bx, by := to(s.Args[1])
			fmt.Fprintf(path, "%.2f %.2f %.2f %.2f %.2f %.2f c\n", x+(ax-x)*2/3, y+(ay-y)*2/3, bx+(ax-bx)*2/3, by+(ay-by)*2/3, bx, by)
			x, y = bx, by
		case opentype.SegmentOpCubeTo:
			bx, by := to(s.Args[1])
			cx, cy := to(s.Args[2])
			fmt.Fprintf(path, "%.2f %.2f %.2f %.2f %.2f %.2f c\n", ax, ay, bx, by, cx, cy)
			x, y = cx, cy
		}
	}
	if len(outline.Segments) > 0 {
		path.WriteString("h f\n")
	}
}

// picture [Private]: writes an image on white.
func (w *writer) picture(picture image.Image) int {
	b := picture.Bounds()
	pixels := make([]byte, 0, b.Dx()*b.Dy()*3)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := picture.At(x, y).RGBA()
			for _, v := range []uint32{r, g, bl} {
				pixels = append(pixels, byte((v+0xffff-a)>>8))
			}
		}
	}
	return w.stream(fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8", b.Dx(), b.Dy()), pixels)
}
