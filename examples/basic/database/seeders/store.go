package seeders

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/models"
)

// Each category has 16 products, 128 in all.
var shelves = []struct {
	name, slug string
	products   []string
}{
	{"Kitchen", "kitchen", []string{"Cast iron skillet", "Chef's knife", "Walnut cutting board", "Stoneware mixing bowls", "Copper saucepan", "French press", "Linen apron", "Salad servers", "Spice grinder", "Enamel casserole", "Bread tin", "Measuring cups", "Pour-over kettle", "Olive wood spoons", "Glass storage jars", "Kitchen scale"}},
	{"Bedroom", "bedroom", []string{"Percale sheet set", "Down pillow", "Weighted blanket", "Linen duvet cover", "Bedside lamp", "Silk sleep mask", "Mattress topper", "Cotton throw", "Oak nightstand", "Under-bed storage", "Alarm clock", "Cedar hangers", "Velvet cushion", "Flannel pillowcases", "Bed tray", "Wool blanket"}},
	{"Bathroom", "bathroom", []string{"Waffle towel set", "Bamboo bath mat", "Ceramic soap dish", "Shower caddy", "Cotton bathrobe", "Teak shower stool", "Toothbrush holder", "Laundry hamper", "Face cloths", "Bath brush", "Glass dispenser", "Shaving mirror", "Towel ladder", "Pumice stone", "Shower curtain", "Hair turban"}},
	{"Living room", "living-room", []string{"Jute rug", "Floor cushion", "Linen curtains", "Coffee table tray", "Ceramic vase", "Bookends", "Wall clock", "Picture frames", "Magazine rack", "Candle holders", "Knitted pouf", "Side table", "Plant stand", "Woven basket", "Coasters", "Fireplace matches"}},
	{"Office", "office", []string{"Dotted notebook", "Fountain pen", "Desk organiser", "Monitor riser", "Leather desk pad", "Task lamp", "Cork board", "Letter tray", "Pencil pot", "Cable clips", "Paper knife", "Weekly planner", "Laptop stand", "Wrist rest", "Document box", "Brass ruler"}},
	{"Garden", "garden", []string{"Pruning shears", "Watering can", "Kneeling pad", "Terracotta pots", "Seed trays", "Garden gloves", "Hand trowel", "Bird feeder", "Hose reel", "Plant labels", "Twine dispenser", "Herb planter", "Compost caddy", "Folding stool", "Dibber", "Leaf rake"}},
	{"Lighting", "lighting", []string{"Paper pendant", "Brass wall light", "Festoon string", "Rechargeable lantern", "Arc floor lamp", "Beeswax candles", "Clip reading light", "Opal globe lamp", "Tea light set", "Outdoor sconce", "Linen lampshade", "Night light", "Dimmer plug", "Filament bulbs", "Hurricane lamp", "Picture light"}},
	{"Pantry", "pantry", []string{"Single origin coffee", "Loose leaf tea", "Wildflower honey", "Sea salt flakes", "Extra virgin olive oil", "Balsamic vinegar", "Saffron threads", "Dark chocolate", "Fig preserve", "Smoked paprika", "Vanilla pods", "Maple syrup", "Arborio rice", "Dried porcini", "Cocoa powder", "Matcha tin"}},
}

// Longer than any table has room for.
var longName = string([]rune("Hand-finished solid walnut serving board with a juice groove, rounded feet, a hanging loop of vegetable-tanned leather, food-safe oil, and a care card that explains how to keep the grain looking its best for many years")[:200])

func categories(ctx context.Context) error {
	var rows []db.Values
	for i, shelf := range shelves {
		rows = append(rows, stamp(ctx, db.Values{
			"id": i + 1, "name": shelf.name, "slug": shelf.slug, "description": "Everything for the " + strings.ToLower(shelf.name) + ".",
		}, time.Duration(300-i)*24*time.Hour))
	}

	return insert(ctx, "categories", rows)
}

func products(ctx context.Context) error {
	var rows []db.Values
	for c, shelf := range shelves {
		for n, name := range shelf.products {
			// Spreads each shelf's products across the dates.
			i := n*len(shelves) + c
			status, currency, amount := models.Live, "EUR", 450+(i*737)%24000
			switch {
			case i%11 == 3:
				status = models.Draft
			case i%17 == 5:
				status = models.Archived
			}
			switch name {
			case "Matcha tin":
				currency, amount = "JPY", 1800
			case "Saffron threads":
				currency, amount = "KWD", 4250
			case "Wool blanket":
				name = "50% wool blanket"
			case "Walnut cutting board":
				name = longName
			}

			row := db.Values{
				"id": i + 1, "name": name, "category_id": c + 1, "status": status,
				"price_amount": amount, "price_currency": currency, "stock": (i * 13) % 140,
			}
			if name == "Hair turban" {
				row = db.Values{
					"id": i + 1, "name": name, "category_id": nil, "status": nil,
					"price_amount": nil, "price_currency": nil, "stock": nil,
				}
			}
			// One has a text too long for a line.
			row["description"] = nil
			if name == "Jute rug" {
				row["description"] = "Handwoven from natural jute. It sheds a little at first, which stops after a few weeks of use.\n\nShake it out instead of washing it, and keep it away from standing water."
			}
			age := time.Duration(i*19+2) * time.Hour
			stocked(ctx, row, i, status, age)
			rows = append(rows, stamp(ctx, row, age))
		}
	}

	if err := insert(ctx, "products", rows); err != nil {
		return err
	}

	return prints(ctx)
}

