package icons

import (
	"slices"
	"strings"
)

// The names a resource may have, by the icon that suits them.
var guesses = map[string]string{
	"users":          "users members employees staff people",
	"user":           "accounts profiles",
	"contact":        "customers clients contacts leads",
	"building-2":     "teams departments companies organizations",
	"package":        "products items goods",
	"shopping-cart":  "orders carts",
	"store":          "stores shops brands",
	"truck":          "suppliers vendors shipments deliveries",
	"receipt":        "invoices receipts bills",
	"credit-card":    "payments transactions subscriptions",
	"banknote":       "prices expenses",
	"percent":        "coupons discounts",
	"folder":         "categories collections",
	"tags":           "tags labels",
	"file-text":      "posts articles pages documents",
	"files":          "files attachments",
	"newspaper":      "news",
	"image":          "images photos media",
	"video":          "videos",
	"message-square": "comments messages chats",
	"mail":           "emails newsletters",
	"bell":           "notifications alerts",
	"star":           "reviews ratings",
	"calendar":       "events bookings appointments reservations",
	"clipboard-list": "tasks todos",
	"briefcase":      "projects jobs",
	"ticket":         "tickets",
	"graduation-cap": "courses students",
	"book":           "books",
	"map-pin":        "addresses locations",
	"globe":          "countries languages",
	"shield":         "roles permissions",
	"settings":       "settings",
}

// For guesses an icon from a resource's slug, by its last word: "blog-posts"
// are posts. What it doesn't know gets a table.
func For(slug string) string {
	word := slug[strings.LastIndex(slug, "-")+1:]
	for icon, words := range guesses {
		if slices.Contains(strings.Fields(words), word) {
			return icon
		}
	}

	return "table"
}
