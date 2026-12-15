package costing

import (
	"errors"
	"fmt"
	"math/big"
	"strings"
)

// Money is an amount in integer minor units — paise in India, centavos in the
// Philippines. Nothing in this tool holds a currency figure in a binary float.
// A per-plate cost is a division, and a division of rupees held as a float
// drifts in the fourth decimal place and then disagrees with itself when it is
// multiplied back up by two hundred guests.
type Money int64

// Currency decides only how a figure is written out. The arithmetic is the
// same in both markets because both currencies have a hundred minor units.
type Currency string

const (
	INR Currency = "INR"
	PHP Currency = "PHP"
)

// Symbol is the sign shown in the interface.
func (c Currency) Symbol() string {
	switch c {
	case PHP:
		return "₱"
	default:
		return "₹"
	}
}

// MinorName names the minor unit, so the interface can say which unit a figure
// is in rather than leaving the reader to guess.
func (c Currency) MinorName() string {
	switch c {
	case PHP:
		return "centavos"
	default:
		return "paise"
	}
}

// ParseCurrency refuses anything but the two markets this tool covers.
func ParseCurrency(s string) (Currency, error) {
	switch Currency(strings.ToUpper(strings.TrimSpace(s))) {
	case INR, "":
		return INR, nil
	case PHP:
		return PHP, nil
	}
	return "", fmt.Errorf("%q is not a currency this tool handles: use INR or PHP", s)
}

// String writes the amount with two decimals and no grouping, which is what a
// spreadsheet wants. The interface adds the symbol.
func (m Money) String() string {
	sign := ""
	v := int64(m)
	if v < 0 {
		sign, v = "-", -v
	}
	return fmt.Sprintf("%s%d.%02d", sign, v/100, v%100)
}

// Grouped writes the amount with thousands separators, for the derivation and
// the reconciliation a human reads. String stays ungrouped, because that is
// what a spreadsheet column wants.
func (m Money) Grouped() string {
	s := m.String()
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	whole, frac, _ := strings.Cut(s, ".")
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	out := b.String() + "." + frac
	if neg {
		return "-" + out
	}
	return out
}

// MaxMoney caps every amount the tool will accept or produce. Ten crore in
// paise is far beyond any single event and small enough that a mistyped figure
// is refused at the form rather than producing nonsense four screens later.
const MaxMoney Money = 1_000_000_000_00

var errDivZero = errors.New("cannot divide by zero")

// mulDiv computes a*b/c exactly and then rounds, through math/big so that a
// pack price in paise times a quantity in milligrams cannot overflow on the
// way to a line cost. Rounding is stated by the caller; there is no default.
func mulDiv(a, b, c int64, round roundMode) (int64, error) {
	if c == 0 {
		return 0, errDivZero
	}
	num := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	den := big.NewInt(c)
	if den.Sign() < 0 {
		num.Neg(num)
		den.Neg(den)
	}
	quo, rem := new(big.Int).QuoRem(num, den, new(big.Int))
	if rem.Sign() == 0 {
		return quo.Int64(), nil
	}
	switch round {
	case roundHalfUp:
		// Away from zero on a tie: twice the remainder against the divisor.
		twice := new(big.Int).Abs(rem)
		twice.Lsh(twice, 1)
		if twice.Cmp(den) >= 0 {
			if num.Sign() < 0 {
				quo.Sub(quo, big.NewInt(1))
			} else {
				quo.Add(quo, big.NewInt(1))
			}
		}
	case roundUp:
		if num.Sign() > 0 {
			quo.Add(quo, big.NewInt(1))
		}
	case roundDown:
		if num.Sign() < 0 {
			quo.Sub(quo, big.NewInt(1))
		}
	}
	if !quo.IsInt64() {
		return 0, fmt.Errorf("the figures are too large for this tool: %s", quo.String())
	}
	return quo.Int64(), nil
}

type roundMode int

const (
	// roundHalfUp is the rounding rule for every MONEY figure: half away from
	// zero, the rule a cash drawer and an invoice both use.
	roundHalfUp roundMode = iota
	// roundUp is the rule for every QUANTITY TO BUY and for the per-plate
	// cost recovery. You cannot buy nine tenths of an egg, and a tool that
	// exists to stop under-costing must never round a cost down.
	roundUp
	// roundDown is used only where the residue is reported separately, so
	// that nothing is lost: the per-plate share of a tax line, for instance,
	// floors and the remainder is named.
	roundDown
)

// RoundingRule is shown in the interface and in the explainer, so the operator
// knows which way each kind of figure moves before they rely on it.
const RoundingRule = "Money rounds half away from zero. Quantities to buy and the per-plate cost recovery round UP — never down, because under-costing is the failure this tool exists to stop. Where a total is divided by the headcount the share floors and the remaining paise are reported, never dropped."

// MoneyFromString reads an amount typed as rupees or pesos — "1350", "1350.50"
// — into minor units. It refuses anything it cannot read rather than treating a
// bad figure as nought.
func MoneyFromString(s string) (Money, error) {
	v, err := parseDecimal(s, 2)
	if err != nil {
		return 0, fmt.Errorf("%q is not an amount: %w", s, err)
	}
	if v > int64(MaxMoney) || v < -int64(MaxMoney) {
		return 0, fmt.Errorf("%q is larger than this tool will handle", s)
	}
	return Money(v), nil
}

