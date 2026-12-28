package costing

import (
	"strings"
	"testing"
)

// confirmTax sets a rate the way an operator would: a figure, and who told
// them. Nothing in this tool ships a rate.
func confirmTax(t *testing.T, r *Register, key string, bp Bp) {
	t.Helper()
	if _, err := r.SetTax(TaxParam{Key: key, Bp: bp, Confirmed: true, ConfirmedBy: "our CA, in writing"}); err != nil {
		t.Fatalf("setting the %s rate: %v", key, err)
	}
	r.Event.TaxKey = key
}

// The whole worked example end to end, at the figures shipped with the tool.
// Every number here was derived by hand from the bill of materials and is
// asserted so that a change to the engine cannot move a plate price quietly.
func TestWorkedExample(t *testing.T) {
	r := New()
	r.LoadExample()
	r.Event.Headcount = 250
	r.Event.Markup = 4_000
	r.Event.PriceStep = 500
	confirmTax(t, r, "in-gst", 500)

	q, err := r.Quote("2026-12-15")
	if err != nil {
		t.Fatalf("quoting: %v", err)
	}
	if len(q.Dishes) != 2 {
		t.Fatalf("two dishes on the example menu, got %d", len(q.Dishes))
	}
	for _, d := range q.Dishes {
		if !d.Complete {
			t.Fatalf("%s should cost completely from the example book: %v", d.Name, d.Problems)
		}
	}
	// 60 per cent of 250 take the biryani, 40 per cent the adobo.
	if q.Dishes[0].Portions != 150 || q.Dishes[1].Portions != 100 {
		t.Fatalf("portions: %d and %d", q.Dishes[0].Portions, q.Dishes[1].Portions)
	}
	checks := []struct {
		name string
		got  Money
		want Money
	}{
		{"biryani bill of materials", q.Dishes[0].Cost, 3_735_684},
		{"adobo bill of materials", q.Dishes[1].Cost, 531_060},
		{"event bill of materials", q.FoodCost, 4_266_744},
		{"per-plate food cost", q.PerPlateFoodCost, 17_067},
		{"over-recovery", q.OverRecovery, 6},
		{"per plate with markup", q.PerPlateWithMarkup, 23_894},
		{"plate price", q.PlatePrice, 24_000},
		{"subtotal", q.Subtotal, 6_000_000},
		{"tax", q.TaxAmount, 300_000},
		{"total", q.Total, 6_300_000},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %s, want %s", c.name, c.got, c.want)
		}
	}
	// A 40 per cent markup on cost is a 28.88 per cent margin once the plate
	// price has been rounded up to the nearest five rupees.
	if q.MarginBp != 2_888 {
		t.Errorf("margin on selling price = %s%%, want 28.88%%", q.MarginBp.Percent())
	}
	// It is still a draft, because every figure in it is one the tool shipped.
	if !q.Draft {
		t.Error("a quote built on the shipped example figures must be a DRAFT")
	}
	if !strings.Contains(strings.Join(q.DraftReasons, " "), "EXAMPLE") {
		t.Errorf("the draft reason must name the example figures: %v", q.DraftReasons)
	}
	if !strings.HasPrefix(q.Headline(), "DRAFT") {
		t.Errorf("a draft quote says so on its face, got %q", q.Headline())
	}
}

