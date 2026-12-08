/* EWT Rate Finder, QAP & 2307 Prep — the local interface.
 *
 * Every rule and every peso of arithmetic lives in the Go package behind /api.
 * This file reads the answers and draws them; it works nothing out for itself,
 * so there is no second copy of the ATC schedule, the tier rules or the
 * rounding to drift out of step with the one that is tested. Amounts cross the
 * wire as whole centavos in integers and are only ever formatted here — never
 * added, multiplied or parsed into a float.
 *
 * Everything is built with createElement and textContent rather than
 * innerHTML: a supplier's registered name is whatever the owner typed, and it
 * goes into the page as text and never as markup. */
(function () {
  "use strict";

  /* ---------- small helpers ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function clear(node) {
    while (node.firstChild) node.removeChild(node.firstChild);
  }

  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }

  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function query(params) {
    var parts = [];
    Object.keys(params).forEach(function (key) {
      var value = params[key];
      if (value === undefined || value === null || value === "") return;
      parts.push(encodeURIComponent(key) + "=" + encodeURIComponent(value));
    });
    return parts.length ? "?" + parts.join("&") : "";
  }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      var type = response.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") < 0) {
        if (!response.ok) throw new Error("the tool returned " + response.status);
        return response.text();
      }
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  /* Centavos in, pesos out. Integer arithmetic only: a tax figure is never put
     through a float on its way to the screen. */
  function pesos(centavos) {
    var n = Number(centavos) || 0;
    var sign = n < 0 ? "-" : "";
    if (n < 0) n = -n;
    var whole = String(Math.floor(n / 100));
    var frac = String(n % 100);
    if (frac.length < 2) frac = "0" + frac;
    var grouped = "";
    for (var i = 0; i < whole.length; i++) {
      if (i > 0 && (whole.length - i) % 3 === 0) grouped += ",";
      grouped += whole.charAt(i);
    }
    return sign + grouped + "." + frac;
  }

  function peso(centavos) { return "₱" + pesos(centavos); }

  /* Basis points in, a percentage out: 150 is "1.5%". */
  function rate(bp) {
    var n = Number(bp) || 0;
    var frac = String(n % 100);
    if (frac.length < 2) frac = "0" + frac;
    var out = Math.floor(n / 100) + "." + frac;
    out = out.replace(/0+$/, "").replace(/\.$/, "");
    return out + "%";
  }

  function monthName(ym) {
    var names = ["January", "February", "March", "April", "May", "June",
      "July", "August", "September", "October", "November", "December"];
    var parts = String(ym || "").split("-");
    if (parts.length !== 2) return ym || "";
    var i = Number(parts[1]) - 1;
    return (names[i] || parts[1]) + " " + parts[0];
  }

  /* A TIN as it is written on a form: 123-456-789-000. */
  function tin(digits) {
    var s = String(digits || "");
    if (s.length < 9) return s;
    var out = s.slice(0, 3) + "-" + s.slice(3, 6) + "-" + s.slice(6, 9);
    return s.length > 9 ? out + "-" + s.slice(9) : out;
  }

  function tierWord(tier) {
    if (tier === "lower") return "lower";
    if (tier === "higher") return "higher";
    return "one rate";
  }

  /* ---------- state the page keeps ---------- */

  var state = null;   // the last /api/state payload
  var report = null;  // the last /api/quarter payload
  var current = "finder";

  function natureLabel(key) {
    if (!state) return key;
    for (var i = 0; i < state.natures.length; i++) {
      if (state.natures[i].key === key) return state.natures[i].label;
    }
    return key;
  }

  function payeeOf(id) {
    if (!state) return null;
    for (var i = 0; i < state.payees.length; i++) {
      if (state.payees[i].id === id) return state.payees[i];
    }
    return null;
  }

  function payeeName(payee) {
    if (!payee) return "";
    if (payee.kind === "nonindividual") return payee.registeredName;
    var name = payee.lastName + ", " + payee.firstName;
    if (payee.middleName) name += " " + payee.middleName;
    return name;
  }

  function scope() {
    return { year: byId("q-year").value, q: byId("q-q").value, asOf: byId("asof").value || undefined };
  }

  /* ---------- tabs ---------- */

  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));

  function show(name) {
    current = name;
    tabs.forEach(function (button) {
      var on = button.getAttribute("data-tab") === name;
      button.setAttribute("aria-pressed", on ? "true" : "false");
      var panel = byId("panel-" + button.getAttribute("data-tab"));
      if (panel) panel.hidden = !on;
    });
    flash("");
  }

  tabs.forEach(function (button) {
    button.addEventListener("click", function () { show(button.getAttribute("data-tab")); });
  });

  /* ---------- selects fed from /api/state ---------- */

  function fillNatures() {
    [byId("f-nature"), byId("rt-nature")].forEach(function (select) {
      var keep = select.value;
      clear(select);
      state.natures.forEach(function (nature) {
        var option = el("option", null, nature.label + (nature.topAgentOnly ? " (top withholding agents)" : ""));
        option.value = nature.key;
        select.appendChild(option);
      });
      if (keep) select.value = keep;
    });
    drawCovers();
  }

  function fillPayeeSelects() {
    var sorted = state.payees.slice().sort(function (a, b) {
      return payeeName(a).localeCompare(payeeName(b));
    });
    [["f-payee", "— not on my list yet —"], ["pm-payee", "— choose a supplier —"]].forEach(function (pair) {
      var select = byId(pair[0]);
      var keep = select.value;
      clear(select);
      var first = el("option", null, pair[1]);
      first.value = "";
      select.appendChild(first);
      sorted.forEach(function (payee) {
        var option = el("option", null, payeeName(payee));
        option.value = payee.id;
        select.appendChild(option);
      });
      select.value = keep;
    });
    byId("f-profile").hidden = byId("f-payee").value !== "";
  }

  /* The ATC list a payment may carry: the codes in the book whose second
     letter matches the chosen supplier. */
  function fillATCs() {
    var select = byId("pm-atc");
    var keep = select.value;
    var payee = payeeOf(byId("pm-payee").value);
    clear(select);
    state.rates.forEach(function (r) {
      if (payee && r.payee !== payee.kind) return;
      var text = r.atc + " · " + natureLabel(r.nature) + " · " + rate(r.bp);
      if (r.tier) text += " (" + tierWord(r.tier) + ")";
      var option = el("option", null, text);
      option.value = r.atc;
      select.appendChild(option);
    });
    select.value = keep;
    if (!select.value && select.options.length) select.selectedIndex = 0;
  }

  function fillRemittanceMonths() {
    var select = byId("rm-month");
    var keep = select.value;
    clear(select);
    if (!report) return;
    // Only the first two months of a quarter carry a 0619-E.
    for (var i = 0; i < 2; i++) {
      var option = el("option", null, monthName(report.months[i].month));
      option.value = report.months[i].month;
      select.appendChild(option);
    }
    select.value = keep;
    if (!select.value && select.options.length) select.selectedIndex = 0;
  }

  function drawCovers() {
    var box = byId("f-covers");
    clear(box);
    var key = byId("f-nature").value;
    for (var i = 0; i < state.natures.length; i++) {
      if (state.natures[i].key !== key) continue;
      var nature = state.natures[i];
      box.appendChild(document.createTextNode(nature.covers || ""));
      if (nature.topAgentOnly && !state.payor.topWithholdingAgent) {
        box.appendChild(el("span", "caveat", "Only a top withholding agent withholds under this item, and you are not marked as one under Payor & settings."));
      }
      if (nature.caveat) box.appendChild(el("span", "caveat", nature.caveat));
      return;
    }
  }

  /* ---------- the rate finder ---------- */

  function runFinder() {
    var params = { nature: byId("f-nature").value, amount: byId("f-amount").value };
    if (byId("f-vatinc").checked) params.vatInclusive = "1";
    var id = byId("f-payee").value;
    if (id) {
      params.payeeId = id;
    } else {
      params.kind = byId("f-kind").value;
      if (byId("f-sworn").checked) params.sworn = "1";
      if (byId("f-over").checked) params.over = "1";
      if (byId("f-vat").checked) params.vat = "1";
      if (byId("f-regular").checked) params.regular = "1";
    }
    api("GET", "api/find" + query(params)).then(drawFinding).catch(fail);
  }

  function drawFinding(finding) {
    flash("");
    var box = byId("f-result");
    clear(box);
    var card = el("div", "finding " + (finding.withhold ? "yes" : "no"));

    if (finding.withhold) {
      card.appendChild(el("div", "k", "Withhold"));
      card.appendChild(el("div", "v", peso(finding.tax)));
      var dl = el("dl");
      [["ATC", finding.rate.atc, "atc"],
        ["Rate", rate(finding.rate.bp), null],
        ["Tax base", peso(finding.base), null],
        ["Pay the supplier", peso(finding.net), null]].forEach(function (row) {
        var div = el("div");
        div.appendChild(el("dt", null, row[0]));
        div.appendChild(el("dd", row[2], row[1]));
        dl.appendChild(div);
      });
      card.appendChild(dl);
    } else {
      card.appendChild(el("div", "k", finding.nature.label));
      card.appendChild(el("div", "v", "Nothing to withhold"));
    }

    var reasons = el("ul", "reasons");
    (finding.reasons || []).forEach(function (text) { reasons.appendChild(el("li", null, text)); });
    if (finding.withhold) {
      reasons.appendChild(el("li", null, finding.nature.label + " · " +
        (finding.rate.payee === "individual" ? "individual payee" : "non-individual payee") +
        (finding.rate.tier ? " · " + tierWord(finding.rate.tier) + " of the two rates" : "") +
        (finding.rate.custom ? " · from your own rate book line" : "")));
    }
    if (finding.nature.caveat) reasons.appendChild(el("li", null, finding.nature.caveat));
    if (reasons.firstChild) card.appendChild(reasons);
    box.appendChild(card);
  }

  byId("f-run").addEventListener("click", runFinder);
  byId("f-amount").addEventListener("keydown", function (e) { if (e.key === "Enter") runFinder(); });
  byId("f-nature").addEventListener("change", drawCovers);
  byId("f-payee").addEventListener("change", function () {
    byId("f-profile").hidden = byId("f-payee").value !== "";
  });

  /* ---------- suppliers ---------- */

  function payeeFormKind() {
    var individual = byId("py-kind").value === "individual";
    byId("py-indiv").hidden = !individual;
    byId("py-corp").hidden = individual;
  }

  function resetPayeeForm() {
    byId("py-id").value = "";
    ["py-tin", "py-regname", "py-last", "py-first", "py-middle", "py-address", "py-zip"].forEach(function (id) {
      byId(id).value = "";
    });
    ["py-sworn", "py-over", "py-vat", "py-regular"].forEach(function (id) { byId(id).checked = false; });
    byId("py-kind").value = "individual";
    payeeFormKind();
  }

  function editPayee(payee) {
    byId("py-id").value = payee.id;
    byId("py-kind").value = payee.kind;
    byId("py-tin").value = payee.tin || "";
    byId("py-regname").value = payee.registeredName || "";
    byId("py-last").value = payee.lastName || "";
    byId("py-first").value = payee.firstName || "";
    byId("py-middle").value = payee.middleName || "";
    byId("py-address").value = payee.address || "";
    byId("py-zip").value = payee.zip || "";
    byId("py-sworn").checked = !!payee.swornDeclaration;
    byId("py-over").checked = !!payee.overThreshold;
    byId("py-vat").checked = !!payee.vatRegistered;
    byId("py-regular").checked = !!payee.regularSupplier;
    payeeFormKind();
    show("payees");
    window.scrollTo(0, 0);
  }

  function basisChips(payee) {
    var box = el("span");
    function add(text, tone) {
      box.appendChild(el("span", "chip " + tone, text));
      box.appendChild(document.createTextNode(" "));
    }
    if (payee.kind === "individual" && payee.vatRegistered) add("VAT-registered", "amber");
    if (payee.overThreshold) add("over the threshold", "amber");
    if (payee.swornDeclaration) add("sworn declaration", "green");
    else add("no sworn declaration", "amber");
    if (payee.regularSupplier) add("regular supplier", "tool");
    return box;
  }

  function drawPayees() {
    var body = byId("payee-table").tBodies[0];
    clear(body);
    var sorted = state.payees.slice().sort(function (a, b) {
      return payeeName(a).localeCompare(payeeName(b));
    });
    sorted.forEach(function (payee) {
      var tr = el("tr");
      tr.appendChild(el("td", null, payeeName(payee)));
      tr.appendChild(el("td", "mono", payee.tin ? tin(payee.tin) : "— none on file —"));
      tr.appendChild(el("td", null, payee.kind === "individual" ? "Individual" : "Non-individual"));
      var basis = el("td");
      basis.appendChild(basisChips(payee));
      tr.appendChild(basis);

      var acts = el("td", "acts");
      var edit = el("button", null, "Edit");
      edit.type = "button";
      edit.addEventListener("click", function () { editPayee(payee); });
      acts.appendChild(edit);
      acts.appendChild(document.createTextNode(" "));
      var remove = el("button", "danger", "Remove");
      remove.type = "button";
      remove.addEventListener("click", function () {
        api("DELETE", "api/payee" + query({ id: payee.id }))
          .then(function () { flash("Removed.", "ok"); return refresh(); })
          .catch(fail);
      });
      acts.appendChild(remove);
      tr.appendChild(acts);
      body.appendChild(tr);
    });
    byId("payee-empty").hidden = sorted.length > 0;
    byId("payee-table").parentNode.hidden = sorted.length === 0;
  }

  byId("py-kind").addEventListener("change", payeeFormKind);
  byId("py-reset").addEventListener("click", resetPayeeForm);
  byId("payee-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var payload = {
      id: byId("py-id").value,
      kind: byId("py-kind").value,
      tin: byId("py-tin").value,
      registeredName: byId("py-regname").value,
      lastName: byId("py-last").value,
      firstName: byId("py-first").value,
      middleName: byId("py-middle").value,
      address: byId("py-address").value,
      zip: byId("py-zip").value,
      vatRegistered: byId("py-vat").checked,
      swornDeclaration: byId("py-sworn").checked,
      overThreshold: byId("py-over").checked,
      regularSupplier: byId("py-regular").checked
    };
    api("PUT", "api/payee", payload).then(function () {
      flash("Supplier saved.", "ok");
      resetPayeeForm();
      return refresh();
    }).catch(fail);
  });

  /* ---------- payments ---------- */

  function resetPaymentForm() {
    byId("pm-id").value = "";
    byId("pm-amount").value = "";
    byId("pm-withheld").value = "";
    byId("pm-ref").value = "";
    byId("pm-note").value = "";
    byId("pm-vatinc").checked = false;
    byId("pm-save").textContent = "Save the payment";
  }

  function editPayment(payment) {
    byId("pm-id").value = payment.id;
    byId("pm-date").value = payment.date;
    byId("pm-payee").value = payment.payeeId;
    fillATCs();
    byId("pm-atc").value = payment.atc;
    byId("pm-amount").value = pesos(payment.income);
    byId("pm-vatinc").checked = false;
    byId("pm-withheld").value = pesos(payment.withheld);
    byId("pm-ref").value = payment.reference || "";
    byId("pm-note").value = payment.note || "";
    byId("pm-save").textContent = "Save the change";
    show("payments");
    window.scrollTo(0, 0);
  }

  function drawPayments() {
    var body = byId("pay-table").tBodies[0];
    clear(body);
    byId("pay-quarter").textContent = report.label;
    report.payments.forEach(function (payment) {
      var tr = el("tr", payment.withheld < payment.expected ? "short" : null);
      tr.appendChild(el("td", "mono", payment.date));
      tr.appendChild(el("td", null, payment.payeeName));
      tr.appendChild(el("td", "mono", payment.atc));
      tr.appendChild(el("td", "num", pesos(payment.income)));
      tr.appendChild(el("td", "num", rate(payment.rateBP)));
      tr.appendChild(el("td", "num", pesos(payment.expected)));
      var withheld = el("td", "num", pesos(payment.withheld));
      if (payment.withheld !== payment.expected) {
        withheld.appendChild(el("span", "sub2", (payment.withheld < payment.expected ? "short by " : "over by ") +
          pesos(Math.abs(payment.withheld - payment.expected))));
      }
      tr.appendChild(withheld);
      tr.appendChild(el("td", null, payment.reference || ""));

      var acts = el("td", "acts");
      var edit = el("button", null, "Edit");
      edit.type = "button";
      edit.addEventListener("click", function () { editPayment(payment); });
      acts.appendChild(edit);
      acts.appendChild(document.createTextNode(" "));
      var remove = el("button", "danger", "Delete");
      remove.type = "button";
      remove.addEventListener("click", function () {
        api("DELETE", "api/payment" + query({ id: payment.id }))
          .then(function () { flash("Deleted.", "ok"); return reload(); })
          .catch(fail);
      });
      acts.appendChild(remove);
      tr.appendChild(acts);
      body.appendChild(tr);
    });
    byId("pay-empty").hidden = report.payments.length > 0;
    byId("pay-table").parentNode.hidden = report.payments.length === 0;
    byId("pay-export").href = "api/payments.csv" + query(scope());
  }

  byId("pm-payee").addEventListener("change", fillATCs);
  byId("pm-reset").addEventListener("click", resetPaymentForm);
  byId("pay-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("PUT", "api/payment", {
      id: byId("pm-id").value,
      date: byId("pm-date").value,
      payeeId: byId("pm-payee").value,
      atc: byId("pm-atc").value,
      reference: byId("pm-ref").value,
      note: byId("pm-note").value,
      amount: byId("pm-amount").value,
      vatInclusive: byId("pm-vatinc").checked,
      withheld: byId("pm-withheld").value
    }).then(function (saved) {
      flash("Payment saved: " + peso(saved.withheld) + " withheld on " + saved.date + ".", "ok");
      resetPaymentForm();
      return reload();
    }).catch(fail);
  });

  /* ---------- the quarter ---------- */

  function count(box, label, value, tone) {
    var card = el("div", "c" + (tone ? " " + tone : ""));
    card.appendChild(el("div", "n", value));
    card.appendChild(el("div", "l", label));
    box.appendChild(card);
  }

  function drawQuarter() {
    var counts = byId("q-counts");
    clear(counts);
    count(counts, "income payments", peso(report.totalIncome), "tool");
    count(counts, "tax withheld", peso(report.totalWithheld), "tool");
    count(counts, "remitted on 0619-E", peso(report.totalRemitted));
    count(counts, report.stillDue < 0 ? "over-remitted" : "still due on the 1601-EQ",
      peso(Math.abs(report.stillDue)), report.stillDue > 0 ? "red" : "green");

    var body = byId("q-months").tBodies[0];
    clear(body);
    report.months.forEach(function (month, i) {
      var tr = el("tr");
      tr.appendChild(el("td", null, monthName(month.month)));
      tr.appendChild(el("td", "num", month.count));
      tr.appendChild(el("td", "num", pesos(month.income)));
      tr.appendChild(el("td", "num", pesos(month.withheld)));
      if (i === 2) {
        tr.appendChild(el("td", "num", "—"));
        tr.appendChild(el("td", null, "remitted on the 1601-EQ"));
      } else if (month.remitted) {
        tr.appendChild(el("td", "num", pesos(month.remitted.amount)));
        var cell = el("td");
        cell.appendChild(el("span", "chip green", "recorded" + (month.remitted.paidOn ? " " + month.remitted.paidOn : "")));
        if (month.remitted.reference) cell.appendChild(el("span", "sub2", month.remitted.reference));
        var drop = el("button", "danger", "clear");
        drop.type = "button";
        drop.addEventListener("click", function () {
          api("DELETE", "api/remittance" + query({ month: month.month }))
            .then(function () { flash("Cleared.", "ok"); return reload(); }).catch(fail);
        });
        cell.appendChild(document.createTextNode(" "));
        cell.appendChild(drop);
        tr.appendChild(cell);
      } else {
        tr.appendChild(el("td", "num", "—"));
        var none = el("td");
        none.appendChild(el("span", "chip" + (month.withheld > 0 ? " amber" : ""), "nothing recorded"));
        tr.appendChild(none);
      }
      body.appendChild(tr);
    });

    var schedule = byId("q-schedule").tBodies[0];
    clear(schedule);
    report.schedule.forEach(function (line) {
      var tr = el("tr");
      tr.appendChild(el("td", "mono", line.atc));
      tr.appendChild(el("td", "num", rate(line.rateBP)));
      tr.appendChild(el("td", "num", pesos(line.base)));
      tr.appendChild(el("td", "num", pesos(line.withheld)));
      schedule.appendChild(tr);
    });
    byId("q-schedule-empty").hidden = report.schedule.length > 0;
    byId("q-schedule").parentNode.hidden = report.schedule.length === 0;

    var due = byId("q-due");
    clear(due);
    var panel = el("div", "due");
    var dl = el("dl");
    [["Total taxes withheld for the quarter", peso(report.totalWithheld), null],
      ["Less remitted on the two 0619-E", peso(report.totalRemitted), null],
      [report.stillDue < 0 ? "Over-remitted" : "Still due with the 1601-EQ",
        peso(Math.abs(report.stillDue)), report.stillDue > 0 ? "red" : "green"]].forEach(function (row) {
      var div = el("div");
      div.appendChild(el("dt", null, row[0]));
      div.appendChild(el("dd", row[2], row[1]));
      dl.appendChild(div);
    });
    panel.appendChild(dl);
    panel.appendChild(el("p", null, "This is the arithmetic of the return, from your ledger. Penalties, " +
      "interest and compromise on a late remittance are not computed here."));
    due.appendChild(panel);

    var flags = byId("q-flags");
    clear(flags);
    if (!report.flags.length) {
      flags.appendChild(el("p", "empty", "Nothing flagged: every payment matches its rate, every 0619-E is recorded, and every certificate is either issued or not yet due."));
    } else {
      var list = el("div", "flaglist");
      report.flags.forEach(function (flag) {
        var item = el("div", "f " + flag.level);
        item.appendChild(el("span", "s", flag.subject));
        item.appendChild(document.createTextNode(flag.message));
        list.appendChild(item);
      });
      flags.appendChild(list);
    }

    var deadlines = byId("q-deadlines").tBodies[0];
    clear(deadlines);
    report.deadlines.forEach(function (deadline) {
      var tr = el("tr");
      tr.appendChild(el("td", "mono", deadline.form));
      tr.appendChild(el("td", null, deadline.period));
      tr.appendChild(el("td", null, deadline.what));
      tr.appendChild(el("td", "mono", deadline.statutory));
      var effective = el("td", "mono", deadline.effective);
      if (deadline.effective !== deadline.statutory) effective.appendChild(el("span", "sub2", "moved off a weekend"));
      tr.appendChild(effective);
      deadlines.appendChild(tr);
    });

    fillRemittanceMonths();
  }

  byId("rm-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("PUT", "api/remittance", {
      month: byId("rm-month").value,
      amount: byId("rm-amount").value,
      paidOn: byId("rm-paidon").value,
      reference: byId("rm-ref").value
    }).then(function () {
      flash("Remittance recorded.", "ok");
      byId("rm-amount").value = "";
      byId("rm-ref").value = "";
      return reload();
    }).catch(fail);
  });

  /* ---------- the alphalist ---------- */

  function drawQAP() {
    var heads = document.querySelectorAll("#qap-table th[data-month]");
    for (var i = 0; i < heads.length; i++) {
      heads[i].textContent = monthName(report.months[i].month);
    }
    var body = byId("qap-table").tBodies[0];
    clear(body);
    report.qap.forEach(function (row) {
      var tr = el("tr");
      tr.appendChild(el("td", "num", row.seq));
      tr.appendChild(el("td", "mono", row.tin || "—"));
      tr.appendChild(el("td", "mono", row.branch || ""));
      var name = row.registeredName || (row.lastName + ", " + row.firstName + (row.middleName ? " " + row.middleName : ""));
      tr.appendChild(el("td", null, name));
      tr.appendChild(el("td", "mono", row.atc));
      tr.appendChild(el("td", null, row.nature));
      tr.appendChild(el("td", "num", rate(row.rateBP)));
      for (var m = 0; m < 3; m++) {
        var cell = el("td", "num", pesos(row.income[m]));
        cell.appendChild(el("span", "sub2", pesos(row.withheld[m]) + " withheld"));
        tr.appendChild(cell);
      }
      tr.appendChild(el("td", "num", pesos(row.totalIncome)));
      tr.appendChild(el("td", "num", pesos(row.totalWithheld)));
      body.appendChild(tr);
    });
    byId("qap-empty").hidden = report.qap.length > 0;
    byId("qap-table").parentNode.hidden = report.qap.length === 0;
    byId("qap-export").href = "api/qap.csv" + query(scope());
  }

  byId("qap-print").addEventListener("click", function () { window.print(); });
  byId("certs-print").addEventListener("click", function () { window.print(); });

  /* ---------- the 2307s ---------- */

  function drawCertificates() {
    var box = byId("certs-body");
    clear(box);
    if (!report.certificates.length) {
      box.appendChild(el("p", "empty", "No payments in this quarter, so there is no certificate to issue."));
      return;
    }
    report.certificates.forEach(function (cert) {
      var card = el("div", "cert");
      var head = el("h3");
      head.appendChild(document.createTextNode(cert.payeeName));
      if (cert.issuedOn) head.appendChild(el("span", "chip green", "issued " + cert.issuedOn));
      else if (cert.overdue) head.appendChild(el("span", "chip red", "overdue since " + cert.dueBy));
      else head.appendChild(el("span", "chip amber", "due by " + cert.dueBy));
      card.appendChild(head);

      var id = cert.payee.tin ? tin(cert.payee.tin) : "no TIN on file";
      card.appendChild(el("p", "idline", id + " · " + cert.from + " to " + cert.to +
        " · " + (cert.payee.kind === "individual" ? "individual" : "non-individual")));

      var table = el("table");
      var thead = el("thead");
      var hr = el("tr");
      ["Income payment subject to EWT", "ATC"].forEach(function (text) { hr.appendChild(el("th", null, text)); });
      for (var m = 0; m < 3; m++) hr.appendChild(el("th", null, monthName(report.months[m].month)));
      hr.appendChild(el("th", null, "Total"));
      hr.appendChild(el("th", null, "Tax withheld"));
      thead.appendChild(hr);
      table.appendChild(thead);

      var tbody = el("tbody");
      cert.lines.forEach(function (line) {
        var tr = el("tr");
        tr.appendChild(el("td", null, line.nature || line.atc));
        tr.appendChild(el("td", null, line.atc));
        for (var m = 0; m < 3; m++) tr.appendChild(el("td", null, pesos(line.income[m])));
        tr.appendChild(el("td", null, pesos(line.total)));
        tr.appendChild(el("td", null, pesos(line.withheld)));
        tbody.appendChild(tr);
      });
      var totals = el("tr", "total");
      totals.appendChild(el("td", null, "Total"));
      totals.appendChild(el("td", null, ""));
      totals.appendChild(el("td", null, ""));
      totals.appendChild(el("td", null, ""));
      totals.appendChild(el("td", null, ""));
      totals.appendChild(el("td", null, pesos(cert.totalIncome)));
      totals.appendChild(el("td", null, pesos(cert.totalWithheld)));
      tbody.appendChild(totals);
      table.appendChild(tbody);
      card.appendChild(table);

      var issue = el("div", "issue");
      var field = el("div", "field");
      var label = el("label", null, "Handed to the payee on");
      var inputId = "issued-" + cert.payee.id;
      label.setAttribute("for", inputId);
      field.appendChild(label);
      var wrap = el("div", "inp");
      var input = document.createElement("input");
      input.type = "date";
      input.id = inputId;
      input.value = cert.issuedOn || "";
      wrap.appendChild(input);
      field.appendChild(wrap);
      issue.appendChild(field);

      var save = el("button", "btn ghost", "Save");
      save.type = "button";
      save.addEventListener("click", function () {
        api("PUT", "api/issued", {
          payeeId: cert.payee.id, year: report.quarter.year, q: report.quarter.q,
          issuedOn: input.value
        }).then(function () {
          flash(input.value ? "Marked as issued." : "Cleared.", "ok");
          return reload();
        }).catch(fail);
      });
      issue.appendChild(save);
      card.appendChild(issue);
      box.appendChild(card);
    });
  }

  /* ---------- the rate book ---------- */

  function drawRates() {
    var body = byId("rates-table").tBodies[0];
    clear(body);
    state.rates.forEach(function (r) {
      var tr = el("tr");
      tr.appendChild(el("td", "mono", r.atc));
      tr.appendChild(el("td", null, natureLabel(r.nature)));
      tr.appendChild(el("td", null, r.payee === "individual" ? "Individual" : "Non-individual"));
      tr.appendChild(el("td", null, r.tier ? tierWord(r.tier) : "—"));
      var cell = el("td", "num", rate(r.bp));
      if (r.custom) cell.appendChild(el("span", "sub2", "your own line"));
      tr.appendChild(cell);
      var acts = el("td", "acts");
      if (r.custom) {
        var remove = el("button", "danger", "Undo my change");
        remove.type = "button";
        remove.addEventListener("click", function () {
          api("DELETE", "api/rate" + query({ atc: r.atc }))
            .then(function () { flash("The built-in line is back where there is one.", "ok"); return refresh(); })
            .catch(fail);
        });
        acts.appendChild(remove);
      } else {
        var edit = el("button", null, "Change");
        edit.type = "button";
        edit.addEventListener("click", function () {
          byId("rt-atc").value = r.atc;
          byId("rt-nature").value = r.nature;
          byId("rt-tier").value = r.tier || "";
          byId("rt-percent").value = rate(r.bp).replace("%", "");
          window.scrollTo(0, 0);
        });
        acts.appendChild(edit);
      }
      tr.appendChild(acts);
      body.appendChild(tr);
    });
    byId("rates-source").textContent = "The built-in table was read from the " + state.scheduleSource +
      ". It is not the whole schedule, and codes added or changed by later issuances are not in it — check the current schedule and correct any line here.";
  }

  byId("rt-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("PUT", "api/rate", {
      atc: byId("rt-atc").value,
      nature: byId("rt-nature").value,
      tier: byId("rt-tier").value,
      percent: byId("rt-percent").value
    }).then(function (saved) {
      flash(saved.atc + " is now " + rate(saved.bp) + " in your rate book.", "ok");
      byId("rt-atc").value = "";
      byId("rt-percent").value = "";
      return refresh();
    }).catch(fail);
  });

  /* ---------- the payor ---------- */

  function drawPayor() {
    byId("po-name").value = state.payor.name || "";
    byId("po-tin").value = state.payor.tin || "";
    byId("po-address").value = state.payor.address || "";
    byId("po-zip").value = state.payor.zip || "";
    byId("po-rdo").value = state.payor.rdo || "";
    byId("po-top").checked = !!state.payor.topWithholdingAgent;
    byId("po-casual").value = pesos(state.params.casualPurchase);
    byId("po-vat").value = rate(state.params.vatBP).replace("%", "");
    byId("data-file").textContent = state.dataFile;
    byId("data-file-full").textContent = state.dataFile;
  }

  byId("po-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("PUT", "api/payor", {
      payor: {
        name: byId("po-name").value,
        tin: byId("po-tin").value,
        address: byId("po-address").value,
        zip: byId("po-zip").value,
        rdo: byId("po-rdo").value,
        topWithholdingAgent: byId("po-top").checked
      },
      casualPurchase: byId("po-casual").value,
      vatPercent: byId("po-vat").value
    }).then(function () {
      flash("Saved.", "ok");
      return refresh();
    }).catch(fail);
  });

  /* ---------- loading ---------- */

  function refresh() {
    return api("GET", "api/state").then(function (payload) {
      state = payload;
      fillNatures();
      fillPayeeSelects();
      fillATCs();
      drawPayees();
      drawRates();
      drawPayor();
      return reload();
    });
  }

  function reload() {
    return api("GET", "api/quarter" + query(scope())).then(function (payload) {
      report = payload;
      drawPayments();
      drawQuarter();
      drawQAP();
      drawCertificates();
    });
  }

  ["q-year", "q-q", "asof"].forEach(function (id) {
    byId(id).addEventListener("change", function () { reload().catch(fail); });
  });

  api("GET", "api/state").then(function (payload) {
    state = payload;
    byId("q-year").value = payload.quarter.year;
    byId("q-q").value = payload.quarter.q;
    byId("asof").value = payload.today;
    byId("pm-date").value = payload.today;
    payeeFormKind();
    return refresh();
  }).catch(fail);

  show("finder");
})();
