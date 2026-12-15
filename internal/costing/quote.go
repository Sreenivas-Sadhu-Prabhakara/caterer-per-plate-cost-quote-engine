package costing

import (
	"fmt"
	"strings"
)

// Event is what is being quoted: the headcount, the dishes off the menu, the
// markup and which tax line applies.
type Event struct {
	Name   string `json:"name"`
	Client string `json:"client"`
	Venue  string `json:"venue"`
	Date   string `json:"date"`

	Headcount int32    `json:"headcount"`
	Dishes    []string `json:"dishes"`

	// Markup is a markup ON COST in basis points: 4000 is "cost plus forty per
	// cent". The margin on the selling price that leaves is reported beside
	// it, because caterers quote both and confusing them is a real way to lose
	// money — a 40 per cent markup is a 28.57 per cent margin.
	Markup Bp `json:"markup"`

	TaxKey    string   `json:"taxKey"`
	PriceStep Money    `json:"priceStep"`
	Currency  Currency `json:"currency"`
	Note      string   `json:"note"`
}

// Valid checks an event.
func (e *Event) Valid() error {
	if e.Headcount < 1 || e.Headcount > MaxHeadcount {
		return fmt.Errorf("a headcount of %d is outside what this tool accepts (1 to %d)", e.Headcount, MaxHeadcount)
	}
	if e.Markup < 0 || e.Markup > MaxBp {
		return fmt.Errorf("a markup of %s per cent is outside what this tool accepts", e.Markup.Percent())
	}
	if e.PriceStep < 0 || e.PriceStep > 100_00 {
		return fmt.Errorf("a rounding step of %s is outside what this tool accepts", e.PriceStep)
	}
	if e.Date != "" && !datePattern.MatchString(e.Date) {
		return fmt.Errorf("write the event date as YYYY-MM-DD")
	}
	for _, f := range []string{e.Name, e.Client, e.Venue, e.Note} {
		if len(f) > MaxTextLen {
			return fmt.Errorf("one of the event's text fields is too long")
		}
	}
	if len(e.Dishes) > MaxDishes {
		return fmt.Errorf("an event of %d dishes is more than this tool keeps", len(e.Dishes))
	}
	if _, err := ParseCurrency(string(e.Currency)); err != nil {
		return err
	}
	return nil
}

// Normalise tidies an event on the way in.
func (e *Event) Normalise() {
	e.Name = strings.TrimSpace(e.Name)
	e.Client = strings.TrimSpace(e.Client)
	e.Venue = strings.TrimSpace(e.Venue)
	e.Date = strings.TrimSpace(e.Date)
	e.Note = strings.TrimSpace(e.Note)
	if e.Currency == "" {
		e.Currency = INR
	}
	if e.TaxKey == "" {
		e.TaxKey = "none"
	}
	if e.Dishes == nil {
		e.Dishes = []string{}
	}
	for i := range e.Dishes {
		e.Dishes[i] = MakeKey(e.Dishes[i])
	}
}

// Quote is the whole answer: every dish costed, the per-plate cost, the plate
// price, the tax line and the event total — with the derivation, the
// reconciliation and every reason it is still a draft.
type Quote struct {
	Event    Event    `json:"event"`
	AsOf     string   `json:"asOf"`
	Currency Currency `json:"currency"`

	Dishes []DishCost `json:"dishes"`

	// FoodCost is the bill of materials for the whole event.
	FoodCost Money `json:"foodCost"`
	// PerPlateFoodCost is FoodCost divided by the headcount, rounded UP.
	PerPlateFoodCost Money `json:"perPlateFoodCost"`
	// OverRecovery is what that rounding up recovers above the bill of
	// materials across the whole event. It is named, not hidden.
	OverRecovery Money `json:"overRecovery"`

	Markup             Bp    `json:"markup"`
	PerPlateWithMarkup Money `json:"perPlateWithMarkup"`
	PriceStep          Money `json:"priceStep"`
	PlatePrice         Money `json:"platePrice"`
	MarginBp           Bp    `json:"marginBp"`
	PlateMargin        Money `json:"plateMargin"`

	Subtotal     Money    `json:"subtotal"`
	Tax          TaxParam `json:"tax"`
	TaxAmount    Money    `json:"taxAmount"`
	TaxPerPlate  Money    `json:"taxPerPlate"`
	TaxRemainder Money    `json:"taxRemainder"`
	Total        Money    `json:"total"`

	// Draft is true while anything the quote rests on is unconfirmed. A draft
	// quote says so on its face. The operator clears the reasons; the tool
	// does not clear them for them.
	Draft        bool     `json:"draft"`
	DraftReasons []string `json:"draftReasons"`
	Warnings     []string `json:"warnings"`

	// Reconciliation states each identity the figures must satisfy, and where
	// any remainder lands. The tests assert every one of them.
	Reconciliation []string `json:"reconciliation"`

	Shopping []ShoppingLine `json:"shopping"`
}

