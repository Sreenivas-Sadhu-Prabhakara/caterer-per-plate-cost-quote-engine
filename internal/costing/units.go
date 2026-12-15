package costing

import (
	"fmt"
	"strings"
)

// A kitchen measures in grams and millilitres and buys in kilos, litres, sacks,
// crates and trays. Converting between the two is the classic error in a plate
// cost, and it is wrong in two directions at once: a sack priced as though it
// were a kilo under-costs a plate by twenty-five times, and a litre of oil
// costed as a kilo of oil is a conversion nobody in this tool is entitled to
// make, because it needs a density this tool does not know.
//
// So every quantity here carries its MEASURE, the conversion is explicit, and a
// conversion across measures is refused rather than guessed.

// Measure is the dimension a quantity lives in. There are three, and there is
// no arithmetic between them.
type Measure string

const (
	// Mass is counted internally in milligrams.
	Mass Measure = "mass"
	// Volume is counted internally in microlitres.
	Volume Measure = "volume"
	// Count is counted internally in thousandths of a piece, so that half an
	// egg in a batter has somewhere to live.
	Count Measure = "count"
)

// Label writes the measure for the interface.
func (m Measure) Label() string {
	switch m {
	case Mass:
		return "weight"
	case Volume:
		return "volume"
	case Count:
		return "count"
	}
	return string(m)
}

// BaseUnit is the unit a measure's internal figure is a thousandth of.
func (m Measure) BaseUnit() Unit {
	switch m {
	case Mass:
		return Gram
	case Volume:
		return Millilitre
	case Count:
		return Piece
	}
	return ""
}

// ParseMeasure refuses an unknown measure rather than defaulting to weight,
// because a default here silently re-prices a menu.
func ParseMeasure(s string) (Measure, error) {
	switch Measure(strings.ToLower(strings.TrimSpace(s))) {
	case Mass:
		return Mass, nil
	case Volume:
		return Volume, nil
	case Count:
		return Count, nil
	}
	return "", fmt.Errorf("%q is not a measure: use mass, volume or count", s)
}

// AllMeasures is the list the interface offers.
func AllMeasures() []Measure { return []Measure{Mass, Volume, Count} }

// Unit is a unit a human types a quantity in.
type Unit string

const (
	Milligram  Unit = "mg"
	Gram       Unit = "g"
	Kilogram   Unit = "kg"
	Quintal    Unit = "q"
	Millilitre Unit = "ml"
	Litre      Unit = "l"
	Piece      Unit = "pc"
	Dozen      Unit = "dozen"
	Hundred    Unit = "hundred"
)

// unitDef is a unit's measure and how many internal milli-units one of it is.
type unitDef struct {
	measure Measure
	milli   int64
	label   string
}

// The whole unit table. There is nothing else: a sack, a crate, a tray, a tin
// and a bag are NOT units here, because none of them has a size. A pack is
// described by what one pack CONTAINS, in one of these units, which is the
// conversion the kitchen actually needs and the one a tool cannot invent.
var unitTable = map[Unit]unitDef{
	Milligram:  {Mass, 1, "milligram"},
	Gram:       {Mass, 1_000, "gram"},
	Kilogram:   {Mass, 1_000_000, "kilogram"},
	Quintal:    {Mass, 100_000_000, "quintal (100 kg)"},
	Millilitre: {Volume, 1_000, "millilitre"},
	Litre:      {Volume, 1_000_000, "litre"},
	Piece:      {Count, 1_000, "piece"},
	Dozen:      {Count, 12_000, "dozen"},
	Hundred:    {Count, 100_000, "hundred pieces"},
}

// ParseUnit refuses a unit it does not know.
func ParseUnit(s string) (Unit, error) {
	u := Unit(strings.TrimSpace(s))
	if _, ok := unitTable[u]; ok {
		return u, nil
	}
	// A kitchen writes litres as L and grams as G often enough to be worth
	// accepting, but nothing is guessed beyond case.
	u = Unit(strings.ToLower(strings.TrimSpace(s)))
	if _, ok := unitTable[u]; ok {
		return u, nil
	}
	return "", fmt.Errorf("%q is not a unit this tool knows: use mg, g, kg, q, ml, l, pc, dozen or hundred", s)
}

// Measure is the dimension the unit belongs to.
func (u Unit) Measure() Measure { return unitTable[u].measure }

// Milli is how many internal milli-units one of this unit is.
func (u Unit) Milli() int64 { return unitTable[u].milli }

// Label writes the unit out in full.
func (u Unit) Label() string { return unitTable[u].label }

