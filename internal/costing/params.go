package costing

import (
	"fmt"
	"strings"
)

// Every figure this tool could have invented lives here, and almost all of
// them are deliberately absent.
//
// There are three kinds of number in a caterer's plate cost, and only one of
// them is the tool's:
//
//  1. INGREDIENT PRICES. Not ours. A kilo of onions is a different price in
//     Vijayawada and in Cebu, and a different price this week from last week.
//     Prices are entered by the operator, against the date and the market or
//     invoice they came from, in the one data file.
//
//  2. KITCHEN YIELDS. Not ours either, and more dangerous, because a yield
//     looks like a constant and is not. Trim loss depends on the butcher, peel
//     loss on the grade of vegetable, cooking loss on the pot and the flame. A
//     yield this tool shipped from recall would under-cost every plate built
//     on it, quietly, for as long as nobody checked.
//
//  3. THE ARITHMETIC. Ours, and tested: pack-to-recipe conversion, the yield
//     direction, scaling to headcount, the markup, the per-plate division and
//     what it reconciles to.
//
// Tax is a fourth kind: real, named, and rate-free here. See TaxParams.

// ---------- sanity caps ----------

const (
	// MaxTextLen caps every free-text field, so a pasted document cannot
	// bloat the data file.
	MaxTextLen = 500
	// MaxIngredients caps the price book. A caterer's book runs to a few
	// hundred lines; the cap stops a broken import filling the disk.
	MaxIngredients = 2000
	// MaxDishes caps the menu.
	MaxDishes = 500
	// MaxLines caps one dish's bill of materials.
	MaxLines = 120
	// MaxHeadcount caps an event. Ten thousand plates is a stadium.
	MaxHeadcount = 100_000
	// MaxBatchSize caps the portions one batch yields.
	MaxBatchSize = 10_000
)

// ---------- rounding the quoted plate ----------

// DefaultPriceStep rounds a quoted plate up to the nearest five rupees or five
// pesos, which is how both markets quote. It is this tool's convention, not a
// rule, and it is editable — including down to 1, which leaves the figure
// exactly as the arithmetic gave it.
const DefaultPriceStep Money = 500

// ---------- tax ----------

// TaxParam is a tax line the operator confirms before it is applied. It ships
// with NO RATE.
//
// This is deliberate and it is the trap this field is here to avoid. Tax on
// catering is not one rate in either market: in India it differs by the setting
// of the supply — a restaurant, outdoor catering, a canteen, a supply at a
// hotel that is a "specified premises" — and the rates and the input
// credit that goes with them have been changed more than once since 2017. The
// tool therefore names the instrument where the rate is prescribed, and asks.
//
// A rate of nought is NOT treated as "no tax". A quote whose tax line has not
// been confirmed is stamped DRAFT and says so on its face, because a tax line
// silently reading nought is exactly the failure this tool must not have.
type TaxParam struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Market      string `json:"market"`
	Bp          Bp     `json:"bp"`
	Confirmed   bool   `json:"confirmed"`
	ConfirmedBy string `json:"confirmedBy"`
	Instrument  string `json:"instrument"`
	Note        string `json:"note"`
}

// TaxParams are the two lines the tool ships, both unconfirmed and both at
// nought. The operator sets the rate their own accountant confirms for their
// own supply, and records who confirmed it.
//
// No HSN or SAC code appears anywhere in this tool. A wrong SAC on a quote
// becomes a wrong SAC on an invoice, and the code for a catering supply depends
// on what the supply actually is.
func TaxParams() []TaxParam {
	return []TaxParam{
		{
			Key:        "in-gst",
			Label:      "GST on the catering supply (India)",
			Market:     "IN",
			Instrument: "Central Goods and Services Tax Act, 2017, and the rate notification for services made under it (Notification No. 11/2017-Central Tax (Rate), as amended)",
			Note:       "The rate turns on what the supply IS — outdoor catering at the customer's premises, a supply from a restaurant, a canteen contract, or a supply at a hotel that is a \"specified premises\" for the financial year — and whether input tax credit comes with it. From 1 April 2025 a hotel is specified premises if it supplied any room above Rs 7,500 per unit per day in the previous financial year, or if it filed a declaration opting in (the definition of \"specified premises\" in paragraph 4(xxxvi) of Notification No. 11/2017-Central Tax (Rate), as amended with effect from 1 April 2025); until 31 March 2025 the test was a declared room tariff above Rs 7,500. Ask the hotel whether it is specified premises for the financial year in which the event falls (status for a year is set by the year before), not for its rate card. Those rates have been amended more than once. This tool quotes none of them. Ask your accountant what rate applies to the supply you are quoting, enter it here, and record who told you. Check current rules.",
		},
		{
			Key:        "ph-vat",
			Label:      "VAT or percentage tax on the catering supply (Philippines)",
			Market:     "PH",
			Instrument: "National Internal Revenue Code of 1997, as amended (including by Republic Act No. 10963, the TRAIN Act, and Republic Act No. 11976, the Ease of Paying Taxes Act)",
			Note:       "Whether you charge VAT at all depends on your registration: a VAT-registered caterer charges VAT on gross sales — what is billed for services rendered, whether or not it has been collected — under section 108 as amended by Republic Act No. 11976, the Ease of Paying Taxes Act, from 22 January 2024 (before that the base was gross receipts, the cash collected), and a caterer below the registration threshold is on percentage tax instead, which is a different rate on a different base. Neither rate nor threshold is stated here. Ask your accountant or your RDO, enter the rate, and record who told you. Check current rules.",
		},
		{
			Key:        "none",
			Label:      "No tax line on this quote",
			Market:     "",
			Confirmed:  true,
			Instrument: "",
			Note:       "Use this only where you have decided, on advice, that this supply carries no tax line — not as a way past the unconfirmed-rate warning. The quote shows that no tax was applied.",
		},
	}
}