// BuildQuote costs the event's menu and prices a plate.
//
// The order is fixed and stated: bill of materials, then per-plate cost
// (rounded up), then markup on cost (rounded up), then the quoting step
// (rounded up), then the headcount, then the tax on the subtotal.
func BuildQuote(book *Book, menu *Menu, event Event, taxes []TaxParam, today string) (Quote, error) {
	event.Normalise()
	if err := event.Valid(); err != nil {
		return Quote{}, err
	}
	currency, err := ParseCurrency(string(event.Currency))
	if err != nil {
		return Quote{}, err
	}
	tax, err := FindTaxParam(taxes, event.TaxKey)
	if err != nil {
		return Quote{}, err
	}

	q := Quote{
		Event:          event,
		AsOf:           today,
		Currency:       currency,
		Dishes:         []DishCost{},
		Markup:         event.Markup,
		PriceStep:      event.PriceStep,
		Tax:            tax,
		DraftReasons:   []string{},
		Warnings:       []string{},
		Reconciliation: []string{},
	}
	heads := int64(event.Headcount)

	if len(event.Dishes) == 0 {
		q.Draft = true
		q.DraftReasons = append(q.DraftReasons, "no dishes are on this event's menu, so there is nothing to cost — a quote of nought is not a quote")
		return q, nil
	}

	for _, key := range event.Dishes {
		dish, found := menu.Find(key)
		if !found {
			q.Draft = true
			q.DraftReasons = append(q.DraftReasons, fmt.Sprintf("%q is on the event but not on the menu — it was removed, so nothing it contains is in this cost", key))
			continue
		}
		dc, err := CostDish(book, dish, heads, today, currency)
		if err != nil {
			return Quote{}, err
		}
		q.Dishes = append(q.Dishes, dc)
		q.FoodCost += dc.Cost
	}
	q.Shopping = ShoppingList(book, q.Dishes)

	// Every reason a figure here is not yet one to quote from.
	for _, dc := range q.Dishes {
		if !dc.Complete {
			for _, p := range dc.Problems {
				q.DraftReasons = append(q.DraftReasons, fmt.Sprintf("%s: %s", dc.Name, p))
			}
		}
		if dc.UsesExample {
			q.DraftReasons = append(q.DraftReasons, fmt.Sprintf("%s is costed partly from EXAMPLE figures shipped with this tool, not from your own prices or your own yields", dc.Name))
		}
		for _, l := range dc.Lines {
			if l.PriceStale && !l.PriceUndated {
				q.Warnings = append(q.Warnings, fmt.Sprintf("%s: the price is from %s, more than %d days before %s — market rates move weekly", l.Name, l.Provenance, StaleAfterDays, today))
			}
			// An example figure is already named in the draft reasons; saying
			// it is also undated is noise on top of a louder problem.
			if l.PriceUndated && l.Priced && !l.Example {
				q.Warnings = append(q.Warnings, fmt.Sprintf("%s: the price has no date against it, so nobody can tell how old it is", l.Name))
			}
			if len(l.UnattributedYield) > 0 {
				q.Warnings = append(q.Warnings, fmt.Sprintf("%s: the yield step(s) %s have no source recorded — a yield nobody can account for is the quiet way a plate gets under-costed", l.Name, strings.Join(l.UnattributedYield, ", ")))
			}
		}
	}
	q.Warnings = dedupe(q.Warnings)
	q.DraftReasons = dedupe(q.DraftReasons)
	if !tax.Confirmed {
		q.DraftReasons = append(q.DraftReasons, fmt.Sprintf("the tax rate for %q has not been confirmed. This tool ships NO rate: %s. %s", tax.Label, tax.Instrument, tax.Note))
	}
	if q.FoodCost <= 0 {
		q.Draft = true
		q.DraftReasons = append(q.DraftReasons, "not one line of this menu could be priced, so there is no food cost to mark up")
		return q, nil
	}

	// ---- the arithmetic, in the order it is stated ----

	perPlate, over, err := RecoverPerHead(q.FoodCost, heads)
	if err != nil {
		return Quote{}, err
	}
	q.PerPlateFoodCost, q.OverRecovery = perPlate, over

	marked, err := MarkUp(perPlate, event.Markup)
	if err != nil {
		return Quote{}, err
	}
	q.PerPlateWithMarkup = marked

	q.PlatePrice = RoundUpTo(marked, event.PriceStep)
	q.PlateMargin = q.PlatePrice - perPlate
	if margin, err := MarginBp(q.PlatePrice, perPlate); err == nil {
		q.MarginBp = margin
	}

	q.Subtotal = q.PlatePrice * Money(heads)
	if q.Subtotal > MaxMoney {
		return Quote{}, fmt.Errorf("an event subtotal of %s is beyond what this tool will handle", q.Subtotal)
	}

	if tax.Bp > 0 {
		amount, err := ApplyRate(q.Subtotal, tax.Bp)
		if err != nil {
			return Quote{}, err
		}
		q.TaxAmount = amount
		share, rem, err := DividePerHead(amount, heads)
		if err != nil {
			return Quote{}, err
		}
		q.TaxPerPlate, q.TaxRemainder = share, rem
	}
	q.Total = q.Subtotal + q.TaxAmount

	q.Draft = len(q.DraftReasons) > 0
	q.Reconciliation = q.reconcile(heads)
	return q, nil
}

