package costing

import (
	"fmt"
	"sort"
	"strings"
)

// ScaleMode answers the question most plate costs get wrong: does this
// ingredient go up with the headcount?
//
// Proteins do. A hundred and eighty grams of mutton per plate is a hundred and
// eighty grams per plate at fifty guests and at five hundred.
//
// Seasonings and oils do not, or not like that. A kadai of biryani for eighty
// takes nothing like four times the whole spice of a kadai for twenty, because
// a good part of the spice is seasoning the pot rather than the portion. Nor
// does the garnish on a buffet counter, which is dressing the counter.
//
// So the mode is per line, it is stated on the quote's derivation, and nothing
// here silently assumes linearity.
type ScaleMode string

const (
	// PerPortion multiplies by the portions served. The default, and right
	// for anything that lands on the plate.
	PerPortion ScaleMode = "per-portion"
	// PerEvent is a fixed quantity for the whole event however many come: the
	// garnish tray, the tempering for the pot, the saffron in the milk.
	PerEvent ScaleMode = "per-event"
	// PerBatch is a quantity per batch of N portions, rounded up to whole
	// batches. This is how a kadai, a handi or a tandoor actually scales:
	// steps, not a slope.
	PerBatch ScaleMode = "per-batch"
)

// Label writes the mode for the interface.
func (s ScaleMode) Label() string {
	switch s {
	case PerPortion:
		return "per portion"
	case PerEvent:
		return "per event (fixed)"
	case PerBatch:
		return "per batch (steps)"
	}
	return string(s)
}

// ParseScaleMode refuses an unknown mode.
func ParseScaleMode(s string) (ScaleMode, error) {
	switch ScaleMode(strings.TrimSpace(s)) {
	case PerPortion, "":
		return PerPortion, nil
	case PerEvent:
		return PerEvent, nil
	case PerBatch:
		return PerBatch, nil
	}
	return "", fmt.Errorf("%q is not a scaling mode: use per-portion, per-event or per-batch", s)
}

// AllScaleModes is the list the interface offers.
func AllScaleModes() []ScaleMode { return []ScaleMode{PerPortion, PerEvent, PerBatch} }

// Line is one ingredient in a dish's bill of materials.
//
// Qty is what reaches the PLATE (or the pot, for a per-event line) — the
// finished, cooked, trimmed quantity. What has to be bought is derived from it
// through the ingredient's yield chain, never typed in, because typing in the
// raw quantity and then applying the yield is how a plate gets costed twice.
type Line struct {
	Ingredient string    `json:"ingredient"`
	Qty        Quantity  `json:"qty"`
	Scale      ScaleMode `json:"scale"`
	// BatchPortions is how many portions one batch yields, for PerBatch.
	BatchPortions int32  `json:"batchPortions"`
	Note          string `json:"note"`
}

// Valid checks a line on its own. Whether the ingredient exists, and whether
// its measure matches, is the engine's business, because a line pointing at a
// deleted ingredient must survive to be reported rather than refuse the edit.
func (l *Line) Valid() error {
	if strings.TrimSpace(l.Ingredient) == "" {
		return fmt.Errorf("a line needs an ingredient")
	}
	if err := l.Qty.Valid(); err != nil {
		return err
	}
	if l.Qty.Milli <= 0 {
		return fmt.Errorf("%s: a quantity of nothing is not a line — delete it instead", l.Ingredient)
	}
	if _, err := ParseScaleMode(string(l.Scale)); err != nil {
		return err
	}
	if l.Scale == PerBatch && (l.BatchPortions < 1 || l.BatchPortions > MaxBatchSize) {
		return fmt.Errorf("%s: a per-batch line needs how many portions one batch yields (1 to %d)", l.Ingredient, MaxBatchSize)
	}
	if len(l.Note) > MaxTextLen {
		return fmt.Errorf("%s: the note is too long", l.Ingredient)
	}
	return nil
}

// Normalise tidies a line on the way in.
func (l *Line) Normalise() {
	l.Ingredient = MakeKey(l.Ingredient)
	l.Note = strings.TrimSpace(l.Note)
	if l.Scale == "" {
		l.Scale = PerPortion
	}
	if l.Scale != PerBatch {
		l.BatchPortions = 0
	}
}

// PortionsServed is how many portions a line's quantity has to cover, and the
// multiplier that goes with it.
//
//   - per portion: one each, so the multiplier is the portions.
//   - per event:   one lot, whatever the headcount, so the multiplier is 1.
//   - per batch:   whole batches, rounded up — 95 portions at 40 a batch is
//     three batches, not two and a bit.
func (l *Line) Multiplier(portions int64) (int64, string, error) {
	switch l.Scale {
	case PerEvent:
		return 1, "one fixed quantity for the whole event", nil
	case PerBatch:
		if l.BatchPortions < 1 {
			return 0, "", fmt.Errorf("%s: a per-batch line with no batch size cannot be scaled", l.Ingredient)
		}
		batches, err := mulDiv(portions, 1, int64(l.BatchPortions), roundUp)
		if err != nil {
			return 0, "", err
		}
		if portions > 0 && batches < 1 {
			batches = 1
		}
		return batches, fmt.Sprintf("%d batches of %d portions for %d portions", batches, l.BatchPortions, portions), nil
	default:
		return portions, fmt.Sprintf("%d portions", portions), nil
	}
}