// UnitsFor lists the units a measure can be typed in, for the interface's unit
// select. Every option there carries one of these as its value.
func UnitsFor(m Measure) []Unit {
	switch m {
	case Mass:
		return []Unit{Gram, Kilogram, Milligram, Quintal}
	case Volume:
		return []Unit{Millilitre, Litre}
	case Count:
		return []Unit{Piece, Dozen, Hundred}
	}
	return nil
}

// MaxQty caps a single quantity at a hundred tonnes' worth of milli-units,
// which no event reaches and a typo does.
const MaxQty int64 = 100_000_000_000

// Quantity is an amount of something, in the internal milli-unit of its
// measure, carrying that measure so it cannot be silently added to or divided
// by a quantity of another kind.
//
// Milli is milligrams for mass, microlitres for volume and thousandths of a
// piece for count. The interface never shows this number; it shows Format.
type Quantity struct {
	Milli   int64   `json:"milli"`
	Measure Measure `json:"measure"`
}

// Zero reports a quantity of nothing, which is different from a quantity that
// was never entered — that one is an error, raised where it is read.
func (q Quantity) Zero() bool { return q.Milli == 0 }

// Valid checks a quantity decoded from the data file or a form.
func (q Quantity) Valid() error {
	if _, err := ParseMeasure(string(q.Measure)); err != nil {
		return err
	}
	if q.Milli < 0 {
		return fmt.Errorf("a quantity cannot be negative")
	}
	if q.Milli > MaxQty {
		return fmt.Errorf("a quantity of %s is beyond what this tool will handle", q.Format())
	}
	return nil
}

// ParseQuantity reads a typed amount and its unit into a Quantity. The unit
// decides the measure, so there is no way to type a quantity whose measure
// disagrees with its unit.
func ParseQuantity(value string, unit Unit) (Quantity, error) {
	def, ok := unitTable[unit]
	if !ok {
		return Quantity{}, fmt.Errorf("%q is not a unit this tool knows", unit)
	}
	// Six decimal places on the typed figure, then scaled by the unit: a
	// quarter of a gram and a tenth of a millilitre both land exactly.
	scaled, err := parseDecimal(value, 6)
	if err != nil {
		return Quantity{}, fmt.Errorf("%q is not a quantity: %w", value, err)
	}
	if scaled < 0 {
		return Quantity{}, fmt.Errorf("%q is negative; a recipe cannot use less than nothing", value)
	}
	milli, err := mulDiv(scaled, def.milli, 1_000_000, roundHalfUp)
	if err != nil {
		return Quantity{}, err
	}
	if milli > MaxQty {
		return Quantity{}, fmt.Errorf("%s %s is beyond what this tool will handle", value, unit)
	}
	if scaled > 0 && milli == 0 {
		return Quantity{}, fmt.Errorf("%s %s is smaller than this tool can hold (a milligram, a microlitre, a thousandth of a piece)", value, unit)
	}
	return Quantity{Milli: milli, Measure: def.measure}, nil
}

// MustQuantity is for tests and seeds only; it panics on a bad figure.
func MustQuantity(value string, unit Unit) Quantity {
	q, err := ParseQuantity(value, unit)
	if err != nil {
		panic(err)
	}
	return q
}

// In writes the quantity in the unit asked for, refusing a unit of another
// measure. The refusal is the point: "230 g" asked for in millilitres is not a
// formatting problem, it is a question the tool cannot answer.
func (q Quantity) In(unit Unit) (string, error) {
	def, ok := unitTable[unit]
	if !ok {
		return "", fmt.Errorf("%q is not a unit this tool knows", unit)
	}
	if def.measure != q.Measure {
		return "", fmt.Errorf("cannot write a %s in %s: %s measures %s", q.Measure.Label(), unit, unit, def.measure.Label())
	}
	return trimDecimals(q.Milli, def.milli), nil
}

// Format writes the quantity in the unit a kitchen would use for a figure that
// size: 180 g rather than 180000 mg, 1.25 kg rather than 1250 g.
func (q Quantity) Format() string {
	unit := q.readableUnit()
	v, err := q.In(unit)
	if err != nil {
		return fmt.Sprintf("%d (%s)", q.Milli, q.Measure)
	}
	return v + " " + string(unit)
}

func (q Quantity) readableUnit() Unit {
	switch q.Measure {
	case Mass:
		switch {
		case q.Milli >= 1_000_000:
			return Kilogram
		case q.Milli >= 1_000:
			return Gram
		default:
			return Milligram
		}
	case Volume:
		if q.Milli >= 1_000_000 {
			return Litre
		}
		return Millilitre
	case Count:
		return Piece
	}
	return q.Measure.BaseUnit()
}