// Every identity the figures must satisfy, asserted on a range of headcounts
// and rates so a remainder cannot hide in a convenient number.
func TestQuoteReconciles(t *testing.T) {
	for _, heads := range []int32{1, 3, 7, 97, 250, 999} {
		for _, rate := range []Bp{0, 500, 1_200, 1_800} {
			r := New()
			r.LoadExample()
			r.Event.Headcount = heads
			r.Event.Markup = 3_500
			r.Event.PriceStep = 500
			confirmTax(t, r, "in-gst", rate)

			q, err := r.Quote("2026-12-15")
			if err != nil {
				t.Fatalf("%d guests at %s%%: %v", heads, rate.Percent(), err)
			}
			label := func(what string) string {
				return what + " at " + q.Event.Currency.Symbol() + " for " + q.Headline()
			}

			// 1. The plate price times the headcount IS the subtotal. No
			//    remainder is possible here and none is reported.
			if q.PlatePrice*Money(heads) != q.Subtotal {
				t.Fatalf("%s: plate %s x %d != subtotal %s", label("subtotal"), q.PlatePrice, heads, q.Subtotal)
			}
			// 2. The subtotal plus the tax IS the total.
			if q.Subtotal+q.TaxAmount != q.Total {
				t.Fatalf("%s: %s + %s != %s", label("total"), q.Subtotal, q.TaxAmount, q.Total)
			}
			// 3. The per-plate food cost times the headcount covers the bill
			//    of materials, and the over-recovery is exactly the excess.
			covered := q.PerPlateFoodCost * Money(heads)
			if covered < q.FoodCost {
				t.Fatalf("%s: %s x %d = %s does not cover the bill of materials %s — a plate has been costed LIGHT",
					label("cost recovery"), q.PerPlateFoodCost, heads, covered, q.FoodCost)
			}
			if covered-q.FoodCost != q.OverRecovery {
				t.Fatalf("%s: over-recovery reported as %s, actually %s", label("over-recovery"), q.OverRecovery, covered-q.FoodCost)
			}
			if q.OverRecovery >= Money(heads) {
				t.Fatalf("%s: rounding up cannot over-recover by a whole minor unit a head, got %s", label("over-recovery"), q.OverRecovery)
			}
			// 4. The per-plate tax share times the headcount plus the
			//    remainder IS the tax. The remainder is named, never dropped.
			if q.TaxPerPlate*Money(heads)+q.TaxRemainder != q.TaxAmount {
				t.Fatalf("%s: %s x %d + %s != %s", label("tax split"), q.TaxPerPlate, heads, q.TaxRemainder, q.TaxAmount)
			}
			// 5. The plate price is never below what the plate costs.
			if q.PlatePrice < q.PerPlateFoodCost {
				t.Fatalf("%s: a plate priced at %s costs %s", label("price"), q.PlatePrice, q.PerPlateFoodCost)
			}
			// 6. The event bill of materials is the sum of the dishes.
			var sum Money
			for _, d := range q.Dishes {
				sum += d.Cost
			}
			if sum != q.FoodCost {
				t.Fatalf("%s: dishes sum to %s, event says %s", label("food cost"), sum, q.FoodCost)
			}
			// 7. The shopping list costs the same as the menu.
			var shopping Money
			for _, s := range q.Shopping {
				shopping += s.Cost
			}
			if shopping != q.FoodCost {
				t.Fatalf("%s: the shopping list comes to %s, the menu to %s", label("shopping"), shopping, q.FoodCost)
			}
			// 8. The rounding step is respected.
			if q.PriceStep > 1 && q.PlatePrice%q.PriceStep != 0 {
				t.Fatalf("%s: %s is not a multiple of the %s step", label("step"), q.PlatePrice, q.PriceStep)
			}
			if len(q.Reconciliation) < 4 {
				t.Fatalf("%s: the quote must state its reconciliation, got %d lines", label("reconciliation"), len(q.Reconciliation))
			}
		}
	}
}

