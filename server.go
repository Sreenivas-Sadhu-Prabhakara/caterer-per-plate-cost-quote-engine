package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/caterer-per-plate-cost-quote-engine/internal/costing"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large: a price book of two thousand ingredients is well inside this.
const maxBodyBytes = 4 << 20 // 4 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin involved and
// no outbound request of any kind — in particular there is no price feed, and
// there is not going to be one.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	// now is injectable so the tests can fix the day a price is judged stale
	// against.
	now func() time.Time
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), now: time.Now}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/quote", s.handleQuote)
	s.mux.HandleFunc("GET /api/costing.csv", s.handleCostingCSV)
	s.mux.HandleFunc("GET /api/shopping.csv", s.handleShoppingCSV)

	s.mux.HandleFunc("PUT /api/ingredient", s.handlePutIngredient)
	s.mux.HandleFunc("DELETE /api/ingredient", s.handleDeleteIngredient)
	s.mux.HandleFunc("PUT /api/dish", s.handlePutDish)
	s.mux.HandleFunc("DELETE /api/dish", s.handleDeleteDish)
	s.mux.HandleFunc("PUT /api/event", s.handlePutEvent)
	s.mux.HandleFunc("PUT /api/tax", s.handlePutTax)
	s.mux.HandleFunc("POST /api/example", s.handleExample)
}

// today is the day prices are judged against, as YYYY-MM-DD.
func (s *Server) today() string { return s.now().Format("2006-01-02") }

// ---------- reads ----------

type unitInfo struct {
	Unit    costing.Unit `json:"unit"`
	Label   string       `json:"label"`
	Measure string       `json:"measure"`
}

type measureInfo struct {
	Measure costing.Measure `json:"measure"`
	Label   string          `json:"label"`
	Units   []unitInfo      `json:"units"`
}

type scaleInfo struct {
	Mode  costing.ScaleMode `json:"mode"`
	Label string            `json:"label"`
}

type notesInfo struct {
	Rounding  string `json:"rounding"`
	FSSAI     string `json:"fssai"`
	FDA       string `json:"fda"`
	Allergens string `json:"allergens"`
}

type stateResponse struct {
	Today      string              `json:"today"`
	DataFile   string              `json:"dataFile"`
	Version    string              `json:"version"`
	Book       costing.Book        `json:"book"`
	Menu       costing.Menu        `json:"menu"`
	Event      costing.Event       `json:"event"`
	Taxes      []costing.TaxParam  `json:"taxes"`
	Groups     []string            `json:"groups"`
	Courses    []string            `json:"courses"`
	Unpriced   []string            `json:"unpriced"`
	HasExample bool                `json:"hasExample"`
	Measures   []measureInfo       `json:"measures"`
	Scales     []scaleInfo         `json:"scales"`
	Companions []costing.Companion `json:"companions"`
	Notes      notesInfo           `json:"notes"`
	Defaults   map[string]int64    `json:"defaults"`
	UsedBy     map[string][]string `json:"usedBy"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:      s.today(),
		DataFile:   s.store.Path(),
		Scales:     []scaleInfo{},
		Measures:   []measureInfo{},
		Companions: costing.NotThisTool,
		Notes: notesInfo{
			Rounding:  costing.RoundingRule,
			FSSAI:     costing.FSSAINote,
			FDA:       costing.FDANote,
			Allergens: costing.AllergenNote,
		},
		Defaults: map[string]int64{
			"priceStep":      int64(costing.DefaultPriceStep),
			"staleAfterDays": costing.StaleAfterDays,
			"maxHeadcount":   costing.MaxHeadcount,
		},
		UsedBy: map[string][]string{},
	}
	for _, m := range costing.AllMeasures() {
		info := measureInfo{Measure: m, Label: m.Label(), Units: []unitInfo{}}
		for _, u := range costing.UnitsFor(m) {
			info.Units = append(info.Units, unitInfo{Unit: u, Label: u.Label(), Measure: string(m)})
		}
		out.Measures = append(out.Measures, info)
	}
	for _, m := range costing.AllScaleModes() {
		out.Scales = append(out.Scales, scaleInfo{Mode: m, Label: m.Label()})
	}

	s.store.Read(func(reg *costing.Register) {
		out.Version = reg.Version
		out.Book = reg.Book
		out.Menu = reg.Menu
		out.Event = reg.Event
		out.Taxes = reg.Taxes
		out.Groups = reg.Book.Groups()
		out.Courses = reg.Menu.Courses()
		out.Unpriced = reg.Book.Unpriced()
		out.HasExample = reg.HasExample()
		for _, i := range reg.Book.Ingredients {
			if used := reg.UsedBy(i.Key); len(used) > 0 {
				out.UsedBy[i.Key] = used
			}
		}
	})
	if out.Groups == nil {
		out.Groups = []string{}
	}
	if out.Courses == nil {
		out.Courses = []string{}
	}
	if out.Unpriced == nil {
		out.Unpriced = []string{}
	}
	writeJSON(w, http.StatusOK, out)
}

type quoteResponse struct {
	Quote       costing.Quote `json:"quote"`
	Headline    string        `json:"headline"`
	Derivations [][]string    `json:"derivations"`
}

func (s *Server) handleQuote(w http.ResponseWriter, r *http.Request) {
	quote, err := s.quote()
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := quoteResponse{Quote: quote, Headline: quote.Headline(), Derivations: [][]string{}}
	for i := range quote.Dishes {
		out.Derivations = append(out.Derivations, quote.Dishes[i].Derivation(quote.Currency))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) quote() (costing.Quote, error) {
	var quote costing.Quote
	var err error
	today := s.today()
	s.store.Read(func(reg *costing.Register) {
		quote, err = reg.Quote(today)
	})
	return quote, err
}

func (s *Server) handleCostingCSV(w http.ResponseWriter, r *http.Request) {
	quote, err := s.quote()
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="plate-costing.csv"`)
	// The status line goes out with the first byte, so a write that fails
	// part-way can only stop. Nothing is lost: an export does not touch the
	// data file and the operator downloads it again.
	_ = costing.WriteCostingCSV(w, &quote)
}

