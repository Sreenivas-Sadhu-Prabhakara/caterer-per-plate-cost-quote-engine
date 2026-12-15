package costing

import (
	"strings"
	"testing"
)

// testBook is a small book with one of every awkward case in it.
func testBook() *Book {
	b := &Book{}
	must := func(i Ingredient) {
		if _, err := b.Put(i); err != nil {
			panic(err)
		}
	}
	must(Ingredient{Key: "rice", Name: "Rice", PackLabel: "25 kg sack", PackSize: MustQuantity("25", Kilogram),
		PackPrice: 135_000, Priced: true, PriceSource: "invoice 412", PriceAsOf: "2026-12-01",
		Yield: YieldChain{Steps: []YieldStep{{Label: "cooks up to", Bp: 25_000, Source: "weighed here"}}}})
	must(Ingredient{Key: "mutton", Name: "Mutton", PackLabel: "kg", PackSize: MustQuantity("1", Kilogram),
		PackPrice: 78_000, Priced: true, PriceSource: "butcher", PriceAsOf: "2026-12-01",
		Yield: YieldChain{Steps: []YieldStep{
			{Label: "bone and trim", Bp: 7_500, Source: "weighed here"},
			{Label: "cook", Bp: 7_000, Source: "weighed here"}}}})
	must(Ingredient{Key: "oil", Name: "Oil", PackLabel: "15 l tin", PackSize: MustQuantity("15", Litre),
		PackPrice: 180_000, Priced: true, PriceSource: "rate card", PriceAsOf: "2026-12-01"})
	must(Ingredient{Key: "spice", Name: "Whole spice", PackLabel: "kg", PackSize: MustQuantity("1", Kilogram),
		PackPrice: 90_000, Priced: true, PriceSource: "rate card", PriceAsOf: "2026-12-01"})
	must(Ingredient{Key: "saffron", Name: "Saffron", PackLabel: "gram pack", PackSize: MustQuantity("1", Gram),
		PackPrice: 50_000, Priced: true, PriceSource: "rate card", PriceAsOf: "2026-12-01"})
	must(Ingredient{Key: "egg", Name: "Egg", PackLabel: "tray of 30", PackSize: MustQuantity("30", Piece),
		PackPrice: 21_000, Priced: true, PriceSource: "rate card", PriceAsOf: "2026-12-01"})
	// Deliberately unpriced: the operator added the line and has not been to
	// the market yet.
	must(Ingredient{Key: "curry-leaf", Name: "Curry leaf", PackLabel: "bunch", PackSize: MustQuantity("100", Gram),
		Priced: false})
	return b
}

const testToday = "2026-12-10"

func TestPortionsFromTakeUp(t *testing.T) {
	cases := []struct {
		heads  int64
		takeUp Bp
		want   int64
	}{
		{100, 10_000, 100},
		{100, 6_000, 60},
		{7, 6_000, 5}, // 4.2 portions is 5 plates
		{1, 100, 1},   // never nought while anybody is coming
		{250, 4_000, 100},
		{0, 10_000, 0},
	}
	for _, c := range cases {
		got, err := Portions(c.heads, c.takeUp)
		if err != nil {
			t.Fatalf("%d guests at %s%%: %v", c.heads, c.takeUp.Percent(), err)
		}
		if got != c.want {
			t.Fatalf("%d guests at %s%% = %d portions, want %d", c.heads, c.takeUp.Percent(), got, c.want)
		}
	}
	if _, err := Portions(MaxHeadcount+1, 10_000); err == nil {
		t.Fatal("an absurd headcount must be refused")
	}
}

