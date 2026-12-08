package ewt

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Payor is the withholding agent: the business that pays suppliers, withholds,
// remits and issues the certificates.
type Payor struct {
	Name    string `json:"name"`
	TIN     string `json:"tin"`
	Address string `json:"address"`
	ZIP     string `json:"zip"`
	RDO     string `json:"rdo"`
	// TopWithholdingAgent: named as one by the BIR. It switches on the 1% on
	// goods and 2% on services for suppliers no other item covers.
	TopWithholdingAgent bool `json:"topWithholdingAgent"`
}

// Params are the figures the user can change, because a rule may.
type Params struct {
	// CasualPurchase is the single-purchase amount from which a top
	// withholding agent withholds from a supplier that is not a regular one.
	CasualPurchase Centavos `json:"casualPurchase"`
	// VATBP is the VAT rate used to bring a VAT-inclusive amount back to the
	// income payment.
	VATBP int `json:"vatBP"`
}

// DefaultParams are the figures in force when this was written.
func DefaultParams() Params {
	return Params{CasualPurchase: 10_000_00, VATBP: 1200}
}

// Payee is a supplier the payor withholds from.
type Payee struct {
	ID   string    `json:"id"`
	Kind PayeeKind `json:"kind"`
	// TIN is digits only: nine, or nine plus a three- to five-digit branch code.
	TIN string `json:"tin"`
	// RegisteredName is for a non-individual; the three name parts are for an
	// individual. The alphalist keeps them in separate columns.
	RegisteredName string `json:"registeredName"`
	LastName       string `json:"lastName"`
	FirstName      string `json:"firstName"`
	MiddleName     string `json:"middleName"`
	Address        string `json:"address"`
	ZIP            string `json:"zip"`

	VATRegistered    bool `json:"vatRegistered"`
	SwornDeclaration bool `json:"swornDeclaration"`
	OverThreshold    bool `json:"overThreshold"`
	RegularSupplier  bool `json:"regularSupplier"`
}

// Name is the payee as one line, for lists and sorting.
func (p Payee) Name() string {
	if p.Kind == NonIndividual {
		return p.RegisteredName
	}
	name := p.LastName + ", " + p.FirstName
	if p.MiddleName != "" {
		name += " " + p.MiddleName
	}
	return name
}

// Profile is the part of the payee the rate depends on.
func (p Payee) Profile() Profile {
	return Profile{Kind: p.Kind, VATRegistered: p.VATRegistered, SwornDeclaration: p.SwornDeclaration,
		OverThreshold: p.OverThreshold, RegularSupplier: p.RegularSupplier}
}

// NormaliseTIN strips the dashes and spaces from a TIN and checks its length.
// An empty TIN is allowed — a supplier may not have given it yet — and is
// flagged on the quarter instead. Only the shape is checked: this tool cannot
// tell whether a TIN is a real one.
func NormaliseTIN(raw string) (string, error) {
	var digits strings.Builder
	for _, ch := range raw {
		switch {
		case ch >= '0' && ch <= '9':
			digits.WriteRune(ch)
		case ch == '-' || ch == ' ':
		default:
			return "", fmt.Errorf("%q is not a TIN: only digits, dashes and spaces belong in one", raw)
		}
	}
	tin := digits.String()
	switch len(tin) {
	case 0, 9, 12, 13, 14:
		return tin, nil
	}
	return "", fmt.Errorf("%q has %d digits: a TIN is nine digits, or nine plus a three- to five-digit branch code", raw, len(tin))
}

// SplitTIN is the nine-digit TIN written 123-456-789, and the branch code.
func SplitTIN(tin string) (base, branch string) {
	if len(tin) < 9 {
		return tin, ""
	}
	return tin[0:3] + "-" + tin[3:6] + "-" + tin[6:9], tin[9:]
}

