package ewt

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
)

// example builds the worked example the README and the explainer page use:
// a trading company's fourth quarter of 2026, four suppliers, seven payments,
// one of them misrated.
func example(t *testing.T) (*Ledger, map[string]Payee) {
	t.Helper()
	l := New()
	if err := l.SetPayor(Payor{Name: "Lakambini Trading Corp.", TIN: "009-876-543-000", RDO: "044"}, DefaultParams()); err != nil {
		t.Fatal(err)
	}
	who := map[string]Payee{
		"reyes":     mustPayee(t, l, Payee{Kind: Individual, TIN: "123-456-789-000", LastName: "Reyes", FirstName: "Maria", MiddleName: "Santos", SwornDeclaration: true}),
		"bayanihan": mustPayee(t, l, Payee{Kind: NonIndividual, TIN: "234-567-890-000", RegisteredName: "Bayanihan Realty Corp."}),
		"kislap":    mustPayee(t, l, Payee{Kind: NonIndividual, TIN: "345-678-901-000", RegisteredName: "Kislap Janitorial Services Inc."}),
		"delacruz":  mustPayee(t, l, Payee{Kind: Individual, TIN: "456-789-012-000", LastName: "Dela Cruz", FirstName: "Juan", VATRegistered: true, SwornDeclaration: true}),
	}
	mustPay(t, l, "2026-10-05", who["reyes"].ID, "WI010", 2000000, nil)
	mustPay(t, l, "2026-10-15", who["bayanihan"].ID, "WC100", 5000000, nil)
	mustPay(t, l, "2026-11-05", who["reyes"].ID, "WI010", 2000000, nil)
	mustPay(t, l, "2026-11-15", who["bayanihan"].ID, "WC100", 5000000, nil)
	mustPay(t, l, "2026-11-28", who["kislap"].ID, "WC120", 3333333, nil)
	mustPay(t, l, "2026-12-15", who["bayanihan"].ID, "WC100", 5000000, nil)
	// A VAT-registered lawyer is on 10%; the cashier took 5%.
	half := Centavos(400000)
	mustPay(t, l, "2026-12-18", who["delacruz"].ID, "WI011", 8000000, &half)
	// Outside the quarter: must not appear anywhere below.
	mustPay(t, l, "2027-01-05", who["reyes"].ID, "WI010", 2000000, nil)

	for _, r := range []Remittance{{Month: "2026-10", Amount: 350000, PaidOn: "2026-11-09"}, {Month: "2026-11", Amount: 416667, PaidOn: "2026-12-10"}} {
		if err := l.PutRemittance(r); err != nil {
			t.Fatal(err)
		}
	}
	return l, who
}

func TestQuarterReportWorkedExample(t *testing.T) {
	l, _ := example(t)
	r := l.Report(Quarter{2026, 4}, "2027-01-10")

	months := []struct{ income, withheld, expected Centavos }{
		{7000000, 350000, 350000},
		{10333333, 416667, 416667},
		{13000000, 650000, 1050000},
	}
	for i, m := range months {
		got := r.Months[i]
		if got.Income != m.income || got.Withheld != m.withheld || got.Expected != m.expected {
			t.Errorf("month %s: %+v, want %+v", got.Month, got, m)
		}
	}
	if len(r.Payments) != 7 {
		t.Errorf("%d payments in the quarter, want 7", len(r.Payments))
	}

	// The 1601-EQ arithmetic: 14,166.67 withheld, 7,666.67 already remitted
	// on the two 0619-Es, 6,500.00 still due.
	if r.TotalIncome != 30333333 || r.TotalWithheld != 1416667 || r.TotalRemitted != 766667 || r.StillDue != 650000 {
		t.Errorf("totals: income %s withheld %s remitted %s due %s", r.TotalIncome, r.TotalWithheld, r.TotalRemitted, r.StillDue)
	}
	if r.TotalExpected != 1816667 {
		t.Errorf("expected tax %s, want 18,166.67", r.TotalExpected)
	}

	wantSchedule := []ScheduleLine{
		{"WC100", 500, 15000000, 750000},
		{"WC120", 200, 3333333, 66667},
		{"WI010", 500, 4000000, 200000},
		{"WI011", 1000, 8000000, 400000},
	}
	if len(r.Schedule) != len(wantSchedule) {
		t.Fatalf("schedule %+v", r.Schedule)
	}
	for i, w := range wantSchedule {
		if r.Schedule[i] != w {
			t.Errorf("schedule line %d = %+v, want %+v", i, r.Schedule[i], w)
		}
	}
}

