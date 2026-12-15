package costing

import (
	"encoding/csv"
	"fmt"
	"io"
)

// The two exports are this tool's own working layouts, not a prescribed form.
// Nothing here is filed with anybody; a caterer takes the shopping list to the
// market and the costing sheet to their accountant.

// WriteCostingCSV writes every line of the derivation: one row per ingredient
// per dish, with the quantity, the yield, what has to be bought and what it
// costs. A line that could not be priced is in the file with its reason, not
// missing from it and not a nought.
func WriteCostingCSV(w io.Writer, q *Quote) error {
	out := csv.NewWriter(w)
	defer out.Flush()

	header := []string{
		"dish", "course", "portions", "ingredient", "group",
		"recipe quantity", "scaling", "scale basis", "on the plate (total)",
		"yield %", "yield steps", "to buy", "packs", "pack", "unit price",
		"cost (" + q.Currency.MinorName() + ")", "cost", "priced", "problem",
	}
	if err := out.Write(header); err != nil {
		return err
	}
	for _, d := range q.Dishes {
		for _, l := range d.Lines {
			row := []string{
				d.Name, d.Course, fmt.Sprint(d.Portions), l.Name, l.Group,
				l.PerUnit, string(l.Scale), l.ScaleNote, l.OnPlate.Format(),
				l.YieldBp.Percent(), l.YieldNote, l.ToBuy.Format(), l.Packs,
				l.PackNote, l.UnitPrice,
				fmt.Sprint(int64(l.Cost)), l.Cost.String(),
				yesNo(l.Priced), l.Problem,
			}
			if err := out.Write(row); err != nil {
				return err
			}
		}
	}
	// The totals go in the same file, named, so a sheet cannot be read as a
	// complete costing when it is not.
	trailer := [][]string{
		{},
		{"EVENT", q.Event.Name, "guests", fmt.Sprint(q.Event.Headcount)},
		{"Bill of materials", q.FoodCost.String()},
		{"Per plate, food cost (rounded up)", q.PerPlateFoodCost.String()},
		{"Over-recovery from that rounding, across the event", q.OverRecovery.String()},
		{"Markup on cost %", q.Markup.Percent()},
		{"Plate price", q.PlatePrice.String()},
		{"Margin on selling price %", q.MarginBp.Percent()},
		{"Subtotal", q.Subtotal.String()},
		{"Tax line", q.Tax.Label, q.Tax.Bp.Percent() + "%", "confirmed", yesNo(q.Tax.Confirmed)},
		{"Tax", q.TaxAmount.String()},
		{"Total", q.Total.String()},
		{"STATUS", status(q.Draft)},
	}
	for _, reason := range q.DraftReasons {
		trailer = append(trailer, []string{"DRAFT BECAUSE", reason})
	}
	for _, warning := range q.Warnings {
		trailer = append(trailer, []string{"WARNING", warning})
	}
	for _, line := range q.Reconciliation {
		trailer = append(trailer, []string{"RECONCILIATION", line})
	}
	for _, row := range trailer {
		if err := out.Write(pad(row, len(header))); err != nil {
			return err
		}
	}
	return out.Error()
}

// pad squares a row off to the header's width. A spreadsheet copes with a
// short row; a strict CSV reader does not, and this file is meant to be
// readable by both.
func pad(row []string, width int) []string {
	for len(row) < width {
		row = append(row, "")
	}
	return row
}

// WriteShoppingCSV writes what has to be bought, added across the whole menu.
func WriteShoppingCSV(w io.Writer, q *Quote) error {
	out := csv.NewWriter(w)
	defer out.Flush()

	header := []string{"ingredient", "group", "to buy", "packs", "pack", "unit price", "cost", "priced", "problem", "used in"}
	if err := out.Write(header); err != nil {
		return err
	}
	for _, l := range q.Shopping {
		used := ""
		for i, name := range l.UsedIn {
			if i > 0 {
				used += "; "
			}
			used += name
		}
		row := []string{
			l.Name, l.Group, l.ToBuy.Format(), l.Packs, l.PackNote, l.UnitPrice,
			l.Cost.String(), yesNo(l.Priced), l.Problem, used,
		}
		if err := out.Write(row); err != nil {
			return err
		}
	}
	if err := out.Write(pad(nil, len(header))); err != nil {
		return err
	}
	if err := out.Write(pad([]string{"TOTAL", "", "", "", "", "", q.FoodCost.String(), "", status(q.Draft)}, len(header))); err != nil {
		return err
	}
	return out.Error()
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func status(draft bool) string {
	if draft {
		return "DRAFT — not fit to quote from, see the reasons"
	}
	return "every figure in this sheet is one you entered and confirmed"
}