// Payment is one income payment to a payee and the tax taken out of it.
type Payment struct {
	ID        string `json:"id"`
	Date      string `json:"date"`
	PayeeID   string `json:"payeeId"`
	ATC       string `json:"atc"`
	Reference string `json:"reference"`
	Note      string `json:"note"`
	// Income is the income payment exclusive of VAT: the tax base.
	Income Centavos `json:"income"`
	// RateBP is the rate book's rate on the day the payment was entered. It is
	// kept with the payment so that a later change to the book does not
	// rewrite a quarter already filed.
	RateBP int `json:"rateBP"`
	// Expected is Income at RateBP. Withheld is what was actually deducted;
	// the two differ when a payment was misrated, and the difference is what
	// the quarter flags.
	Expected Centavos `json:"expected"`
	Withheld Centavos `json:"withheld"`
}

// Remittance is a 0619-E payment for the first or second month of a quarter.
type Remittance struct {
	Month     string   `json:"month"` // YYYY-MM
	Amount    Centavos `json:"amount"`
	PaidOn    string   `json:"paidOn"`
	Reference string   `json:"reference"`
}

// Issue records that a payee's 2307 for a quarter has been handed over.
type Issue struct {
	PayeeID  string `json:"payeeId"`
	Year     int    `json:"year"`
	Q        int    `json:"q"`
	IssuedOn string `json:"issuedOn"`
}

// Ledger is everything the tool keeps: one payor, its payees, the payments
// made to them, the monthly remittances, and which certificates have gone out.
type Ledger struct {
	Payor       Payor        `json:"payor"`
	Params      Params       `json:"params"`
	CustomRates []Rate       `json:"customRates"`
	Payees      []Payee      `json:"payees"`
	Payments    []Payment    `json:"payments"`
	Remittances []Remittance `json:"remittances"`
	Issued      []Issue      `json:"issued"`
	NextID      int          `json:"nextId"`
}

// New is an empty ledger with the default figures.
func New() *Ledger {
	l := &Ledger{Params: DefaultParams()}
	l.Normalise()
	return l
}

// Normalise repairs what a hand-edited or older data file may lack, so the
// rest of the package can rely on non-nil slices and sane parameters.
func (l *Ledger) Normalise() {
	if l.CustomRates == nil {
		l.CustomRates = []Rate{}
	}
	if l.Payees == nil {
		l.Payees = []Payee{}
	}
	if l.Payments == nil {
		l.Payments = []Payment{}
	}
	if l.Remittances == nil {
		l.Remittances = []Remittance{}
	}
	if l.Issued == nil {
		l.Issued = []Issue{}
	}
	if l.Params.VATBP <= 0 || l.Params.VATBP > 10_000 {
		l.Params.VATBP = DefaultParams().VATBP
	}
	if l.Params.CasualPurchase < 0 {
		l.Params.CasualPurchase = DefaultParams().CasualPurchase
	}
	if l.NextID < 1 {
		l.NextID = 1
	}
}

func (l *Ledger) newID(prefix string) string {
	id := fmt.Sprintf("%s%d", prefix, l.NextID)
	l.NextID++
	return id
}

// Rates is the built-in table with the user's lines laid over it.
func (l *Ledger) Rates() []Rate { return MergeRates(l.CustomRates) }

// RateFor looks one ATC up in the book.
func (l *Ledger) RateFor(atc string) (Rate, bool) {
	for _, r := range l.Rates() {
		if r.ATC == atc {
			return r, true
		}
	}
	return Rate{}, false
}

// Payee looks a payee up by ID.
func (l *Ledger) Payee(id string) (Payee, bool) {
	for _, p := range l.Payees {
		if p.ID == id {
			return p, true
		}
	}
	return Payee{}, false
}

// SetPayor saves the payor's details and the editable figures.
func (l *Ledger) SetPayor(payor Payor, params Params) error {
	tin, err := NormaliseTIN(payor.TIN)
	if err != nil {
		return err
	}
	if params.VATBP <= 0 || params.VATBP > 10_000 {
		return errors.New("the VAT rate has to be more than 0% and no more than 100%")
	}
	if params.CasualPurchase < 0 || params.CasualPurchase > maxAmount {
		return errors.New("the casual purchase amount is out of range")
	}
	payor.TIN = tin
	payor.Name = strings.TrimSpace(payor.Name)
	payor.Address = strings.TrimSpace(payor.Address)
	payor.ZIP = strings.TrimSpace(payor.ZIP)
	payor.RDO = strings.TrimSpace(payor.RDO)
	l.Payor, l.Params = payor, params
	return nil
}

