package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/caterer-per-plate-cost-quote-engine/internal/costing"
)

func TestStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "book.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("opening: %v", err)
	}
	// Opening must not create the file: running the tool to look at it leaves
	// nothing behind.
	if _, err := os.Stat(path); err == nil {
		t.Fatal("opening an empty store must not write a file")
	}

	err = store.Write(func(r *costing.Register) error {
		_, err := r.Book.Put(costing.Ingredient{
			Name: "Onion", PackLabel: "25 kg bag", PackSize: costing.MustQuantity("25", costing.Kilogram),
			PackPrice: 70_000, Priced: true, PriceSource: "mandi", PriceAsOf: "2026-12-01",
			Yield: costing.YieldChain{Steps: []costing.YieldStep{{Label: "peel", Bp: 8_500, Source: "weighed here"}}},
		})
		return err
	})
	if err != nil {
		t.Fatalf("writing: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("the file must exist after a write: %v", err)
	}
	// What a caterer pays their suppliers is nobody else's business.
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("the data file must be owner-only, got %o", perm)
	}

	again, err := OpenStore(path)
	if err != nil {
		t.Fatalf("reopening: %v", err)
	}
	again.Read(func(r *costing.Register) {
		onion, ok := r.Book.Find("onion")
		if !ok {
			t.Fatal("the onion must survive a round trip")
		}
		if onion.PackPrice != 70_000 || !onion.Priced {
			t.Fatalf("the price must survive exactly, got %s", onion.PackPrice)
		}
		if onion.PackSize.Milli != 25_000_000 {
			t.Fatalf("the pack size must survive exactly, got %d", onion.PackSize.Milli)
		}
		if len(onion.Yield.Steps) != 1 || onion.Yield.Steps[0].Bp != 8_500 {
			t.Fatal("the yield must survive the round trip")
		}
	})

	// No temporary file is left lying beside it.
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("an atomic write must leave one file, found %d", len(entries))
	}
}

func TestStoreRejectsBadJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a corrupt data file must be reported, not silently replaced with an empty book")
	}
}

func TestStoreDoesNotSaveARejectedEdit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	err = store.Write(func(r *costing.Register) error {
		_, err := r.Book.Put(costing.Ingredient{Name: "No pack", PackSize: costing.Quantity{Measure: costing.Mass}})
		return err
	})
	if err == nil {
		t.Fatal("an ingredient with no pack size must be refused")
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("a rejected edit must not write the file")
	}
	store.Read(func(r *costing.Register) {
		if len(r.Book.Ingredients) != 0 {
			t.Fatal("a rejected edit must leave the book untouched")
		}
	})
}

func TestVersionTagIsWritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.json")
	store, _ := OpenStore(path)
	if err := store.Write(func(r *costing.Register) error { r.LoadExample(); return nil }); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var probe struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		t.Fatal(err)
	}
	if probe.Version != costing.RegisterVersion {
		t.Fatalf("the data file must be tagged with its shape, got %q", probe.Version)
	}
}