// Each scaling mode is asserted on the same ten-portion dish, because
// assuming linearity for the whole bill of materials is the quiet error: the
// spice in a kadai does not quadruple when the kadai does.
func TestScalingModes(t *testing.T) {
	dish := &Dish{Key: "d", Name: "Test dish", TakeUp: 10_000, Lines: []Line{
		{Ingredient: "rice", Qty: MustQuantity("220", Gram), Scale: PerPortion},
		{Ingredient: "spice", Qty: MustQuantity("55", Gram), Scale: PerBatch, BatchPortions: 40},
		{Ingredient: "saffron", Qty: MustQuantity("1.5", Gram), Scale: PerEvent},
	}}
	dish.Normalise()
	dc, err := CostDish(testBook(), dish, 10, testToday, INR)
	if err != nil {
		t.Fatalf("costing: %v", err)
	}
	if dc.Portions != 10 {
		t.Fatalf("10 guests all taking it is 10 portions, got %d", dc.Portions)
	}
	if !dc.Complete {
		t.Fatalf("every line is priced, so the dish must be complete: %v", dc.Problems)
	}

	// per portion: 220 g x 10 = 2.2 kg on the plate; at a 250% yield buy
	// 880 g; 880 g of a 1350.00 sack of 25 kg = 47.52.
	rice := dc.Lines[0]
	if rice.OnPlate.Format() != "2.2 kg" || rice.ToBuy.Format() != "880 g" || rice.Cost != 4_752 {
		t.Fatalf("rice: on plate %s, buy %s, cost %s", rice.OnPlate.Format(), rice.ToBuy.Format(), rice.Cost)
	}

	// per batch: 10 portions still needs one whole kadai of spice.
	spice := dc.Lines[1]
	if spice.Multiplier != 1 || spice.OnPlate.Format() != "55 g" || spice.Cost != 4_950 {
		t.Fatalf("spice: x%d, %s, %s", spice.Multiplier, spice.OnPlate.Format(), spice.Cost)
	}

	// per event: the saffron is the same whoever comes.
	saffron := dc.Lines[2]
	if saffron.Multiplier != 1 || saffron.Cost != 75_000 {
		t.Fatalf("saffron: x%d, %s", saffron.Multiplier, saffron.Cost)
	}

	if dc.Cost != 4_752+4_950+75_000 {
		t.Fatalf("the dish total must be the sum of its lines, got %s", dc.Cost)
	}

	// Now four times the guests. The protein-style line quadruples; the
	// per-event line does not move at all; the batch line steps once.
	big, err := CostDish(testBook(), dish, 40, testToday, INR)
	if err != nil {
		t.Fatal(err)
	}
	if big.Lines[0].Cost != 4*rice.Cost {
		t.Fatalf("a per-portion line must scale linearly: %s vs %s", big.Lines[0].Cost, rice.Cost)
	}
	if big.Lines[1].Multiplier != 1 {
		t.Fatalf("40 portions is still one batch of 40, got %d", big.Lines[1].Multiplier)
	}
	if big.Lines[2].Cost != saffron.Cost {
		t.Fatal("a per-event line must NOT scale with the headcount")
	}
	bigger, err := CostDish(testBook(), dish, 41, testToday, INR)
	if err != nil {
		t.Fatal(err)
	}
	if bigger.Lines[1].Multiplier != 2 {
		t.Fatalf("41 portions needs a second kadai, got %d batches", bigger.Lines[1].Multiplier)
	}
}

// An unpriced ingredient must say so, loudly, and must never cost nought.
func TestUnpricedIngredientIsNotZero(t *testing.T) {
	dish := &Dish{Key: "d", Name: "Test dish", TakeUp: 10_000, Lines: []Line{
		{Ingredient: "rice", Qty: MustQuantity("200", Gram), Scale: PerPortion},
		{Ingredient: "curry-leaf", Qty: MustQuantity("3", Gram), Scale: PerPortion},
	}}
	dish.Normalise()
	dc, err := CostDish(testBook(), dish, 50, testToday, INR)
	if err != nil {
		t.Fatalf("costing: %v", err)
	}
	leaf := dc.Lines[1]
	if leaf.Priced {
		t.Fatal("an ingredient with no price must not be reported as priced")
	}
	if leaf.Cost != 0 {
		t.Fatal("an unpriced line must carry no cost at all, not a guessed one")
	}
	if !strings.Contains(leaf.Problem, "no price entered") {
		t.Fatalf("the problem must say no price was entered, got %q", leaf.Problem)
	}
	if dc.Complete {
		t.Fatal("a dish with an unpriced line is NOT complete")
	}
	if len(dc.Problems) != 1 {
		t.Fatalf("the dish must carry the reason, got %v", dc.Problems)
	}
	// The derivation must not read as a finished costing.
	joined := strings.Join(dc.Derivation(INR), "\n")
	if !strings.Contains(joined, "AT LEAST") || !strings.Contains(joined, "NOT COSTED") {
		t.Fatalf("an incomplete derivation must say so:\n%s", joined)
	}
	// And the quantity to buy is still worked out, because the leaf still has
	// to be bought.
	if leaf.ToBuy.Format() != "150 g" {
		t.Fatalf("3 g x 50 portions = 150 g to buy, got %s", leaf.ToBuy.Format())
	}
}

