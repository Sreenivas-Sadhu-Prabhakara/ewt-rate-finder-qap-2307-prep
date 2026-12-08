package main

import (
	"encoding/csv"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/ewt-rate-finder-qap-2307-prep/internal/ewt"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "ledger-data.json"))
	if err != nil {
		t.Fatal(err)
	}
	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		t.Fatal(err)
	}
	return NewServer(store, ui)
}

// call sends one request and decodes a JSON answer into out when it is given.
func call(t *testing.T, s *Server, method, path, body string, wantStatus int, out any) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != wantStatus {
		t.Fatalf("%s %s = %d, want %d: %s", method, path, rec.Code, wantStatus, rec.Body.String())
	}
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatalf("%s %s: %v in %s", method, path, err, rec.Body.String())
		}
	}
	return rec
}

func TestInterfaceIsServedWithItsHeaders(t *testing.T) {
	s := newTestServer(t)
	rec := call(t, s, "GET", "/", "", http.StatusOK, nil)
	if !strings.Contains(rec.Body.String(), "<title>EWT Rate Finder") {
		t.Error("the page should be served from the binary")
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("headers %v", rec.Header())
	}
	for _, asset := range []string{"/assets/app.js", "/assets/style.css", "/assets/accent.css", "/assets/app.css", "/assets/ui.js", "/assets/theme-init.js", "/assets/favicon.svg"} {
		call(t, s, "GET", asset, "", http.StatusOK, nil)
	}
	// Nothing answers a cross-origin preflight, which is what keeps a page on
	// another origin from writing here.
	if rec := httptest.NewRecorder(); true {
		s.ServeHTTP(rec, httptest.NewRequest("OPTIONS", "/api/payment", nil))
		if rec.Code == http.StatusOK || rec.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("a preflight must not be answered: %d %v", rec.Code, rec.Header())
		}
	}
}

func TestStateCarriesTheRateBook(t *testing.T) {
	s := newTestServer(t)
	var state stateResponse
	call(t, s, "GET", "/api/state", "", http.StatusOK, &state)
	if len(state.Rates) != len(ewt.BuiltinRates()) || len(state.Natures) == 0 || state.Payees == nil ||
		state.Params.CasualPurchase != 1000000 || state.ScheduleSource == "" || state.Quarter.Q < 1 {
		t.Errorf("state %+v", state)
	}
}

