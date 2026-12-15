package costing

import (
	"fmt"
)

// LineCost is one ingredient's contribution to a dish, with every step of how
// it got there. Nothing in this struct is a summary: the quote shows the whole
// derivation, because a per-plate figure nobody can take apart is a figure
// nobody can check.
type LineCost struct {
	Ingredient string `json:"ingredient"`
	Name       string `json:"name"`
	Group      string `json:"group"`

	Scale      ScaleMode `json:"scale"`
	ScaleNote  string    `json:"scaleNote"`
	Multiplier int64     `json:"multiplier"`
	PerUnit    string    `json:"perUnit"`

	// OnPlate is the finished quantity this line has to produce across the
	// whole event; ToBuy is what has to be purchased to produce it.
	OnPlate   Quantity `json:"onPlate"`
	YieldBp   Bp       `json:"yieldBp"`
	YieldNote string   `json:"yieldNote"`
	ToBuy     Quantity `json:"toBuy"`

	PackNote  string `json:"packNote"`
	Packs     string `json:"packs"`
	UnitPrice string `json:"unitPrice"`

	Cost   Money `json:"cost"`
	Priced bool  `json:"priced"`

	// Problem is loud and empty only when there is none. An unpriced or
	// unconvertible line NEVER reads as a cost of nought.
	Problem           string   `json:"problem"`
	Example           bool     `json:"example"`
	Provenance        string   `json:"provenance"`
	PriceUndated      bool     `json:"priceUndated"`
	PriceStale        bool     `json:"priceStale"`
	UnattributedYield []string `json:"unattributedYield"`
}

// DishCost is a dish costed across an event.
type DishCost struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Course string `json:"course"`

	TakeUp   Bp    `json:"takeUp"`
	Portions int64 `json:"portions"`

	Lines []LineCost `json:"lines"`

	// Cost is the bill of materials for this dish across the event, counting
	// only the lines that could be priced. Complete says whether that is all
	// of them; where it is false, Cost is a FLOOR and is labelled as one.
	Cost       Money `json:"cost"`
	PerPortion Money `json:"perPortion"`
	// PerPortionOver is what rounding the per-portion share up recovers over
	// the dish's own bill of materials, in minor units, across the event.
	PerPortionOver Money `json:"perPortionOver"`

	Complete    bool     `json:"complete"`
	Problems    []string `json:"problems"`
	UsesExample bool     `json:"usesExample"`
	Allergens   string   `json:"allergens"`
	Note        string   `json:"note"`
}

// Portions is how many plates of a dish an event needs: the headcount times
// the share of guests who take it, rounded UP, because a half plate is a plate.
func Portions(headcount int64, takeUp Bp) (int64, error) {
	if headcount < 0 || headcount > MaxHeadcount {
		return 0, fmt.Errorf("a headcount of %d is outside what this tool accepts (0 to %d)", headcount, MaxHeadcount)
	}
	if takeUp < 1 || takeUp > 10_000 {
		return 0, fmt.Errorf("a take-up of %s per cent is outside what this tool accepts", takeUp.Percent())
	}
	if headcount == 0 {
		return 0, nil
	}
	v, err := mulDiv(headcount, int64(takeUp), 10_000, roundUp)
	if err != nil {
		return 0, err
	}
	if v < 1 {
		v = 1
	}
	return v, nil
}