func TestQAPTiesToTheReturn(t *testing.T) {
	l, _ := example(t)
	r := l.Report(Quarter{2026, 4}, "2027-01-10")
	if len(r.QAP) != 4 {
		t.Fatalf("%d alphalist rows, want 4", len(r.QAP))
	}
	wantOrder := []string{"WC100", "WI011", "WC120", "WI010"} // Bayanihan, Dela Cruz, Kislap, Reyes
	var income, withheld Centavos
	var byMonth [3]Centavos
	for i, row := range r.QAP {
		if row.Seq != i+1 || row.ATC != wantOrder[i] {
			t.Errorf("row %d: seq %d ATC %s, want %s", i, row.Seq, row.ATC, wantOrder[i])
		}
		income += row.TotalIncome
		withheld += row.TotalWithheld
		for m := range row.Withheld {
			byMonth[m] += row.Withheld[m]
		}
		if row.Income[0]+row.Income[1]+row.Income[2] != row.TotalIncome {
			t.Errorf("row %d does not add across", i)
		}
	}
	if income != r.TotalIncome || withheld != r.TotalWithheld {
		t.Errorf("alphalist %s / %s does not tie to the return %s / %s", income, withheld, r.TotalIncome, r.TotalWithheld)
	}
	for m := range byMonth {
		if byMonth[m] != r.Months[m].Withheld {
			t.Errorf("month %d of the alphalist does not tie to its 0619-E figure", m+1)
		}
	}

	rent := r.QAP[0]
	if rent.TIN != "234-567-890" || rent.Branch != "000" || rent.RegisteredName != "Bayanihan Realty Corp." || rent.LastName != "" ||
		rent.Income != [3]Centavos{5000000, 5000000, 5000000} || rent.Withheld != [3]Centavos{250000, 250000, 250000} || rent.Nature != "Rentals" {
		t.Errorf("rent row %+v", rent)
	}
	cpa := r.QAP[3]
	if cpa.LastName != "Reyes" || cpa.FirstName != "Maria" || cpa.MiddleName != "Santos" || cpa.RegisteredName != "" ||
		cpa.Income != [3]Centavos{2000000, 2000000, 0} || cpa.TotalWithheld != 200000 {
		t.Errorf("CPA row %+v", cpa)
	}
}

func TestARateChangeMidQuarterSplitsTheLine(t *testing.T) {
	l, who := example(t)
	if _, err := l.PutRate(Rate{ATC: "WC100", Nature: "rental", BP: 600}); err != nil {
		t.Fatal(err)
	}
	mustPay(t, l, "2026-12-28", who["bayanihan"].ID, "WC100", 1000000, nil)
	r := l.Report(Quarter{2026, 4}, "2027-01-10")
	var lines, rows int
	for _, s := range r.Schedule {
		if s.ATC == "WC100" {
			lines++
		}
	}
	for _, row := range r.QAP {
		if row.ATC == "WC100" {
			rows++
		}
	}
	if lines != 2 || rows != 2 {
		t.Errorf("a line cannot carry two rates: %d schedule lines, %d alphalist rows", lines, rows)
	}
	// The 2307 has no rate column, so the certificate keeps one line per ATC.
	for _, c := range r.Certificates {
		if c.Payee.ID == who["bayanihan"].ID && (len(c.Lines) != 1 || c.Lines[0].Total != 16000000 || c.Lines[0].Withheld != 810000) {
			t.Errorf("certificate lines %+v", c.Lines)
		}
	}
}

