package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "book.json"))
	if err != nil {
		t.Fatal(err)
	}
	s := NewServer(store, os.DirFS("web"))
	// A fixed day, so a test cannot start failing because a price aged.
	s.now = func() time.Time { return time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC) }
	return s
}

func do(t *testing.T, s *Server, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, reader)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder, into any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
		t.Fatalf("decoding %s: %v", rec.Body.String(), err)
	}
}

func TestStateIsEmptyAndHonestOnFirstRun(t *testing.T) {
	s := testServer(t)
	rec := do(t, s, "GET", "/api/state", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("state: %d %s", rec.Code, rec.Body.String())
	}
	var state struct {
		Book struct {
			Ingredients []json.RawMessage `json:"ingredients"`
		} `json:"book"`
		Taxes []struct {
			Key       string `json:"key"`
			Bp        int    `json:"bp"`
			Confirmed bool   `json:"confirmed"`
		} `json:"taxes"`
		HasExample bool   `json:"hasExample"`
		Today      string `json:"today"`
		Notes      struct {
			Rounding string `json:"rounding"`
		} `json:"notes"`
		Measures []struct {
			Units []struct {
				Unit string `json:"unit"`
			} `json:"units"`
		} `json:"measures"`
	}
	decode(t, rec, &state)
	if len(state.Book.Ingredients) != 0 || state.HasExample {
		t.Fatal("a fresh install ships no prices at all")
	}
	if state.Today != "2026-12-15" {
		t.Fatalf("today: %q", state.Today)
	}
	if state.Notes.Rounding == "" {
		t.Fatal("the rounding rule must reach the interface, not just the README")
	}
	for _, p := range state.Taxes {
		if p.Key != "none" && (p.Bp != 0 || p.Confirmed) {
			t.Fatalf("%s must arrive with no rate and unconfirmed", p.Key)
		}
	}
	// Every unit the interface offers must carry an explicit value, which is
	// what these entries become.
	for _, m := range state.Measures {
		for _, u := range m.Units {
			if strings.TrimSpace(u.Unit) == "" {
				t.Fatal("a unit option with no value would submit its own label")
			}
		}
	}
}

