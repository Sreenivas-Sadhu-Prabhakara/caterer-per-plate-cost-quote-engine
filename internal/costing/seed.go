package costing

// This file holds the ONLY figures this tool ships, and every one of them is
// flagged as an example.
//
// There is no starter price list and there is no yield table, because there
// cannot honestly be one. A kilo of mutton is not one price across India, let
// alone across India and the Philippines, and it is not the same price this
// Friday as it was last. A trim yield is your butcher's, a peel yield is the
// grade of onion in the sack this week, and a cooking yield is your pot and
// your flame.
//
// What is here is a WORKED EXAMPLE: a small book and two dishes, so the
// arithmetic can be seen working before anybody types a figure of their own.
// Every ingredient in it carries Example: true, the interface paints that
// loudly, and every quote that leans on one is stamped DRAFT with the reason
// named. Clearing it is one action.
//
// An empty book is the correct state of this tool on first run. An
// authoritative-looking wrong price is far worse than a blank line the
// operator has to fill.

const exampleSource = "EXAMPLE, not a market rate"

// ExampleIngredients is the worked example's price book.
func ExampleIngredients() []Ingredient {
	ex := func(key, name, group, packLabel, size string, unit Unit, price string, steps ...YieldStep) Ingredient {
		money, err := MoneyFromString(price)
		if err != nil {
			panic(err)
		}
		if steps == nil {
			steps = []YieldStep{}
		}
		return Ingredient{
			Key:         key,
			Name:        name,
			Group:       group,
			PackLabel:   packLabel,
			PackSize:    MustQuantity(size, unit),
			PackPrice:   money,
			Priced:      true,
			PriceSource: exampleSource,
			Yield:       YieldChain{Steps: steps},
			Example:     true,
		}
	}
	step := func(label string, bp Bp) YieldStep {
		return YieldStep{Label: label, Bp: bp, Source: exampleSource}
	}
	return []Ingredient{
		ex("rice-sona-masoori", "Rice, sona masoori", "Grain", "25 kg sack", "25", Kilogram, "1350",
			// Rice GAINS weight: a yield above 100 per cent is real and the
			// engine handles it. 100 g of raw rice makes about 250 g cooked.
			step("cooks up to", 25_000)),
		ex("mutton-shoulder", "Mutton, shoulder, bone-in", "Meat", "", "1", Kilogram, "780",
			step("bone and trim", 7_500),
			step("cook", 7_000)),
		ex("chicken-curry-cut", "Chicken, curry cut", "Meat", "", "1", Kilogram, "240",
			step("cook", 7_000)),
		ex("onion", "Onion", "Vegetable", "25 kg bag", "25", Kilogram, "700",
			step("peel and top", 8_500)),
		ex("garlic-peeled", "Garlic, peeled", "Vegetable", "", "1", Kilogram, "180"),
		ex("refined-oil", "Refined oil", "Fat", "15 l tin", "15", Litre, "1800"),
		ex("ghee", "Ghee", "Fat", "1 kg tin", "1", Kilogram, "650"),
		ex("egg", "Egg", "Dairy & eggs", "tray of 30", "30", Piece, "210"),
		ex("saffron", "Saffron", "Spice", "1 g pack", "1", Gram, "500"),
		ex("whole-spice-mix", "Whole spice mix (biryani)", "Spice", "", "1", Kilogram, "900"),
		ex("soy-sauce", "Soy sauce", "Condiment", "litre bottle", "1", Litre, "95"),
		ex("cane-vinegar", "Cane vinegar", "Condiment", "litre bottle", "1", Litre, "70"),
		ex("bay-leaf", "Bay leaf", "Spice", "pack of 100 leaves", "100", Piece, "40"),
	}
}

