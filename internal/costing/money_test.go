package costing

import "testing"

func TestMoneyParseAndFormat(t *testing.T) {
	cases := []struct {
		in    string
		minor Money
		out   string
	}{
		{"1350", 135_000, "1350.00"},
		{"1350.50", 135_050, "1350.50"},
		{"0.05", 5, "0.05"},
		{"1,350.75", 135_075, "1350.75"},
		{"0", 0, "0.00"},
	}
	for _, c := range cases {
		got, err := MoneyFromString(c.in)
		if err != nil {
			t.Fatalf("%q: %v", c.in, err)
		}
		if got != c.minor {
			t.Fatalf("%q = %d minor units, want %d", c.in, got, c.minor)
		}
		if got.String() != c.out {
			t.Fatalf("%d writes as %q, want %q", got, got.String(), c.out)
		}
	}
	for _, bad := range []string{"", "abc", "1.234", "12-3", "1.2.3"} {
		if _, err := MoneyFromString(bad); err == nil {
			t.Fatalf("%q must not parse as an amount", bad)
		}
	}
}

// The rounding rule is half away from zero, and it is tested at the boundary
// in both directions, because a rule nobody tested is a rule nobody can rely
// on when a quote and an invoice disagree by a paisa.
func TestRoundingHalfAwayFromZero(t *testing.T) {
	cases := []struct {
		base Money
		rate Bp
		want Money
	}{
		{100, 500, 5},   // 1.00 at 5% = 0.05 exactly
		{101, 500, 5},   // 1.01 at 5% = 0.0505 -> 0.05
		{110, 500, 6},   // 1.10 at 5% = 0.055 -> 0.06, the tie, up
		{130, 500, 7},   // 1.30 at 5% = 0.065 -> 0.07, the tie, up
		{-110, 500, -6}, // and away from zero on the other side
		{100_000, 1_800, 18_000},
	}
	for _, c := range cases {
		got, err := ApplyRate(c.base, c.rate)
		if err != nil {
			t.Fatalf("%s at %s%%: %v", c.base, c.rate.Percent(), err)
		}
		if got != c.want {
			t.Fatalf("%s at %s%% = %s, want %s", c.base, c.rate.Percent(), got, c.want)
		}
	}
}

// A markup rounds UP. A markup that rounds down hands the customer a fraction
// of the caterer's margin on every plate.
func TestMarkUpRoundsUp(t *testing.T) {
	got, err := MarkUp(333, 4_000) // 3.33 + 40% = 4.662
	if err != nil {
		t.Fatal(err)
	}
	if got != 467 {
		t.Fatalf("3.33 marked up 40%% rounds up to 4.67, got %s", got)
	}
	if got, _ := MarkUp(1_000, 0); got != 1_000 {
		t.Fatalf("no markup must leave the cost alone, got %s", got)
	}
}

// A markup on cost and a margin on the selling price are different numbers,
// and quoting one as the other is a real way to lose money.
func TestMarginIsNotMarkup(t *testing.T) {
	cost := Money(10_000)
	price, err := MarkUp(cost, 4_000)
	if err != nil {
		t.Fatal(err)
	}
	if price != 14_000 {
		t.Fatalf("100.00 plus 40%% = 140.00, got %s", price)
	}
	margin, err := MarginBp(price, cost)
	if err != nil {
		t.Fatal(err)
	}
	// 40/140 = 28.57 per cent, not 40.
	if margin != 2_857 {
		t.Fatalf("a 40%% markup is a 28.57%% margin, got %s%%", margin.Percent())
	}
}

func TestRoundUpToStep(t *testing.T) {
	cases := []struct{ in, step, want Money }{
		{46_733, 500, 47_000},
		{47_000, 500, 47_000},
		{47_001, 500, 47_500},
		{46_733, 1, 46_733},
		{46_733, 0, 46_733},
		{46_733, 1_000, 47_000},
	}
	for _, c := range cases {
		if got := RoundUpTo(c.in, c.step); got != c.want {
			t.Fatalf("%s rounded up to a step of %s = %s, want %s", c.in, c.step, got, c.want)
		}
	}
}

// Per-plate division is where the residue appears. A cost share rounds UP and
// reports what it over-recovers; a tax share floors and reports what is left.
func TestPerHeadDivisionReconciles(t *testing.T) {
	total := Money(100_000) // 1000.00
	heads := int64(7)

	share, over, err := RecoverPerHead(total, heads)
	if err != nil {
		t.Fatal(err)
	}
	if share != 14_286 {
		t.Fatalf("1000.00 across 7 rounds up to 142.86 each, got %s", share)
	}
	if share*Money(heads)-total != over {
		t.Fatalf("the over-recovery must be the difference: %s x %d - %s != %s", share, heads, total, over)
	}
	if over != 2 {
		t.Fatalf("142.86 x 7 = 1000.02, two paise over, got %s", over)
	}

	floor, rem, err := DividePerHead(total, heads)
	if err != nil {
		t.Fatal(err)
	}
	if floor != 14_285 || rem != 5 {
		t.Fatalf("1000.00 across 7 floors to 142.85 with 5 paise left, got %s and %s", floor, rem)
	}
	if floor*Money(heads)+rem != total {
		t.Fatal("the floored share plus the remainder must come back to the total")
	}

	if _, _, err := DividePerHead(total, 0); err == nil {
		t.Fatal("dividing by a headcount of nought must be refused")
	}
	if _, _, err := RecoverPerHead(total, -1); err == nil {
		t.Fatal("a negative headcount must be refused")
	}
}

func TestBpParsing(t *testing.T) {
	for _, c := range []struct {
		in   string
		want Bp
	}{{"18", 1_800}, {"18.5", 1_850}, {"2.25", 225}, {"0", 0}} {
		got, err := BpFromString(c.in)
		if err != nil {
			t.Fatalf("%q: %v", c.in, err)
		}
		if got != c.want {
			t.Fatalf("%q = %d bp, want %d", c.in, got, c.want)
		}
	}
	if _, err := BpFromString("-5"); err == nil {
		t.Fatal("a negative rate must be refused")
	}
	if got := Bp(1_850).Percent(); got != "18.50" {
		t.Fatalf("1850 bp writes as 18.50, got %q", got)
	}
}

func TestCurrencyRefusesUnknown(t *testing.T) {
	if _, err := ParseCurrency("USD"); err == nil {
		t.Fatal("this tool covers INR and PHP only")
	}
	if c, _ := ParseCurrency("php"); c != PHP || c.MinorName() != "centavos" {
		t.Fatal("PHP must read as PHP with centavos as its minor unit")
	}
}