func TestCertificates(t *testing.T) {
	l, who := example(t)
	q := Quarter{2026, 4}
	if err := l.SetIssued(who["reyes"].ID, q, "2027-01-12"); err != nil {
		t.Fatal(err)
	}

	r := l.Report(q, "2027-01-21") // the day after the 2307s were due
	if len(r.Certificates) != 4 {
		t.Fatalf("%d certificates, want one per payee paid", len(r.Certificates))
	}
	var total Centavos
	for _, c := range r.Certificates {
		total += c.TotalWithheld
		if c.From != "2026-10-01" || c.To != "2026-12-31" || c.DueBy != "2027-01-20" {
			t.Errorf("%s: period %s to %s due %s", c.PayeeName, c.From, c.To, c.DueBy)
		}
		issued := c.Payee.ID == who["reyes"].ID
		if issued != (c.IssuedOn != "") || c.Overdue == issued {
			t.Errorf("%s: issued %q overdue %v", c.PayeeName, c.IssuedOn, c.Overdue)
		}
	}
	if total != r.TotalWithheld {
		t.Errorf("certificates add to %s, the return to %s", total, r.TotalWithheld)
	}
	if r.Certificates[0].PayeeName != "Bayanihan Realty Corp." || r.Certificates[3].PayeeName != "Reyes, Maria Santos" {
		t.Errorf("certificates should be in name order")
	}
	cpa := r.Certificates[3]
	if len(cpa.Lines) != 1 || cpa.Lines[0].ATC != "WI010" || cpa.Lines[0].Income != [3]Centavos{2000000, 2000000, 0} ||
		cpa.Lines[0].Total != 4000000 || cpa.Lines[0].Withheld != 200000 {
		t.Errorf("CPA certificate %+v", cpa.Lines)
	}

	// On the due date itself nothing is overdue yet.
	for _, c := range l.Report(q, "2027-01-20").Certificates {
		if c.Overdue {
			t.Errorf("%s is not overdue on the due date", c.PayeeName)
		}
	}
}

func hasFlag(flags []Flag, level, subjectPart, messagePart string) bool {
	for _, f := range flags {
		if f.Level == level && strings.Contains(f.Subject, subjectPart) && strings.Contains(f.Message, messagePart) {
			return true
		}
	}
	return false
}

func TestFlags(t *testing.T) {
	l, who := example(t)
	q := Quarter{2026, 4}
	r := l.Report(q, "2027-01-10")
	if !hasFlag(r.Flags, "bad", "Dela Cruz", "4,000.00 short") {
		t.Errorf("the under-withheld payment should be flagged: %+v", r.Flags)
	}
	if len(r.Flags) != 1 {
		t.Errorf("only the misrated payment should be flagged in a clean quarter: %+v", r.Flags)
	}

	// A lower-rate code on a payee with no sworn declaration.
	late := mustPayee(t, l, Payee{Kind: Individual, LastName: "Santos", FirstName: "Pedro"})
	mustPay(t, l, "2026-12-20", late.ID, "WI010", 1000000, nil)
	over := Centavos(300000)
	mustPay(t, l, "2026-12-21", who["kislap"].ID, "WC120", 1000000, &over)
	// A higher-rate code on a payee whose details point to the lower one.
	mustPay(t, l, "2026-12-22", who["reyes"].ID, "WI011", 1000000, nil)
	l.RemoveRemittance("2026-11")
	if err := l.PutRemittance(Remittance{Month: "2026-10", Amount: 300000}); err != nil {
		t.Fatal(err)
	}

	r = l.Report(q, "2027-01-21")
	checks := []struct{ level, subject, message string }{
		{"bad", "Santos, Pedro · WI010", "no sworn declaration"},
		{"bad", "Santos, Pedro", "No TIN is on file"},
		{"warn", "Kislap", "2,800.00 over"},
		{"warn", "Reyes, Maria Santos · WI011", "lower rate"},
		{"bad", "0619-E 2026-11", "no remittance is recorded"},
		{"warn", "0619-E 2026-10", "3,000.00 was remitted"},
		{"bad", "2307 · Bayanihan", "not marked as issued"},
	}
	for _, c := range checks {
		if !hasFlag(r.Flags, c.level, c.subject, c.message) {
			t.Errorf("missing %s flag on %q containing %q", c.level, c.subject, c.message)
		}
	}
	for i := 1; i < len(r.Flags); i++ {
		if r.Flags[i-1].Level == "warn" && r.Flags[i].Level == "bad" {
			t.Error("the serious flags should come first")
		}
	}

	// Before the 0619-E is due, a missing remittance is not yet a finding.
	if early := l.Report(q, "2026-12-10"); hasFlag(early.Flags, "bad", "0619-E 2026-11", "") {
		t.Error("the November 0619-E is not late on 10 December")
	}
}

