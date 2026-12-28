package costing

import (
	"fmt"
	"strings"
)

// Register is everything the tool keeps: the price book, the menu, the event
// being quoted and the tax lines. It is the whole of the one data file, and
// the one place ingredient prices and kitchen yields live.
type Register struct {
	Version string     `json:"version"`
	Book    Book       `json:"book"`
	Menu    Menu       `json:"menu"`
	Event   Event      `json:"event"`
	Taxes   []TaxParam `json:"taxes"`
}

// RegisterVersion tags the data file's shape, so a file written by a later
// build can be recognised rather than silently half-read.
const RegisterVersion = "caterer-plate-cost-v1"

// New starts an empty register: no prices, no yields, no menu. Empty is the
// honest starting state — this tool ships no market rate and no kitchen yield.
func New() *Register {
	return &Register{
		Version: RegisterVersion,
		Book:    Book{Ingredients: []Ingredient{}},
		Menu:    Menu{Dishes: []Dish{}},
		Event: Event{
			Headcount: 100,
			Dishes:    []string{},
			Markup:    4000,
			TaxKey:    "none",
			PriceStep: DefaultPriceStep,
			Currency:  INR,
		},
		Taxes: TaxParams(),
	}
}

// Normalise tidies a register loaded from disk and fills in anything a file
// written by an older build is missing.
func (r *Register) Normalise() {
	if r.Version == "" {
		r.Version = RegisterVersion
	}
	if r.Book.Ingredients == nil {
		r.Book.Ingredients = []Ingredient{}
	}
	if r.Menu.Dishes == nil {
		r.Menu.Dishes = []Dish{}
	}
	for i := range r.Book.Ingredients {
		r.Book.Ingredients[i].Normalise()
	}
	for i := range r.Menu.Dishes {
		r.Menu.Dishes[i].Normalise()
	}
	r.Event.Normalise()
	if r.Event.Headcount < 1 {
		r.Event.Headcount = 1
	}
	if len(r.Taxes) == 0 {
		r.Taxes = TaxParams()
	}
	// A tax line the shipped set no longer has, or one the file is missing,
	// is reconciled against the shipped set so the keys the interface offers
	// always exist.
	shipped := TaxParams()
	for _, s := range shipped {
		if _, err := FindTaxParam(r.Taxes, s.Key); err != nil {
			r.Taxes = append(r.Taxes, s)
		}
	}
	// The label, instrument and note are the tool's wording, not the user's:
	// a file saved by an older build must show the current wording. The rate
	// and who confirmed it are the user's and are left exactly as saved.
	for i := range r.Taxes {
		for _, s := range shipped {
			if r.Taxes[i].Key == s.Key {
				r.Taxes[i].Label, r.Taxes[i].Market, r.Taxes[i].Instrument, r.Taxes[i].Note = s.Label, s.Market, s.Instrument, s.Note
			}
		}
	}
	r.Book.Sort()
	r.Menu.Sort()
}

// SetTax records a confirmed (or re-opened) tax rate.
func (r *Register) SetTax(in TaxParam) (TaxParam, error) {
	existing, err := FindTaxParam(r.Taxes, in.Key)
	if err != nil {
		return TaxParam{}, err
	}
	if existing.Key == "none" && (in.Bp != 0 || !in.Confirmed) {
		return TaxParam{}, fmt.Errorf("the %q line carries no rate by definition; pick one of the market lines to set a rate", existing.Label)
	}
	existing.Bp = in.Bp
	existing.Confirmed = in.Confirmed
	existing.ConfirmedBy = strings.TrimSpace(in.ConfirmedBy)
	if err := existing.Valid(); err != nil {
		return TaxParam{}, err
	}
	for i := range r.Taxes {
		if r.Taxes[i].Key == existing.Key {
			r.Taxes[i] = existing
			return existing, nil
		}
	}
	return TaxParam{}, fmt.Errorf("%q is not one of this tool's tax lines", in.Key)
}

// SetEvent replaces the event being quoted, refusing a dish key that is not on
// the menu rather than quietly costing a shorter menu.
func (r *Register) SetEvent(in Event) (Event, error) {
	in.Normalise()
	if err := in.Valid(); err != nil {
		return Event{}, err
	}
	if _, err := FindTaxParam(r.Taxes, in.TaxKey); err != nil {
		return Event{}, err
	}
	seen := map[string]bool{}
	kept := make([]string, 0, len(in.Dishes))
	for _, key := range in.Dishes {
		if seen[key] {
			continue
		}
		if _, ok := r.Menu.Find(key); !ok {
			return Event{}, fmt.Errorf("%q is not a dish on your menu", key)
		}
		seen[key] = true
		kept = append(kept, key)
	}
	in.Dishes = kept
	r.Event = in
	return in, nil
}

// Quote costs the current event against the current book and menu.
func (r *Register) Quote(today string) (Quote, error) {
	return BuildQuote(&r.Book, &r.Menu, r.Event, r.Taxes, today)
}

// UsedBy names the dishes an ingredient appears in, so deleting one says what
// it will break before it breaks it.
func (r *Register) UsedBy(ingredient string) []string {
	var out []string
	for _, d := range r.Menu.Dishes {
		for _, l := range d.Lines {
			if l.Ingredient == ingredient {
				out = append(out, d.Name)
				break
			}
		}
	}
	return out
}

// RemoveDish drops a dish and takes it off the event with it.
func (r *Register) RemoveDish(key string) bool {
	if !r.Menu.Remove(key) {
		return false
	}
	kept := r.Event.Dishes[:0]
	for _, k := range r.Event.Dishes {
		if k != key {
			kept = append(kept, k)
		}
	}
	r.Event.Dishes = kept
	return true
}