var tagNames = []string{"Bestseller", "Gift idea", "Handmade", "Natural", "New in", "Sale"}

// The first two products have two tags each.
func tags(ctx context.Context) error {
	var rows, links []db.Values
	for i, name := range tagNames {
		rows = append(rows, stamp(ctx, db.Values{"id": i + 1, "name": name}, time.Duration(200-i)*24*time.Hour))
	}
	for _, link := range [][2]int{{1, 1}, {1, 3}, {2, 2}, {2, 4}} {
		links = append(links, db.Values{"product_id": link[0], "tag_id": link[1]})
	}
	if err := insert(ctx, "tags", rows); err != nil {
		return err
	}

	return insert(ctx, "product_tag", links)
}

// prints adds as many drafts as BASIC_SAMPLE_PRINTS says, for trying a list
// that is longer than one request can act on.
func prints(ctx context.Context) error {
	n, _ := strconv.Atoi(os.Getenv("BASIC_SAMPLE_PRINTS"))
	var rows []db.Values
	for i := 1; i <= n; i++ {
		age := time.Duration(400*24+i) * time.Hour
		row := db.Values{
			"id": 1000 + i, "name": fmt.Sprintf("Sample print %04d", i), "category_id": 1, "status": models.Draft,
			"price_amount": 900, "price_currency": "EUR", "stock": 1 + i%40,
		}
		stocked(ctx, row, i, models.Draft, age)
		rows = append(rows, stamp(ctx, row, age))
		if len(rows) == 200 || i == n {
			if err := insert(ctx, "products", rows); err != nil {
				return err
			}
			rows = rows[:0]
		}
	}

	return nil
}

// What only a product's own page shows.
func stocked(ctx context.Context, row db.Values, i int, status models.ProductStatus, age time.Duration) {
	row["weight"], row["restocked_at"], row["available_on"] = nil, nil, nil
	if row["stock"] == nil {
		return
	}
	row["weight"] = fmt.Sprintf("%d.%03d", i%9, (i*125)%1000)
	// A fraction of a second, which the form's input can't show.
	row["restocked_at"] = date.Now(ctx).Add(-age / 2).UTC().Truncate(time.Second).Add(123456 * time.Microsecond)
	if status == models.Draft {
		row["available_on"] = date.Of(date.Now(ctx).Add(30 * 24 * time.Hour))
	}
}

var (
	// 15 in the EU, 13 in the US and 12 in Asia Pacific.
	people = []struct {
		region string
		names  []string
	}{
		{"eu", []string{"Amélie Laurent", "Björn Eriksson", "Chiara Romano", "Dieter Vogel", "Elena Popescu", "Femke de Vries", "Giorgos Nikolaidis", "Hanne Larsen", "Inés García", "Jakub Nowak", "Katarina Horvat", "Liam O'Connor", "Marta Silva", "Niklas Weber", "Oona Virtanen"}},
		{"us", []string{"Avery Brooks", "Blake Carter", "Carmen Diaz", "Devon Ellis", "Emery Flores", "Frankie Grant", "Harper Hayes", "Jordan Irving", "Kendall James", "Logan Kim", "Morgan Lee", "Parker Moore", "Quinn Nguyen"}},
		{"apac", []string{"Aiko Tanaka", "Bima Santoso", "Chen Wei", "Dewi Lestari", "Haruto Sato", "Isha Patel", "Ji-woo Park", "Kiri Ngata", "Mei Lin Ong", "Nadia Rahman", "Ravi Iyer", "Tama Waaka"}},
	}
	plain = strings.NewReplacer(" ", ".", "'", "", "é", "e", "ö", "o")
)

func notes(ctx context.Context) error {
	var rows []db.Values
	for i, note := range []struct {
		title, about string
		id           int
	}{
		{"Season it before the first use.", "product", 1},
		{"Asks for gift wrapping on every order.", "customer", 1},
		{"The blade steel changed with the last delivery.", "product", 2},
	} {
		rows = append(rows, stamp(ctx, db.Values{
			"id": i + 1, "title": note.title, "subject_type": note.about, "subject_id": note.id,
		}, time.Duration(30-i)*24*time.Hour))
	}

	return insert(ctx, "notes", rows)
}

func customers(ctx context.Context) error {
	var rows []db.Values
	id := 0
	for _, group := range people {
		for _, name := range group.names {
			id++
			ago := time.Duration((id*97)%720+3) * 24 * time.Hour
			rows = append(rows, stamp(ctx, db.Values{
				"id": id, "name": name, "email": strings.ToLower(plain.Replace(name)) + "@example.com",
				"region": group.region, "orders": (id * 7) % 31, "joined_on": date.Of(date.Now(ctx).Add(-ago)),
			}, ago))
		}
	}

	return insert(ctx, "customers", rows)
}
