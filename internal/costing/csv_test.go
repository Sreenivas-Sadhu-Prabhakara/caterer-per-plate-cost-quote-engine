package costing

import (
	"encoding/csv"
	"strings"
	"testing"
)

func TestCostingCSVCarriesTheProblems(t *testing.T) {
	r := New()
	r.LoadExample()
	rice, _ := r.Book.Find("rice-sona-masoori")
	rice.Priced = false
	rice.PackPrice = 0
	q, err := r.Quote("2026-12-15")
	if err != nil {
		t.Fatal(err)
	}

	var sheet strings.Builder
	if err := WriteCostingCSV(&sheet, &q); err != nil {
		t.Fatalf("writing the costing sheet: %v", err)
	}
	rows, err := csv.NewReader(strings.NewReader(sheet.String())).ReadAll()
	if err != nil {
		t.Fatalf("the sheet must parse as CSV: %v", err)
	}
	if len(rows) < 10 {
		t.Fatalf("the sheet is too short to be a costing: %d rows", len(rows))
	}
	text := sheet.String()
	// The unpriced line is IN the file, with its reason, marked not priced.
	if !strings.Contains(text, "no price entered") {
		t.Fatal("the unpriced line's reason must be in the sheet")
	}
	if !strings.Contains(text, "DRAFT") {
		t.Fatal("a draft costing must be stamped DRAFT in the file itself")
	}
	if !strings.Contains(text, "RECONCILIATION") {
		t.Fatal("the reconciliation must travel with the sheet")
	}
	// Every row has the same number of fields as the header, or csv would
	// have refused it above; check the header names the unit of the money.
	if !strings.Contains(rows[0][15], "paise") {
		t.Fatalf("the money column must name its unit, got %q", rows[0][15])
	}
}

func TestShoppingCSV(t *testing.T) {
	r := New()
	r.LoadExample()
	r.Event.Headcount = 250
	q, err := r.Quote("2026-12-15")
	if err != nil {
		t.Fatal(err)
	}
	var sheet strings.Builder
	if err := WriteShoppingCSV(&sheet, &q); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(sheet.String())).ReadAll()
	if err != nil {
		t.Fatalf("the shopping list must parse as CSV: %v", err)
	}
	// Header, the twelve ingredients the two example dishes actually use (the
	// egg is in the book but on neither dish), a blank row and a total.
	if len(rows) != 1+12+1+1 {
		t.Fatalf("unexpected row count %d", len(rows))
	}
	if !strings.Contains(sheet.String(), "42.857 kg") {
		t.Fatal("the mutton to buy must be on the shopping list at its raw weight")
	}
}
