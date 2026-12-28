# Caterer Per-Plate Cost & Quote Engine

Cost a catering menu from the **ingredients up**. Enter each ingredient in the pack you buy it in, what you last paid for that pack, and the losses between that pack and the plate. The tool works out what has to be bought, what a plate costs, and what it should be quoted at — and shows every step of how it got there.

It is part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/), free software for micro and small businesses in India and the Philippines. It is a single Go binary with no dependencies outside the standard library. It serves a small web interface on the loopback address and keeps everything in one local JSON file.

Explainer: <https://sreenivas-sadhu-prabhakara.github.io/caterer-per-plate-cost-quote-engine/>

## What it does

A caterer quotes per plate. The plate cost behind that quote is usually a remembered figure, and the remembered figure is nearly always low — because the three things that move it all move quietly:

- **market prices**, which change weekly and differ by city;
- **kitchen yields** — peel, trim, bone, cooking loss — which are the butcher's, the grade in this week's sack, your pot and your flame;
- **the conversion between the sack you buy and the gram you cook**, which is the classic arithmetic error in a plate cost.

So the tool does the arithmetic and refuses to invent the inputs.

- **Price book.** One line per thing you buy: the pack the supplier delivers, what one of those packs cost you, where that price came from and when you paid it. Prices are **yours**: this tool ships no market rate.
- **Yields, in the right direction.** Each ingredient carries a chain of yield steps — 75% for bone and trim, then 70% for cooking — with a source against each. A recipe needing 700 g of cooked meat at a 70% yield means buying **1 kg**, not 490 g. Yields **above** 100% are handled too: rice and dal come out heavier than they went in.
- **Pack-to-recipe conversion, explicitly.** A 25 kg sack prices a 180 g portion. A litre prices 15 ml. A tray of thirty eggs prices one egg, and **refuses** to price 250 g of egg, because thirty eggs in a tray says nothing about what thirty eggs weigh. Any conversion across measures is refused by name rather than guessed on a density the tool has no business inventing.
- **Scaling that is not assumed linear.** Each ingredient line is *per portion* (scales with the headcount), *per event* (a fixed quantity however many come — the saffron steeping, the tempering) or *per batch* (steps up a kadai at a time, rounded up to whole batches). Seasonings and oils genuinely do not scale the way proteins do.
- **Take-up per dish.** On a buffet with three mains, nobody takes three mains. Each dish is costed at its own share of the headcount.
- **A quote.** Per-plate food cost, a markup on cost, rounding up to a quoting step, the headcount, a tax line, and the event total — with the **margin on the selling price** shown beside the markup, because a 40% markup is a 28.57% margin and quoting one as the other loses money.
- **The derivation.** Every quoted plate shows its ingredients, quantities, yields, pack conversion and markup, in words. It prints, and it downloads as CSV.
- **A shopping list.** The same arithmetic added the other way round, in **raw** quantities after the yield has been applied — what you take to the market, not what reaches the plate.
- **An unpriced ingredient reports "no price entered".** It never costs nothing. The dish is marked incomplete, the shortfall is named, and the quote is stamped DRAFT.

### Worked example (shipped with the tool; every figure in it is marked an example)

250 guests, two dishes, 40% markup on cost, rounded up to a ₹5 step, GST at a rate the operator confirmed:

```
Mutton biryani   150 portions (60% take-up)   ₹37,356.84   ₹249.05 a portion
Chicken adobo    100 portions (40% take-up)    ₹5,310.60    ₹53.11 a portion

Bill of materials                     ₹42,667.44
÷ 250 guests, rounded up                 ₹170.67 a plate   (over-recovers ₹0.06 across the event)
+ 40.00% markup on cost                  ₹238.94
rounded up to a ₹5.00 step               ₹240.00  ← the quoted plate
margin on the selling price               28.88%
× 250 guests                          ₹60,000.00
GST at 5.00% (confirmed by the operator)  ₹3,000.00
Event total                           ₹63,000.00
```

One line of the derivation behind it:

```
Mutton, shoulder, bone-in: 150 g per portion × 150 portions = 22.5 kg on the plate;
at 52.50% yield (bone and trim 75.00% then cook 70.00%) buy 42.857 kg;
42.858 of a 1 kg at ₹780.00 per kg = ₹33,428.57
```

## Who it's for

Caterers, banquet and event cooks, tiffin units scaling to events, and cloud kitchens, in **India** and the **Philippines** — the ones quoting per plate from a figure in their head, where the person doing the costing is also the person running the kitchen.

## The named rules it implements

There is **no statutory rule** behind a plate cost: it is management accounting, and the tool's arithmetic is covered by tests in `internal/costing`. Two real regimes touch the quote, and both are handled by naming the instrument and asking for the figure rather than stating one.

| Rule / regime | Instrument | How the tool treats it |
|---|---|---|
| GST on a catering supply (India) | Central Goods and Services Tax Act, 2017, and the rate notification for services made under it (Notification No. 11/2017-Central Tax (Rate), as amended). "Specified premises" test from 1 April 2025: paragraph 4(xxxvi) of that notification, as amended — source: CBIC FAQ, https://taxguru.in/goods-and-service-tax/faqs-restaurant-service-supplied-specified-premises.html, and Notification No. 08/2025-Central Tax (Rate), which refers to that clause, https://gstcouncil.gov.in/sites/default/files/2025-01/ctr08-2025.pdf (16 January 2025, in force 1 April 2025); checked 22 December 2026 | **Ships no rate.** The rate turns on what the supply is — outdoor catering, a restaurant supply, a canteen contract, a supply at a hotel that is a "specified premises" for the financial year — and whether input tax credit comes with it, and those rates have been amended more than once. The tool names where the rate is prescribed and asks you for the figure your accountant confirms, with a record of who confirmed it. From 1 April 2025 a hotel is specified premises if it supplied any room above Rs 7,500 per unit per day in the previous financial year, or declared itself one; until 31 March 2025 the test was a declared room tariff above Rs 7,500. Ask the hotel whether it is specified premises for the financial year in which the event falls (status for a year is set by the year before), not for its rate card. **No HSN or SAC code appears anywhere in this tool.** |
| VAT or percentage tax on a catering supply (Philippines) | National Internal Revenue Code of 1997, as amended (including by Republic Act No. 10963, the TRAIN Act, and Republic Act No. 11976, the Ease of Paying Taxes Act, in force 22 January 2024 — source: https://lawphil.net/statutes/repacts/ra2024/ra_11976_2024.html, section 108; checked 22 December 2026) | **Ships no rate and no threshold.** Whether you charge VAT at all depends on your registration; a VAT-registered caterer charges VAT on gross sales — what is billed for services rendered, whether or not collected (before 22 January 2024 the base was gross receipts, the cash collected); below the threshold it is percentage tax, a different rate on a different base. You enter what your accountant or your RDO confirms. |
| Food business licensing (India) | Food Safety and Standards Act, 2006 — the Food Safety and Standards Authority of India (FSSAI) | Named, with a pointer to your own licence conditions and the current labelling and display regulations. **The tool asserts no menu-labelling or allergen requirement**, because what applies to you depends on your establishment and what you serve. |
| Food regulation (Philippines) | Food and Drug Administration (FDA Philippines), and local government health offices for establishment and food-handler licensing | Named, with a pointer to your own licence to operate and your city or municipal health office. |
| Allergen and dietary notes | — | Whatever you write is **your own declaration about your own kitchen**, carried onto the quote unchanged. The tool derives nothing from it and checks nothing against the bill of materials. Cross-contact in a shared kitchen is yours to assess and to state. |

**Until a tax rate is confirmed with a source, every quote is stamped DRAFT and says why.** A rate of nought is not treated as "no tax due".

### Money and rounding

All money is held as **integer minor units** — paise, centavos — and all rates as basis points. No currency figure goes through a binary float, anywhere, including on its way to the screen.

- Money rounds **half away from zero**.
- Quantities to buy, and the per-plate cost recovery, round **UP** — never down, because under-costing is the failure this tool exists to stop.
- Where a total is divided by the headcount the share **floors** and the remaining paise are reported, never dropped.

The quote states its own reconciliation in words, and every line of it is asserted by a test: plate price × headcount is the subtotal exactly; subtotal + tax is the total exactly; the per-plate food cost × headcount covers the bill of materials, with the over-recovery named; and the per-plate tax share × headcount plus the remainder is the tax. Tax is computed **once on the subtotal**, not plate by plate, which is how it appears on an invoice.

## Install and run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
# build it once, then run the binary anywhere
go build -o caterer-per-plate-cost-quote-engine .
./caterer-per-plate-cost-quote-engine

# or run it straight from the source directory
go run .

# choose a different port or data file
./caterer-per-plate-cost-quote-engine -addr 127.0.0.1:8137 -data ~/plate-costs.json

# the checks
gofmt -l .
go vet ./...
go test ./...
```

Then open `http://127.0.0.1:8080/`. It binds to the loopback address, so it is not reachable from your network unless you deliberately change `-addr`.

Start with **Data & scope → Load the worked example** to see the arithmetic working, then clear it and enter your own prices. An empty price book is the correct state of this tool on a fresh install.

## What it stores

One JSON file at the path given by `-data`, printed when the tool starts and shown in the interface. It holds your price book, your yields, your recipes and the event you are quoting — **the one documented home of the two things this tool will not invent.** It is written with owner-only permissions (0600) and written atomically, so an interrupted write cannot corrupt what you already had. Back it up by copying that one file. It is readable by you and by anyone with your user account on this machine, and by nobody else.

What a caterer pays their suppliers and what their kitchen actually yields is commercially sensitive. Nothing leaves your machine: the interface is embedded in the binary, the tool binds to loopback, and it makes **no outbound network call of any kind** — no account, no telemetry, no analytics, no update check, no third-party script or font, and **no price feed**. There is not going to be a price feed; a market rate this tool fetched would be a rate you could not check.

## Scope and accuracy — what it does NOT do

- **It does not know what anything costs.** Every price is one you entered, against the invoice or market it came from. The tool nudges you when a price has no date against it or is more than three weeks old; it never updates one.
- **It does not know your yields.** Trim, peel, bone and cooking losses are entered by you with a source against each. A yield this tool shipped from recall would under-cost every plate built on it, quietly, for as long as nobody checked. The worked example's yields are marked EXAMPLE and stamp any quote that uses them as DRAFT.
- **It refuses conversions it cannot make.** Oil bought by the litre cannot price a recipe line written in grams; a tray of eggs cannot price 250 g of egg. Those lines are reported as uncosted, by name.
- **It states no tax rate, no HSN or SAC code and no notification number**, and no menu-labelling or allergen requirement.
- **It is not a BEO builder.** Staffing, transport, hire, the advance and the balance, prep sheets, stations and timelines belong to the companion tool below. This one answers the question that tool starts from.
- **It makes nobody compliant.** It is a costing aid. It files nothing, is connected to no government system, and knows only what you typed in.

## Companion tools in this catalog

| Tool | What it does with a plate cost |
|---|---|
| [Catering Quote & BEO Builder](https://sreenivas-sadhu-prabhakara.github.io/catering-quote-beo-builder/) | Takes a finished per-plate cost and builds the event around it: guaranteed guests plus overage, staffing and its wage cost, transport and hire, the advance and the balance, and a banquet event order with prep sheets, stations and a timeline. |
| [Menu Engineering Matrix](https://sreenivas-sadhu-prabhakara.github.io/menu-engineering-matrix/) | Takes each a-la-carte dish's plate cost with how many you sold, and classifies the menu into stars, plowhorses, puzzles and dogs. This tool is where that plate cost comes from. |
| [Per-Brand Cloud-Kitchen P&L](https://sreenivas-sadhu-prabhakara.github.io/per-brand-cloud-kitchen-pnl/) | Allocates one kitchen's shared rent, labour and prep across several virtual brands. Food cost per brand is an input there; it is an output here. |

## Licence

MIT. See [LICENSE](LICENSE).
