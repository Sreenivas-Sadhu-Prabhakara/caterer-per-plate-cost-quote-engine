package costing

import (
	"strings"
	"testing"
)

// The conversion between the pack a caterer buys and the unit a recipe is
// written in is the classic error in a plate cost, so it is tested from both
// ends and in every case the tool must refuse.

func TestSackToPortion(t *testing.T) {
	// A 25 kg sack of rice at 1350.00, against 180 g for one portion.
	// 135000 paise x 180000 mg / 25000000 mg = 972 paise.
	sack := MustQuantity("25", Kilogram)
	need := MustQuantity("180", Gram)
	cost, err := CostOf(need, sack, 135_000)
	if err != nil {
		t.Fatalf("pricing 180 g out of a 25 kg sack: %v", err)
	}
	if cost != 972 {
		t.Fatalf("180 g of a 1350.00 sack of 25 kg = 9.72, got %s", cost)
	}
	// And the sack itself must price back to exactly what it cost.
	whole, err := CostOf(sack, sack, 135_000)
	if err != nil || whole != 135_000 {
		t.Fatalf("a whole sack must price to the pack price: got %s, %v", whole, err)
	}
	packs, err := PacksFor(need, sack)
	if err != nil {
		t.Fatalf("packs: %v", err)
	}
	if packs != "0.008" {
		t.Fatalf("180 g is 0.0072 of a 25 kg sack, rounded up to 0.008 of a pack; got %q", packs)
	}
}

func TestLitreToMillilitre(t *testing.T) {
	// A 1 litre bottle at 140.00, against 15 ml in a portion.
	bottle := MustQuantity("1", Litre)
	if bottle.Milli != 1_000_000 {
		t.Fatalf("one litre is a million microlitres, got %d", bottle.Milli)
	}
	need := MustQuantity("15", Millilitre)
	cost, err := CostOf(need, bottle, 14_000)
	if err != nil {
		t.Fatalf("pricing 15 ml out of a litre: %v", err)
	}
	if cost != 210 {
		t.Fatalf("15 ml of a 140.00 litre = 2.10, got %s", cost)
	}
	// A 15 litre tin and 15 one-litre bottles must come to the same rate.
	tin := MustQuantity("15", Litre)
	tinCost, err := CostOf(need, tin, 14_000*15)
	if err != nil || tinCost != cost {
		t.Fatalf("a 15 L tin at 15x the price must give the same ml rate: got %s, want %s (%v)", tinCost, cost, err)
	}
}

func TestCountHasNoMassConversion(t *testing.T) {
	// A tray of 30 eggs at 210.00. One egg is 7.00.
	tray := MustQuantity("30", Piece)
	one, err := CostOf(MustQuantity("1", Piece), tray, 21_000)
	if err != nil {
		t.Fatalf("pricing one egg: %v", err)
	}
	if one != 700 {
		t.Fatalf("one egg out of a 210.00 tray of 30 = 7.00, got %s", one)
	}
	// Half an egg in a batter is a real line and must work.
	half, err := CostOf(MustQuantity("0.5", Piece), tray, 21_000)
	if err != nil || half != 350 {
		t.Fatalf("half an egg = 3.50, got %s (%v)", half, err)
	}
	// Asking for eggs by weight must be REFUSED, not guessed. Thirty eggs in
	// a tray says nothing about what thirty eggs weigh.
	_, err = CostOf(MustQuantity("250", Gram), tray, 21_000)
	if err == nil {
		t.Fatal("pricing 250 g of egg against a tray of 30 pieces must be refused")
	}
	if !strings.Contains(err.Error(), "will not convert") {
		t.Fatalf("the refusal must say it will not convert: %v", err)
	}
}

func TestMismatchedUnitsAreRefused(t *testing.T) {
	cases := []struct {
		name string
		need Quantity
		pack Quantity
	}{
		{"grams out of a litre tin", MustQuantity("200", Gram), MustQuantity("15", Litre)},
		{"millilitres out of a kilo tin", MustQuantity("30", Millilitre), MustQuantity("1", Kilogram)},
		{"pieces out of a kilo", MustQuantity("2", Piece), MustQuantity("1", Kilogram)},
		{"grams out of a pack of leaves", MustQuantity("5", Gram), MustQuantity("100", Piece)},
	}
	for _, c := range cases {
		if _, err := CostOf(c.need, c.pack, 10_000); err == nil {
			t.Fatalf("%s must be refused, not converted", c.name)
		}
		if _, err := PacksFor(c.need, c.pack); err == nil {
			t.Fatalf("%s must not produce a pack count", c.name)
		}
	}
	// A pack with no recorded size prices nothing at all.
	if _, err := CostOf(MustQuantity("1", Kilogram), Quantity{Measure: Mass}, 10_000); err == nil {
		t.Fatal("a pack with no size must refuse to price anything")
	}
}

func TestParseQuantityAndFormat(t *testing.T) {
	cases := []struct {
		value string
		unit  Unit
		milli int64
		shown string
	}{
		{"25", Kilogram, 25_000_000, "25 kg"},
		{"1.25", Kilogram, 1_250_000, "1.25 kg"},
		{"180", Gram, 180_000, "180 g"},
		{"0.5", Gram, 500, "500 mg"},
		{"1", Litre, 1_000_000, "1 l"},
		{"15", Millilitre, 15_000, "15 ml"},
		{"30", Piece, 30_000, "30 pc"},
		{"1", Dozen, 12_000, "12 pc"},
		{"1", Quintal, 100_000_000, "100 kg"},
	}
	for _, c := range cases {
		q, err := ParseQuantity(c.value, c.unit)
		if err != nil {
			t.Fatalf("%s %s: %v", c.value, c.unit, err)
		}
		if q.Milli != c.milli {
			t.Fatalf("%s %s = %d milli-units, want %d", c.value, c.unit, q.Milli, c.milli)
		}
		if got := q.Format(); got != c.shown {
			t.Fatalf("%s %s formats as %q, want %q", c.value, c.unit, got, c.shown)
		}
	}
	for _, bad := range []string{"", "-5", "abc", "1.2.3", "1e5"} {
		if _, err := ParseQuantity(bad, Gram); err == nil {
			t.Fatalf("%q must not parse as a quantity", bad)
		}
	}
	if _, err := ParseUnit("sack"); err == nil {
		t.Fatal("a sack is not a unit: it has no size, so it must be refused")
	}
	if u, err := ParseUnit("KG"); err != nil || u != Kilogram {
		t.Fatalf("KG should read as kg: %v", err)
	}
}

func TestQuantityInRefusesOtherMeasures(t *testing.T) {
	q := MustQuantity("230", Gram)
	if _, err := q.In(Millilitre); err == nil {
		t.Fatal("a weight must not be written out in millilitres")
	}
	if s, err := q.In(Kilogram); err != nil || s != "0.23" {
		t.Fatalf("230 g in kg = 0.23, got %q (%v)", s, err)
	}
}

func TestQuantityAddRefusesAcrossMeasures(t *testing.T) {
	if _, err := MustQuantity("1", Kilogram).Add(MustQuantity("1", Litre)); err == nil {
		t.Fatal("a kilo plus a litre must be refused")
	}
	sum, err := MustQuantity("1", Kilogram).Add(MustQuantity("250", Gram))
	if err != nil || sum.Format() != "1.25 kg" {
		t.Fatalf("1 kg + 250 g = 1.25 kg, got %q (%v)", sum.Format(), err)
	}
}