// The whole job once through the API: set the payor up, add suppliers, record
// payments, remit, and read the quarter, the alphalist and the certificates.
func TestAQuarterThroughTheAPI(t *testing.T) {
	s := newTestServer(t)

	call(t, s, "PUT", "/api/payor", `{"payor":{"name":"Lakambini Trading Corp.","tin":"009-876-543-000","address":"Quezon City","zip":"1100","rdo":"","topWithholdingAgent":true},"casualPurchase":"10,000","vatPercent":"12"}`, http.StatusOK, nil)

	var cpa, lessor, shop ewt.Payee
	call(t, s, "PUT", "/api/payee", `{"kind":"individual","tin":"123-456-789-000","lastName":"Reyes","firstName":"Maria","swornDeclaration":true}`, http.StatusOK, &cpa)
	call(t, s, "PUT", "/api/payee", `{"kind":"nonindividual","tin":"234-567-890-000","registeredName":"Bayanihan Realty Corp."}`, http.StatusOK, &lessor)
	call(t, s, "PUT", "/api/payee", `{"kind":"nonindividual","tin":"345-678-901-000","registeredName":"Papel Supplies Inc.","regularSupplier":true}`, http.StatusOK, &shop)

	// The finder, for a payee on the list and for one described in the query.
	var finding ewt.Finding
	call(t, s, "GET", "/api/find?nature=professional&amount=20000&payeeId="+cpa.ID, "", http.StatusOK, &finding)
	if !finding.Withhold || finding.Rate.ATC != "WI010" || finding.Tax != 100000 {
		t.Errorf("finding %+v", finding)
	}
	call(t, s, "GET", "/api/find?nature=professional&amount=20000&kind=individual&sworn=1&vat=1", "", http.StatusOK, &finding)
	if finding.Rate.ATC != "WI011" || finding.Tax != 200000 {
		t.Errorf("finding %+v", finding)
	}
	// 56,000 including VAT is a 50,000 income payment.
	call(t, s, "GET", "/api/find?nature=rental&amount=56000&vatInclusive=1&payeeId="+lessor.ID, "", http.StatusOK, &finding)
	if finding.Base != 5000000 || finding.Tax != 250000 || finding.Net != 4750000 {
		t.Errorf("finding %+v", finding)
	}
	call(t, s, "GET", "/api/find?nature=twa-goods&amount=500&payeeId="+shop.ID, "", http.StatusOK, &finding)
	if !finding.Withhold || finding.Rate.ATC != "WC158" || finding.Tax != 500 {
		t.Errorf("a top agent withholds 1%% from a regular supplier of goods: %+v", finding)
	}
	call(t, s, "GET", "/api/find?nature=professional&amount=abc&payeeId="+cpa.ID, "", http.StatusBadRequest, nil)
	call(t, s, "GET", "/api/find?nature=professional&amount=1&payeeId=nobody", "", http.StatusBadRequest, nil)
	call(t, s, "GET", "/api/find?nature=professional&amount=1&kind=martian", "", http.StatusBadRequest, nil)

	var p1, p2, p3 ewt.Payment
	call(t, s, "PUT", "/api/payment", `{"date":"2026-10-05","payeeId":"`+cpa.ID+`","atc":"WI010","amount":"20,000.00","reference":"OR 1001"}`, http.StatusOK, &p1)
	call(t, s, "PUT", "/api/payment", `{"date":"2026-11-15","payeeId":"`+lessor.ID+`","atc":"WC100","amount":"56000","vatInclusive":true}`, http.StatusOK, &p2)
	call(t, s, "PUT", "/api/payment", `{"date":"2026-12-01","payeeId":"`+shop.ID+`","atc":"WC158","amount":"12345.67","withheld":"100"}`, http.StatusOK, &p3)
	if p1.Withheld != 100000 || p2.Income != 5000000 || p2.Withheld != 250000 || p3.Expected != 12346 || p3.Withheld != 10000 {
		t.Errorf("payments %+v %+v %+v", p1, p2, p3)
	}

	call(t, s, "PUT", "/api/remittance", `{"month":"2026-10","amount":"1000","paidOn":"2026-11-10","reference":"ref 1"}`, http.StatusOK, nil)
	call(t, s, "PUT", "/api/remittance", `{"month":"2026-12","amount":"1"}`, http.StatusBadRequest, nil)
	call(t, s, "PUT", "/api/issued", `{"payeeId":"`+cpa.ID+`","year":2026,"q":4,"issuedOn":"2027-01-15"}`, http.StatusOK, nil)
	call(t, s, "PUT", "/api/issued", `{"payeeId":"`+cpa.ID+`","year":2026,"q":7,"issuedOn":"2027-01-15"}`, http.StatusBadRequest, nil)

	var report ewt.QuarterReport
	call(t, s, "GET", "/api/quarter?year=2026&q=4&asOf=2027-01-25", "", http.StatusOK, &report)
	if report.TotalWithheld != 360000 || report.TotalRemitted != 100000 || report.StillDue != 260000 {
		t.Errorf("withheld %s remitted %s due %s", report.TotalWithheld, report.TotalRemitted, report.StillDue)
	}
	if len(report.QAP) != 3 || len(report.Certificates) != 3 || len(report.Payments) != 3 {
		t.Errorf("report %+v", report)
	}
	issued := 0
	for _, c := range report.Certificates {
		if c.IssuedOn != "" {
			issued++
		} else if !c.Overdue {
			t.Errorf("%s should be overdue on 25 January", c.PayeeName)
		}
	}
	if issued != 1 {
		t.Errorf("%d certificates issued, want 1", issued)
	}

	rec := call(t, s, "GET", "/api/qap.csv?year=2026&q=4", "", http.StatusOK, nil)
	if !strings.Contains(rec.Header().Get("Content-Disposition"), "qap-2026-q4.csv") {
		t.Errorf("disposition %q", rec.Header().Get("Content-Disposition"))
	}
	rows, err := csv.NewReader(rec.Body).ReadAll()
	if err != nil || len(rows) != 5 || rows[4][17] != "3600.00" {
		t.Errorf("alphalist csv %v %v", rows, err)
	}
	rec = call(t, s, "GET", "/api/payments.csv?year=2026&q=4", "", http.StatusOK, nil)
	if n := strings.Count(rec.Body.String(), "\n"); n != 4 {
		t.Errorf("payments csv has %d lines", n)
	}

	// Deletes, and what refuses to be deleted.
	call(t, s, "DELETE", "/api/payee?id="+cpa.ID, "", http.StatusBadRequest, nil)
	call(t, s, "DELETE", "/api/payment?id="+p1.ID, "", http.StatusOK, nil)
	call(t, s, "DELETE", "/api/payment?id="+p1.ID, "", http.StatusBadRequest, nil)
	call(t, s, "DELETE", "/api/payee?id="+cpa.ID, "", http.StatusOK, nil)
	call(t, s, "DELETE", "/api/remittance?month=2026-10", "", http.StatusOK, nil)
	call(t, s, "DELETE", "/api/remittance?month=2026-10", "", http.StatusBadRequest, nil)

	// What was saved is what a fresh process reads back.
	reopened, err := OpenStore(s.store.Path())
	if err != nil {
		t.Fatal(err)
	}
	reopened.Read(func(l *ewt.Ledger) {
		if len(l.Payees) != 2 || len(l.Payments) != 2 || len(l.Remittances) != 0 || !l.Payor.TopWithholdingAgent {
			t.Errorf("reopened %+v", l)
		}
	})
}

