// Package invoiceapi:
//
//	invoices := invoiceapi.New(invoiceapi.Config{From: invoiceapi.Party{Name: "Sok Shop", Lines: []string{"Street 271, Phnom Penh"}}})
//	err := invoices.Init()
//	pdf, err := invoices.PDF(invoiceapi.Invoice{Number: "2026-001", To: buyer, Items: items, Currency: "USD"})
//
// Custom: Config{Logo: png, Text: map[string]string{"Invoice": "វិក្កយបត្រ"}, Fonts: [][]byte{chinese}}
package invoiceapi

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"strconv"
	"time"
)

// Config [Public]: settings.
type Config struct {
	From  Party             // your shop
	Logo  []byte            // PNG or JPEG
	Text  map[string]string // {"Invoice": "វិក្កយបត្រ"}, English word -> your word
	Fonts [][]byte          // TTF or OTF files for more letters; Latin and Khmer are inside
	Zone  *time.Location    // time.Local (default)
}

// Party [Public]: a seller or buyer.
type Party struct {
	Name  string
	Lines []string // address, phone, tax number
}

// Item [Public]: one line of the table.
type Item struct {
	Name     string
	Quantity int64
	Cents    int64 // price of one; KHR: riel
}

// Fee [Public]: shipping, tax or a discount below zero.
type Fee struct {
	Name  string
	Cents int64
}

// Invoice [Public]: a bill, or a receipt when it is paid.
type Invoice struct {
	Number   string    // required, "2026-001"
	Title    string    // "Invoice" (default), "Receipt" with Paid
	Date     time.Time // now (default)
	Due      time.Time // zero = no line
	Paid     time.Time // zero = not paid
	From     Party     // another seller than Config.From
	To       Party
	Items    []Item // required
	Fees     []Fee
	Currency string // "USD" (default) | "KHR" | ...
	Note     string // "Thank you"
}

// Total [Public]: returns the price of all items and fees.
func (i Invoice) Total() int64 {
	total := i.subtotal()
	for _, fee := range i.Fees {
		total += fee.Cents
	}
	return total
}

// subtotal [Private]: returns the price of the items.
func (i Invoice) subtotal() int64 {
	total := int64(0)
	for _, item := range i.Items {
		total += item.Quantity * item.Cents
	}
	return total
}

// Module [Public]: makes PDF bills.
type Module struct {
	config        Config
	regular, bold []*face
	logo          image.Image
}

// New [Public]: creates the module.
func New(config Config) *Module {
	if config.Zone == nil {
		config.Zone = time.Local
	}
	return &Module{config: config}
}

// Init [Public]: reads the fonts and the logo.
func (m *Module) Init() error {
	var err error
	if m.regular, err = loadFaces("regular", m.config.Fonts); err != nil {
		return err
	}
	if m.bold, err = loadFaces("bold", m.config.Fonts); err != nil {
		return err
	}
	if len(m.config.Logo) > 0 {
		size, _, err := image.DecodeConfig(bytes.NewReader(m.config.Logo))
		if err == nil && size.Width*size.Height > 4_000_000 {
			err = errors.New("4 million pixels at most")
		}
		if err == nil {
			m.logo, _, err = image.Decode(bytes.NewReader(m.config.Logo))
		}
		if err != nil {
			return fmt.Errorf("invoice-api: Logo: %w", err)
		}
	}
	return nil
}

// Money [Public]: 1250, "USD" -> "12.50 USD"; 40000, "KHR" -> "40,000 KHR".
func Money(cents int64, currency string) string {
	sign, part := "", ""
	if cents < 0 {
		sign, cents = "-", -cents
	}
	if currency != "KHR" {
		part, cents = fmt.Sprintf(".%02d", cents%100), cents/100
	}
	whole := strconv.FormatInt(cents, 10)
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	return sign + whole + part + " " + currency
}

// text [Private]: returns the word of Config.Text.
func (m *Module) text(word string) string {
	if own := m.config.Text[word]; own != "" {
		return own
	}
	return word
}

const (
	left, right = 48.0, pageWidth - 48.0
	bottom      = 72.0
	quantityX   = right - 200 // right side of the column
	priceX      = right - 95
	nameWidth   = quantityX - 55 - left
)