func TestMissingIngredientIsReported(t *testing.T) {
	dish := &Dish{Key: "d", Name: "Test dish", TakeUp: 10_000, Lines: []Line{
		{Ingredient: "ghost", Qty: MustQuantity("10", Gram), Scale: PerPortion},
	}}
	dish.Normalise()
	dc, err := CostDish(testBook(), dish, 10, testToday, INR)
	if err != nil {
		t.Fatal(err)
	}
	if dc.Complete || !strings.Contains(dc.Lines[0].Problem, "not in the price book") {
		t.Fatalf("a line pointing at a deleted ingredient must be reported: %q", dc.Lines[0].Problem)
	}
	if dc.Cost != 0 || dc.PerPortion != 0 {
		t.Fatal("nothing could be priced, so there is no cost to report")
	}
}

// A recipe line written in the wrong measure for its pack must be refused on
// that line and named, not quietly converted.
func TestMeasureMismatchIsRefusedOnTheLine(t *testing.T) {
	dish := &Dish{Key: "d", Name: "Test dish", TakeUp: 10_000, Lines: []Line{
		// Oil is bought by the litre; this line asks for grams.
		{Ingredient: "oil", Qty: MustQuantity("12", Gram), Scale: PerPortion},
		// Eggs are bought by the tray; this line asks for grams.
		{Ingredient: "egg", Qty: MustQuantity("50", Gram), Scale: PerPortion},
	}}
	dish.Normalise()
	dc, err := CostDish(testBook(), dish, 10, testToday, INR)
	if err != nil {
		t.Fatal(err)
	}
	for i, l := range dc.Lines {
		if l.Priced {
			t.Fatalf("line %d must not be priced across measures", i)
		}
		if !strings.Contains(l.Problem, "will not convert") {
			t.Fatalf("line %d must say it will not convert: %q", i, l.Problem)
		}
	}
	if dc.Complete || dc.Cost != 0 {
		t.Fatal("a dish whose lines cannot be converted is not costed")
	}
	// The same ingredient in its own measure works.
	dish.Lines = []Line{{Ingredient: "oil", Qty: MustQuantity("12", Millilitre), Scale: PerPortion}}
	dc, err = CostDish(testBook(), dish, 10, testToday, INR)
	if err != nil {
		t.Fatal(err)
	}
	// 120 ml of a 1800.00 tin of 15 L = 14.40.
	if !dc.Complete || dc.Cost != 1_440 {
		t.Fatalf("120 ml of oil = 14.40, got %s (%v)", dc.Cost, dc.Problems)
	}
}

func TestShoppingListAddsAcrossDishes(t *testing.T) {
	book := testBook()
	a := &Dish{Key: "a", Name: "A", TakeUp: 10_000, Lines: []Line{
		{Ingredient: "oil", Qty: MustQuantity("10", Millilitre), Scale: PerPortion}}}
	b := &Dish{Key: "b", Name: "B", TakeUp: 10_000, Lines: []Line{
		{Ingredient: "oil", Qty: MustQuantity("5", Millilitre), Scale: PerPortion}}}
	a.Normalise()
	b.Normalise()
	ca, _ := CostDish(book, a, 100, testToday, INR)
	cb, _ := CostDish(book, b, 100, testToday, INR)
	list := ShoppingList(book, []DishCost{ca, cb})
	if len(list) != 1 {
		t.Fatalf("one ingredient across two dishes is one line, got %d", len(list))
	}
	if list[0].ToBuy.Format() != "1.5 l" {
		t.Fatalf("1 litre plus 500 ml = 1.5 l, got %s", list[0].ToBuy.Format())
	}
	if list[0].Cost != ca.Cost+cb.Cost {
		t.Fatal("the shopping list must add to the same figure as the dishes")
	}
	if len(list[0].UsedIn) != 2 {
		t.Fatalf("the line must name both dishes, got %v", list[0].UsedIn)
	}
}