// ExampleDishes is the worked example's menu. Between them the two dishes
// exercise every case the engine has to get right: a yield above 100 per cent,
// a chain of two yields, a volume bought by the litre and cooked by the
// millilitre, a counted ingredient with no mass conversion at all, an
// ingredient that does not scale with the headcount, and one that steps up a
// kadai at a time.
func ExampleDishes() []Dish {
	return []Dish{
		{
			Key:    "mutton-biryani",
			Name:   "Mutton biryani",
			Course: "Main",
			TakeUp: 6_000, // six guests in ten take the mutton on a buffet
			Lines: []Line{
				{Ingredient: "rice-sona-masoori", Qty: MustQuantity("220", Gram), Scale: PerPortion, Note: "cooked rice on the plate"},
				{Ingredient: "mutton-shoulder", Qty: MustQuantity("150", Gram), Scale: PerPortion, Note: "cooked meat on the plate"},
				{Ingredient: "onion", Qty: MustQuantity("60", Gram), Scale: PerPortion, Note: "birista and masala"},
				{Ingredient: "ghee", Qty: MustQuantity("18", Gram), Scale: PerPortion},
				{Ingredient: "refined-oil", Qty: MustQuantity("12", Millilitre), Scale: PerPortion},
				{Ingredient: "whole-spice-mix", Qty: MustQuantity("55", Gram), Scale: PerBatch, BatchPortions: 40, Note: "one kadai does 40 portions; the spice seasons the pot, not the plate"},
				{Ingredient: "saffron", Qty: MustQuantity("1.5", Gram), Scale: PerEvent, Note: "one steeping for the whole event"},
			},
			Allergens: "Contains dairy (ghee). Cooked in a kitchen that also handles nuts and wheat.",
			Note:      "Example dish shipped with the tool.",
		},
		{
			Key:    "chicken-adobo",
			Name:   "Chicken adobo",
			Course: "Main",
			TakeUp: 4_000,
			Lines: []Line{
				{Ingredient: "chicken-curry-cut", Qty: MustQuantity("140", Gram), Scale: PerPortion, Note: "cooked meat on the plate"},
				{Ingredient: "soy-sauce", Qty: MustQuantity("18", Millilitre), Scale: PerPortion},
				{Ingredient: "cane-vinegar", Qty: MustQuantity("14", Millilitre), Scale: PerPortion},
				{Ingredient: "garlic-peeled", Qty: MustQuantity("8", Gram), Scale: PerPortion},
				{Ingredient: "refined-oil", Qty: MustQuantity("8", Millilitre), Scale: PerPortion},
				{Ingredient: "bay-leaf", Qty: MustQuantity("1", Piece), Scale: PerBatch, BatchPortions: 25, Note: "one leaf a pot"},
			},
			Allergens: "Contains soya. Cooked in a kitchen that also handles shellfish.",
			Note:      "Example dish shipped with the tool.",
		},
	}
}

// LoadExample fills a register with the worked example, replacing whatever was
// in the book and menu. It is only ever called from an explicit action.
func (r *Register) LoadExample() {
	r.Book.Ingredients = ExampleIngredients()
	r.Menu.Dishes = ExampleDishes()
	r.Event.Dishes = []string{"mutton-biryani", "chicken-adobo"}
	if r.Event.Headcount < 1 {
		r.Event.Headcount = 250
	}
	r.Normalise()
}

// ClearExample drops every figure this tool shipped, leaving whatever the
// operator added themselves. Dishes that lose an ingredient keep the line and
// report it as unpriced, which is the honest outcome.
func (r *Register) ClearExample() int {
	kept := make([]Ingredient, 0, len(r.Book.Ingredients))
	removed := 0
	for _, i := range r.Book.Ingredients {
		if i.Example {
			removed++
			continue
		}
		kept = append(kept, i)
	}
	r.Book.Ingredients = kept
	for _, d := range ExampleDishes() {
		if existing, ok := r.Menu.Find(d.Key); ok && existing.Note == d.Note {
			r.RemoveDish(d.Key)
		}
	}
	return removed
}

// HasExample reports whether any shipped figure is still in the book.
func (r *Register) HasExample() bool {
	for _, i := range r.Book.Ingredients {
		if i.Example {
			return true
		}
	}
	return false
}