// FindTaxParam looks a tax line up by key and refuses an unknown one, so a
// form that submits a stray value cannot slip past as a zero-rate line.
func FindTaxParam(params []TaxParam, key string) (TaxParam, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		key = "none"
	}
	for _, p := range params {
		if p.Key == key {
			return p, nil
		}
	}
	return TaxParam{}, fmt.Errorf("%q is not one of this tool's tax lines", key)
}

// Valid checks an edited tax line.
func (p TaxParam) Valid() error {
	if p.Bp < 0 || p.Bp > 10_000 {
		return fmt.Errorf("a tax rate of %s per cent is outside what this tool accepts (0 to 100)", p.Bp.Percent())
	}
	if p.Confirmed && p.Key != "none" && strings.TrimSpace(p.ConfirmedBy) == "" {
		return fmt.Errorf("say who confirmed the rate — your accountant, your CA, the RDO — so the quote can show it")
	}
	if len(p.ConfirmedBy) > MaxTextLen {
		return fmt.Errorf("the confirmation note is too long")
	}
	return nil
}

// ---------- food safety ----------

// The two food-safety regulators are real and named. What this tool does NOT
// do is state a menu-labelling or allergen rule, because the obligations
// differ by market, by whether the food is packaged, and by what kind of
// establishment is serving it, and a requirement invented here would be read as
// a requirement.

const (
	// FSSAINote names the Indian regulator and the Act it sits under.
	FSSAINote = "India: the Food Safety and Standards Authority of India (FSSAI), under the Food Safety and Standards Act, 2006, licenses and registers food businesses, including caterers. Your licence or registration number belongs on your quote and your invoice if your licence requires it — check your own licence conditions and the current FSSAI labelling and display regulations."
	// FDANote names the Philippine regulator.
	FDANote = "Philippines: the Food and Drug Administration (FDA Philippines) regulates food products, and local government health offices license food establishments and food handlers. Check what your own licence to operate and your city or municipal health office require."
	// AllergenNote is shown against every allergen field in the tool.
	AllergenNote = "Anything written in an allergen or dietary note is the CATERER'S OWN DECLARATION about their own kitchen. This tool does not derive it, does not check it against the bill of materials, and asserts no labelling requirement. It carries your words onto the quote unchanged. Cross-contact in a shared kitchen is yours to assess and to state."
)

// ---------- what this tool does not do ----------

// NotThisTool is shown in the interface and the explainer. Three other tools in
// this catalog cover the neighbouring jobs, and duplicating them here would be
// two places for the same figures to go out of date.
var NotThisTool = []Companion{
	{
		Title: "Catering Quote & BEO Builder",
		Does:  "Takes a finished per-plate cost and builds the event around it: guaranteed guests plus overage, the staffing plan and its wage cost, transport and hire, the advance and the balance, and a banquet event order with prep sheets, stations and a timeline. Start there once this tool has told you what a plate costs.",
		URL:   "https://sreenivas-sadhu-prabhakara.github.io/catering-quote-beo-builder/",
	},
	{
		Title: "Menu Engineering Matrix",
		Does:  "Takes the plate cost of each a-la-carte dish with how many of it you sold, and classifies the menu into stars, plowhorses, puzzles and dogs. This tool is where that plate cost comes from.",
		URL:   "https://sreenivas-sadhu-prabhakara.github.io/menu-engineering-matrix/",
	},
	{
		Title: "Per-Brand Cloud-Kitchen P&L",
		Does:  "Allocates one kitchen's shared rent, labour and prep across several virtual brands and reads each brand as keep, fix or kill. Food cost per brand is an input there; it is an output here.",
		URL:   "https://sreenivas-sadhu-prabhakara.github.io/per-brand-cloud-kitchen-pnl/",
	},
}

// Companion is a neighbouring tool in the catalog.
type Companion struct {
	Title string `json:"title"`
	Does  string `json:"does"`
	URL   string `json:"url"`
}
