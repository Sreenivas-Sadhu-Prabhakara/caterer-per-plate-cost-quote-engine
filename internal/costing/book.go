package costing

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Ingredient is one line of the price book: a thing you buy, in the pack you
// buy it in, at the price you last paid, with the losses between that pack and
// the plate.
//
// Priced is a field of its own rather than a price of nought, because they are
// different facts and the difference is the whole point. An unpriced
// ingredient makes the dish it is in INCOMPLETE and says so; it never
// contributes nought to a plate cost and lets the quote go out light.
type Ingredient struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Group string `json:"group"`

	// PackLabel is what the supplier calls the pack: "25 kg sack",
	// "tray of 30", "15 kg tin", "crate". It is a label, not a unit — the
	// tool gets the size from PackSize and nothing else.
	PackLabel string   `json:"packLabel"`
	PackSize  Quantity `json:"packSize"`

	// PackPrice is what ONE pack costs, in minor units.
	PackPrice Money `json:"packPrice"`
	// Priced says whether a price has been entered at all.
	Priced bool `json:"priced"`
	// PriceSource and PriceAsOf are where and when the figure came from —
	// an invoice number, a mandi, a wet market, a supplier's rate card.
	PriceSource string `json:"priceSource"`
	PriceAsOf   string `json:"priceAsOf"`

	// Yield is the chain between the pack and the plate, the operator's own.
	Yield YieldChain `json:"yield"`

	// Example marks a figure this tool shipped as an illustration rather than
	// one the operator entered. Any quote that leans on one is stamped DRAFT.
	Example bool `json:"example"`

	Note string `json:"note"`
}

var keyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// MakeKey turns a typed name into a stable key.
func MakeKey(name string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			prevDash = false
		default:
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 64 {
		out = strings.Trim(out[:64], "-")
	}
	return out
}

// Valid checks one ingredient before it goes into the book.
func (i *Ingredient) Valid() error {
	if !keyPattern.MatchString(i.Key) {
		return fmt.Errorf("%q is not a usable key: lower case letters, digits and hyphens", i.Key)
	}
	if strings.TrimSpace(i.Name) == "" {
		return fmt.Errorf("an ingredient needs a name")
	}
	for _, f := range []string{i.Name, i.Group, i.PackLabel, i.PriceSource, i.Note} {
		if len(f) > MaxTextLen {
			return fmt.Errorf("%s: one of its text fields is too long", i.Name)
		}
	}
	if err := i.PackSize.Valid(); err != nil {
		return fmt.Errorf("%s: the pack size is not usable: %w", i.Name, err)
	}
	if i.PackSize.Milli <= 0 {
		return fmt.Errorf("%s: say what ONE %s contains — 25 kg, 1 litre, 30 pieces. A pack with no size cannot price anything", i.Name, i.packWord())
	}
	if i.Priced {
		if i.PackPrice <= 0 {
			return fmt.Errorf("%s: a price of %s is not a price. Either enter what you paid for one %s, or leave it unpriced", i.Name, i.PackPrice, i.packWord())
		}
		if i.PackPrice > MaxMoney {
			return fmt.Errorf("%s: that pack price is beyond what this tool will handle", i.Name)
		}
		if i.PriceAsOf != "" && !datePattern.MatchString(i.PriceAsOf) {
			return fmt.Errorf("%s: write the price date as YYYY-MM-DD", i.Name)
		}
	}
	return i.Yield.Valid()
}

var datePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func (i *Ingredient) packWord() string {
	if s := strings.TrimSpace(i.PackLabel); s != "" {
		return s
	}
	return "pack"
}

// Normalise tidies an ingredient on the way in.
func (i *Ingredient) Normalise() {
	i.Key = MakeKey(i.Key)
	if i.Key == "" {
		i.Key = MakeKey(i.Name)
	}
	i.Name = strings.TrimSpace(i.Name)
	i.Group = strings.TrimSpace(i.Group)
	i.PackLabel = strings.TrimSpace(i.PackLabel)
	i.PriceSource = strings.TrimSpace(i.PriceSource)
	i.PriceAsOf = strings.TrimSpace(i.PriceAsOf)
	i.Note = strings.TrimSpace(i.Note)
	if !i.Priced {
		i.PackPrice = 0
	}
	if i.Yield.Steps == nil {
		i.Yield.Steps = []YieldStep{}
	}
}

// PackDescription writes the pack for a derivation line: "25 kg sack (25 kg)".
func (i *Ingredient) PackDescription() string {
	size := i.PackSize.Format()
	if label := strings.TrimSpace(i.PackLabel); label != "" && label != size {
		return fmt.Sprintf("%s — %s", label, size)
	}
	return size
}