// An unconfirmed tax rate must BLOCK: the quote is stamped draft and says why,
// rather than quietly showing a tax line of nought as though none were due.
func TestUnconfirmedTaxBlocks(t *testing.T) {
	r := New()
	r.LoadExample()
	r.Event.TaxKey = "in-gst"
	q, err := r.Quote("2026-12-15")
	if err != nil {
		t.Fatal(err)
	}
	if !q.Draft {
		t.Fatal("a quote whose tax rate is unconfirmed must be a draft")
	}
	joined := strings.Join(q.DraftReasons, "\n")
	if !strings.Contains(joined, "has not been confirmed") {
		t.Fatalf("the draft reason must name the unconfirmed rate:\n%s", joined)
	}
	// And it must name the instrument rather than a rate this tool invented.
	if !strings.Contains(joined, "Central Goods and Services Tax Act, 2017") {
		t.Fatalf("the reason must name where the rate is prescribed:\n%s", joined)
	}
	for _, p := range TaxParams() {
		if p.Key != "none" && p.Bp != 0 {
			t.Fatalf("this tool must ship NO tax rate; %s ships %s%%", p.Key, p.Bp.Percent())
		}
		if p.Key != "none" && p.Confirmed {
			t.Fatalf("%s must ship unconfirmed", p.Key)
		}
	}
	// The explicit no-tax line is allowed and says so.
	r.Event.TaxKey = "none"
	q, err = r.Quote("2026-12-15")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(q.Reconciliation, "\n"), "No tax has been applied") {
		t.Fatal("a quote with no tax line must say so plainly")
	}
	if strings.Contains(strings.Join(q.DraftReasons, "\n"), "has not been confirmed") {
		t.Fatal("the explicit no-tax line is confirmed by definition")
	}
}

// An unpriced ingredient must stop the quote reading as finished.
func TestUnpricedIngredientMakesTheQuoteDraft(t *testing.T) {
	r := New()
	r.LoadExample()
	confirmTax(t, r, "in-gst", 500)
	// Take the price off the rice, as though a new sack had arrived at an
	// unknown price.
	rice, _ := r.Book.Find("rice-sona-masoori")
	rice.Priced = false
	rice.PackPrice = 0
	rice.Example = false

	q, err := r.Quote("2026-12-15")
	if err != nil {
		t.Fatal(err)
	}
	if !q.Draft {
		t.Fatal("a menu with an unpriced ingredient must be a draft")
	}
	if !strings.Contains(strings.Join(q.DraftReasons, "\n"), "no price entered") {
		t.Fatalf("the reason must name the unpriced ingredient: %v", q.DraftReasons)
	}
	// Crucially, the rice has NOT contributed nought: the dish is short and
	// says so, and the per-plate figure carries the same warning.
	if q.Dishes[0].Complete {
		t.Fatal("the biryani is not completely costed")
	}
	if q.FoodCost >= 4_266_744 {
		t.Fatal("the bill of materials must be lower with the rice missing, and labelled a floor")
	}
}

func TestEmptyMenuIsNotAQuote(t *testing.T) {
	r := New()
	q, err := r.Quote("2026-12-15")
	if err != nil {
		t.Fatal(err)
	}
	if !q.Draft || q.PlatePrice != 0 {
		t.Fatal("an empty menu must not produce a plate price")
	}
	if !strings.Contains(strings.Join(q.DraftReasons, " "), "nothing to cost") {
		t.Fatalf("it must say there is nothing to cost: %v", q.DraftReasons)
	}
}

func TestEventValidationRefusesUnknownSelections(t *testing.T) {
	r := New()
	r.LoadExample()
	// A form that submits an option's label instead of its value must be
	// refused server-side, not treated as a zero-rate tax line or a blank dish.
	if _, err := r.SetEvent(Event{Headcount: 50, TaxKey: "— pick one —", PriceStep: 500, Currency: INR}); err == nil {
		t.Fatal("an unknown tax key must be refused")
	}
	if _, err := r.SetEvent(Event{Headcount: 50, TaxKey: "none", Dishes: []string{"not-a-dish"}, PriceStep: 500, Currency: INR}); err == nil {
		t.Fatal("a dish that is not on the menu must be refused")
	}
	if _, err := r.SetEvent(Event{Headcount: 0, TaxKey: "none", PriceStep: 500, Currency: INR}); err == nil {
		t.Fatal("a headcount of nought must be refused")
	}
	ev, err := r.SetEvent(Event{Headcount: 50, TaxKey: "none", Dishes: []string{"mutton-biryani", "mutton-biryani"}, PriceStep: 500, Currency: INR, Markup: 3_000})
	if err != nil {
		t.Fatal(err)
	}
	if len(ev.Dishes) != 1 {
		t.Fatalf("a dish listed twice is one dish, got %v", ev.Dishes)
	}
}