// CostDish prices one dish's bill of materials across an event.
//
// It never fails on a line it cannot price. A missing ingredient, a missing
// price or a conversion it will not make is recorded on that line, named in the
// dish's problems, and leaves the dish INCOMPLETE — never silently nought.
func CostDish(book *Book, dish *Dish, headcount int64, today string, c Currency) (DishCost, error) {
	portions, err := Portions(headcount, dish.TakeUp)
	if err != nil {
		return DishCost{}, err
	}
	out := DishCost{
		Key:       dish.Key,
		Name:      dish.Name,
		Course:    dish.Course,
		TakeUp:    dish.TakeUp,
		Portions:  portions,
		Lines:     make([]LineCost, 0, len(dish.Lines)),
		Complete:  true,
		Problems:  []string{},
		Allergens: dish.Allergens,
		Note:      dish.Note,
	}

	for i := range dish.Lines {
		line := dish.Lines[i]
		lc := LineCost{
			Ingredient: line.Ingredient,
			Name:       line.Ingredient,
			Scale:      line.Scale,
			PerUnit:    line.Qty.Format() + " " + perWhat(line),
		}

		ing, found := book.Find(line.Ingredient)
		if !found {
			lc.Problem = fmt.Sprintf("%q is not in the price book — it was removed or never added, so this line cannot be costed", line.Ingredient)
			out.fail(&lc)
			out.Lines = append(out.Lines, lc)
			continue
		}
		lc.Name = ing.Name
		lc.Group = ing.Group
		lc.Example = ing.Example
		lc.Provenance = ing.PriceProvenance()
		lc.PackNote = ing.PackDescription()
		lc.UnitPrice = ing.UnitPriceNote(c)
		lc.UnattributedYield = ing.Yield.Unattributed()
		lc.YieldNote = ing.Yield.Describe()

		multiplier, note, err := line.Multiplier(portions)
		if err != nil {
			lc.Problem = err.Error()
			out.fail(&lc)
			out.Lines = append(out.Lines, lc)
			continue
		}
		lc.Multiplier, lc.ScaleNote = multiplier, note

		onPlate, err := line.Qty.Scale(multiplier)
		if err != nil {
			lc.Problem = err.Error()
			out.fail(&lc)
			out.Lines = append(out.Lines, lc)
			continue
		}
		lc.OnPlate = onPlate

		toBuy, yieldBp, err := RawRequiredChain(onPlate, ing.Yield)
		if err != nil {
			lc.Problem = fmt.Sprintf("%s: %v", ing.Name, err)
			out.fail(&lc)
			out.Lines = append(out.Lines, lc)
			continue
		}
		lc.ToBuy, lc.YieldBp = toBuy, yieldBp

		if packs, err := PacksFor(toBuy, ing.PackSize); err == nil {
			lc.Packs = packs
		}

		if !ing.Priced {
			lc.Problem = fmt.Sprintf("no price entered for %s — this line is NOT costed, and the dish total below is short by whatever it comes to", ing.Name)
			out.fail(&lc)
			out.Lines = append(out.Lines, lc)
			continue
		}
		lc.PriceUndated = ing.PriceAsOf == ""
		lc.PriceStale = ing.Stale(today, StaleAfterDays)

		cost, err := CostOf(toBuy, ing.PackSize, ing.PackPrice)
		if err != nil {
			lc.Problem = fmt.Sprintf("%s: %v", ing.Name, err)
			out.fail(&lc)
			out.Lines = append(out.Lines, lc)
			continue
		}
		lc.Cost, lc.Priced = cost, true
		if ing.Example {
			out.UsesExample = true
		}
		out.Cost += cost
		out.Lines = append(out.Lines, lc)
	}

	if portions > 0 && out.Cost > 0 {
		share, over, err := RecoverPerHead(out.Cost, portions)
		if err != nil {
			return DishCost{}, err
		}
		out.PerPortion, out.PerPortionOver = share, over
	}
	return out, nil
}

// fail records a line that could not be costed. The dish stops being complete
// the moment one line cannot be priced, and the reason travels with it.
func (d *DishCost) fail(lc *LineCost) {
	lc.Priced = false
	lc.Cost = 0
	d.Complete = false
	d.Problems = append(d.Problems, lc.Problem)
}

func perWhat(l Line) string {
	switch l.Scale {
	case PerEvent:
		return "for the whole event"
	case PerBatch:
		return fmt.Sprintf("per batch of %d portions", l.BatchPortions)
	default:
		return "per portion"
	}
}

