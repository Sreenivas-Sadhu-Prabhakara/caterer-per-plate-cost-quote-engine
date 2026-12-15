package costing

import "testing"

// The direction of the yield is the single most expensive thing to get wrong
// in a plate cost, so it is asserted in both directions and in a chain.

func TestYieldDirection(t *testing.T) {
	// 700 g has to reach the plate. The cooking yield is 70 per cent.
	// You must BUY 1 kg. Multiplying instead of dividing gives 490 g and
	// under-buys by 30 per cent, which under-costs the plate by the same.
	raw, err := RawRequired(MustQuantity("700", Gram), 7_000)
	if err != nil {
		t.Fatalf("raw required: %v", err)
	}
	if raw.Format() != "1 kg" {
		t.Fatalf("700 g on the plate at a 70%% yield needs 1 kg raw, got %s", raw.Format())
	}
	if raw.Milli == 490_000 {
		t.Fatal("the yield has been applied in the wrong direction: 700 x 0.7 instead of 700 / 0.7")
	}
	if raw.Milli <= 700_000 {
		t.Fatalf("a loss yield must require MORE than reaches the plate, got %s", raw.Format())
	}
}

func TestYieldChainOfTwo(t *testing.T) {
	// Mutton: 75 per cent after bone and trim, then 70 per cent cooking.
	// Effective 52.5 per cent. 150 g cooked on the plate needs 285.715 g.
	chain := YieldChain{Steps: []YieldStep{
		{Label: "bone and trim", Bp: 7_500, Source: "our butcher, weighed over a month"},
		{Label: "cook", Bp: 7_000, Source: "weighed in our kitchen"},
	}}
	bp, err := chain.EffectiveBp()
	if err != nil {
		t.Fatalf("effective: %v", err)
	}
	if bp != 5_250 {
		t.Fatalf("75%% then 70%% is 52.5%%, got %s%%", bp.Percent())
	}
	raw, _, err := RawRequiredChain(MustQuantity("150", Gram), chain)
	if err != nil {
		t.Fatalf("chain: %v", err)
	}
	// 150000 mg x 10000 / 5250, rounded up = 285715 mg.
	if raw.Milli != 285_715 {
		t.Fatalf("150 g at 52.5%% needs 285715 mg, got %d", raw.Milli)
	}
	// The steps must compose the same way whichever order they are listed,
	// because multiplication does.
	reversed := YieldChain{Steps: []YieldStep{chain.Steps[1], chain.Steps[0]}}
	rbp, err := reversed.EffectiveBp()
	if err != nil || rbp != bp {
		t.Fatalf("the chain must multiply out the same either way: %s vs %s", rbp.Percent(), bp.Percent())
	}
}

func TestYieldOfOneHundredPerCent(t *testing.T) {
	raw, err := RawRequired(MustQuantity("250", Gram), 10_000)
	if err != nil {
		t.Fatalf("100%%: %v", err)
	}
	if raw.Milli != 250_000 {
		t.Fatalf("at a 100%% yield what you buy is what reaches the plate, got %s", raw.Format())
	}
	empty := YieldChain{}
	bp, err := empty.EffectiveBp()
	if err != nil || bp != 10_000 {
		t.Fatalf("an empty chain is 100%%, got %s%% (%v)", bp.Percent(), err)
	}
	raw, bp, err = RawRequiredChain(MustQuantity("1", Kilogram), empty)
	if err != nil || raw.Milli != 1_000_000 || bp != 10_000 {
		t.Fatalf("an empty chain must leave the quantity alone, got %s at %s%% (%v)", raw.Format(), bp.Percent(), err)
	}
}

func TestYieldAboveOneHundredPerCent(t *testing.T) {
	// Rice gains: 100 g raw makes about 250 g cooked, a 250 per cent yield.
	// 220 g of cooked rice on the plate needs 88 g of raw rice.
	raw, err := RawRequired(MustQuantity("220", Gram), 25_000)
	if err != nil {
		t.Fatalf("gain yield: %v", err)
	}
	if raw.Milli != 88_000 {
		t.Fatalf("220 g cooked at a 250%% yield needs 88 g raw, got %s", raw.Format())
	}
	if raw.Milli >= 220_000 {
		t.Fatal("a gain yield must require LESS than reaches the plate")
	}
}

func TestYieldRefusals(t *testing.T) {
	if _, err := RawRequired(MustQuantity("1", Kilogram), 0); err == nil {
		t.Fatal("a yield of nought must be refused")
	}
	if _, err := RawRequired(MustQuantity("1", Kilogram), 50); err == nil {
		t.Fatal("a yield of half a per cent must be refused as a typo")
	}
	bad := YieldChain{Steps: []YieldStep{{Label: "", Bp: 7_000}}}
	if err := bad.Valid(); err == nil {
		t.Fatal("a yield step with no name must be refused")
	}
	long := YieldChain{}
	for i := 0; i < MaxYieldSteps+1; i++ {
		long.Steps = append(long.Steps, YieldStep{Label: "step", Bp: 9_000})
	}
	if err := long.Valid(); err == nil {
		t.Fatalf("a chain of %d steps must be refused", len(long.Steps))
	}
}

func TestYieldAttribution(t *testing.T) {
	chain := YieldChain{Steps: []YieldStep{
		{Label: "peel", Bp: 8_500},
		{Label: "cook", Bp: 7_000, Source: "weighed here"},
	}}
	un := chain.Unattributed()
	if len(un) != 1 || un[0] != "peel" {
		t.Fatalf("a yield with no source must be named as unattributed, got %v", un)
	}
	if chain.Describe() == "" {
		t.Fatal("a chain must describe itself for the derivation")
	}
}
