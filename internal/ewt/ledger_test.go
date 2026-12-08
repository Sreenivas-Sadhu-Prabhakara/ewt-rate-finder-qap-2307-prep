package ewt

import (
	"strings"
	"testing"
)

func mustPayee(t *testing.T, l *Ledger, p Payee) Payee {
	t.Helper()
	saved, err := l.PutPayee(p)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func mustPay(t *testing.T, l *Ledger, date, payeeID, atc string, income Centavos, withheld *Centavos) Payment {
	t.Helper()
	saved, err := l.PutPayment(Payment{Date: date, PayeeID: payeeID, ATC: atc, Income: income}, withheld)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func TestNormaliseTIN(t *testing.T) {
	good := map[string]string{
		"": "", "123-456-789": "123456789", "123-456-789-000": "123456789000",
		"123 456 789 00000": "12345678900000", "1234567890001": "1234567890001",
	}
	for in, want := range good {
		if got, err := NormaliseTIN(in); err != nil || got != want {
			t.Errorf("NormaliseTIN(%q) = %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{"12345678", "1234567890", "123-456-78X", "123456789000000"} {
		if _, err := NormaliseTIN(bad); err == nil {
			t.Errorf("NormaliseTIN(%q) should fail", bad)
		}
	}
	if base, branch := SplitTIN("12345678900000"); base != "123-456-789" || branch != "00000" {
		t.Errorf("SplitTIN = %q %q", base, branch)
	}
	if base, branch := SplitTIN(""); base != "" || branch != "" {
		t.Errorf("SplitTIN of nothing = %q %q", base, branch)
	}
}

func TestPutPayee(t *testing.T) {
	l := New()
	corp := mustPayee(t, l, Payee{Kind: NonIndividual, TIN: "111-222-333-000", RegisteredName: " Bayanihan Realty Corp. ", LastName: "ignored"})
	if corp.ID == "" || corp.TIN != "111222333000" || corp.RegisteredName != "Bayanihan Realty Corp." || corp.LastName != "" {
		t.Errorf("saved %+v", corp)
	}
	person := mustPayee(t, l, Payee{Kind: Individual, LastName: "Reyes", FirstName: "Maria", MiddleName: "Santos"})
	if person.Name() != "Reyes, Maria Santos" || person.ID == corp.ID {
		t.Errorf("saved %+v", person)
	}

	refused := []Payee{
		{Kind: "trust", RegisteredName: "X"},
		{Kind: NonIndividual},
		{Kind: Individual, LastName: "Reyes"},
		{Kind: Individual, LastName: "A", FirstName: "B", TIN: "12"},
		{Kind: NonIndividual, RegisteredName: "Twin", TIN: "111222333000"}, // same TIN as corp
		{ID: "payee-99", Kind: NonIndividual, RegisteredName: "Ghost"},
	}
	for _, p := range refused {
		if _, err := l.PutPayee(p); err == nil {
			t.Errorf("%+v should be refused", p)
		}
	}
	if len(l.Payees) != 2 {
		t.Errorf("refused payees must not be added: %d on the list", len(l.Payees))
	}

	// An update keeps the ID and replaces the details.
	person.SwornDeclaration = true
	if _, err := l.PutPayee(person); err != nil {
		t.Fatal(err)
	}
	if got, _ := l.Payee(person.ID); !got.SwornDeclaration || len(l.Payees) != 2 {
		t.Errorf("update lost: %+v", got)
	}
}

func TestPutPayment(t *testing.T) {
	l := New()
	cpa := mustPayee(t, l, Payee{Kind: Individual, LastName: "Reyes", FirstName: "Maria", SwornDeclaration: true})
	lessor := mustPayee(t, l, Payee{Kind: NonIndividual, RegisteredName: "Bayanihan Realty Corp."})

	p := mustPay(t, l, "2026-10-05", cpa.ID, "wi010", 2000000, nil)
	if p.ATC != "WI010" || p.RateBP != 500 || p.Expected != 100000 || p.Withheld != 100000 {
		t.Errorf("payment %+v", p)
	}
	short := Centavos(50000)
	p2 := mustPay(t, l, "2026-10-01", lessor.ID, "WC100", 5000000, &short)
	if p2.Expected != 250000 || p2.Withheld != 50000 {
		t.Errorf("payment %+v", p2)
	}
	if l.Payments[0].ID != p2.ID {
		t.Error("payments should be kept in date order")
	}

	tooMuch := Centavos(2000001)
	refused := []struct {
		pay      Payment
		withheld *Centavos
	}{
		{Payment{Date: "2026-13-01", PayeeID: cpa.ID, ATC: "WI010", Income: 100}, nil},
		{Payment{Date: "2026-10-05", PayeeID: "nobody", ATC: "WI010", Income: 100}, nil},
		{Payment{Date: "2026-10-05", PayeeID: cpa.ID, ATC: "WI999", Income: 100}, nil},
		{Payment{Date: "2026-10-05", PayeeID: cpa.ID, ATC: "WC010", Income: 100}, nil}, // corporate code, individual payee
		{Payment{Date: "2026-10-05", PayeeID: lessor.ID, ATC: "WI100", Income: 100}, nil},
		{Payment{Date: "2026-10-05", PayeeID: cpa.ID, ATC: "WI010", Income: 0}, nil},
		{Payment{Date: "2026-10-05", PayeeID: cpa.ID, ATC: "WI010", Income: 2000000}, &tooMuch},
		{Payment{ID: "pay-99", Date: "2026-10-05", PayeeID: cpa.ID, ATC: "WI010", Income: 100}, nil},
	}
	for _, r := range refused {
		if _, err := l.PutPayment(r.pay, r.withheld); err == nil {
			t.Errorf("%+v should be refused", r.pay)
		}
	}
	if len(l.Payments) != 2 {
		t.Errorf("refused payments must not be added: %d on the ledger", len(l.Payments))
	}

	// Editing a payment re-reads the rate book.
	p.Income = 4000000
	edited, err := l.PutPayment(p, nil)
	if err != nil || edited.Expected != 200000 || len(l.Payments) != 2 {
		t.Errorf("edit: %+v %v", edited, err)
	}
}

func TestAPaymentKeepsTheRateItWasEnteredAt(t *testing.T) {
	l := New()
	firm := mustPayee(t, l, Payee{Kind: NonIndividual, RegisteredName: "Kislap Janitorial Services Inc."})
	before := mustPay(t, l, "2026-10-05", firm.ID, "WC120", 1000000, nil)
	if _, err := l.PutRate(Rate{ATC: "WC120", Nature: "contractor", BP: 300}); err != nil {
		t.Fatal(err)
	}
	after := mustPay(t, l, "2026-11-05", firm.ID, "WC120", 1000000, nil)
	if l.Payments[0].RateBP != 200 || l.Payments[0].Expected != before.Expected || after.RateBP != 300 || after.Expected != 30000 {
		t.Errorf("before %+v, after %+v", l.Payments[0], after)
	}
}

func TestPayeesWithPaymentsAreProtected(t *testing.T) {
	l := New()
	cpa := mustPayee(t, l, Payee{Kind: Individual, LastName: "Reyes", FirstName: "Maria"})
	idle := mustPayee(t, l, Payee{Kind: Individual, LastName: "Cruz", FirstName: "Ana"})
	pay := mustPay(t, l, "2026-10-05", cpa.ID, "WI011", 100000, nil)

	if err := l.RemovePayee(cpa.ID); err == nil {
		t.Error("a payee with payments must not be removable")
	}
	flipped := cpa
	flipped.Kind, flipped.RegisteredName = NonIndividual, "Reyes & Co."
	if _, err := l.PutPayee(flipped); err == nil {
		t.Error("a payee with payments must not change kind")
	}
	if err := l.RemovePayee(idle.ID); err != nil {
		t.Error(err)
	}
	if err := l.RemovePayment(pay.ID); err != nil {
		t.Error(err)
	}
	if err := l.RemovePayee(cpa.ID); err != nil {
		t.Error(err)
	}
	if err := l.RemovePayment("pay-404"); err == nil {
		t.Error("removing a payment that is not there should say so")
	}
}

func TestRemittances(t *testing.T) {
	l := New()
	if err := l.PutRemittance(Remittance{Month: "2026-10", Amount: 350000, PaidOn: "2026-11-09", Reference: "eFPS 123"}); err != nil {
		t.Fatal(err)
	}
	// A second entry for the month replaces the first.
	if err := l.PutRemittance(Remittance{Month: "2026-10", Amount: 360000}); err != nil {
		t.Fatal(err)
	}
	if len(l.Remittances) != 1 || l.Remittances[0].Amount != 360000 {
		t.Errorf("remittances %+v", l.Remittances)
	}
	err := l.PutRemittance(Remittance{Month: "2026-12", Amount: 1})
	if err == nil || !strings.Contains(err.Error(), "1601-EQ") {
		t.Errorf("the third month has no 0619-E: %v", err)
	}
	if err := l.PutRemittance(Remittance{Month: "2026-11", Amount: 1, PaidOn: "yesterday"}); err == nil {
		t.Error("a bad paid-on date should be refused")
	}
	if !l.RemoveRemittance("2026-10") || l.RemoveRemittance("2026-10") {
		t.Error("remove should succeed once")
	}
}

func TestIssued(t *testing.T) {
	l := New()
	cpa := mustPayee(t, l, Payee{Kind: Individual, LastName: "Reyes", FirstName: "Maria"})
	q := Quarter{2026, 4}
	if err := l.SetIssued(cpa.ID, q, "2027-01-15"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetIssued(cpa.ID, q, "2027-01-18"); err != nil {
		t.Fatal(err)
	}
	if len(l.Issued) != 1 || l.Issued[0].IssuedOn != "2027-01-18" {
		t.Errorf("issued %+v", l.Issued)
	}
	if err := l.SetIssued(cpa.ID, q, ""); err != nil || len(l.Issued) != 0 {
		t.Errorf("clearing: %v %+v", err, l.Issued)
	}
	if err := l.SetIssued("nobody", q, "2027-01-15"); err == nil {
		t.Error("an unknown payee should be refused")
	}
	if err := l.SetIssued(cpa.ID, q, "15 Jan"); err == nil {
		t.Error("a bad date should be refused")
	}
}

func TestRateBookEdits(t *testing.T) {
	l := New()
	shop := mustPayee(t, l, Payee{Kind: NonIndividual, RegisteredName: "Tindahan Online Inc."})
	if _, err := l.PutRate(Rate{ATC: "WC820", BP: 50}); err != nil {
		t.Fatal(err)
	}
	if _, err := l.PutRate(Rate{ATC: "WC820", BP: 100}); err != nil {
		t.Fatal(err)
	}
	if len(l.CustomRates) != 1 || l.CustomRates[0].BP != 100 {
		t.Errorf("putting the same ATC twice should replace: %+v", l.CustomRates)
	}
	mustPay(t, l, "2026-10-05", shop.ID, "WC820", 100000, nil)
	if err := l.RemoveRate("WC820"); err == nil {
		t.Error("a custom code payments use, with no built-in behind it, must stay")
	}
	// An override of a built-in can always be dropped: the built-in returns.
	if _, err := l.PutRate(Rate{ATC: "WC100", Nature: "rental", BP: 700}); err != nil {
		t.Fatal(err)
	}
	if err := l.RemoveRate("WC100"); err != nil {
		t.Error(err)
	}
	if r, _ := l.RateFor("WC100"); r.BP != 500 || r.Custom {
		t.Errorf("the built-in should be back: %+v", r)
	}
}

func TestSetPayor(t *testing.T) {
	l := New()
	err := l.SetPayor(Payor{Name: " Lakambini Trading Corp. ", TIN: "009-876-543-000", TopWithholdingAgent: true}, DefaultParams())
	if err != nil || l.Payor.TIN != "009876543000" || l.Payor.Name != "Lakambini Trading Corp." {
		t.Errorf("payor %+v, %v", l.Payor, err)
	}
	if err := l.SetPayor(Payor{TIN: "12"}, DefaultParams()); err == nil {
		t.Error("a bad TIN should be refused")
	}
	if err := l.SetPayor(Payor{}, Params{VATBP: 0, CasualPurchase: 1}); err == nil {
		t.Error("a zero VAT rate should be refused")
	}
}

func TestNormaliseRepairsAHandEditedFile(t *testing.T) {
	l := &Ledger{}
	l.Normalise()
	if l.Payees == nil || l.Payments == nil || l.Remittances == nil || l.Issued == nil || l.CustomRates == nil {
		t.Error("slices should never be nil")
	}
	if l.Params.VATBP != 1200 || l.NextID != 1 {
		t.Errorf("params %+v next %d", l.Params, l.NextID)
	}
}