func TestTaxParamValidation(t *testing.T) {
	r := New()
	if _, err := r.SetTax(TaxParam{Key: "in-gst", Bp: 500, Confirmed: true}); err == nil {
		t.Fatal("confirming a rate without saying who confirmed it must be refused")
	}
	if _, err := r.SetTax(TaxParam{Key: "in-gst", Bp: 20_000, Confirmed: true, ConfirmedBy: "x"}); err == nil {
		t.Fatal("a tax rate above 100 per cent must be refused")
	}
	if _, err := r.SetTax(TaxParam{Key: "ph-vat", Bp: 1_200, Confirmed: true, ConfirmedBy: "our accountant"}); err != nil {
		t.Fatalf("a confirmed PH rate must be accepted: %v", err)
	}
	if _, err := r.SetTax(TaxParam{Key: "none", Bp: 500, Confirmed: true, ConfirmedBy: "x"}); err == nil {
		t.Fatal("the no-tax line cannot carry a rate")
	}
}

func TestClearExampleLeavesNothingShipped(t *testing.T) {
	r := New()
	r.LoadExample()
	if !r.HasExample() {
		t.Fatal("the example must be recognisable as shipped")
	}
	removed := r.ClearExample()
	if removed == 0 || r.HasExample() {
		t.Fatalf("clearing must remove every shipped figure, removed %d", removed)
	}
	if len(r.Book.Ingredients) != 0 {
		t.Fatalf("nothing but the example was in the book, got %d left", len(r.Book.Ingredients))
	}
	if len(r.Event.Dishes) != 0 {
		t.Fatalf("the event must not still point at dishes that are gone: %v", r.Event.Dishes)
	}
}

func TestNewRegisterShipsNoFigures(t *testing.T) {
	r := New()
	if len(r.Book.Ingredients) != 0 {
		t.Fatal("this tool ships no ingredient prices: an empty book is the correct first-run state")
	}
	if len(r.Menu.Dishes) != 0 {
		t.Fatal("this tool ships no recipes")
	}
	for _, p := range r.Taxes {
		if p.Key != "none" && (p.Bp != 0 || p.Confirmed) {
			t.Fatalf("%s must ship with no rate and unconfirmed", p.Key)
		}
	}
}

// A file saved before the 2025 GST and 2024 VAT wording changed keeps the
// operator's rate and confirmation, but shows the current wording.
func TestSavedTaxLineGetsCurrentWordingKeepsRate(t *testing.T) {
	r := New()
	confirmTax(t, r, "in-gst", 1800)
	for i := range r.Taxes {
		switch r.Taxes[i].Key {
		case "in-gst":
			r.Taxes[i].Note = "a supply at premises with a declared room tariff above a threshold"
		case "ph-vat":
			r.Taxes[i].Note = "a VAT-registered caterer charges VAT on the gross receipts"
		}
	}
	r.Normalise()
	gst, _ := FindTaxParam(r.Taxes, "in-gst")
	if gst.Bp != 1800 || !gst.Confirmed || gst.ConfirmedBy != "our CA, in writing" {
		t.Fatalf("the operator's rate and confirmation must survive a reload: %+v", gst)
	}
	if !strings.Contains(gst.Note, "specified premises") || !strings.Contains(gst.Note, "Rs 7,500") {
		t.Fatalf("saved GST wording was not refreshed: %q", gst.Note)
	}
	vat, _ := FindTaxParam(r.Taxes, "ph-vat")
	if !strings.Contains(vat.Note, "gross sales") || !strings.Contains(vat.Note, "11976") {
		t.Fatalf("saved VAT wording was not refreshed: %q", vat.Note)
	}
}

// Specified-premises status is fixed per financial year from the year before,
// so a quote made in March for an April event needs next year's status, not
// "this financial year".
func TestSpecifiedPremisesAskedForTheEventsYear(t *testing.T) {
	gst, err := FindTaxParam(TaxParams(), "in-gst")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(gst.Note, "this financial year") || !strings.Contains(gst.Note, "financial year in which the event falls") {
		t.Fatalf("the GST note must ask about the event's financial year: %q", gst.Note)
	}
}