// parseDecimal reads a decimal string into an integer scaled by 10^scale,
// without going through a binary float. More fraction digits than the scale
// allows is an error rather than a silent truncation.
func parseDecimal(s string, scale int) (int64, error) {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, ",", "")
	if s == "" {
		return 0, errors.New("it is empty")
	}
	neg := false
	switch s[0] {
	case '-':
		neg, s = true, s[1:]
	case '+':
		s = s[1:]
	}
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" {
		whole = "0"
	}
	if len(frac) > scale {
		trimmed := strings.TrimRight(frac, "0")
		if len(trimmed) > scale {
			return 0, fmt.Errorf("it has more than %d decimal places", scale)
		}
		frac = trimmed
	}
	for len(frac) < scale {
		frac += "0"
	}
	var out int64
	for _, part := range []string{whole, frac} {
		for _, r := range part {
			if r < '0' || r > '9' {
				return 0, fmt.Errorf("%q is not a digit", string(r))
			}
			if out > (1<<62)/10 {
				return 0, errors.New("it is too large")
			}
			out = out*10 + int64(r-'0')
		}
	}
	if neg {
		out = -out
	}
	return out, nil
}

// Bp is a rate in basis points: 1850 is 18.50 per cent. Rates are held as
// integers for the same reason money is.
type Bp int32

// MaxBp caps a rate at 1000 per cent, which catches a markup typed as 250 when
// 2.5 was meant while leaving room for a genuine four-times markup.
const MaxBp Bp = 100_000

// Percent writes the rate for the interface.
func (b Bp) Percent() string {
	sign := ""
	v := int64(b)
	if v < 0 {
		sign, v = "-", -v
	}
	return fmt.Sprintf("%s%d.%02d", sign, v/100, v%100)
}

// BpFromString reads a rate typed as a percentage — "18", "18.5", "1.25".
func BpFromString(s string) (Bp, error) {
	v, err := parseDecimal(s, 2)
	if err != nil {
		return 0, fmt.Errorf("%q is not a percentage: %w", s, err)
	}
	if v < 0 || v > int64(MaxBp) {
		return 0, fmt.Errorf("%s per cent is outside the range this tool accepts", Bp(v).Percent())
	}
	return Bp(v), nil
}

// ApplyRate returns the amount a rate adds to a base — tax on a subtotal, or a
// markup on a cost. Money rounds half away from zero.
func ApplyRate(base Money, rate Bp) (Money, error) {
	v, err := mulDiv(int64(base), int64(rate), 10_000, roundHalfUp)
	if err != nil {
		return 0, err
	}
	return Money(v), nil
}

// MarkUp raises a cost by a markup on cost, rounding UP: a markup that rounds
// down is a margin the caterer did not agree to.
func MarkUp(cost Money, markup Bp) (Money, error) {
	v, err := mulDiv(int64(cost), 10_000+int64(markup), 10_000, roundUp)
	if err != nil {
		return 0, err
	}
	return Money(v), nil
}

// MarginBp is the margin a price leaves on the selling price, in basis points,
// which is the number caterers quote to each other even when they price by a
// markup on cost. It is reported, never used to set a price.
func MarginBp(price, cost Money) (Bp, error) {
	if price == 0 {
		return 0, errors.New("a price of nought has no margin")
	}
	v, err := mulDiv(int64(price-cost), 10_000, int64(price), roundDown)
	if err != nil {
		return 0, err
	}
	return Bp(v), nil
}

// RoundUpTo rounds a price up to a step — ₹5, ₱5, ₹10 — because a quoted plate
// price of ₹487.33 is not a price anybody quotes. A step of nought or one
// leaves the figure alone.
func RoundUpTo(price, step Money) Money {
	if step <= 1 || price <= 0 {
		return price
	}
	if rem := price % step; rem != 0 {
		return price + (step - rem)
	}
	return price
}

// DividePerHead splits a total across the headcount, flooring the share and
// returning the paise left over so they can be reported rather than lost.
func DividePerHead(total Money, heads int64) (share, remainder Money, err error) {
	if heads <= 0 {
		return 0, 0, errors.New("a headcount of nought cannot be divided by")
	}
	v, err := mulDiv(int64(total), 1, heads, roundDown)
	if err != nil {
		return 0, 0, err
	}
	return Money(v), total - Money(v)*Money(heads), nil
}

// RecoverPerHead is DividePerHead's opposite number for a COST: it rounds the
// share UP so that the share times the headcount covers the whole bill of
// materials, and reports what that over-recovers by.
func RecoverPerHead(total Money, heads int64) (share, over Money, err error) {
	if heads <= 0 {
		return 0, 0, errors.New("a headcount of nought cannot be divided by")
	}
	v, err := mulDiv(int64(total), 1, heads, roundUp)
	if err != nil {
		return 0, 0, err
	}
	return Money(v), Money(v)*Money(heads) - total, nil
}