// PutPayee adds a payee, or replaces the one with the same ID.
func (l *Ledger) PutPayee(p Payee) (Payee, error) {
	kind, err := ParsePayeeKind(string(p.Kind))
	if err != nil {
		return p, err
	}
	p.Kind = kind
	if p.TIN, err = NormaliseTIN(p.TIN); err != nil {
		return p, err
	}
	for _, field := range []*string{&p.RegisteredName, &p.LastName, &p.FirstName, &p.MiddleName, &p.Address, &p.ZIP} {
		*field = strings.TrimSpace(*field)
	}
	if kind == NonIndividual {
		if p.RegisteredName == "" {
			return p, errors.New("a non-individual payee needs its registered name")
		}
		p.LastName, p.FirstName, p.MiddleName = "", "", ""
	} else {
		if p.LastName == "" || p.FirstName == "" {
			return p, errors.New("an individual payee needs a last name and a first name")
		}
		p.RegisteredName = ""
	}

	if p.ID == "" {
		for _, other := range l.Payees {
			if p.TIN != "" && other.TIN == p.TIN {
				return p, fmt.Errorf("%s is already on the list with that TIN", other.Name())
			}
		}
		p.ID = l.newID("payee-")
		l.Payees = append(l.Payees, p)
		return p, nil
	}
	for i, existing := range l.Payees {
		if existing.ID != p.ID {
			continue
		}
		if existing.Kind != p.Kind && l.paidTo(p.ID) {
			// The payments carry WI or WC codes that would no longer fit.
			return p, errors.New("this payee already has payments recorded, so it cannot change between individual and non-individual")
		}
		l.Payees[i] = p
		return p, nil
	}
	return p, fmt.Errorf("there is no payee %q to update", p.ID)
}

func (l *Ledger) paidTo(payeeID string) bool {
	for _, pay := range l.Payments {
		if pay.PayeeID == payeeID {
			return true
		}
	}
	return false
}