func TestIngredientLifecycle(t *testing.T) {
	s := testServer(t)
	body := `{"key":"","name":"Mutton, shoulder","group":"Meat","packLabel":"kg",
	  "packSize":{"milli":1000000,"measure":"mass"},"packPrice":78000,"priced":true,
	  "priceSource":"butcher's bill 88","priceAsOf":"2026-12-12",
	  "yield":{"steps":[{"label":"bone and trim","bp":7500,"source":"weighed here"}]},
	  "example":false,"note":""}`
	rec := do(t, s, "PUT", "/api/ingredient", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("putting an ingredient: %d %s", rec.Code, rec.Body.String())
	}
	var saved struct {
		Key     string `json:"key"`
		Example bool   `json:"example"`
	}
	decode(t, rec, &saved)
	if saved.Key != "mutton-shoulder" {
		t.Fatalf("key: %q", saved.Key)
	}
	if saved.Example {
		t.Fatal("a figure the operator typed is never marked as the tool's example")
	}

	// An ingredient claiming to be an example must not be able to say so.
	rec = do(t, s, "PUT", "/api/ingredient", `{"name":"Sneaky","packSize":{"milli":1000,"measure":"mass"},"packPrice":100,"priced":true,"example":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	decode(t, rec, &saved)
	if saved.Example {
		t.Fatal("the API must not let a typed figure claim to be a shipped example")
	}

	// A pack with no size is refused with a readable reason.
	rec = do(t, s, "PUT", "/api/ingredient", `{"name":"No size","packSize":{"milli":0,"measure":"mass"}}`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "cannot price anything") {
		t.Fatalf("expected a refusal naming the missing pack size: %d %s", rec.Code, rec.Body.String())
	}

	// Deleting it reports what still uses it.
	rec = do(t, s, "DELETE", "/api/ingredient?key=mutton-shoulder", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(t, s, "DELETE", "/api/ingredient?key=mutton-shoulder", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("deleting it twice must 404, got %d", rec.Code)
	}
}

func TestQuoteFromTheExampleAndItsDraftStamp(t *testing.T) {
	s := testServer(t)
	if rec := do(t, s, "POST", "/api/example?mode=load", ""); rec.Code != http.StatusOK {
		t.Fatalf("loading the example: %d %s", rec.Code, rec.Body.String())
	}
	rec := do(t, s, "GET", "/api/quote", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("quote: %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Quote struct {
			Draft        bool     `json:"draft"`
			DraftReasons []string `json:"draftReasons"`
			PlatePrice   int64    `json:"platePrice"`
			FoodCost     int64    `json:"foodCost"`
		} `json:"quote"`
		Headline    string     `json:"headline"`
		Derivations [][]string `json:"derivations"`
	}
	decode(t, rec, &out)
	if !out.Quote.Draft {
		t.Fatal("a quote built on the shipped example must be a draft")
	}
	if !strings.HasPrefix(out.Headline, "DRAFT") {
		t.Fatalf("headline: %q", out.Headline)
	}
	if len(out.Derivations) != 2 || len(out.Derivations[0]) < 5 {
		t.Fatal("every quoted plate must come with its derivation")
	}
	if out.Quote.FoodCost <= 0 || out.Quote.PlatePrice <= 0 {
		t.Fatal("the example must actually cost")
	}

	// Clearing it leaves nothing the tool shipped.
	if rec := do(t, s, "POST", "/api/example?mode=clear", ""); rec.Code != http.StatusOK {
		t.Fatalf("clearing: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(t, s, "GET", "/api/state", "")
	if strings.Contains(rec.Body.String(), "EXAMPLE") {
		t.Fatal("clearing must remove every shipped figure")
	}
	if rec := do(t, s, "POST", "/api/example?mode=wipe", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("an unknown mode must be refused, got %d", rec.Code)
	}
}

// A select whose option carries no value submits its label. The server must
// refuse the label rather than read it as a blank or a zero-rate line.
func TestServerRefusesALabelSubmittedAsAValue(t *testing.T) {
	s := testServer(t)
	do(t, s, "POST", "/api/example?mode=load", "")

	cases := []string{
		`{"headcount":100,"dishes":[],"markup":4000,"taxKey":"— choose a tax line —","priceStep":500,"currency":"INR","name":"","client":"","venue":"","date":"","note":""}`,
		`{"headcount":100,"dishes":["— pick a dish —"],"markup":4000,"taxKey":"none","priceStep":500,"currency":"INR","name":"","client":"","venue":"","date":"","note":""}`,
		`{"headcount":100,"dishes":[],"markup":4000,"taxKey":"none","priceStep":500,"currency":"Rupees","name":"","client":"","venue":"","date":"","note":""}`,
	}
	for i, body := range cases {
		rec := do(t, s, "PUT", "/api/event", body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("case %d must be refused, got %d %s", i, rec.Code, rec.Body.String())
		}
	}

	ok := `{"headcount":250,"dishes":["mutton-biryani"],"markup":4000,"taxKey":"none","priceStep":500,"currency":"INR","name":"Wedding","client":"","venue":"","date":"2027-01-10","note":""}`
	rec := do(t, s, "PUT", "/api/event", ok)
	if rec.Code != http.StatusOK {
		t.Fatalf("a valid event must be accepted: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "derivations") {
		t.Fatal("saving the event must answer with the re-costed quote")
	}
}

func TestTaxMustBeConfirmedWithASource(t *testing.T) {
	s := testServer(t)
	rec := do(t, s, "PUT", "/api/tax", `{"key":"in-gst","label":"","market":"","bp":500,"confirmed":true,"confirmedBy":"","instrument":"","note":""}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("confirming without saying who must be refused, got %d %s", rec.Code, rec.Body.String())
	}
	rec = do(t, s, "PUT", "/api/tax", `{"key":"in-gst","label":"","market":"","bp":500,"confirmed":true,"confirmedBy":"our CA, 12 Dec","instrument":"","note":""}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("a confirmed rate must be accepted: %d %s", rec.Code, rec.Body.String())
	}
	// The instrument the tool ships must survive the edit: the operator sets
	// the rate, not the citation.
	if !strings.Contains(rec.Body.String(), "Central Goods and Services Tax Act, 2017") {
		t.Fatalf("the instrument must stay on the record: %s", rec.Body.String())
	}
	rec = do(t, s, "PUT", "/api/tax", `{"key":"made-up","bp":500,"confirmed":true,"confirmedBy":"x"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("an unknown tax key must be refused, got %d", rec.Code)
	}
}

func TestCSVDownloads(t *testing.T) {
	s := testServer(t)
	do(t, s, "POST", "/api/example?mode=load", "")
	for _, path := range []string{"/api/costing.csv", "/api/shopping.csv"} {
		rec := do(t, s, "GET", path, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d", path, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
			t.Fatalf("%s content type %q", path, ct)
		}
		if !strings.Contains(rec.Header().Get("Content-Disposition"), ".csv") {
			t.Fatalf("%s must download as a file", path)
		}
		if rec.Body.Len() < 200 {
			t.Fatalf("%s is suspiciously short", path)
		}
	}
}

func TestUnknownFieldsAreRefused(t *testing.T) {
	s := testServer(t)
	rec := do(t, s, "PUT", "/api/ingredient", `{"name":"X","packSize":{"milli":1000,"measure":"mass"},"packPrice":100,"priced":true,"surprise":1}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("an unknown field must be refused, got %d", rec.Code)
	}
}

func TestInterfaceIsServedAndSelfContained(t *testing.T) {
	s := testServer(t)
	rec := do(t, s, "GET", "/", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("the interface must be served: %d", rec.Code)
	}
	page := rec.Body.String()
	if !strings.Contains(page, "Content-Security-Policy") {
		t.Fatal("the page must carry its content policy")
	}
	for _, forbidden := range []string{"http://", "https://cdn", "googleapis"} {
		if strings.Contains(page, forbidden) {
			t.Fatalf("the interface must make no outbound request: found %q", forbidden)
		}
	}
	// Every select option in the shipped page must carry an explicit value.
	for _, chunk := range strings.Split(page, "<option")[1:] {
		head := chunk
		if i := strings.Index(chunk, ">"); i >= 0 {
			head = chunk[:i]
		}
		if !strings.Contains(head, "value=") {
			t.Fatalf("an <option> with no explicit value submits its own label: <option%s>", head)
		}
	}
}