// trimDecimals writes milli/per with up to three decimals and no trailing
// zeroes, which is how a kitchen writes 1.25 kg and 180 g.
func trimDecimals(milli, per int64) string {
	if per <= 0 {
		return fmt.Sprint(milli)
	}
	whole := milli / per
	rem := milli % per
	if rem == 0 {
		return fmt.Sprint(whole)
	}
	// Three decimals is a gram in a kilo and a millilitre in a litre.
	thousandths, err := mulDiv(rem, 1000, per, roundHalfUp)
	if err != nil || thousandths == 0 {
		return fmt.Sprint(whole)
	}
	if thousandths == 1000 {
		return fmt.Sprint(whole + 1)
	}
	out := fmt.Sprintf("%d.%03d", whole, thousandths)
	return strings.TrimRight(strings.TrimRight(out, "0"), ".")
}

// Scale multiplies a quantity by a count of portions.
func (q Quantity) Scale(times int64) (Quantity, error) {
	if times < 0 {
		return Quantity{}, fmt.Errorf("cannot scale a quantity by %d", times)
	}
	v, err := mulDiv(q.Milli, times, 1, roundUp)
	if err != nil {
		return Quantity{}, err
	}
	if v > MaxQty {
		return Quantity{}, fmt.Errorf("%s across %d portions is beyond what this tool will handle", q.Format(), times)
	}
	return Quantity{Milli: v, Measure: q.Measure}, nil
}

// Add sums two quantities of the same measure and refuses two of different
// measures.
func (q Quantity) Add(other Quantity) (Quantity, error) {
	if q.Milli == 0 && q.Measure == "" {
		return other, nil
	}
	if q.Measure != other.Measure {
		return Quantity{}, fmt.Errorf("cannot add a %s to a %s", other.Measure.Label(), q.Measure.Label())
	}
	return Quantity{Milli: q.Milli + other.Milli, Measure: q.Measure}, nil
}

// CostOf prices a quantity against a pack: what one pack contains, and what one
// pack costs. This single function is where the purchase pack meets the recipe
// unit, and it REFUSES rather than guesses in every case it cannot answer:
//
//   - a pack that contains a weight cannot price a volume, or the other way
//     about: that needs a density, which is the ingredient's and the supplier's,
//     not this tool's;
//   - a pack of a counted thing cannot price a weight: thirty eggs in a tray
//     says nothing about what thirty eggs weigh;
//   - a pack whose contents are not recorded cannot price anything at all.
//
// It returns the cost in minor units, rounded half away from zero.
func CostOf(need Quantity, packContains Quantity, packPrice Money) (Money, error) {
	if err := need.Valid(); err != nil {
		return 0, err
	}
	if err := packContains.Valid(); err != nil {
		return 0, fmt.Errorf("the pack size is not usable: %w", err)
	}
	if packContains.Milli <= 0 {
		return 0, fmt.Errorf("the pack has no recorded size, so a %s of it cannot be priced", need.Measure.Label())
	}
	if need.Measure != packContains.Measure {
		return 0, fmt.Errorf("the recipe asks for a %s (%s) but the pack is sold by %s (%s) — this tool will not convert between them, because that needs a density or a piece weight it has no business inventing. Record the pack in %s, or write the recipe line in %s",
			need.Measure.Label(), need.Format(), packContains.Measure.Label(), packContains.Format(),
			need.Measure.BaseUnit(), packContains.Measure.BaseUnit())
	}
	v, err := mulDiv(int64(packPrice), need.Milli, packContains.Milli, roundHalfUp)
	if err != nil {
		return 0, err
	}
	if v > int64(MaxMoney) {
		return 0, fmt.Errorf("pricing %s works out beyond what this tool will handle", need.Format())
	}
	return Money(v), nil
}

// PacksFor writes how much of a pack a quantity is — "0.045 of a 25 kg sack" —
// so a purchase list can be read against what the supplier actually delivers.
func PacksFor(need Quantity, packContains Quantity) (string, error) {
	if packContains.Milli <= 0 {
		return "", fmt.Errorf("the pack has no recorded size")
	}
	if need.Measure != packContains.Measure {
		return "", fmt.Errorf("cannot measure a %s against a pack sold by %s", need.Measure.Label(), packContains.Measure.Label())
	}
	thousandths, err := mulDiv(need.Milli, 1000, packContains.Milli, roundUp)
	if err != nil {
		return "", err
	}
	return trimDecimals(thousandths, 1000), nil
}