func (s *Server) handleShoppingCSV(w http.ResponseWriter, r *http.Request) {
	quote, err := s.quote()
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="shopping-list.csv"`)
	_ = costing.WriteShoppingCSV(w, &quote)
}

// ---------- writes ----------

func (s *Server) handlePutIngredient(w http.ResponseWriter, r *http.Request) {
	var in costing.Ingredient
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	// A figure the operator typed is theirs, never the tool's example.
	in.Example = false
	var saved costing.Ingredient
	if err := s.store.Write(func(reg *costing.Register) error {
		var err error
		saved, err = reg.Book.Put(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteIngredient(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.URL.Query().Get("key"))
	var used []string
	if err := s.store.Write(func(reg *costing.Register) error {
		used = reg.UsedBy(key)
		if !reg.Book.Remove(key) {
			return fmt.Errorf("%q is not in the price book", key)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	// Dishes that used it keep the line and report it as uncosted, which is
	// the honest outcome: the ingredient is still in the recipe.
	writeJSON(w, http.StatusOK, map[string]any{"removed": key, "stillUsedIn": used})
}

func (s *Server) handlePutDish(w http.ResponseWriter, r *http.Request) {
	var in costing.Dish
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved costing.Dish
	if err := s.store.Write(func(reg *costing.Register) error {
		var err error
		saved, err = reg.Menu.Put(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteDish(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.URL.Query().Get("key"))
	if err := s.store.Write(func(reg *costing.Register) error {
		if !reg.RemoveDish(key) {
			return fmt.Errorf("%q is not a dish on your menu", key)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": key})
}

func (s *Server) handlePutEvent(w http.ResponseWriter, r *http.Request) {
	var in costing.Event
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	// Every selection is validated against what the register actually holds,
	// so a form that submits an option's label rather than its value is
	// refused here rather than quietly becoming a blank dish or a nought rate.
	if err := s.store.Write(func(reg *costing.Register) error {
		_, err := reg.SetEvent(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleQuote(w, r)
}

func (s *Server) handlePutTax(w http.ResponseWriter, r *http.Request) {
	var in costing.TaxParam
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved costing.TaxParam
	if err := s.store.Write(func(reg *costing.Register) error {
		var err error
		saved, err = reg.SetTax(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type exampleResponse struct {
	Mode    string `json:"mode"`
	Removed int    `json:"removed"`
}

func (s *Server) handleExample(w http.ResponseWriter, r *http.Request) {
	mode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mode")))
	out := exampleResponse{Mode: mode}
	if err := s.store.Write(func(reg *costing.Register) error {
		switch mode {
		case "load":
			reg.LoadExample()
			return nil
		case "clear":
			out.Removed = reg.ClearExample()
			return nil
		}
		return fmt.Errorf("%q is not a mode: use load or clear", mode)
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// ---------- plumbing ----------

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