func TestStalePriceIsFlagged(t *testing.T) {
	i := Ingredient{Priced: true, PriceAsOf: "2026-11-01"}
	if !i.Stale("2026-12-10", StaleAfterDays) {
		t.Fatal("a price from five weeks ago must be flagged")
	}
	if i.Stale("2026-11-05", StaleAfterDays) {
		t.Fatal("a price from four days ago is not stale")
	}
	undated := Ingredient{Priced: true}
	if !undated.Stale("2026-12-10", StaleAfterDays) {
		t.Fatal("a price with no date is always suspect")
	}
	if (&Ingredient{Priced: false}).Stale("2026-12-10", StaleAfterDays) {
		t.Fatal("an unpriced ingredient has no stale price to report")
	}
}

func TestIngredientValidation(t *testing.T) {
	b := &Book{}
	if _, err := b.Put(Ingredient{Name: "No pack size", PackSize: Quantity{Measure: Mass}}); err == nil {
		t.Fatal("an ingredient with no pack size must be refused: a pack with no size prices nothing")
	}
	if _, err := b.Put(Ingredient{Name: "Priced at nought", PackSize: MustQuantity("1", Kilogram), Priced: true}); err == nil {
		t.Fatal("a price of nought is not a price")
	}
	if _, err := b.Put(Ingredient{Name: "Bad date", PackSize: MustQuantity("1", Kilogram), PackPrice: 100, Priced: true, PriceAsOf: "01/12/2026"}); err == nil {
		t.Fatal("a price date must be YYYY-MM-DD")
	}
	ok, err := b.Put(Ingredient{Name: "Sona Masoori Rice", PackSize: MustQuantity("25", Kilogram), PackPrice: 135_000, Priced: true})
	if err != nil {
		t.Fatal(err)
	}
	if ok.Key != "sona-masoori-rice" {
		t.Fatalf("the key comes from the name, got %q", ok.Key)
	}
	if got := ok.UnitPriceNote(INR); got != "₹54.00 per kg" {
		t.Fatalf("a 1350.00 sack of 25 kg is 54.00 per kg, got %q", got)
	}
	if (&Ingredient{Priced: false}).UnitPriceNote(INR) != "no price entered" {
		t.Fatal("an unpriced ingredient must report no price, never a rate")
	}
}

func TestDishValidation(t *testing.T) {
	m := &Menu{}
	if _, err := m.Put(Dish{Name: "No lines is fine", TakeUp: 10_000}); err != nil {
		t.Fatalf("a dish with no lines yet is allowed: %v", err)
	}
	if _, err := m.Put(Dish{Name: "Bad take-up", TakeUp: 20_000}); err == nil {
		t.Fatal("a take-up above 100 per cent must be refused")
	}
	if _, err := m.Put(Dish{Name: "Twice", TakeUp: 10_000, Lines: []Line{
		{Ingredient: "rice", Qty: MustQuantity("1", Gram), Scale: PerPortion},
		{Ingredient: "rice", Qty: MustQuantity("2", Gram), Scale: PerPortion}}}); err == nil {
		t.Fatal("the same ingredient twice in one dish must be refused")
	}
	if _, err := m.Put(Dish{Name: "No batch size", TakeUp: 10_000, Lines: []Line{
		{Ingredient: "spice", Qty: MustQuantity("55", Gram), Scale: PerBatch}}}); err == nil {
		t.Fatal("a per-batch line needs a batch size")
	}
	if _, err := ParseScaleMode("per-guest"); err == nil {
		t.Fatal("an unknown scaling mode must be refused rather than defaulted")
	}
}
