package invoiceapi

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPDF(t *testing.T) {
	picture := image.NewNRGBA(image.Rect(0, 0, 60, 30))
	for i := range 60 {
		picture.Set(i, i/2, color.NRGBA{200, 60, 40, 255})
	}
	var logo bytes.Buffer
	if err := png.Encode(&logo, picture); err != nil {
		t.Fatal(err)
	}
	m := New(Config{Logo: logo.Bytes(), Zone: time.UTC, From: Party{"Sok Shop", []string{"ផ្ទះលេខ ១២ ផ្លូវ ២៧១ ភ្នំពេញ"}}, Text: map[string]string{"Item": "ទំនិញ"}})
	if _, err := m.PDF(Invoice{Number: "1", Items: []Item{{"a", 1, 1}}}); err == nil {
		t.Error("works without Init")
	}
	if err := m.Init(); err != nil {
		t.Fatal(err)
	}
	if _, err := m.PDF(Invoice{Number: "1"}); err == nil {
		t.Error("a bill without items")
	}
	in := Invoice{Number: "2026-001", Date: time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC), Paid: time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC), To: Party{Name: "សុខ ស្រីមុំ", Lines: []string{"user@example.com"}},
		Items: []Item{{"Cotton shirt (red), size M \\ ok", 2, 1250}, {"ក្រមាខ្មែរត្បាញដោយដៃពីខេត្តតាកែវ ពណ៌ក្រហម និងពណ៌ស ប្រវែងមួយម៉ែត្រកន្លះ សម្រាប់បុរស និងស្ត្រី", 1, 600}, {strings.Repeat("long", 60), 1, 0}},
		Fees:  []Fee{{"Shipping", 150}, {"Coupon NEW10", -310}}, Note: "សូមអរគុណ! Thank you € ៛ 漢"}
	for i := range 60 {
		in.Items = append(in.Items, Item{fmt.Sprint("Thing ", i), 1, 0})
	}
	if in.Total() != 2940 {
		t.Error(in.Total())
	}
	file, err := m.PDF(in)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "a.pdf")
	if own := os.Getenv("INVOICE_OUT"); own != "" {
		path = own
	}
	if err := os.WriteFile(path, file, 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("pdftotext", "-layout", path, "-").CombinedOutput()
	if err != nil {
		t.Skip("no pdftotext: ", err)
	}
	text := string(out)
	for _, want := range []string{"Receipt", "2026-001", "Sok Shop", "ភ្នំពេញ", "ទំនិញ", "Cotton shirt (red), size M \\ ok", "25.00 USD", "-3.10 USD", "29.40 USD", "1 / 3", "3 / 3", "Thing 59", "សូមអរគុណ"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is not in the PDF", want)
		}
	}
	if strings.Contains(text, "rror") {
		t.Error(text)
	}
	if strings.Count(text, "ទំនិញ") < 2 {
		t.Error("the second page has no table head")
	}
}

func TestMoney(t *testing.T) {
	for want, got := range map[string]string{"12.50 USD": Money(1250, "USD"), "-0.05 USD": Money(-5, "USD"), "1,234,567.00 USD": Money(123456700, "USD"), "40,000 KHR": Money(40000, "KHR"), "999 KHR": Money(999, "KHR")} {
		if got != want {
			t.Error(got, want)
		}
	}
}