func TestRateBookThroughTheAPI(t *testing.T) {
	s := newTestServer(t)
	var saved ewt.Rate
	call(t, s, "PUT", "/api/rate", `{"atc":"wc820","nature":"other","tier":"","percent":"0.5"}`, http.StatusOK, &saved)
	if saved.ATC != "WC820" || saved.BP != 50 || saved.Payee != ewt.NonIndividual {
		t.Errorf("saved %+v", saved)
	}
	call(t, s, "PUT", "/api/rate", `{"atc":"WC120","nature":"contractor","tier":"","percent":"3%"}`, http.StatusOK, nil)
	var state stateResponse
	call(t, s, "GET", "/api/state", "", http.StatusOK, &state)
	custom := 0
	for _, r := range state.Rates {
		if r.Custom {
			custom++
		}
		if r.ATC == "WC120" && r.BP != 300 {
			t.Errorf("override not shown: %+v", r)
		}
	}
	if custom != 2 || len(state.Rates) != len(ewt.BuiltinRates())+1 {
		t.Errorf("%d custom lines of %d", custom, len(state.Rates))
	}
	call(t, s, "DELETE", "/api/rate?atc=wc120", "", http.StatusOK, nil)
	// A fresh value: decoding into the one above would reuse its elements, and
	// "custom" is omitted rather than sent as false.
	var after stateResponse
	call(t, s, "GET", "/api/state", "", http.StatusOK, &after)
	for _, r := range after.Rates {
		if r.ATC == "WC120" && (r.BP != 200 || r.Custom) {
			t.Errorf("the built-in should be back: %+v", r)
		}
	}
	call(t, s, "PUT", "/api/rate", `{"atc":"XX120","nature":"other","tier":"","percent":"3"}`, http.StatusBadRequest, nil)
	call(t, s, "PUT", "/api/rate", `{"atc":"WC120","nature":"other","tier":"","percent":"lots"}`, http.StatusBadRequest, nil)
}

func TestBadRequestsAreRefused(t *testing.T) {
	s := newTestServer(t)
	cases := []struct{ method, path, body string }{
		{"PUT", "/api/payee", `{not json`},
		{"PUT", "/api/payee", `{"kind":"individual","lastName":"A","firstName":"B","admin":true}`}, // unknown field
		{"PUT", "/api/payee", `{"kind":"individual"}`},
		{"PUT", "/api/payment", `{"date":"2026-10-05","payeeId":"x","atc":"WI010","amount":"-5"}`},
		{"PUT", "/api/payment", `{"date":"2026-10-05","payeeId":"x","atc":"WI010","amount":"10","withheld":"1.999"}`},
		{"PUT", "/api/payor", `{"payor":{"tin":"12"},"casualPurchase":"10000","vatPercent":"12"}`},
		{"PUT", "/api/payor", `{"payor":{},"casualPurchase":"","vatPercent":"12"}`},
		{"PUT", "/api/payor", `{"payor":{},"casualPurchase":"10000","vatPercent":"0"}`},
		{"PUT", "/api/remittance", `{"month":"2026-10","amount":"x"}`},
		{"GET", "/api/quarter?year=2026", ``},
		{"GET", "/api/quarter?year=2026&q=5", ``},
		{"GET", "/api/quarter?asOf=tomorrow", ``},
		{"GET", "/api/qap.csv?year=x&q=1", ``},
	}
	for _, c := range cases {
		var out map[string]string
		call(t, s, c.method, c.path, c.body, http.StatusBadRequest, &out)
		if out["error"] == "" {
			t.Errorf("%s %s: a refusal should say why", c.method, c.path)
		}
	}
	call(t, s, "POST", "/api/payee", `{}`, http.StatusMethodNotAllowed, nil)
	// With no quarter named it is the one today falls in.
	var report ewt.QuarterReport
	call(t, s, "GET", "/api/quarter", "", http.StatusOK, &report)
	if report.Quarter.Q < 1 || report.Quarter.Q > 4 {
		t.Errorf("default quarter %+v", report.Quarter)
	}
}
