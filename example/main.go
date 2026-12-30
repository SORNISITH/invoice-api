// Demo of invoice-api: go run ./example, then open http://127.0.0.1:8122
package main

import (
	_ "embed"
	"html/template"
	"log"
	"net/http"
	"time"

	invoiceapi "github.com/SORNISITH/invoice-api"
	themeui "github.com/SORNISITH/theme-ui"
	"github.com/gin-gonic/gin"
)

//go:embed index.html
var pageText string

var page = template.Must(template.New("page").Parse(pageText))

// check [Private]: stops the demo on a setup error.
func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	r := gin.New()
	check(themeui.New(themeui.Config{Router: r, Pick: func(c *gin.Context) themeui.Theme {
		name, _ := c.Cookie("theme")
		theme, _ := themeui.Find(name)
		return theme
	}}).Init())
	r.GET("/", func(c *gin.Context) {
		if name, set := c.GetQuery("theme"); set {
			if theme, ok := themeui.Find(name); ok {
				c.SetCookie("theme", theme.Name, 0, "/", "", false, true)
			} else {
				c.SetCookie("theme", "", -1, "/", "", false, true)
			}
			c.Redirect(http.StatusSeeOther, "/")
			return
		}
		name, _ := c.Cookie("theme")
		theme, _ := themeui.Find(name)
		c.Header("Content-Type", "text/html; charset=utf-8")
		if err := page.Execute(c.Writer, gin.H{"Themes": themeui.Themes, "Theme": theme}); err != nil {
			log.Print(err)
		}
	})
	invoices := invoiceapi.New(invoiceapi.Config{
		From: invoiceapi.Party{Name: "Sok Shop", Lines: []string{"Street 271, Phnom Penh", "+855 12 345 678"}},
		Zone: time.UTC,
	})
	check(invoices.Init())
	r.GET("/invoice.pdf", func(c *gin.Context) {
		now := time.Now().UTC()
		pdf, err := invoices.PDF(invoiceapi.Invoice{
			Number: "2026-001",
			Date:   now,
			Due:    now.AddDate(0, 0, 14),
			To:     invoiceapi.Party{Name: "Dara Sok", Lines: []string{"dara@example.com", "House 12, Street 271"}},
			Items: []invoiceapi.Item{
				{Name: "Cotton shirt", Quantity: 2, Cents: 1250},
				{Name: "ក្រមាខ្មែរ", Quantity: 1, Cents: 1800},
			},
			Fees: []invoiceapi.Fee{{Name: "Shipping", Cents: 150}},
			Note: "Thank you for your order!",
		})
		if err != nil {
			c.String(http.StatusInternalServerError, err.Error())
			return
		}
		c.Header("Content-Disposition", `inline; filename="invoice-2026-001.pdf"`)
		c.Data(http.StatusOK, "application/pdf", pdf)
	})
	check(r.Run("127.0.0.1:8122"))
}