// Dish is a menu item and its bill of materials.
type Dish struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Course string `json:"course"`
	Lines  []Line `json:"lines"`
	// TakeUp is the share of the headcount who actually take this dish, in
	// basis points. On a buffet with three mains, nobody takes three mains.
	// 10000 is everybody.
	TakeUp Bp `json:"takeUp"`
	// Allergens is the caterer's OWN declaration, carried onto the quote
	// unchanged. The tool derives nothing from it and checks nothing against
	// it. See AllergenNote.
	Allergens string `json:"allergens"`
	Note      string `json:"note"`
}

// Valid checks a dish.
func (d *Dish) Valid() error {
	if !keyPattern.MatchString(d.Key) {
		return fmt.Errorf("%q is not a usable dish key: lower case letters, digits and hyphens", d.Key)
	}
	if strings.TrimSpace(d.Name) == "" {
		return fmt.Errorf("a dish needs a name")
	}
	for _, f := range []string{d.Name, d.Course, d.Allergens, d.Note} {
		if len(f) > MaxTextLen {
			return fmt.Errorf("%s: one of its text fields is too long", d.Name)
		}
	}
	if d.TakeUp < 1 || d.TakeUp > 10_000 {
		return fmt.Errorf("%s: the share of guests taking this dish must be between 0.01 and 100 per cent", d.Name)
	}
	if len(d.Lines) > MaxLines {
		return fmt.Errorf("%s: a dish of %d ingredients is more than this tool keeps (%d)", d.Name, len(d.Lines), MaxLines)
	}
	seen := map[string]bool{}
	for i := range d.Lines {
		if err := d.Lines[i].Valid(); err != nil {
			return fmt.Errorf("%s: %w", d.Name, err)
		}
		if seen[d.Lines[i].Ingredient] {
			return fmt.Errorf("%s: %s appears twice — put it on one line", d.Name, d.Lines[i].Ingredient)
		}
		seen[d.Lines[i].Ingredient] = true
	}
	return nil
}

// Normalise tidies a dish on the way in.
func (d *Dish) Normalise() {
	d.Key = MakeKey(d.Key)
	if d.Key == "" {
		d.Key = MakeKey(d.Name)
	}
	d.Name = strings.TrimSpace(d.Name)
	d.Course = strings.TrimSpace(d.Course)
	d.Allergens = strings.TrimSpace(d.Allergens)
	d.Note = strings.TrimSpace(d.Note)
	if d.TakeUp == 0 {
		d.TakeUp = 10_000
	}
	if d.Lines == nil {
		d.Lines = []Line{}
	}
	for i := range d.Lines {
		d.Lines[i].Normalise()
	}
}

// Menu is the dishes, keyed.
type Menu struct {
	Dishes []Dish `json:"dishes"`
}

// Find returns a dish by key.
func (m *Menu) Find(key string) (*Dish, bool) {
	for i := range m.Dishes {
		if m.Dishes[i].Key == key {
			return &m.Dishes[i], true
		}
	}
	return nil, false
}

// Put adds or replaces a dish.
func (m *Menu) Put(in Dish) (Dish, error) {
	in.Normalise()
	if err := in.Valid(); err != nil {
		return Dish{}, err
	}
	for i := range m.Dishes {
		if m.Dishes[i].Key == in.Key {
			m.Dishes[i] = in
			return in, nil
		}
	}
	if len(m.Dishes) >= MaxDishes {
		return Dish{}, fmt.Errorf("the menu already holds %d dishes", MaxDishes)
	}
	m.Dishes = append(m.Dishes, in)
	m.Sort()
	return in, nil
}

// Remove drops a dish.
func (m *Menu) Remove(key string) bool {
	for i := range m.Dishes {
		if m.Dishes[i].Key == key {
			m.Dishes = append(m.Dishes[:i], m.Dishes[i+1:]...)
			return true
		}
	}
	return false
}

// Sort orders the menu by course then name.
func (m *Menu) Sort() {
	sort.SliceStable(m.Dishes, func(i, j int) bool {
		if m.Dishes[i].Course != m.Dishes[j].Course {
			return m.Dishes[i].Course < m.Dishes[j].Course
		}
		return strings.ToLower(m.Dishes[i].Name) < strings.ToLower(m.Dishes[j].Name)
	})
}

// Courses lists the courses on the menu.
func (m *Menu) Courses() []string {
	seen := map[string]bool{}
	var out []string
	for _, d := range m.Dishes {
		if d.Course != "" && !seen[d.Course] {
			seen[d.Course] = true
			out = append(out, d.Course)
		}
	}
	sort.Strings(out)
	return out
}
