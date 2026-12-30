# invoice-api: Invoices and receipts as PDF

**[Example](https://sornisith.github.io/example/invoice-api)**

Makes a clean A4 PDF in Go, without another program. Latin and Khmer letters are inside, text can be copied.

## Configuration

```go
invoices := invoiceapi.New(invoiceapi.Config{From: invoiceapi.Party{Name: "Sok Shop", Lines: []string{"Street 271, Phnom Penh"}}})
err := invoices.Init()
pdf, err := invoices.PDF(invoiceapi.Invoice{
	Number: "2026-001", To: invoiceapi.Party{Name: "Eve"}, Paid: time.Now(),
	Items: []invoiceapi.Item{{Name: "Cotton shirt", Quantity: 2, Cents: 1250}},
	Fees:  []invoiceapi.Fee{{Name: "Shipping", Cents: 150}},
})
```

### Config

| Field | Type | Default |
| --- | --- | --- |
| `From` | `invoiceapi.Party` | your shop: `Name`, `Lines` |
| `Logo` | `[]byte` | none; PNG or JPEG |
| `Text` | `map[string]string` | English |
| `Fonts` | `[][]byte` | none; TTF or OTF files for more letters |
| `Zone` | `*time.Location` | `time.Local` |

## Custom

```go
invoiceapi.Invoice{From: invoiceapi.Party{Name: "Ann Shop"}, To: buyer, Items: items} // another seller than Config.From
```

```go
invoiceapi.Config{Text: map[string]string{"Invoice": "វិក្កយបត្រ", "Total": "សរុប"}, Logo: png}

r.GET("/invoice/:id", auth.RequireAuth(), func(c *gin.Context) {
	pdf, err := invoices.PDF(invoiceOf(c.Param("id")))
	if err != nil {
		c.AbortWithStatus(500)
		return
	}
	c.Data(200, "application/pdf", pdf)
})
mailapi.Message{Files: []mailapi.File{{Name: "invoice.pdf", Data: pdf}}} // with the email
```

## API

- `invoiceapi.New(config Config) *Module`, `(m *Module) Init() error`, `PDF(Invoice) ([]byte, error)`
- `invoiceapi.Invoice`: `Number`, `Title`, `Date`, `Due`, `Paid`, `To`, `Items`, `Fees`, `Currency`, `Note`; `Total() int64`
- `invoiceapi.Money(cents int64, currency string) string`: `"12.50 USD"`, `"40,000 KHR"`

## Limits

- `Paid` changes the title to "Receipt".
- Letters that no font has are shown as boxes: add a font with `Fonts`.
- It does not count invoice numbers. The law of your country can ask for numbers without gaps.
- Fonts: [THIRD_PARTY.md](THIRD_PARTY.md).