// PDF [Public]: returns the finished file.
func (m *Module) PDF(in Invoice) ([]byte, error) {
	if m.regular == nil {
		return nil, errors.New("invoice-api: call Init first")
	}
	if in.Number == "" || len(in.Items) == 0 || len(in.Items) > 5000 {
		return nil, errors.New("invoice-api: Number and 1 to 5000 Items are required")
	}
	if in.Currency == "" {
		in.Currency = "USD"
	}
	if in.Date.IsZero() {
		in.Date = time.Now()
	}
	if in.Title == "" {
		in.Title = "Invoice"
		if !in.Paid.IsZero() {
			in.Title = "Receipt"
		}
	}
	d := newDrawing()
	d.page()
	y := m.head(d, in)
	y = m.table(d, in, y)
	y = m.totals(d, in, y)
	if in.Note != "" {
		y -= 24
		for _, line := range d.wrap(m.regular, 10, in.Note, right-left) {
			y = d.room(y, 14, nil)
			d.line(line, left, y, black)
			y -= 14
		}
	}
	for i := range d.pages {
		d.at = i
		d.text(m.regular, 8, fmt.Sprintf("%s   %d / %d", in.Number, i+1, len(d.pages)), right, 36, grey, true)
	}
	return d.file(m.text(in.Title) + " " + in.Number)
}

// head [Private]: writes logo, names and dates and returns the place below.
func (m *Module) head(d *drawing, in Invoice) float64 {
	y := pageHeight - 60.0
	if m.logo != nil {
		size := m.logo.Bounds().Size()
		scale := min(150/float64(size.X), 56/float64(size.Y))
		d.image(m.logo, left, y+14-float64(size.Y)*scale, float64(size.X)*scale, float64(size.Y)*scale)
		y -= 62
	}
	d.text(m.bold, 20, m.text(in.Title), left, y, black, false)
	side := y
	for _, row := range [][2]string{{"Number", in.Number}, {"Date", m.day(in.Date)}, {"Due", m.day(in.Due)}, {"Paid", m.day(in.Paid)}} {
		if row[1] != "" {
			d.text(m.regular, 10, m.text(row[0]), right-190, side, grey, false)
			d.text(m.regular, 10, row[1], right, side, black, true)
			side -= 16
		}
	}
	y = min(y-34, side-18)
	end := y
	from := in.From
	if from.Name == "" {
		from = m.config.From
	}
	for i, party := range []Party{from, in.To} {
		x, line := left+float64(i)*(right-left)/2, y
		if party.Name == "" {
			continue
		}
		d.text(m.regular, 9, m.text([]string{"From", "To"}[i]), x, line, grey, false)
		line -= 16
		for n, text := range append([]string{party.Name}, party.Lines...) {
			faces := m.regular
			if n == 0 {
				faces = m.bold
			}
			for _, part := range d.wrap(faces, 10, text, (right-left)/2-16) {
				if line > bottom {
					d.line(part, x, line, black)
				}
				line -= 15
			}
		}
		end = min(end, line)
	}
	return max(end-16, bottom)
}

// day [Private]: "2026-12-25", "" for no time.
func (m *Module) day(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(m.config.Zone).Format("2006-01-02")
}

// table [Private]: writes the items, the head again on every page.
func (m *Module) table(d *drawing, in Invoice, y float64) float64 {
	head := func(y float64) float64 {
		d.text(m.bold, 9, m.text("Item"), left, y, grey, false)
		d.text(m.bold, 9, m.text("Quantity"), quantityX, y, grey, true)
		d.text(m.bold, 9, m.text("Price"), priceX, y, grey, true)
		d.text(m.bold, 9, m.text("Total"), right, y, grey, true)
		d.rule(left, right, y-7)
		return y - 23
	}
	y = head(d.room(y, 60, nil))
	for _, item := range in.Items {
		for i, line := range d.wrap(m.regular, 10, item.Name, nameWidth) {
			y = d.room(y, 15, head)
			d.line(line, left, y, black)
			if i == 0 {
				d.text(m.regular, 10, strconv.FormatInt(item.Quantity, 10), quantityX, y, black, true)
				d.text(m.regular, 10, Money(item.Cents, in.Currency), priceX, y, black, true)
				d.text(m.regular, 10, Money(item.Cents*item.Quantity, in.Currency), right, y, black, true)
			}
			y -= 15
		}
		y -= 4
	}
	d.rule(left, right, y+7)
	return y - 9
}

// totals [Private]: writes fees and the total.
func (m *Module) totals(d *drawing, in Invoice, y float64) float64 {
	row := func(faces []*face, size float64, name string, cents int64) {
		for i, line := range d.wrap(faces, size, name, 190) {
			y = d.room(y, 18, nil)
			d.line(line, right-300, y, black)
			if i == 0 {
				d.text(faces, size, Money(cents, in.Currency), right, y, black, true)
			}
			y -= 17
		}
	}
	if len(in.Fees) > 0 {
		row(m.regular, 10, m.text("Subtotal"), in.subtotal())
		for _, fee := range in.Fees {
			row(m.regular, 10, m.text(fee.Name), fee.Cents)
		}
	}
	y -= 2
	row(m.bold, 12, m.text("Total"), in.Total())
	return y
}