// Derivation writes a dish's costing out as lines of plain text — the thing a
// caterer reads back to a customer who asks why a plate costs what it costs.
func (d *DishCost) Derivation(c Currency) []string {
	out := make([]string, 0, len(d.Lines)+2)
	out = append(out, fmt.Sprintf("%s — %d portions (%s%% of the headcount take it)", d.Name, d.Portions, d.TakeUp.Percent()))
	for _, l := range d.Lines {
		if !l.Priced {
			out = append(out, fmt.Sprintf("  %s — NOT COSTED: %s", l.Name, l.Problem))
			continue
		}
		step := fmt.Sprintf("  %s: %s × %s = %s on the plate", l.Name, l.PerUnit, l.ScaleNote, l.OnPlate.Format())
		if l.YieldBp != 10_000 {
			step += fmt.Sprintf("; at %s%% yield (%s) buy %s", l.YieldBp.Percent(), l.YieldNote, l.ToBuy.Format())
		} else {
			step += fmt.Sprintf("; no yield loss, buy %s", l.ToBuy.Format())
		}
		step += fmt.Sprintf("; %s of a %s at %s = %s%s", l.Packs, l.PackNote, l.UnitPrice, c.Symbol(), l.Cost.Grouped())
		out = append(out, step)
	}
	if d.Complete {
		out = append(out, fmt.Sprintf("  = %s%s for %d portions, %s%s a portion", c.Symbol(), d.Cost.Grouped(), d.Portions, c.Symbol(), d.PerPortion.Grouped()))
	} else {
		out = append(out, fmt.Sprintf("  = AT LEAST %s%s for %d portions — %d line(s) could not be costed", c.Symbol(), d.Cost.Grouped(), d.Portions, len(d.Problems)))
	}
	return out
}

// ShoppingLine is one ingredient's total across the whole event, which is the
// list that goes to the market. It is the same arithmetic as the plate cost,
// added up the other way, so the two can never disagree.
type ShoppingLine struct {
	Ingredient string   `json:"ingredient"`
	Name       string   `json:"name"`
	Group      string   `json:"group"`
	ToBuy      Quantity `json:"toBuy"`
	Packs      string   `json:"packs"`
	PackNote   string   `json:"packNote"`
	UnitPrice  string   `json:"unitPrice"`
	Cost       Money    `json:"cost"`
	Priced     bool     `json:"priced"`
	Problem    string   `json:"problem"`
	UsedIn     []string `json:"usedIn"`
}

// ShoppingList adds every dish's lines together by ingredient. A line that
// could not be priced stays on the list with its problem against it, because
// the ingredient still has to be bought.
func ShoppingList(book *Book, dishes []DishCost) []ShoppingLine {
	order := []string{}
	byKey := map[string]*ShoppingLine{}
	for _, d := range dishes {
		for _, l := range d.Lines {
			entry, ok := byKey[l.Ingredient]
			if !ok {
				entry = &ShoppingLine{
					Ingredient: l.Ingredient,
					Name:       l.Name,
					Group:      l.Group,
					PackNote:   l.PackNote,
					UnitPrice:  l.UnitPrice,
					Priced:     true,
					ToBuy:      Quantity{Measure: l.ToBuy.Measure},
					UsedIn:     []string{},
				}
				byKey[l.Ingredient] = entry
				order = append(order, l.Ingredient)
			}
			entry.UsedIn = append(entry.UsedIn, d.Name)
			if l.ToBuy.Milli > 0 && l.ToBuy.Measure == entry.ToBuy.Measure {
				entry.ToBuy.Milli += l.ToBuy.Milli
			}
			if l.Priced {
				entry.Cost += l.Cost
				continue
			}
			entry.Priced = false
			if entry.Problem == "" {
				entry.Problem = l.Problem
			}
		}
	}
	out := make([]ShoppingLine, 0, len(order))
	for _, key := range order {
		entry := byKey[key]
		if ing, ok := book.Find(key); ok && entry.ToBuy.Milli > 0 {
			if packs, err := PacksFor(entry.ToBuy, ing.PackSize); err == nil {
				entry.Packs = packs
			}
		}
		out = append(out, *entry)
	}
	return out
}