// RemovePayee takes a payee off the list. One with payments stays: the
// alphalist for those quarters still needs its name and TIN.
func (l *Ledger) RemovePayee(id string) error {
	if l.paidTo(id) {
		return errors.New("this payee has payments recorded and cannot be removed; remove the payments first")
	}
	for i, p := range l.Payees {
		if p.ID == id {
			l.Payees = append(l.Payees[:i], l.Payees[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("there is no payee %q", id)
}

// PutPayment adds a payment, or replaces the one with the same ID. withheld
// is nil when the user left it blank, meaning "what the rate book says".
func (l *Ledger) PutPayment(p Payment, withheld *Centavos) (Payment, error) {
	if _, err := ParseDay(p.Date); err != nil {
		return p, err
	}
	p.Date = strings.TrimSpace(p.Date)
	payee, ok := l.Payee(p.PayeeID)
	if !ok {
		return p, errors.New("pick the payee this payment was made to")
	}
	p.ATC = strings.ToUpper(strings.TrimSpace(p.ATC))
	rate, ok := l.RateFor(p.ATC)
	if !ok {
		return p, fmt.Errorf("%q is not in the rate book; add it there first", p.ATC)
	}
	if rate.Payee != payee.Kind {
		return p, fmt.Errorf("%s is the code for %s payees, and %s is not one", p.ATC, kindWord(rate.Payee), payee.Name())
	}
	if p.Income <= 0 || p.Income > maxAmount {
		return p, errors.New("the income payment has to be more than zero")
	}
	p.Reference = strings.TrimSpace(p.Reference)
	p.Note = strings.TrimSpace(p.Note)
	p.RateBP = rate.BP
	p.Expected = p.Income.MulBP(rate.BP)
	p.Withheld = p.Expected
	if withheld != nil {
		if *withheld < 0 || *withheld > p.Income {
			return p, errors.New("the tax withheld cannot be more than the income payment")
		}
		p.Withheld = *withheld
	}

	if p.ID == "" {
		p.ID = l.newID("pay-")
		l.Payments = append(l.Payments, p)
	} else {
		found := false
		for i := range l.Payments {
			if l.Payments[i].ID == p.ID {
				l.Payments[i], found = p, true
			}
		}
		if !found {
			return p, fmt.Errorf("there is no payment %q to update", p.ID)
		}
	}
	sort.SliceStable(l.Payments, func(i, j int) bool { return l.Payments[i].Date < l.Payments[j].Date })
	return p, nil
}

func kindWord(k PayeeKind) string {
	if k == NonIndividual {
		return "non-individual"
	}
	return "individual"
}

// RemovePayment deletes one payment.
func (l *Ledger) RemovePayment(id string) error {
	for i, p := range l.Payments {
		if p.ID == id {
			l.Payments = append(l.Payments[:i], l.Payments[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("there is no payment %q", id)
}

// PutRemittance records the 0619-E payment for a month, replacing any earlier
// entry for that month.
func (l *Ledger) PutRemittance(r Remittance) error {
	r.Month = strings.TrimSpace(r.Month)
	if _, _, err := RemittanceMonth(r.Month); err != nil {
		return err
	}
	if r.Amount < 0 || r.Amount > maxAmount {
		return errors.New("the amount remitted is out of range")
	}
	r.PaidOn = strings.TrimSpace(r.PaidOn)
	if r.PaidOn != "" {
		if _, err := ParseDay(r.PaidOn); err != nil {
			return err
		}
	}
	r.Reference = strings.TrimSpace(r.Reference)
	l.RemoveRemittance(r.Month)
	l.Remittances = append(l.Remittances, r)
	sort.Slice(l.Remittances, func(i, j int) bool { return l.Remittances[i].Month < l.Remittances[j].Month })
	return nil
}

// RemoveRemittance clears the entry for a month, if there is one.
func (l *Ledger) RemoveRemittance(month string) bool {
	for i, r := range l.Remittances {
		if r.Month == month {
			l.Remittances = append(l.Remittances[:i], l.Remittances[i+1:]...)
			return true
		}
	}
	return false
}

// SetIssued records the day a payee's 2307 for a quarter was issued. An empty
// date clears the record.
func (l *Ledger) SetIssued(payeeID string, q Quarter, issuedOn string) error {
	if _, ok := l.Payee(payeeID); !ok {
		return fmt.Errorf("there is no payee %q", payeeID)
	}
	issuedOn = strings.TrimSpace(issuedOn)
	if issuedOn != "" {
		if _, err := ParseDay(issuedOn); err != nil {
			return err
		}
	}
	kept := l.Issued[:0]
	for _, i := range l.Issued {
		if !(i.PayeeID == payeeID && i.Year == q.Year && i.Q == q.Q) {
			kept = append(kept, i)
		}
	}
	l.Issued = kept
	if issuedOn != "" {
		l.Issued = append(l.Issued, Issue{PayeeID: payeeID, Year: q.Year, Q: q.Q, IssuedOn: issuedOn})
	}
	return nil
}

// PutRate adds a line to the rate book or overrides a built-in one.
func (l *Ledger) PutRate(r Rate) (Rate, error) {
	r, err := NormaliseRate(r)
	if err != nil {
		return r, err
	}
	for i := range l.CustomRates {
		if l.CustomRates[i].ATC == r.ATC {
			l.CustomRates[i] = r
			return r, nil
		}
	}
	l.CustomRates = append(l.CustomRates, r)
	return r, nil
}

// RemoveRate drops the user's line for an ATC, which brings the built-in line
// back if there is one. A code that payments still use and that has no
// built-in line to fall back on stays.
func (l *Ledger) RemoveRate(atc string) error {
	for i, r := range l.CustomRates {
		if r.ATC != atc {
			continue
		}
		rest := append(append([]Rate{}, l.CustomRates[:i]...), l.CustomRates[i+1:]...)
		stillThere := false
		for _, m := range MergeRates(rest) {
			stillThere = stillThere || m.ATC == atc
		}
		if !stillThere {
			for _, p := range l.Payments {
				if p.ATC == atc {
					return fmt.Errorf("%s is used by payments on the ledger and cannot be removed", atc)
				}
			}
		}
		l.CustomRates = rest
		return nil
	}
	return nil
}
