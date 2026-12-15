/* Caterer per-plate cost & quote engine — the local interface.
   Everything here is same-origin: it talks to /api on the loopback address
   this binary is serving and to nothing else. There is no outbound request,
   no font, no script and no price feed from anywhere.

   Money arrives as integer minor units (paise / centavos) and is formatted by
   integer arithmetic here too: no currency figure goes through a float on its
   way to the screen, so what is shown is exactly what was computed. */
(function () {
  "use strict";

  /* ---------- theme, same behaviour as the shared kit ---------- */
  var root = document.documentElement;
  function themeNow() {
    var t = root.getAttribute("data-theme");
    if (t) return t;
    return (window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches) ? "dark" : "light";
  }
  var themer = document.querySelector("[data-themer]");
  function paintThemer() {
    if (!themer) return;
    var dark = themeNow() === "dark";
    themer.textContent = dark ? "☀ Light" : "☾ Dark";
    themer.setAttribute("aria-label", dark ? "Switch to light theme" : "Switch to dark theme");
  }
  if (themer) {
    paintThemer();
    themer.addEventListener("click", function () {
      var next = themeNow() === "dark" ? "light" : "dark";
      root.setAttribute("data-theme", next);
      try { localStorage.setItem("omsme-theme", next); } catch (e) { /* private mode */ }
      paintThemer();
    });
  }

  /* ---------- helpers ---------- */
  function $(id) { return document.getElementById(id); }
  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function clear(n) { while (n && n.firstChild) n.removeChild(n.firstChild); }

  // option() always sets an explicit value. An <option> without one submits
  // its own label text, which is how a placeholder ends up in a data file.
  function option(value, label) {
    var o = document.createElement("option");
    o.value = String(value);
    o.textContent = label;
    return o;
  }

  function group3(digits) {
    var out = "", count = 0;
    for (var i = digits.length - 1; i >= 0; i--) {
      out = digits[i] + out;
      if (++count % 3 === 0 && i > 0) out = "," + out;
    }
    return out;
  }
  // money formats integer minor units without ever dividing by 100 in a float.
  function money(minor) {
    var n = Number(minor) || 0;
    var sign = n < 0 ? "-" : "";
    n = Math.abs(n);
    var whole = Math.floor(n / 100), paise = n % 100;
    return sign + group3(String(whole)) + "." + (paise < 10 ? "0" : "") + paise;
  }
  function cash(minor) { return symbol() + money(minor); }
  function pct(bp) {
    var n = Number(bp) || 0;
    var sign = n < 0 ? "-" : "";
    n = Math.abs(n);
    var whole = Math.floor(n / 100), frac = n % 100;
    return sign + whole + "." + (frac < 10 ? "0" : "") + frac + "%";
  }
  function symbol() {
    return (S && S.event && S.event.currency === "PHP") ? "₱" : "₹";
  }

  /* A quantity is held as milli-base units: milligrams, microlitres, or
     thousandths of a piece. The same choice of readable unit as the Go side. */
  var UNIT_MILLI = { mg: 1, g: 1000, kg: 1000000, q: 100000000, ml: 1000, l: 1000000, pc: 1000, dozen: 12000, hundred: 100000 };
  function trim3(milli, per) {
    var whole = Math.floor(milli / per), rem = milli % per;
    if (rem === 0) return String(whole);
    var th = Math.round(rem * 1000 / per);
    if (th === 1000) return String(whole + 1);
    var s = whole + "." + ("00" + th).slice(-3);
    return s.replace(/0+$/, "").replace(/\.$/, "");
  }
  function readableUnit(q) {
    if (!q) return "g";
    if (q.measure === "volume") return q.milli >= 1000000 ? "l" : "ml";
    if (q.measure === "count") return "pc";
    if (q.milli >= 1000000) return "kg";
    if (q.milli >= 1000) return "g";
    return "mg";
  }
  function qtyValue(q, unit) { return trim3(Number(q.milli) || 0, UNIT_MILLI[unit] || 1); }
  function qtyText(q) {
    if (!q || !q.measure) return "—";
    var u = readableUnit(q);
    return qtyValue(q, u) + " " + u;
  }

  function flash(message, level) {
    var box = $("flash");
    box.textContent = message;
    box.setAttribute("data-level", level || "");
    box.hidden = !message;
    if (message) box.scrollIntoView({ block: "nearest" });
  }

  function api(method, path, body) {
    var init = { method: method, headers: { "Accept": "application/json" } };
    if (body !== undefined) {
      init.headers["Content-Type"] = "application/json";
      init.body = JSON.stringify(body);
    }
    return fetch(path, init).then(function (res) {
      return res.text().then(function (text) {
        var payload = null;
        try { payload = text ? JSON.parse(text) : null; } catch (e) { payload = null; }
        if (!res.ok) {
          throw new Error((payload && payload.error) || ("the tool refused that: HTTP " + res.status));
        }
        return payload;
      });
    });
  }

  /* ---------- state ---------- */
  var S = null;   // /api/state
  var Q = null;   // /api/quote
  var bom = [];   // the bill-of-materials rows being edited

  function load(message, level) {
    return Promise.all([api("GET", "api/state"), api("GET", "api/quote")])
      .then(function (both) {
        S = both[0];
        Q = both[1];
        renderAll();
        if (message) flash(message, level || "ok");
      })
      .catch(function (err) { flash(err.message, "bad"); });
  }

  function renderAll() {
    $("data-file").textContent = S.dataFile.split("/").pop();
    $("data-file-full").textContent = S.dataFile;
    $("foot-version").textContent = "data file format " + S.version;
    $("rounding-note").textContent = S.notes.rounding;
    $("fssai-note").textContent = S.notes.fssai;
    $("fda-note").textContent = S.notes.fda;
    $("allergen-note").textContent = S.notes.allergens;
    $("ing-price-sym").textContent = symbol();
    $("ev-step-sym").textContent = symbol();
    renderQuote();
    renderBook();
    renderDishes();
    renderEvent();
    renderTax();
    renderPackUnits();
  }

  /* ---------- the quote ---------- */
  function renderQuote() {
    var q = Q.quote;
    var stamp = $("quote-stamp");
    clear(stamp);

    var box = el("div", "stamp" + (q.draft ? "" : " ok"));
    box.appendChild(el("div", "hd", q.draft ? "DRAFT — not fit to quote from yet" : "Every figure in this quote is one you entered"));
    if (q.draft) {
      box.appendChild(el("p", null,
        "This quote rests on " + q.draftReasons.length + " thing(s) nobody has confirmed. Each one is a way the plate price below can be wrong, so the quote stays stamped DRAFT until you clear them. The tool will not clear them for you."));
      var ul = el("ul");
      q.draftReasons.forEach(function (r) { ul.appendChild(el("li", null, r)); });
      box.appendChild(ul);
    } else {
      box.appendChild(el("p", null, "Every price and every yield behind this plate is one you entered, and the tax rate has been confirmed with a source. " + S.notes.rounding));
    }
    stamp.appendChild(box);

    if (q.warnings && q.warnings.length) {
      var warn = el("div", "stamp warn");
      warn.appendChild(el("div", "hd", "Worth checking before you send it"));
      var wl = el("ul");
      q.warnings.forEach(function (r) { wl.appendChild(el("li", null, r)); });
      warn.appendChild(wl);
      stamp.appendChild(warn);
    }

    var head = $("quote-headline");
    clear(head);
    head.appendChild(el("span", "k", q.draft ? "Draft plate price" : "Plate price"));
    head.appendChild(el("span", "v", q.platePrice ? cash(q.platePrice) : "—"));
    head.appendChild(el("span", "sub", q.platePrice
      ? (q.event.headcount + " guests · " + cash(q.total) + " in all · a plate costs " + cash(q.perPlateFoodCost) + " in ingredients")
      : "Nothing could be costed yet. Add an ingredient and a dish, or load the worked example under Data & scope."));

    var counts = $("quote-counts");
    clear(counts);
    function count(cls, n, label) {
      var c = el("div", "c " + cls);
      c.appendChild(el("div", "n", n));
      c.appendChild(el("div", "l", label));
      counts.appendChild(c);
    }
    var uncosted = 0;
    q.dishes.forEach(function (d) { d.lines.forEach(function (l) { if (!l.priced) uncosted++; }); });
    count("accent", cash(q.perPlateFoodCost), "ingredient cost a plate");
    count("accent", pct(q.marginBp), "margin on the selling price");
    count("", cash(q.foodCost), "bill of materials, whole event");
    count(uncosted ? "red" : "green", uncosted, uncosted === 1 ? "line not costed" : "lines not costed");

    renderLadder(q);
    renderDerivations(q);
    renderShopping(q);

    var rec = $("quote-reconciliation");
    clear(rec);
    (q.reconciliation || []).forEach(function (line) { rec.appendChild(el("li", null, line)); });
  }

  function renderLadder(q) {
    var t = $("quote-ladder");
    clear(t);
    var body = el("tbody");
    function row(label, step, value, hi) {
      var tr = el("tr", hi ? "hi" : null);
      tr.appendChild(el("td", null, label));
      tr.appendChild(el("td", "step", step));
      tr.appendChild(el("td", "num mono", value));
      body.appendChild(tr);
    }
    var heads = q.event.headcount;
    row("Bill of materials", "every ingredient in every dish, at your prices, after your yields", cash(q.foodCost));
    row("÷ " + heads + " guests, rounded up", "a cost share never rounds down", cash(q.perPlateFoodCost));
    row("Over-recovered by rounding up", "across the whole event; it stays in your margin", cash(q.overRecovery));
    row("+ markup on cost " + pct(q.markup), "cost plus; the margin it leaves is the figure below", cash(q.perPlateWithMarkup));
    row("Rounded up to a " + cash(q.priceStep) + " step", "a quoted plate is a round figure", cash(q.platePrice), true);
    row("Margin on the selling price", "not the same number as the markup", pct(q.marginBp));
    row("× " + heads + " guests", "exactly, with no remainder", cash(q.subtotal));
    row(q.tax.label || "No tax line", q.tax.confirmed
      ? ("confirmed at " + pct(q.tax.bp) + (q.tax.confirmedBy ? " by " + q.tax.confirmedBy : ""))
      : "NOT CONFIRMED — see Tax & rules", cash(q.taxAmount));
    row("Event total", "subtotal plus tax", cash(q.total), true);
    t.appendChild(body);
  }

  function renderDerivations(q) {
    var host = $("quote-derivations");
    clear(host);
    if (!q.dishes.length) {
      host.appendChild(el("p", "empty", "No dishes on this event yet."));
      return;
    }
    q.dishes.forEach(function (d, i) {
      var card = el("div", "deriv" + (d.complete ? "" : " bad"));
      var h = el("h4");
      h.appendChild(el("span", null, d.name));
      h.appendChild(el("span", "chip " + (d.complete ? "green" : "red"), d.complete ? "costed" : d.problems.length + " line(s) not costed"));
      if (d.usesExample) h.appendChild(el("span", "chip amber", "example figures"));
      card.appendChild(h);
      card.appendChild(el("p", "meta", d.portions + " portions · " + pct(d.takeUp) + " of the headcount take it"
        + (d.course ? " · " + d.course : "")));

      var steps = (Q.derivations && Q.derivations[i]) ? Q.derivations[i].slice(1) : [];
      var ol = el("ol");
      steps.forEach(function (line) {
        var text = line.replace(/^\s+/, "");
        if (text.indexOf("= ") === 0) return;
        ol.appendChild(el("li", text.indexOf("NOT COSTED") >= 0 ? "bad" : null, text));
      });
      card.appendChild(ol);

      var tot = el("p", "tot");
      tot.textContent = d.complete
        ? (cash(d.cost) + " for " + d.portions + " portions — " + cash(d.perPortion) + " a portion")
        : ("AT LEAST " + cash(d.cost) + " for " + d.portions + " portions — the figure is short by whatever the uncosted lines come to");
      card.appendChild(tot);
      if (d.perPortionOver > 0) {
        card.appendChild(el("p", "alg", "Rounding the per-portion share up recovers " + cash(d.perPortionOver) + " more than this dish's own bill of materials, across the event."));
      }
      if (d.allergens) {
        card.appendChild(el("p", "alg", "Allergen note (the caterer's own declaration, not this tool's): " + d.allergens));
      }
      host.appendChild(card);
    });
  }

  function renderShopping(q) {
    var t = $("quote-shopping");
    clear(t);
    var head = el("thead"), hr = el("tr");
    ["Ingredient", "To buy (raw)", "Packs", "Pack", "Unit price", "Cost", "Used in"].forEach(function (h, i) {
      hr.appendChild(el("th", i === 5 ? "num" : null, h));
    });
    head.appendChild(hr);
    t.appendChild(head);
    var body = el("tbody");
    (q.shopping || []).forEach(function (l) {
      var tr = el("tr", l.priced ? null : "bad");
      var name = el("td");
      name.appendChild(el("span", null, l.name));
      if (l.problem) name.appendChild(el("span", "sub2", l.problem));
      tr.appendChild(name);
      tr.appendChild(el("td", "mono", qtyText(l.toBuy)));
      tr.appendChild(el("td", "mono", l.packs || "—"));
      tr.appendChild(el("td", null, l.packNote || "—"));
      tr.appendChild(el("td", "mono", l.unitPrice));
      tr.appendChild(el("td", "num mono", l.priced ? cash(l.cost) : "not costed"));
      tr.appendChild(el("td", null, (l.usedIn || []).join(", ")));
      body.appendChild(tr);
    });
    if (!(q.shopping || []).length) {
      var tr = el("tr");
      var td = el("td", "empty", "Nothing to buy yet.");
      td.colSpan = 7;
      tr.appendChild(td);
      body.appendChild(tr);
    }
    t.appendChild(body);
  }

  /* ---------- price book ---------- */
  function renderPackUnits() {
    var sel = $("ing-pack-unit");
    if (sel.options.length) return; // the unit table does not change
    S.measures.forEach(function (m) {
      var g = document.createElement("optgroup");
      g.label = m.label;
      m.units.forEach(function (u) { g.appendChild(option(u.unit, u.unit + " — " + u.label)); });
      sel.appendChild(g);
    });
    sel.value = "kg";
  }

  function renderBook() {
    var warn = $("book-unpriced");
    clear(warn);
    if (S.unpriced.length) {
      var box = el("div", "stamp warn");
      box.appendChild(el("div", "hd", S.unpriced.length + " ingredient(s) have no price against them"));
      box.appendChild(el("p", null, "Any dish using one of these cannot be costed. The tool reports those lines by name rather than costing them at nothing: " + S.unpriced.join(", ") + "."));
      warn.appendChild(box);
    }

    var t = $("book-table");
    clear(t);
    var head = el("thead"), hr = el("tr");
    ["Ingredient", "Pack", "Price", "Unit price", "Yield to the plate", "Where the price came from", "Used in", ""].forEach(function (h, i) {
      hr.appendChild(el("th", i === 2 ? "num" : null, h));
    });
    head.appendChild(hr);
    t.appendChild(head);

    var body = el("tbody");
    S.book.ingredients.forEach(function (ing) {
      var tr = el("tr", ing.priced ? null : "bad");
      var name = el("td");
      name.appendChild(el("span", null, ing.name));
      var sub = [];
      if (ing.group) sub.push(ing.group);
      if (ing.note) sub.push(ing.note);
      if (sub.length) name.appendChild(el("span", "sub2", sub.join(" · ")));
      if (ing.example) name.appendChild(el("span", "chip amber", "EXAMPLE figure"));
      tr.appendChild(name);
      tr.appendChild(el("td", "mono", (ing.packLabel ? ing.packLabel + " — " : "") + qtyText(ing.packSize)));
      tr.appendChild(el("td", "num mono", ing.priced ? cash(ing.packPrice) : "no price entered"));
      tr.appendChild(el("td", "mono", unitPriceOf(ing)));
      tr.appendChild(el("td", null, yieldText(ing)));
      tr.appendChild(el("td", null, provenanceOf(ing)));
      tr.appendChild(el("td", null, (S.usedBy[ing.key] || []).join(", ") || "—"));

      var acts = el("td", "acts");
      var edit = el("button", null, "Edit");
      edit.type = "button";
      edit.addEventListener("click", function () { fillIngredientForm(ing); });
      acts.appendChild(edit);
      var del = el("button", "danger", "Delete");
      del.type = "button";
      del.addEventListener("click", function () { removeIngredient(ing); });
      acts.appendChild(del);
      tr.appendChild(acts);
      body.appendChild(tr);
    });
    if (!S.book.ingredients.length) {
      var tr = el("tr");
      var td = el("td", "empty", "The price book is empty, which is the correct state of this tool on a fresh install: it ships no market rate and no kitchen yield. Add what you buy below, or load the worked example under Data & scope.");
      td.colSpan = 8;
      tr.appendChild(td);
      body.appendChild(tr);
    }
    t.appendChild(body);
  }

  // unitPriceOf mirrors the Go side: a pack of a kilo or more reads per kilo,
  // a smaller pack reads per gram.
  function unitPriceOf(ing) {
    if (!ing.priced || !ing.packSize.milli) return "no price entered";
    var per = ing.packSize.measure === "count" ? "pc"
      : ing.packSize.measure === "volume" ? (ing.packSize.milli >= 1000000 ? "l" : "ml")
        : (ing.packSize.milli >= 1000000 ? "kg" : "g");
    var cost = Math.round(ing.packPrice * UNIT_MILLI[per] / ing.packSize.milli);
    return cash(cost) + " per " + per;
  }

  function yieldText(ing) {
    if (!ing.yield || !ing.yield.steps || !ing.yield.steps.length) return "no loss recorded";
    var bp = 10000;
    var parts = ing.yield.steps.map(function (s) {
      bp = Math.round(bp * s.bp / 10000);
      return s.label + " " + pct(s.bp) + (s.source ? "" : " (no source)");
    });
    return parts.join(" then ") + " = " + pct(bp) + " to the plate";
  }

  function provenanceOf(ing) {
    if (!ing.priced) return "no price entered";
    if (ing.example) return "EXAMPLE figure shipped with the tool — replace with your own";
    var bits = [];
    if (ing.priceSource) bits.push(ing.priceSource);
    if (ing.priceAsOf) bits.push(ing.priceAsOf); else bits.push("no date recorded");
    return bits.join(", ");
  }

  function yieldRows(steps) {
    var host = $("ing-yield-rows");
    clear(host);
    for (var i = 0; i < 3; i++) {
      var s = steps && steps[i] ? steps[i] : { label: "", bp: 0, source: "" };
      var row = el("div", "yrow");
      var label = document.createElement("input");
      label.type = "text";
      label.maxLength = 60;
      label.placeholder = i === 0 ? "trim, peel, bone" : (i === 1 ? "cook" : "drain");
      label.value = s.label || "";
      label.setAttribute("aria-label", "Yield step " + (i + 1) + " name");
      var bp = document.createElement("input");
      bp.type = "text";
      bp.placeholder = "%";
      bp.value = s.bp ? pct(s.bp).replace("%", "") : "";
      bp.setAttribute("aria-label", "Yield step " + (i + 1) + " per cent");
      var src = document.createElement("input");
      src.type = "text";
      src.maxLength = 120;
      src.placeholder = "where this figure came from";
      src.value = s.source || "";
      src.setAttribute("aria-label", "Yield step " + (i + 1) + " source");
      row.appendChild(label);
      row.appendChild(bp);
      row.appendChild(src);
      host.appendChild(row);
    }
  }

  function fillIngredientForm(ing) {
    $("ing-form-title").textContent = "Edit " + ing.name;
    $("ing-key").value = ing.key;
    $("ing-name").value = ing.name;
    $("ing-group").value = ing.group || "";
    $("ing-pack-label").value = ing.packLabel || "";
    var unit = readableUnit(ing.packSize);
    $("ing-pack-unit").value = unit;
    $("ing-pack-size").value = qtyValue(ing.packSize, unit);
    $("ing-unpriced").checked = !ing.priced;
    $("ing-price").value = ing.priced ? money(ing.packPrice) : "";
    $("ing-price-source").value = ing.example ? "" : (ing.priceSource || "");
    $("ing-price-date").value = ing.priceAsOf || "";
    $("ing-note").value = ing.note || "";
    yieldRows(ing.yield ? ing.yield.steps : []);
    togglePriceRow();
    $("ing-form").scrollIntoView({ block: "start", behavior: "smooth" });
  }

  function resetIngredientForm() {
    $("ing-form-title").textContent = "Add an ingredient";
    $("ing-form").reset();
    $("ing-key").value = "";
    $("ing-pack-unit").value = "kg";
    yieldRows([]);
    togglePriceRow();
  }

  function togglePriceRow() {
    var off = $("ing-unpriced").checked;
    $("ing-price-row").hidden = off;
    $("ing-price").required = !off;
  }

  function parsePercentField(value) {
    var raw = String(value || "").trim();
    if (!raw) return 0;
    var n = Number(raw);
    if (!isFinite(n)) throw new Error("\"" + raw + "\" is not a percentage");
    return Math.round(n * 100);
  }
  function parseMoneyField(value, what) {
    var raw = String(value || "").trim().replace(/,/g, "");
    if (!raw) throw new Error(what + " is empty");
    if (!/^\d+(\.\d{1,2})?$/.test(raw)) throw new Error("\"" + raw + "\" is not an amount: write it as 1350 or 1350.50");
    var parts = raw.split(".");
    var paise = parts[1] ? (parts[1] + "00").slice(0, 2) : "00";
    return Number(parts[0]) * 100 + Number(paise);
  }
  function parseQuantityField(value, unit, what) {
    var raw = String(value || "").trim();
    if (!/^\d+(\.\d{1,6})?$/.test(raw)) throw new Error(what + ": \"" + raw + "\" is not a quantity");
    var per = UNIT_MILLI[unit];
    if (!per) throw new Error("\"" + unit + "\" is not a unit this tool knows");
    var parts = raw.split(".");
    var frac = parts[1] ? (parts[1] + "000000").slice(0, 6) : "000000";
    var milli = Math.round((Number(parts[0]) + Number(frac) / 1000000) * per);
    if (milli <= 0) throw new Error(what + " cannot be nothing");
    return { milli: milli, measure: measureOfUnit(unit) };
  }
  function measureOfUnit(unit) {
    var found = "";
    S.measures.forEach(function (m) {
      m.units.forEach(function (u) { if (u.unit === unit) found = m.measure; });
    });
    if (!found) throw new Error("\"" + unit + "\" is not a unit this tool knows");
    return found;
  }

  function submitIngredient(event) {
    event.preventDefault();
    try {
      var unpriced = $("ing-unpriced").checked;
      var unit = $("ing-pack-unit").value;
      var steps = [];
      var rows = $("ing-yield-rows").querySelectorAll(".yrow");
      for (var i = 0; i < rows.length; i++) {
        var inputs = rows[i].querySelectorAll("input");
        var label = inputs[0].value.trim();
        var bp = parsePercentField(inputs[1].value);
        if (!label && !bp) continue;
        if (!label) throw new Error("a yield step needs a name — trim, peel, cook, drain");
        if (!bp) throw new Error("the yield step \"" + label + "\" needs a percentage");
        steps.push({ label: label, bp: bp, source: inputs[2].value.trim() });
      }
      var payload = {
        key: $("ing-key").value,
        name: $("ing-name").value.trim(),
        group: $("ing-group").value.trim(),
        packLabel: $("ing-pack-label").value.trim(),
        packSize: parseQuantityField($("ing-pack-size").value, unit, "the pack size"),
        packPrice: unpriced ? 0 : parseMoneyField($("ing-price").value, "the pack price"),
        priced: !unpriced,
        priceSource: unpriced ? "" : $("ing-price-source").value.trim(),
        priceAsOf: unpriced ? "" : $("ing-price-date").value,
        yield: { steps: steps },
        example: false,
        note: $("ing-note").value.trim()
      };
      api("PUT", "api/ingredient", payload)
        .then(function (saved) {
          resetIngredientForm();
          return load("Saved " + saved.name + ".", "ok");
        })
        .catch(function (err) { flash(err.message, "bad"); });
    } catch (err) {
      flash(err.message, "bad");
    }
  }

  function removeIngredient(ing) {
    var used = S.usedBy[ing.key] || [];
    var warning = used.length
      ? "Delete " + ing.name + "? It is still in " + used.join(", ") + ". Those lines will report as uncosted rather than disappearing."
      : "Delete " + ing.name + "?";
    if (!window.confirm(warning)) return;
    api("DELETE", "api/ingredient?key=" + encodeURIComponent(ing.key))
      .then(function () { return load("Deleted " + ing.name + ".", "ok"); })
      .catch(function (err) { flash(err.message, "bad"); });
  }

  /* ---------- dishes ---------- */
  function renderDishes() {
    var t = $("dish-table");
    clear(t);
    var head = el("thead"), hr = el("tr");
    ["Dish", "Course", "Take-up", "Ingredients", "Allergen note (yours)", ""].forEach(function (h) { hr.appendChild(el("th", null, h)); });
    head.appendChild(hr);
    t.appendChild(head);
    var body = el("tbody");
    S.menu.dishes.forEach(function (dish) {
      var tr = el("tr");
      var name = el("td");
      name.appendChild(el("span", null, dish.name));
      if (dish.note) name.appendChild(el("span", "sub2", dish.note));
      tr.appendChild(name);
      tr.appendChild(el("td", null, dish.course || "—"));
      tr.appendChild(el("td", "mono", pct(dish.takeUp)));
      var lines = el("td");
      lines.appendChild(el("span", null, dish.lines.length + " line(s)"));
      lines.appendChild(el("span", "sub2", dish.lines.map(function (l) {
        var ing = findIngredient(l.ingredient);
        return (ing ? ing.name : l.ingredient + " (not in the book)") + " " + qtyText(l.qty);
      }).join(", ")));
      tr.appendChild(lines);
      tr.appendChild(el("td", null, dish.allergens || "—"));
      var acts = el("td", "acts");
      var edit = el("button", null, "Edit");
      edit.type = "button";
      edit.addEventListener("click", function () { fillDishForm(dish); });
      acts.appendChild(edit);
      var del = el("button", "danger", "Delete");
      del.type = "button";
      del.addEventListener("click", function () { removeDish(dish); });
      acts.appendChild(del);
      tr.appendChild(acts);
      body.appendChild(tr);
    });
    if (!S.menu.dishes.length) {
      var tr = el("tr");
      var td = el("td", "empty", "No dishes yet. Add one below once the price book has the ingredients it needs.");
      td.colSpan = 6;
      tr.appendChild(td);
      body.appendChild(tr);
    }
    t.appendChild(body);
    renderBom();
  }

  function findIngredient(key) {
    var found = null;
    S.book.ingredients.forEach(function (i) { if (i.key === key) found = i; });
    return found;
  }

  function renderBom() {
    var t = $("bom-table");
    clear(t);
    var head = el("thead"), hr = el("tr");
    ["Ingredient", "On the plate", "Unit", "Scaling with headcount", "Portions a batch", "Note", ""].forEach(function (h) { hr.appendChild(el("th", null, h)); });
    head.appendChild(hr);
    t.appendChild(head);
    var body = el("tbody");

    bom.forEach(function (row, index) {
      var tr = el("tr");

      var pick = document.createElement("select");
      pick.appendChild(option("", "— choose an ingredient —"));
      S.book.ingredients.forEach(function (i) {
        pick.appendChild(option(i.key, i.name + (i.priced ? "" : " (no price entered)")));
      });
      if (row.ingredient && !findIngredient(row.ingredient)) {
        pick.appendChild(option(row.ingredient, row.ingredient + " (not in the price book)"));
      }
      pick.value = row.ingredient || "";
      pick.setAttribute("aria-label", "Ingredient for line " + (index + 1));
      pick.addEventListener("change", function () {
        row.ingredient = pick.value;
        var ing = findIngredient(pick.value);
        if (ing) {
          // Default the unit to the measure the ingredient is bought in: the
          // conversion the tool refuses is the one across measures, so the
          // form starts on the side that works.
          row.unit = ing.packSize.measure === "volume" ? "ml" : (ing.packSize.measure === "count" ? "pc" : "g");
          renderBom();
        }
      });
      var cell = el("td");
      cell.appendChild(pick);
      var ing = findIngredient(row.ingredient);
      if (ing) cell.appendChild(el("span", "sub2", "bought as " + (ing.packLabel ? ing.packLabel + " — " : "") + qtyText(ing.packSize) + ", measured by " + ing.packSize.measure));
      tr.appendChild(cell);

      var qty = document.createElement("input");
      qty.type = "text";
      qty.value = row.value || "";
      qty.placeholder = "180";
      qty.setAttribute("aria-label", "Quantity for line " + (index + 1));
      qty.addEventListener("input", function () { row.value = qty.value; });
      var qtyCell = el("td", "qty");
      qtyCell.appendChild(qty);
      tr.appendChild(qtyCell);

      var unit = document.createElement("select");
      S.measures.forEach(function (m) {
        var g = document.createElement("optgroup");
        g.label = m.label;
        m.units.forEach(function (u) { g.appendChild(option(u.unit, u.unit)); });
        unit.appendChild(g);
      });
      unit.value = row.unit || "g";
      unit.setAttribute("aria-label", "Unit for line " + (index + 1));
      unit.addEventListener("change", function () { row.unit = unit.value; });
      var unitCell = el("td", "unit");
      unitCell.appendChild(unit);
      tr.appendChild(unitCell);

      var scale = document.createElement("select");
      S.scales.forEach(function (s) { scale.appendChild(option(s.mode, s.label)); });
      scale.value = row.scale || "per-portion";
      scale.setAttribute("aria-label", "Scaling for line " + (index + 1));
      scale.addEventListener("change", function () { row.scale = scale.value; renderBom(); });
      var scaleCell = el("td");
      scaleCell.appendChild(scale);
      tr.appendChild(scaleCell);

      var batchCell = el("td", "batch");
      if (row.scale === "per-batch") {
        var batch = document.createElement("input");
        batch.type = "number";
        batch.min = "1";
        batch.max = "10000";
        batch.value = row.batchPortions || "";
        batch.placeholder = "40";
        batch.setAttribute("aria-label", "Portions a batch for line " + (index + 1));
        batch.addEventListener("input", function () { row.batchPortions = batch.value; });
        batchCell.appendChild(batch);
      } else {
        batchCell.appendChild(el("span", "sub2", "—"));
      }
      tr.appendChild(batchCell);

      var note = document.createElement("input");
      note.type = "text";
      note.maxLength = 200;
      note.value = row.note || "";
      note.setAttribute("aria-label", "Note for line " + (index + 1));
      note.addEventListener("input", function () { row.note = note.value; });
      var noteCell = el("td");
      noteCell.appendChild(note);
      tr.appendChild(noteCell);

      var acts = el("td", "acts");
      var drop = el("button", "danger", "Remove");
      drop.type = "button";
      drop.addEventListener("click", function () { bom.splice(index, 1); renderBom(); });
      acts.appendChild(drop);
      tr.appendChild(acts);
      body.appendChild(tr);
    });

    if (!bom.length) {
      var tr = el("tr");
      var td = el("td", "empty", "No ingredient lines yet. Quantities here are what reaches the plate; what has to be bought is worked out from the yield.");
      td.colSpan = 7;
      tr.appendChild(td);
      body.appendChild(tr);
    }
    t.appendChild(body);
  }

  function fillDishForm(dish) {
    $("dish-form-title").textContent = "Edit " + dish.name;
    $("dish-key").value = dish.key;
    $("dish-name").value = dish.name;
    $("dish-course").value = dish.course || "";
    $("dish-takeup").value = pct(dish.takeUp).replace("%", "");
    $("dish-allergens").value = dish.allergens || "";
    $("dish-note").value = dish.note || "";
    bom = dish.lines.map(function (l) {
      var unit = readableUnit(l.qty);
      return {
        ingredient: l.ingredient,
        value: qtyValue(l.qty, unit),
        unit: unit,
        scale: l.scale,
        batchPortions: l.batchPortions || "",
        note: l.note || ""
      };
    });
    renderBom();
    $("dish-form").scrollIntoView({ block: "start", behavior: "smooth" });
  }

  function resetDishForm() {
    $("dish-form-title").textContent = "Add a dish";
    $("dish-form").reset();
    $("dish-key").value = "";
    $("dish-takeup").value = "100";
    bom = [];
    renderBom();
  }

  function submitDish(event) {
    event.preventDefault();
    try {
      var takeUp = parsePercentField($("dish-takeup").value);
      if (!takeUp) throw new Error("say what share of the guests take this dish — 100 if everybody does");
      var lines = bom.map(function (row, index) {
        if (!row.ingredient) throw new Error("line " + (index + 1) + " has no ingredient chosen");
        var line = {
          ingredient: row.ingredient,
          qty: parseQuantityField(row.value, row.unit, "line " + (index + 1)),
          scale: row.scale || "per-portion",
          batchPortions: 0,
          note: row.note || ""
        };
        if (line.scale === "per-batch") {
          line.batchPortions = Number(row.batchPortions) || 0;
          if (!line.batchPortions) throw new Error("line " + (index + 1) + " steps up a batch at a time, so it needs how many portions one batch yields");
        }
        return line;
      });
      var payload = {
        key: $("dish-key").value,
        name: $("dish-name").value.trim(),
        course: $("dish-course").value.trim(),
        lines: lines,
        takeUp: takeUp,
        allergens: $("dish-allergens").value.trim(),
        note: $("dish-note").value.trim()
      };
      api("PUT", "api/dish", payload)
        .then(function (saved) {
          resetDishForm();
          return load("Saved " + saved.name + ".", "ok");
        })
        .catch(function (err) { flash(err.message, "bad"); });
    } catch (err) {
      flash(err.message, "bad");
    }
  }

  function removeDish(dish) {
    if (!window.confirm("Delete " + dish.name + "? It comes off the event menu with it.")) return;
    api("DELETE", "api/dish?key=" + encodeURIComponent(dish.key))
      .then(function () { return load("Deleted " + dish.name + ".", "ok"); })
      .catch(function (err) { flash(err.message, "bad"); });
  }

  /* ---------- the event ---------- */
  function renderEvent() {
    var ev = S.event;
    $("ev-name").value = ev.name || "";
    $("ev-client").value = ev.client || "";
    $("ev-venue").value = ev.venue || "";
    $("ev-date").value = ev.date || "";
    $("ev-heads").value = ev.headcount;
    $("ev-currency").value = ev.currency;
    $("ev-markup").value = pct(ev.markup).replace("%", "");
    $("ev-step").value = money(ev.priceStep);
    $("ev-note").value = ev.note || "";

    var tax = $("ev-tax");
    clear(tax);
    S.taxes.forEach(function (t) {
      tax.appendChild(option(t.key, t.label + (t.confirmed ? (t.bp ? " — confirmed at " + pct(t.bp) : "") : " — NOT CONFIRMED")));
    });
    tax.value = ev.taxKey;

    var host = $("ev-dishes");
    clear(host);
    if (!S.menu.dishes.length) {
      host.appendChild(el("p", "empty", "No dishes on the menu yet."));
      return;
    }
    S.menu.dishes.forEach(function (dish) {
      var label = el("label");
      var box = document.createElement("input");
      box.type = "checkbox";
      box.value = dish.key;
      box.checked = ev.dishes.indexOf(dish.key) >= 0;
      label.appendChild(box);
      label.appendChild(el("span", null, dish.name + " — " + pct(dish.takeUp) + " of guests, " + dish.lines.length + " ingredients"));
      host.appendChild(label);
    });
  }

  function submitEvent(event) {
    event.preventDefault();
    try {
      var dishes = [];
      var boxes = $("ev-dishes").querySelectorAll("input[type=checkbox]");
      for (var i = 0; i < boxes.length; i++) {
        if (boxes[i].checked) dishes.push(boxes[i].value);
      }
      var payload = {
        name: $("ev-name").value.trim(),
        client: $("ev-client").value.trim(),
        venue: $("ev-venue").value.trim(),
        date: $("ev-date").value,
        headcount: Number($("ev-heads").value) || 0,
        dishes: dishes,
        markup: parsePercentField($("ev-markup").value),
        taxKey: $("ev-tax").value,
        priceStep: parseMoneyField($("ev-step").value, "the rounding step"),
        currency: $("ev-currency").value,
        note: $("ev-note").value.trim()
      };
      api("PUT", "api/event", payload)
        .then(function () { return load("Re-costed for " + payload.headcount + " guests.", "ok"); })
        .catch(function (err) { flash(err.message, "bad"); });
    } catch (err) {
      flash(err.message, "bad");
    }
  }

  /* ---------- tax & rules ---------- */
  function renderTax() {
    var host = $("tax-cards");
    clear(host);
    S.taxes.forEach(function (t) {
      if (t.key === "none") return;
      var card = el("div", "taxcard" + (t.confirmed ? " confirmed" : ""));
      var h = el("h3");
      h.appendChild(el("span", null, t.label));
      h.appendChild(el("span", "chip " + (t.confirmed ? "green" : "red"), t.confirmed ? "confirmed" : "NOT CONFIRMED"));
      card.appendChild(h);
      card.appendChild(el("p", "inst", "Where the rate is prescribed: " + t.instrument));
      card.appendChild(el("p", "note2", t.note));

      var fields = el("div", "fields");
      var rateField = el("div", "field");
      var rateLabel = el("label", null, "Rate");
      rateLabel.setAttribute("for", "tax-bp-" + t.key);
      rateField.appendChild(rateLabel);
      var rateWrap = el("div", "inp");
      var rate = document.createElement("input");
      rate.type = "text";
      rate.id = "tax-bp-" + t.key;
      rate.value = t.bp ? pct(t.bp).replace("%", "") : "";
      rate.placeholder = "ask your accountant";
      rateWrap.appendChild(rate);
      rateWrap.appendChild(el("span", "suf", "%"));
      rateField.appendChild(rateWrap);
      fields.appendChild(rateField);

      var byField = el("div", "field");
      var byLabel = el("label", null, "Who confirmed it, and when");
      byLabel.setAttribute("for", "tax-by-" + t.key);
      byField.appendChild(byLabel);
      var byWrap = el("div", "inp");
      var by = document.createElement("input");
      by.type = "text";
      by.id = "tax-by-" + t.key;
      by.maxLength = 200;
      by.value = t.confirmedBy || "";
      by.placeholder = "our CA, in writing, 12 December";
      byWrap.appendChild(by);
      byField.appendChild(byWrap);
      fields.appendChild(byField);

      var save = el("button", "btn primary", "Confirm this rate");
      save.type = "button";
      save.addEventListener("click", function () {
        try {
          api("PUT", "api/tax", {
            key: t.key,
            label: "",
            market: "",
            bp: parsePercentField(rate.value),
            confirmed: true,
            confirmedBy: by.value.trim(),
            instrument: "",
            note: ""
          }).then(function () { return load("Rate confirmed for " + t.label + ".", "ok"); })
            .catch(function (err) { flash(err.message, "bad"); });
        } catch (err) { flash(err.message, "bad"); }
      });
      fields.appendChild(save);
      card.appendChild(fields);
      host.appendChild(card);
    });

    var comps = $("companions");
    clear(comps);
    S.companions.forEach(function (c) {
      var box = el("div", "feat");
      box.appendChild(el("h3", null, c.title));
      box.appendChild(el("p", null, c.does));
      box.appendChild(el("p", null, c.url));
      comps.appendChild(box);
    });
  }

  /* ---------- wiring ---------- */
  var tabs = document.querySelectorAll(".tabs button");
  for (var i = 0; i < tabs.length; i++) {
    tabs[i].addEventListener("click", function (e) {
      var want = e.currentTarget.getAttribute("data-tab");
      for (var j = 0; j < tabs.length; j++) {
        var mine = tabs[j].getAttribute("data-tab");
        tabs[j].setAttribute("aria-pressed", mine === want ? "true" : "false");
        $("panel-" + mine).hidden = mine !== want;
      }
      flash("");
    });
  }

  $("ing-form").addEventListener("submit", submitIngredient);
  $("ing-reset").addEventListener("click", resetIngredientForm);
  $("ing-unpriced").addEventListener("change", togglePriceRow);
  $("dish-form").addEventListener("submit", submitDish);
  $("dish-reset").addEventListener("click", resetDishForm);
  $("bom-add").addEventListener("click", function () {
    bom.push({ ingredient: "", value: "", unit: "g", scale: "per-portion", batchPortions: "", note: "" });
    renderBom();
  });
  $("event-form").addEventListener("submit", submitEvent);
  $("load-example").addEventListener("click", function () {
    if (!window.confirm("Load the worked example? It replaces the price book and the menu with the tool's example figures, every one of them marked as an example.")) return;
    api("POST", "api/example?mode=load")
      .then(function () { return load("The worked example is loaded. Every figure in it is an example, so the quote is stamped DRAFT.", "ok"); })
      .catch(function (err) { flash(err.message, "bad"); });
  });
  $("clear-example").addEventListener("click", function () {
    if (!window.confirm("Remove every figure this tool shipped? Anything you entered yourself stays.")) return;
    api("POST", "api/example?mode=clear")
      .then(function (out) { return load("Removed " + out.removed + " example figure(s).", "ok"); })
      .catch(function (err) { flash(err.message, "bad"); });
  });
  var printer = document.querySelector("[data-print]");
  if (printer) printer.addEventListener("click", function () { window.print(); });

  yieldRows([]);
  load();
})();
