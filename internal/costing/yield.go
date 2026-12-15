package costing

import (
	"fmt"
	"strings"
)

// A recipe is written in what reaches the plate; a market bill is written in
// what came through the door. Between them sit the losses — the peel, the
// trim, the bone, the water that cooks off — and sometimes a gain, because
// rice and dal come out heavier than they went in.
//
// The direction is the thing that goes wrong. A kitchen needing 700 g of
// cooked chicken at a 70 per cent cooking yield must buy 1 kg raw. Multiplying
// instead of dividing gives 490 g and under-buys by nearly a third, and the
// plate cost comes out thirty per cent light — which reads as a healthy margin
// right up to the day of the event.
//
// Yields are KITCHEN AND SUPPLIER SPECIFIC. A butcher's trim loss is not your
// butcher's trim loss, and a yield this tool invented would silently
// under-cost every plate built on it. Every yield here is the operator's own
// figure, entered and attributed by them.

// MaxYieldSteps caps a chain. Trim, peel, cook and a drain is already more
// steps than most kitchens record.
const MaxYieldSteps = 6

// MinYieldBp stops a yield of a fraction of a per cent turning a kilo into a
// lorry-load. One per cent is already an extreme trim.
const MinYieldBp Bp = 100

// MaxYieldBp allows a gain of up to ten times, which covers rice and dried
// pulses taking up water and refuses a figure typed as 300 when 3000 was meant
// only in the sense of capping the absurd.
const MaxYieldBp Bp = 100_000

// YieldStep is one loss or gain between purchase and plate, as a percentage of
// what went into that step, in basis points: 7000 is "70 per cent of what went
// in comes out".
type YieldStep struct {
	Label  string `json:"label"`
	Bp     Bp     `json:"bp"`
	Source string `json:"source"`
}

// Valid checks one step.
func (s YieldStep) Valid() error {
	if strings.TrimSpace(s.Label) == "" {
		return fmt.Errorf("a yield step needs a name — trim, peel, cook, drain")
	}
	if len(s.Label) > MaxTextLen {
		return fmt.Errorf("the yield step name is too long")
	}
	if s.Bp < MinYieldBp || s.Bp > MaxYieldBp {
		return fmt.Errorf("a yield of %s per cent is outside what this tool accepts (%s to %s)", s.Bp.Percent(), MinYieldBp.Percent(), MaxYieldBp.Percent())
	}
	return nil
}

// Describe writes the step for a derivation line.
func (s YieldStep) Describe() string {
	out := fmt.Sprintf("%s %s%%", s.Label, s.Bp.Percent())
	if strings.TrimSpace(s.Source) != "" {
		return out + " (" + s.Source + ")"
	}
	return out
}

// Attributed reports whether the operator said where the figure came from.
// A yield nobody can account for is shown as unverified, not hidden.
func (s YieldStep) Attributed() bool { return strings.TrimSpace(s.Source) != "" }

// YieldChain is the steps in the order they happen to the ingredient: raw into
// the first step, plate out of the last.
type YieldChain struct {
	Steps []YieldStep `json:"steps"`
}

// Valid checks the whole chain.
func (c YieldChain) Valid() error {
	if len(c.Steps) > MaxYieldSteps {
		return fmt.Errorf("a yield chain of %d steps is more than this tool keeps (%d)", len(c.Steps), MaxYieldSteps)
	}
	for i, s := range c.Steps {
		if err := s.Valid(); err != nil {
			return fmt.Errorf("yield step %d: %w", i+1, err)
		}
	}
	return nil
}

// Empty reports a chain with nothing in it, which means "what you buy is what
// reaches the plate" — true of a sealed packet of biscuits and of nothing that
// gets cut, peeled or cooked.
func (c YieldChain) Empty() bool { return len(c.Steps) == 0 }

// EffectiveBp multiplies the steps together: 90 per cent trim followed by 70
// per cent cooking is 63 per cent of the raw weight on the plate. An empty
// chain is 100 per cent.
func (c YieldChain) EffectiveBp() (Bp, error) {
	if err := c.Valid(); err != nil {
		return 0, err
	}
	out := int64(10_000)
	for _, s := range c.Steps {
		v, err := mulDiv(out, int64(s.Bp), 10_000, roundHalfUp)
		if err != nil {
			return 0, err
		}
		out = v
	}
	if out <= 0 {
		return 0, fmt.Errorf("the yield steps multiply out to nothing")
	}
	return Bp(out), nil
}

// Describe writes the chain for a derivation line.
func (c YieldChain) Describe() string {
	if c.Empty() {
		return "no yield loss recorded"
	}
	parts := make([]string, 0, len(c.Steps))
	for _, s := range c.Steps {
		parts = append(parts, s.Describe())
	}
	return strings.Join(parts, " then ")
}

// Unattributed names the steps whose figure has no source against it.
func (c YieldChain) Unattributed() []string {
	var out []string
	for _, s := range c.Steps {
		if !s.Attributed() {
			out = append(out, s.Label)
		}
	}
	return out
}

// RawRequired is the direction that matters. Given what has to reach the plate
// and the yield between purchase and plate, it gives what has to be bought:
//
//	raw = plate / yield
//
// Not plate × yield. The division is rounded UP, because a kitchen that buys
// 999 g where it needed 1000 g is short, and because this tool's whole purpose
// is to stop a plate being costed light.
func RawRequired(onPlate Quantity, yield Bp) (Quantity, error) {
	if err := onPlate.Valid(); err != nil {
		return Quantity{}, err
	}
	if yield < MinYieldBp || yield > MaxYieldBp {
		return Quantity{}, fmt.Errorf("a yield of %s per cent is outside what this tool accepts", yield.Percent())
	}
	v, err := mulDiv(onPlate.Milli, 10_000, int64(yield), roundUp)
	if err != nil {
		return Quantity{}, err
	}
	if v > MaxQty {
		return Quantity{}, fmt.Errorf("buying for %s at a %s%% yield is beyond what this tool will handle", onPlate.Format(), yield.Percent())
	}
	return Quantity{Milli: v, Measure: onPlate.Measure}, nil
}

// RawRequiredChain applies a whole chain in the one correct direction.
func RawRequiredChain(onPlate Quantity, chain YieldChain) (Quantity, Bp, error) {
	bp, err := chain.EffectiveBp()
	if err != nil {
		return Quantity{}, 0, err
	}
	raw, err := RawRequired(onPlate, bp)
	if err != nil {
		return Quantity{}, 0, err
	}
	return raw, bp, nil
}
