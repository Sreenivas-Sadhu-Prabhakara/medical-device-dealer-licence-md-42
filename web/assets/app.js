/* MD-42 Dealer Records — the local page.
 *
 * Every rule lives in the Go package behind /api. This file asks and draws; it
 * works nothing out for itself except formatting. Everything typed by the owner
 * goes into the page through textContent, never as markup. */
(function () {
  "use strict";

  function byId(id) { return document.getElementById(id); }
  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function clear(n) { while (n.firstChild) n.removeChild(n.firstChild); }
  function val(id) { return byId(id).value.trim(); }
  function setVal(id, v) { byId(id).value = v === undefined || v === null ? "" : v; }

  function flash(msg, level) {
    var box = byId("flash");
    box.textContent = msg || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !msg;
    if (msg) box.scrollIntoView({ block: "nearest" });
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function api(method, path, body) {
    var opt = { method: method, headers: {} };
    if (body !== undefined) { opt.headers["Content-Type"] = "application/json"; opt.body = JSON.stringify(body); }
    return fetch(path, opt).then(function (res) {
      return res.json().then(function (p) {
        if (!res.ok) throw new Error((p && p.error) || ("the tool answered " + res.status));
        return p;
      }, function () { throw new Error("the tool answered " + res.status + " with something that is not JSON"); });
    });
  }

  /* Indian grouping, the same form the server reads back. */
  function group(n) {
    var s = String(n), head = s.slice(0, -3), tail = s.slice(-3), out = [];
    if (s.length <= 3) return s;
    while (head.length > 2) { out.unshift(head.slice(-2)); head = head.slice(0, -2); }
    out.unshift(head);
    return out.join(",") + "," + tail;
  }
  function rupees(paise) {
    var neg = paise < 0; paise = Math.abs(paise);
    var r = Math.floor(paise / 100), p = paise % 100;
    return (neg ? "-" : "") + group(r) + "." + (p < 10 ? "0" : "") + p;
  }
  function qty(n) { return n < 0 ? "-" + group(-n) : group(n); }

  /* A table that stacks into labelled rows on a phone. */
  function table(cols, rows) {
    var wrap = el("div", "tablewrap"), t = el("table", "rows"), thead = el("thead"), tr = el("tr");
    wrap.tabIndex = 0;
    wrap.setAttribute("role", "region");
    wrap.setAttribute("aria-label", "table");
    cols.forEach(function (c) { var th = el("th", c.num ? "num" : "", c.label); th.scope = "col"; tr.appendChild(th); });
    thead.appendChild(tr); t.appendChild(thead);
    var tb = el("tbody");
    rows.forEach(function (row) {
      var r = el("tr", row.cls || "");
      cols.forEach(function (c, i) {
        var td = el("td", (c.num ? "num " : "") + (c.mono ? "mono " : "") + (c.nowrap ? "nowrap " : "") + (c.cls || ""));
        td.setAttribute("data-label", c.label);
        var v = row.cells[i];
        if (v instanceof Node) td.appendChild(v); else td.textContent = v === undefined || v === null ? "" : String(v);
        r.appendChild(td);
      });
      tb.appendChild(r);
    });
    t.appendChild(tb); wrap.appendChild(t);
    return wrap;
  }

  function chip(state) {
    var map = { "deemed-cancelled": ["red", "Deemed cancelled"], "late": ["red", "Fee overdue"], "due-soon": ["amber", "Fee due soon"], "ok": ["green", "Registered"] };
    var m = map[state] || ["", state];
    return el("span", "chip " + m[0], m[1]);
  }
  function stateColour(state) { return { "deemed-cancelled": "red", "late": "red", "due-soon": "amber", "ok": "green" }[state] || ""; }

  /* ---------- state ---------- */

  var S = null;            // last /api/state

  function deviceById(id) { for (var i = 0; i < S.devices.length; i++) if (S.devices[i].id === id) return S.devices[i]; return null; }
  function entryBySeq(seq) { return S.entries[seq - 1] && S.entries[seq - 1].seq === seq ? S.entries[seq - 1] : null; }
  function stockKind(e) { if (e.kind !== "reversal") return e.kind; var t = entryBySeq(e.reversesSeq); return t ? t.kind : ""; }

  var dateInputs = ["pur-date", "sale-date", "rc-date", "note-date"];

  /* "Today" comes from the server on every load and replaces a date the page
     itself put in earlier, so a page left open overnight moves to the new day.
     A date the owner typed is left alone. */
  function freshDates() {
    dateInputs.forEach(function (id) {
      var i = byId(id);
      if (!i.value || i.getAttribute("data-auto") === i.value) { i.value = S.today; i.setAttribute("data-auto", S.today); }
      i.max = S.today;
    });
  }

  function load() {
    return api("GET", "api/state").then(function (st) {
      S = st;
      byId("data-file").textContent = st.dataFile;
      freshDates();
      renderChain(); renderVault(); renderDevices(); renderDeviceSelects(); renderPurchases(); renderSales();
      renderRecalls(); renderRecords(); renderSettings();
    }).catch(fail);
  }

  function renderChain() {
    var box = byId("chainline"); clear(box);
    var v = S.verify;
    if (!v.ok) {
      box.appendChild(el("span", "bad", "REGISTER CHECK FAILED at entry " + v.breakAtSeq + ": " + v.reason));
      return;
    }
    box.textContent = S.entries.length ? (S.entries.length + " entries, every hash checks out. Head " + v.headHash.slice(0, 12) + "… (Stock, check & export tab to compare it with one you wrote down).") : "No entries recorded yet.";
  }

  /* ---------- vault ---------- */

  function renderVault() {
    var list = byId("cert-list"); clear(list);
    byId("cert-empty").hidden = S.certificates.length > 0;
    S.certificates.forEach(function (c) {
      var r = c.retention, card = el("article", "cert " + stateColour(r.state));
      var h = el("h3"); h.appendChild(chip(r.state)); h.appendChild(document.createTextNode(" " + c.registrationNo));
      card.appendChild(h);
      card.appendChild(el("p", "meta", c.premises + " · issued " + c.issueDate + (c.authority ? " by " + c.authority : "") + (c.competentPerson ? " · competent person " + c.competentPerson : "")));
      card.appendChild(el("p", "msg", r.message));
      card.appendChild(el("p", "meta", "Worked out from " + r.rule + ". Recorded payments only: a fee paid but not entered here still shows as unpaid."));
      card.appendChild(table([
        { label: "Period" }, { label: "Pay by", nowrap: true }, { label: "Last day before deemed cancellation", nowrap: true }, { label: "Paid on" }, { label: "Months late" }, { label: "Fee + late fee, Rs", num: true }, { label: "Note", cls: "why" }
      ], r.periods.map(function (p) {
        return { cls: p.problem ? "flag" : "", cells: [p.period, p.due, p.lastLateDay, p.paidOn ? p.paidOn + (p.ref ? " (" + p.ref + ")" : "") : "not recorded", p.monthsLate, rupees(p.totalPaise), p.problem] };
      })));
      card.appendChild(paymentForm(c));
      var row = el("div", "btnrow");
      var edit = el("button", "btn ghost", "Edit details"); edit.type = "button";
      edit.addEventListener("click", function () { fillCert(c); });
      var rm = el("button", "btn ghost", "Remove from vault"); rm.type = "button";
      rm.addEventListener("click", function () {
        if (!window.confirm("Remove certificate " + c.registrationNo + " from the vault? The paper certificate is not affected.")) return;
        api("DELETE", "api/certificate?id=" + encodeURIComponent(c.id)).then(function () { flash("Removed.", "ok"); return load(); }).catch(fail);
      });
      row.appendChild(edit); row.appendChild(rm);
      c.payments.forEach(function (p) {
        var b = el("button", "btn ghost", "Remove payment for period " + p.period); b.type = "button";
        b.addEventListener("click", function () {
          if (!window.confirm("Remove the payment recorded for period " + p.period + " on " + p.paidOn + "?")) return;
          api("DELETE", "api/payment?id=" + encodeURIComponent(c.id) + "&period=" + p.period).then(function () { return load(); }).catch(fail);
        });
        row.appendChild(b);
      });
      card.appendChild(row);
      list.appendChild(card);
    });
  }

  function paymentForm(c) {
    var f = el("form", "payform"), id = "pay-" + c.id;
    f.noValidate = true;
    function cell(label, input) { var d = el("div"); var l = el("label", "", label); l.htmlFor = input.id; d.appendChild(l); d.appendChild(input); return d; }
    var period = el("select"); period.id = id + "-period";
    var next = c.retention.next && c.retention.next.period ? c.retention.next.period : (c.payments.length + 1);
    for (var n = 1; n <= next; n++) {
      var paid = c.payments.some(function (p) { return p.period === n; });
      if (paid) continue;
      var o = el("option", "", "Period " + n); o.value = String(n); period.appendChild(o);
    }
    var date = el("input"); date.type = "date"; date.id = id + "-date"; date.max = S.today;
    var ref = el("input"); ref.id = id + "-ref"; ref.autocomplete = "off";
    var go = el("button", "btn primary", "Record fee paid"); go.type = "submit";
    f.appendChild(cell("Fee for", period)); f.appendChild(cell("Paid on", date)); f.appendChild(cell("Receipt or challan", ref)); f.appendChild(go);
    f.addEventListener("submit", function (ev) {
      ev.preventDefault();
      api("POST", "api/payment", { certificateId: c.id, period: parseInt(period.value, 10) || 0, paidOn: date.value, ref: ref.value })
        .then(function () { flash("Retention fee payment recorded.", "ok"); return load(); }).catch(fail);
    });
    return f;
  }

  function fillCert(c) {
    setVal("cert-id", c.id); setVal("cert-no", c.registrationNo); setVal("cert-issue", c.issueDate); setVal("cert-premises", c.premises);
    setVal("cert-authority", c.authority); setVal("cert-person", c.competentPerson); setVal("cert-kept", c.keptAt); setVal("cert-note", c.note);
    byId("cert-form-title").textContent = "Edit certificate " + c.registrationNo;
    byId("cert-no").focus();
  }
  function resetCert() {
    ["cert-id", "cert-no", "cert-issue", "cert-premises", "cert-authority", "cert-person", "cert-kept", "cert-note"].forEach(function (i) { setVal(i, ""); });
    byId("cert-form-title").textContent = "Add a certificate";
  }
  byId("cert-reset").addEventListener("click", resetCert);
  byId("cert-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("PUT", "api/certificate", { id: val("cert-id"), registrationNo: val("cert-no"), issueDate: val("cert-issue"), premises: val("cert-premises"),
      authority: val("cert-authority"), competentPerson: val("cert-person"), keptAt: val("cert-kept"), note: val("cert-note"), payments: [] })
      .then(function () { resetCert(); flash("Certificate saved.", "ok"); return load(); }).catch(fail);
  });

  /* ---------- devices ---------- */

  var devFields = { "dev-id": "id", "dev-name": "name", "dev-model": "model", "dev-class": "riskClass", "dev-unit": "unit", "dev-role": "makerRole",
    "dev-maker": "makerName", "dev-maker-addr": "makerAddress", "dev-udi": "udi", "dev-note": "note" };

  function renderDevices() {
    var list = byId("dev-list"); clear(list);
    byId("dev-empty").hidden = S.devices.length > 0;
    if (!S.devices.length) return;
    list.appendChild(table([
      { label: "Device" }, { label: "Risk class" }, { label: "Manufacturer or importer" }, { label: "Unit" }, { label: "Entries", num: true }, { label: "" }
    ], S.devices.map(function (d) {
      var name = el("span", "", d.name + (d.model ? " · " + d.model : "") + (d.ivd ? " (IVD)" : ""));
      if (d.riskClass === "unknown") name.appendChild(el("span", "tag2", "risk class not checked"));
      if (d.stale.length) name.appendChild(el("span", "tag2 info", "entries " + d.stale.join(", ") + " recorded with older details"));
      var acts = el("span");
      var e = el("button", "", "Edit"); e.type = "button"; e.setAttribute("aria-label", "Edit " + d.name);
      e.addEventListener("click", function () { Object.keys(devFields).forEach(function (k) { setVal(k, d[devFields[k]]); }); byId("dev-ivd").checked = d.ivd; byId("dev-name").focus(); });
      acts.appendChild(e);
      if (!d.entries) {
        var x = el("button", "", "Delete"); x.type = "button"; x.setAttribute("aria-label", "Delete " + d.name);
        x.addEventListener("click", function () {
          if (!window.confirm("Delete " + d.name + " from the device master?")) return;
          api("DELETE", "api/device?id=" + encodeURIComponent(d.id)).then(load).catch(fail);
        });
        acts.appendChild(document.createTextNode(" ")); acts.appendChild(x);
      }
      return { cells: [name, S.riskClasses[d.riskClass] || d.riskClass, d.makerRole + ": " + d.makerName + ", " + d.makerAddress, d.unit, d.entries, acts] };
    })));
  }
  function resetDev() { Object.keys(devFields).forEach(function (k) { setVal(k, ""); }); byId("dev-ivd").checked = false; }
  byId("dev-reset").addEventListener("click", resetDev);
  byId("dev-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var body = {};
    Object.keys(devFields).forEach(function (k) { body[devFields[k]] = val(k); });
    body.ivd = byId("dev-ivd").checked;
    api("PUT", "api/device", body).then(function (res) {
      resetDev();
      if (res.stale && res.stale.length) {
        flash("Device saved. Entries " + res.stale.join(", ") + " were recorded with the earlier details and keep them: the register shows what was recorded at the time. If those details were wrong, cancel and re-record those entries.", "bad");
      } else flash("Device saved.", "ok");
      return load();
    }).catch(fail);
  });

  function renderDeviceSelects() {
    ["pur-device", "sale-device", "trace-device", "rc-device"].forEach(function (id) {
      var s = byId(id), keep = s.value, first = s.options[0];
      clear(s); s.appendChild(first);
      S.devices.forEach(function (d) {
        var o = el("option", "", d.name + (d.model ? " · " + d.model : "") + " (class " + (d.riskClass === "unknown" ? "?" : d.riskClass) + ")");
        o.value = d.id; s.appendChild(o);
      });
      s.value = keep && deviceById(keep) ? keep : "";
    });
    unitHint("pur-device", "pur-unit"); fillSaleBatches();
  }
  function unitHint(sel, hint) { var d = deviceById(byId(sel).value); byId(hint).textContent = d ? "in " + d.unit + ", whole units" : "whole units"; }

  /* ---------- purchases and sales ---------- */

  byId("pur-device").addEventListener("change", function () { unitHint("pur-device", "pur-unit"); setVal("pur-batch", ""); setVal("pur-expiry", ""); setVal("pur-qty", ""); });
  byId("pur-noexpiry").addEventListener("change", function () { byId("pur-expiry").disabled = this.checked; if (this.checked) setVal("pur-expiry", ""); });

  function after(formIds, msg) {
    formIds.forEach(function (i) { setVal(i, ""); });
    flash(msg, "ok");
    return load();
  }

  byId("pur-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("POST", "api/entry", { kind: "purchase", deviceId: val("pur-device"), eventDate: val("pur-date"), batch: val("pur-batch"), expiry: val("pur-expiry"),
      noExpiry: byId("pur-noexpiry").checked, quantity: val("pur-qty"), party: val("pur-party"), partyAddress: val("pur-addr"), partyLicence: val("pur-lic"),
      invoiceRef: val("pur-inv"), openingStock: byId("pur-opening").checked, recordedBy: val("pur-by"), note: val("pur-note") })
      .then(function (e) { byId("pur-opening").checked = false; return after(["pur-batch", "pur-expiry", "pur-qty", "pur-inv", "pur-note"], "Purchase recorded as entry " + e.seq + "."); })
      .catch(fail);
  });

  function fillSaleBatches() {
    var s = byId("sale-batch"), d = deviceById(byId("sale-device").value), keep = s.value;
    clear(s);
    var first = el("option", "", d ? "Choose…" : "Choose a device first"); first.value = ""; s.appendChild(first);
    unitHint("sale-device", "sale-unit");
    if (!d) return;
    S.stock.filter(function (r) { return r.deviceId === d.id && r.onHand > 0; }).forEach(function (r) {
      var o = el("option", "", r.batch + " · " + (r.noExpiry ? "no expiry" : "exp " + r.expiry) + " · " + qty(r.onHand) + " on hand" + (r.expired ? " · EXPIRED" : ""));
      o.value = r.batch; s.appendChild(o);
    });
    s.value = keep;
    if (s.value !== keep) s.value = "";
  }
  byId("sale-device").addEventListener("change", function () { setVal("sale-qty", ""); fillSaleBatches(); });

  byId("sale-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("POST", "api/entry", { kind: "sale", deviceId: val("sale-device"), eventDate: val("sale-date"), batch: val("sale-batch"), quantity: val("sale-qty"),
      party: val("sale-party"), partyAddress: val("sale-addr"), partyLicence: val("sale-lic"), invoiceRef: val("sale-inv"), recordedBy: val("sale-by"),
      note: val("sale-note"), soldExpired: byId("sale-expired").checked })
      .then(function (e) {
        byId("sale-expired").checked = false;
        return after(["sale-qty", "sale-party", "sale-addr", "sale-lic", "sale-inv", "sale-note"], "Sale recorded as entry " + e.seq + (e.soldExpired ? ", marked as sold after expiry." : "."));
      }).catch(fail);
  });

  function cancelCell(e) {
    if (e.kind === "reversal") return "cancels entry " + e.reversesSeq + ": " + e.reason;
    if (e.cancelledBy) return "cancelled by entry " + e.cancelledBy;
    return e.soldExpired ? "sold after expiry: " + e.note : e.note;
  }

  function registerTable(kind, cols) {
    var rows = S.entries.filter(function (e) { return stockKind(e) === kind; }).slice().reverse();
    if (!rows.length) return el("p", "empty", "No " + kind + "s recorded yet.");
    return table(cols.concat([{ label: "Note or correction", cls: "why" }]), rows.map(function (e) {
      var cells = [e.seq, e.eventDate, e.deviceName + (e.model ? " · " + e.model : "") + " (class " + e.riskClass + ")", e.batch,
        e.noExpiry ? "none" : e.expiry, (e.kind === "reversal" ? "−" : "") + qty(e.quantity) + " " + e.unit, e.party + ", " + e.partyAddress, e.invoiceRef];
      if (kind === "purchase") cells.splice(7, 0, e.makerRole + ": " + e.makerName);
      cells.push(cancelCell(e));
      return { cls: e.cancelledBy ? "cancelled" : (e.soldExpired ? "flag" : ""), cells: cells };
    }));
  }
  var baseCols = [{ label: "Entry", num: true }, { label: "Date", nowrap: true }, { label: "Device" }, { label: "Batch", mono: true }, { label: "Expiry", nowrap: true }, { label: "Quantity", num: true }];
  function renderPurchases() { var b = byId("pur-list"); clear(b); b.appendChild(registerTable("purchase", baseCols.concat([{ label: "Supplier" }, { label: "Maker or importer" }, { label: "Invoice" }]))); }
  function renderSales() { var b = byId("sale-list"); clear(b); b.appendChild(registerTable("sale", baseCols.concat([{ label: "Buyer" }, { label: "Invoice" }]))); }

  /* ---------- recalls ---------- */

  function runTrace(device, batch) {
    var q = "?device=" + encodeURIComponent(device) + "&batch=" + encodeURIComponent(batch);
    return api("GET", "api/trace" + q).then(function (t) {
      var out = byId("trace-out"); clear(out);
      var box = el("div", "trace " + t.outcome);
      box.appendChild(el("p", "verdict" + (t.outcome === "not-in-records" ? " bad" : ""), t.message));
      if (t.lookAlikes.length) {
        var la = el("div", "lookalikes");
        la.appendChild(el("h4", "", "Look-alike batches NOT included in the answer above"));
        la.appendChild(table([{ label: "Device" }, { label: "Batch", mono: true }, { label: "Why it looks alike" }, { label: "Sold", num: true }, { label: "On hand", num: true }],
          t.lookAlikes.map(function (l) { return { cells: [l.deviceName, l.batch, l.why, qty(l.sold), qty(l.onHand)] }; })));
        box.appendChild(la);
      }
      t.batches.forEach(function (b) {
        box.appendChild(el("h4", "", b.deviceName + " · batch " + b.batch + " · " + (b.noExpiry ? "no expiry" : "exp " + b.expiry) +
          " · bought " + qty(b.bought) + ", sold " + qty(b.sold) + ", on hand " + qty(b.onHand) + " " + b.unit + (b.spellings.length > 1 ? " · typed as: " + b.spellings.join(" / ") : "")));
        var lines = b.purchases.map(function (p) { return { cls: p.cancelled ? "cancelled" : "", cells: ["Bought from", p.seq, p.date, p.party + ", " + p.partyAddress, p.partyLicence, p.invoiceRef, qty(p.quantity), p.cancelled ? "cancelled by entry " + p.cancelledBy : ""] }; })
          .concat(b.sales.map(function (p) { return { cls: p.cancelled ? "cancelled" : "", cells: ["Sold to", p.seq, p.date, p.party + ", " + p.partyAddress, p.partyLicence, p.invoiceRef, qty(p.quantity), p.cancelled ? "cancelled by entry " + p.cancelledBy : ""] }; }));
        box.appendChild(table([{ label: "Movement" }, { label: "Entry", num: true }, { label: "Date", nowrap: true }, { label: "Party" }, { label: "Licence or reg. no." }, { label: "Invoice" }, { label: "Quantity", num: true }, { label: "Note", cls: "why" }], lines));
      });
      out.appendChild(box);
      var link = byId("trace-csv"); link.href = "api/trace.csv" + q; link.hidden = false;
    });
  }
  byId("trace-form").addEventListener("submit", function (ev) { ev.preventDefault(); flash(""); runTrace(val("trace-device"), val("trace-batch")).catch(fail); });

  byId("rc-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("POST", "api/entry", { kind: val("rc-kind"), deviceId: val("rc-device"), eventDate: val("rc-date"), batch: val("rc-batch"), party: val("rc-party"),
      reference: val("rc-ref"), recordedBy: val("rc-by"), note: byId("rc-note").value.trim() })
      .then(function (e) {
        setVal("rc-batch", ""); setVal("rc-ref", ""); byId("rc-note").value = "";
        flash((e.kind === "recall" ? "Recall" : "Complaint") + " recorded as entry " + e.seq + ". The trace below is from the records as they stand now.", "ok");
        return load().then(function () { setVal("trace-device", e.deviceId); setVal("trace-batch", e.batch); return runTrace(e.deviceId, e.batch); });
      }).catch(fail);
  });

  function renderRecalls() {
    var box = byId("rc-list"); clear(box);
    var items = S.entries.filter(function (e) { return e.kind === "recall" || e.kind === "complaint"; }).slice().reverse();
    if (!items.length) { box.appendChild(el("p", "empty", "No recall notice or complaint recorded.")); return; }
    box.appendChild(table([{ label: "Entry", num: true }, { label: "Kind" }, { label: "Date" }, { label: "Device and batch" }, { label: "From" }, { label: "What it says, and follow-up", cls: "why" }, { label: "" }],
      items.map(function (e) {
        var notes = S.entries.filter(function (n) { return n.kind === "note" && n.refersToSeq === e.seq; });
        var what = el("div", "", e.note || "");
        if (e.reference) what.appendChild(el("div", "", "Ref: " + e.reference));
        notes.forEach(function (n) { what.appendChild(el("div", "", "• " + n.eventDate + " (" + n.recordedBy + ", entry " + n.seq + "): " + n.note + (n.cancelledBy ? " [cancelled by " + n.cancelledBy + "]" : ""))); });
        if (e.cancelledBy) what.appendChild(el("div", "", "Withdrawn: cancelled by entry " + e.cancelledBy));
        var acts = el("span");
        var tr = el("button", "", "Trace"); tr.type = "button"; tr.setAttribute("aria-label", "Trace entry " + e.seq);
        tr.addEventListener("click", function () { setVal("trace-device", e.deviceId); setVal("trace-batch", e.batch); runTrace(e.deviceId, e.batch).then(function () { byId("trace-out").scrollIntoView(); }).catch(fail); });
        var nb = el("button", "", "Add note"); nb.type = "button"; nb.setAttribute("aria-label", "Add a follow-up note to entry " + e.seq);
        nb.addEventListener("click", function () { setVal("note-ref", e.seq); byId("note-title").textContent = "Follow-up note on entry " + e.seq; byId("note-form").hidden = false; byId("note-text").focus(); });
        acts.appendChild(tr); acts.appendChild(document.createTextNode(" ")); acts.appendChild(nb);
        return { cls: e.cancelledBy ? "cancelled" : "", cells: [e.seq, e.kindLabel, e.eventDate, e.deviceName + " · " + (e.batch || "every batch"), e.party, what, acts] };
      })));
  }
  byId("note-cancel").addEventListener("click", function () { byId("note-form").hidden = true; });
  byId("note-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("POST", "api/entry", { kind: "note", refersToSeq: parseInt(val("note-ref"), 10) || 0, eventDate: val("note-date"), recordedBy: val("note-by"), note: byId("note-text").value.trim() })
      .then(function (e) { byId("note-text").value = ""; byId("note-form").hidden = true; flash("Note recorded as entry " + e.seq + ".", "ok"); return load(); }).catch(fail);
  });

  /* ---------- records ---------- */

  function renderRecords() {
    var box = byId("stock-list"); clear(box);
    if (!S.stock.length) box.appendChild(el("p", "empty", "No stock recorded."));
    else box.appendChild(table([{ label: "Device" }, { label: "Class" }, { label: "Batch", mono: true }, { label: "Expiry", nowrap: true }, { label: "Bought", num: true }, { label: "Sold", num: true }, { label: "On hand", num: true }, { label: "Check", cls: "why" }],
      S.stock.map(function (r) {
        var flags = [];
        if (r.expired) flags.push("EXPIRED with stock on hand: set aside");
        if (r.spellings.length > 1) flags.push("batch typed " + r.spellings.length + " ways: " + r.spellings.join(" / "));
        return { cls: r.expired ? "flag" : "", cells: [r.deviceName + (r.model ? " · " + r.model : ""), r.riskClass, r.batch, r.noExpiry ? "none" : r.expiry, qty(r.bought), qty(r.sold), qty(r.onHand) + " " + r.unit, flags.join("; ")] };
      })));
    byId("layout-note").textContent = S.layout + " Exports carry customers' names and addresses: keep the files as carefully as the register.";
    byId("keep-note").textContent = S.keepUntil ? ("Rule 87B(7): keep these records for not less than " + S.params.keepYears + " years from the last entry. With the last entry as it stands, that is until at least " + S.keepUntil + "; every new entry moves it on.") : "";
    renderVerify(S.verify);
  }
  function renderVerify(v) {
    var out = byId("verify-out"); clear(out);
    var box = el("div", "verify " + (v.ok ? "ok" : "bad"));
    box.appendChild(el("p", v.ok ? "" : "verdict bad", v.ok ? ("All " + v.entries + " entries check out" + (v.headChecked ? ", and the register ends at the head hash you wrote down." : ". Nothing to compare the end against: type a head hash you wrote down to check that too.")) : ("BROKEN at entry " + v.breakAtSeq + " (position " + (v.breakAtIndex + 1) + " in the file): " + v.reason)));
    var h = el("p", "hash", "Head hash now: " + v.headHash);
    box.appendChild(h);
    out.appendChild(box);
  }
  byId("verify-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("GET", "api/verify?head=" + encodeURIComponent(val("verify-head"))).then(renderVerify).catch(fail);
  });
  byId("rev-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var seq = parseInt(val("rev-seq"), 10);
    var e = entryBySeq(seq);
    if (!e) { fail(new Error("there is no entry " + val("rev-seq"))); return; }
    if (!window.confirm("Cancel entry " + seq + " (" + e.kindLabel + ", " + e.deviceName + " " + e.batch + ")? It stays in the register, marked as cancelled.")) return;
    api("POST", "api/reverse", { seq: seq, reason: val("rev-reason"), recordedBy: val("rev-by") })
      .then(function (r) { return after(["rev-seq", "rev-reason"], "Entry " + seq + " cancelled by entry " + r.seq + ". Record it again correctly if it happened."); }).catch(fail);
  });

  /* ---------- settings ---------- */

  function fillParams(p) {
    setVal("p-fee", rupees(p.retentionFeePaise)); setVal("p-years", p.retentionYears);
    setVal("p-late", (p.lateFeeBasisPoints / 100).toFixed(2)); setVal("p-months", p.lateMonths); setVal("p-keep", p.keepYears); setVal("p-lead", p.leadDays);
  }
  function renderSettings() {
    setVal("biz-name", S.business.name); setVal("biz-addr", S.business.address);
    fillParams(S.params);
    byId("params-source").textContent = "As printed in " + S.source + " (" + S.sourceUrl + "), read on 29 December 2026. A later amendment may change them: check the current Second Schedule and rule 87C.";
    var d = byId("params-differ");
    d.hidden = !S.differs.length;
    d.textContent = S.differs.length ? ("You have changed the " + S.differs.join(", ") + " from the figures printed in G.S.R. 754(E). Every reminder uses your figures.") : "";
  }
  byId("biz-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("PUT", "api/business", { name: val("biz-name"), address: val("biz-addr") }).then(function () { flash("Saved.", "ok"); return load(); }).catch(fail);
  });
  function saveParams() {
    return api("PUT", "api/params", { retentionFee: val("p-fee"), lateFeePercent: val("p-late"), retentionYears: parseInt(val("p-years"), 10) || 0,
      lateMonths: parseInt(val("p-months"), 10), keepYears: parseInt(val("p-keep"), 10) || 0, leadDays: parseInt(val("p-lead"), 10) })
      .then(function () { flash("Figures saved.", "ok"); return load(); }).catch(fail);
  }
  byId("params-form").addEventListener("submit", function (ev) { ev.preventDefault(); saveParams(); });
  byId("params-default").addEventListener("click", function () { fillParams(S.defaults); saveParams(); });

  /* ---------- tabs ---------- */

  var tabs = document.querySelectorAll("[data-tab]");
  function show(name) {
    tabs.forEach(function (t) { t.setAttribute("aria-pressed", t.getAttribute("data-tab") === name ? "true" : "false"); });
    document.querySelectorAll("section.panel[id^=panel-]").forEach(function (p) { p.hidden = p.id !== "panel-" + name; });
    load(); // a fresh "today" and fresh figures every time a section opens
  }
  tabs.forEach(function (t) { t.addEventListener("click", function () { flash(""); show(t.getAttribute("data-tab")); }); });

  load();
})();