// dedupe keeps the first of each repeated message. The same unpriced
// ingredient in four dishes is one thing to fix, not four.
func dedupe(in []string) []string {
	seen := map[string]bool{}
	out := in[:0]
	for _, s := range in {
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// reconcile states each identity in words, with the figures in it, so that the
// per-plate figure and the event total can be checked against each other by
// eye. Every line here is asserted by a test.
func (q *Quote) reconcile(heads int64) []string {
	s := q.Currency.Symbol()
	out := []string{
		fmt.Sprintf("Bill of materials across the event: %s%s. Divided by %d guests and rounded UP: %s%s a plate. That recovers %s%s more than the bill of materials across the event (%s%s x %d = %s%s), which stays in the caterer's margin — rounding a cost down is the error this tool exists to stop.",
			s, q.FoodCost.Grouped(), heads, s, q.PerPlateFoodCost.Grouped(),
			s, q.OverRecovery.Grouped(), s, q.PerPlateFoodCost.Grouped(), heads, s, (q.PerPlateFoodCost * Money(heads)).Grouped()),
		fmt.Sprintf("Plate price %s%s x %d guests = subtotal %s%s, exactly. The plate price is a whole figure, so there is no remainder here.",
			s, q.PlatePrice.Grouped(), heads, s, q.Subtotal.Grouped()),
	}
	if q.TaxAmount > 0 {
		out = append(out, fmt.Sprintf("Tax is worked out ONCE on the subtotal — %s%s at %s%% = %s%s — not plate by plate. The per-plate share shown (%s%s) is that figure divided by %d and floored, leaving %s%s on the event total; it is for reading, not for invoicing.",
			s, q.Subtotal.Grouped(), q.Tax.Bp.Percent(), s, q.TaxAmount.Grouped(),
			s, q.TaxPerPlate.Grouped(), heads, s, q.TaxRemainder.Grouped()))
	} else {
		out = append(out, "No tax has been applied to this quote. That is not a finding that none is due — see the draft reasons.")
	}
	out = append(out, fmt.Sprintf("Subtotal %s%s + tax %s%s = total %s%s.", s, q.Subtotal.Grouped(), s, q.TaxAmount.Grouped(), s, q.Total.Grouped()))
	if q.Markup > 0 {
		out = append(out, fmt.Sprintf("A markup of %s%% on cost leaves a margin of %s%% on the selling price (%s%s a plate over the %s%s it costs). The two are different numbers and this quote shows both.",
			q.Markup.Percent(), q.MarginBp.Percent(), s, q.PlateMargin.Grouped(), s, q.PerPlateFoodCost.Grouped()))
	}
	return out
}

// Headline is the one line a caterer reads off the screen.
func (q *Quote) Headline() string {
	s := q.Currency.Symbol()
	prefix := ""
	if q.Draft {
		prefix = "DRAFT — "
	}
	return fmt.Sprintf("%s%s%s a plate for %d guests, %s%s in all", prefix, s, q.PlatePrice.Grouped(), q.Event.Headcount, s, q.Total.Grouped())
}