// UnitPriceNote writes what the pack price works out to per base unit, which is
// the figure a caterer checks a quote against: "₹54.00 per kg".
func (i *Ingredient) UnitPriceNote(c Currency) string {
	if !i.Priced {
		return "no price entered"
	}
	// Quote the rate in the unit the pack is bought in: a 25 kg sack reads
	// per kilo, a one-gram pack of saffron reads per gram.
	per := i.PackSize.Measure.BaseUnit()
	switch {
	case i.PackSize.Measure == Mass && i.PackSize.Milli >= 1_000_000:
		per = Kilogram
	case i.PackSize.Measure == Volume && i.PackSize.Milli >= 1_000_000:
		per = Litre
	}
	cost, err := CostOf(Quantity{Milli: per.Milli(), Measure: i.PackSize.Measure}, i.PackSize, i.PackPrice)
	if err != nil {
		return "no price entered"
	}
	return fmt.Sprintf("%s%s per %s", c.Symbol(), cost, per)
}

// PriceProvenance says where the price came from, or that nobody said.
func (i *Ingredient) PriceProvenance() string {
	if !i.Priced {
		return "no price entered"
	}
	switch {
	case i.Example:
		return "EXAMPLE figure shipped with the tool — replace with your own"
	case i.PriceSource != "" && i.PriceAsOf != "":
		return fmt.Sprintf("%s, %s", i.PriceSource, i.PriceAsOf)
	case i.PriceSource != "":
		return i.PriceSource
	case i.PriceAsOf != "":
		return "no source recorded, " + i.PriceAsOf
	}
	return "no source or date recorded"
}

// Stale reports a price with no date against it, or one older than the day
// given. Market rates move weekly; a six-week-old onion price is not a price.
func (i *Ingredient) Stale(today string, days int) bool {
	if !i.Priced {
		return false
	}
	if i.PriceAsOf == "" {
		return true
	}
	if !datePattern.MatchString(today) {
		return false
	}
	return daysBetween(i.PriceAsOf, today) > days
}

// daysBetween is a plain civil-date difference on YYYY-MM-DD strings. It is
// approximate across month lengths by design: it drives a "check this price"
// nudge, never a figure.
func daysBetween(from, to string) int {
	f, errF := civilDays(from)
	t, errT := civilDays(to)
	if errF != nil || errT != nil {
		return 0
	}
	return t - f
}

func civilDays(s string) (int, error) {
	if !datePattern.MatchString(s) {
		return 0, fmt.Errorf("%q is not a date", s)
	}
	var y, m, d int
	if _, err := fmt.Sscanf(s, "%4d-%2d-%2d", &y, &m, &d); err != nil {
		return 0, err
	}
	if m < 3 {
		y--
		m += 12
	}
	era := y / 400
	yoe := y - era*400
	doy := (153*(m-3)+2)/5 + d - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468, nil
}

// StaleAfterDays is when the tool starts nudging about a price. Three weeks is
// this tool's own convention, not a rule, and it is only a nudge.
const StaleAfterDays = 21

// Book is the price book: the ingredients, keyed.
type Book struct {
	Ingredients []Ingredient `json:"ingredients"`
}

// Find returns an ingredient by key.
func (b *Book) Find(key string) (*Ingredient, bool) {
	for idx := range b.Ingredients {
		if b.Ingredients[idx].Key == key {
			return &b.Ingredients[idx], true
		}
	}
	return nil, false
}

// Put adds or replaces an ingredient, validating it first so a rejected edit
// leaves the book exactly as it was.
func (b *Book) Put(in Ingredient) (Ingredient, error) {
	in.Normalise()
	if err := in.Valid(); err != nil {
		return Ingredient{}, err
	}
	for idx := range b.Ingredients {
		if b.Ingredients[idx].Key == in.Key {
			b.Ingredients[idx] = in
			return in, nil
		}
	}
	if len(b.Ingredients) >= MaxIngredients {
		return Ingredient{}, fmt.Errorf("the price book already holds %d ingredients", MaxIngredients)
	}
	b.Ingredients = append(b.Ingredients, in)
	b.Sort()
	return in, nil
}

// Remove drops an ingredient. It is the caller's job to say what that does to
// the dishes using it; the engine reports them as unpriced rather than nought.
func (b *Book) Remove(key string) bool {
	for idx := range b.Ingredients {
		if b.Ingredients[idx].Key == key {
			b.Ingredients = append(b.Ingredients[:idx], b.Ingredients[idx+1:]...)
			return true
		}
	}
	return false
}

// Sort orders the book by group then name, which is the order a market list is
// written in.
func (b *Book) Sort() {
	sort.SliceStable(b.Ingredients, func(i, j int) bool {
		if b.Ingredients[i].Group != b.Ingredients[j].Group {
			return b.Ingredients[i].Group < b.Ingredients[j].Group
		}
		return strings.ToLower(b.Ingredients[i].Name) < strings.ToLower(b.Ingredients[j].Name)
	})
}

// Groups lists the groups in the book, for the interface's filter.
func (b *Book) Groups() []string {
	seen := map[string]bool{}
	var out []string
	for _, i := range b.Ingredients {
		if i.Group != "" && !seen[i.Group] {
			seen[i.Group] = true
			out = append(out, i.Group)
		}
	}
	sort.Strings(out)
	return out
}

// Unpriced names the ingredients with no price against them. It is shown as a
// count in the interface, loudly, because every one of them is a hole in a
// plate cost.
func (b *Book) Unpriced() []string {
	var out []string
	for _, i := range b.Ingredients {
		if !i.Priced {
			out = append(out, i.Name)
		}
	}
	return out
}