func TestAnEmptyQuarter(t *testing.T) {
	r := New().Report(Quarter{2026, 4}, "2027-03-01")
	if r.TotalWithheld != 0 || r.StillDue != 0 || len(r.Flags) != 0 || len(r.QAP) != 0 || len(r.Certificates) != 0 {
		t.Errorf("an empty quarter should be all zeroes and no flags: %+v", r)
	}
	if r.Schedule == nil || r.QAP == nil || r.Flags == nil || r.Payments == nil {
		t.Error("the interface expects empty lists, not nulls")
	}
}

func TestOverRemittanceIsNegative(t *testing.T) {
	l, _ := example(t)
	if err := l.PutRemittance(Remittance{Month: "2026-11", Amount: 2000000}); err != nil {
		t.Fatal(err)
	}
	if r := l.Report(Quarter{2026, 4}, "2027-01-10"); r.StillDue != -933333 {
		t.Errorf("still due %s, want an over-remittance of 9,333.33", r.StillDue)
	}
}

func TestQAPCSV(t *testing.T) {
	l, who := example(t)
	trap := who["kislap"]
	trap.RegisteredName = "=HYPERLINK(\"http://example.invalid\")"
	if _, err := l.PutPayee(trap); err != nil {
		t.Fatal(err)
	}
	r := l.Report(Quarter{2026, 4}, "2027-01-10")
	var buf bytes.Buffer
	if err := WriteQAPCSV(&buf, r); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 6 { // header, four payees, total
		t.Fatalf("%d rows", len(rows))
	}
	if rows[0][10] != "2026-10 Income Payment" || rows[0][15] != "2026-12 Tax Withheld" || len(rows[0]) != 18 {
		t.Errorf("header %v", rows[0])
	}
	// Row 1 is the formula-named payee: "=" sorts ahead of the letters.
	if !strings.HasPrefix(rows[1][3], "'=") {
		t.Errorf("a name that starts like a formula must be defused: %q", rows[1][3])
	}
	rent := rows[2]
	want := []string{"2", "234-567-890", "000", "Bayanihan Realty Corp.", "", "", "", "WC100", "Rentals", "5%",
		"50000.00", "2500.00", "50000.00", "2500.00", "50000.00", "2500.00", "150000.00", "7500.00"}
	if strings.Join(rent, "|") != strings.Join(want, "|") {
		t.Errorf("rent row\n got %v\nwant %v", rent, want)
	}
	total := rows[5]
	if total[8] != "TOTAL" || total[16] != "303333.33" || total[17] != "14166.67" || total[11] != "3500.00" {
		t.Errorf("total row %v", total)
	}
}

func TestPaymentsCSV(t *testing.T) {
	l, _ := example(t)
	var buf bytes.Buffer
	if err := WritePaymentsCSV(&buf, l.Report(Quarter{2026, 4}, "2027-01-10")); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil || len(rows) != 8 {
		t.Fatalf("%d rows, %v", len(rows), err)
	}
	last := rows[7]
	want := []string{"2026-12-18", "Dela Cruz, Juan", "WI011", "", "80000.00", "10%", "8000.00", "4000.00", "-4000.00", ""}
	if strings.Join(last, "|") != strings.Join(want, "|") {
		t.Errorf("last row\n got %v\nwant %v", last, want)
	}
}
