package ewt

import (
	"fmt"
	"sort"
)

// MonthTotal is one month of the quarter: what a 0619-E for it would carry.
type MonthTotal struct {
	Month    string   `json:"month"`
	Count    int      `json:"count"`
	Income   Centavos `json:"income"`
	Expected Centavos `json:"expected"`
	Withheld Centavos `json:"withheld"`
	// Remitted is what was recorded as paid on the 0619-E for the month; nil
	// when nothing is recorded, and always nil for the third month.
	Remitted *Remittance `json:"remitted"`
}

// ScheduleLine is one line of Part II of the 1601-EQ: an ATC, the tax base for
// the quarter, the rate and the tax withheld.
type ScheduleLine struct {
	ATC      string   `json:"atc"`
	RateBP   int      `json:"rateBP"`
	Base     Centavos `json:"base"`
	Withheld Centavos `json:"withheld"`
}

// QAPRow is one line of the Quarterly Alphalist of Payees: a payee and an ATC,
// with the income payments and the tax withheld month by month.
type QAPRow struct {
	Seq            int         `json:"seq"`
	PayeeID        string      `json:"payeeId"`
	TIN            string      `json:"tin"`
	Branch         string      `json:"branch"`
	RegisteredName string      `json:"registeredName"`
	LastName       string      `json:"lastName"`
	FirstName      string      `json:"firstName"`
	MiddleName     string      `json:"middleName"`
	ATC            string      `json:"atc"`
	Nature         string      `json:"nature"`
	RateBP         int         `json:"rateBP"`
	Income         [3]Centavos `json:"income"`
	Withheld       [3]Centavos `json:"withheld"`
	TotalIncome    Centavos    `json:"totalIncome"`
	TotalWithheld  Centavos    `json:"totalWithheld"`
}

// CertLine is one line of Part III of a 2307.
type CertLine struct {
	ATC      string      `json:"atc"`
	Nature   string      `json:"nature"`
	Income   [3]Centavos `json:"income"`
	Total    Centavos    `json:"total"`
	Withheld Centavos    `json:"withheld"`
}

// Certificate is what goes on one payee's BIR Form 2307 for the quarter.
type Certificate struct {
	Payee         Payee      `json:"payee"`
	PayeeName     string     `json:"payeeName"`
	From          string     `json:"from"`
	To            string     `json:"to"`
	Lines         []CertLine `json:"lines"`
	TotalIncome   Centavos   `json:"totalIncome"`
	TotalWithheld Centavos   `json:"totalWithheld"`
	IssuedOn      string     `json:"issuedOn"`
	DueBy         string     `json:"dueBy"`
	Overdue       bool       `json:"overdue"`
}

// Flag is something on the quarter a person should look at before filing.
type Flag struct {
	Level   string `json:"level"` // "bad" or "warn"
	Subject string `json:"subject"`
	Message string `json:"message"`
}

// PaymentLine is a payment with the payee's name beside it, for listing.
type PaymentLine struct {
	Payment
	PayeeName string `json:"payeeName"`
}

// QuarterReport is the whole quarter worked out from the ledger.
type QuarterReport struct {
	Quarter Quarter `json:"quarter"`
	Label   string  `json:"label"`
	From    string  `json:"from"`
	To      string  `json:"to"`
	AsOf    string  `json:"asOf"`

	Months   [3]MonthTotal  `json:"months"`
	Schedule []ScheduleLine `json:"schedule"`

	// The 1601-EQ arithmetic. TotalWithheld is the form's "Total Taxes
	// Withheld for the Quarter"; TotalRemitted is the two 0619-E payments;
	// StillDue is the difference and is negative for an over-remittance.
	TotalIncome   Centavos `json:"totalIncome"`
	TotalExpected Centavos `json:"totalExpected"`
	TotalWithheld Centavos `json:"totalWithheld"`
	TotalRemitted Centavos `json:"totalRemitted"`
	StillDue      Centavos `json:"stillDue"`

	Deadlines    []Deadline    `json:"deadlines"`
	Flags        []Flag        `json:"flags"`
	QAP          []QAPRow      `json:"qap"`
	Certificates []Certificate `json:"certificates"`
	Payments     []PaymentLine `json:"payments"`
}

// Report works a quarter out. asOf is the day lateness is judged against.
func (l *Ledger) Report(q Quarter, asOf string) QuarterReport {
	months := q.Months()
	out := QuarterReport{
		Quarter: q, Label: q.String(), From: q.Start(), To: q.End(), AsOf: asOf,
		Deadlines: q.Deadlines(),
		Schedule:  []ScheduleLine{}, Flags: []Flag{}, QAP: []QAPRow{},
		Certificates: []Certificate{}, Payments: []PaymentLine{},
	}
	for i := range out.Months {
		out.Months[i].Month = months[i]
	}

	natureOf := map[string]string{}
	rateOf := map[string]Rate{}
	for _, r := range l.Rates() {
		rateOf[r.ATC] = r
		if n, ok := natureByKey(r.Nature); ok {
			natureOf[r.ATC] = n.Label
		}
	}

	type key struct {
		payee, atc string
		bp         int
	}
	schedule := map[key]*ScheduleLine{}
	qap := map[key]*QAPRow{}
	certs := map[string]*Certificate{}
	certLines := map[key]*CertLine{}

	for _, p := range l.Payments {
		m := q.monthIndex(p.Date)
		if m < 0 {
			continue
		}
		payee, _ := l.Payee(p.PayeeID)
		out.Payments = append(out.Payments, PaymentLine{Payment: p, PayeeName: payee.Name()})

		month := &out.Months[m]
		month.Count++
		month.Income += p.Income
		month.Expected += p.Expected
		month.Withheld += p.Withheld

		sk := key{atc: p.ATC, bp: p.RateBP}
		if schedule[sk] == nil {
			schedule[sk] = &ScheduleLine{ATC: p.ATC, RateBP: p.RateBP}
		}
		schedule[sk].Base += p.Income
		schedule[sk].Withheld += p.Withheld

		qk := key{payee: p.PayeeID, atc: p.ATC, bp: p.RateBP}
		row := qap[qk]
		if row == nil {
			base, branch := SplitTIN(payee.TIN)
			row = &QAPRow{PayeeID: payee.ID, TIN: base, Branch: branch,
				RegisteredName: payee.RegisteredName, LastName: payee.LastName,
				FirstName: payee.FirstName, MiddleName: payee.MiddleName,
				ATC: p.ATC, Nature: natureOf[p.ATC], RateBP: p.RateBP}
			qap[qk] = row
		}
		row.Income[m] += p.Income
		row.Withheld[m] += p.Withheld
		row.TotalIncome += p.Income
		row.TotalWithheld += p.Withheld

		cert := certs[p.PayeeID]
		if cert == nil {
			cert = &Certificate{Payee: payee, PayeeName: payee.Name(), From: q.Start(), To: q.End(), Lines: []CertLine{}}
			certs[p.PayeeID] = cert
		}
		ck := key{payee: p.PayeeID, atc: p.ATC}
		line := certLines[ck]
		if line == nil {
			line = &CertLine{ATC: p.ATC, Nature: natureOf[p.ATC]}
			certLines[ck] = line
		}
		line.Income[m] += p.Income
		line.Total += p.Income
		line.Withheld += p.Withheld
		cert.TotalIncome += p.Income
		cert.TotalWithheld += p.Withheld

		out.Flags = append(out.Flags, paymentFlags(p, payee, rateOf[p.ATC])...)
	}

	for i := range out.Months {
		out.TotalIncome += out.Months[i].Income
		out.TotalExpected += out.Months[i].Expected
		out.TotalWithheld += out.Months[i].Withheld
	}

	// 1601-EQ schedule, by ATC.
	for _, line := range schedule {
		out.Schedule = append(out.Schedule, *line)
	}
	sort.Slice(out.Schedule, func(i, j int) bool {
		a, b := out.Schedule[i], out.Schedule[j]
		return a.ATC < b.ATC || (a.ATC == b.ATC && a.RateBP < b.RateBP)
	})

	// Alphalist, by payee name and then ATC, numbered once sorted.
	for _, row := range qap {
		out.QAP = append(out.QAP, *row)
	}
	nameOf := func(r QAPRow) string { return r.RegisteredName + r.LastName + "\x00" + r.FirstName }
	sort.Slice(out.QAP, func(i, j int) bool {
		a, b := out.QAP[i], out.QAP[j]
		if nameOf(a) != nameOf(b) {
			return nameOf(a) < nameOf(b)
		}
		if a.PayeeID != b.PayeeID {
			return a.PayeeID < b.PayeeID
		}
		return a.ATC < b.ATC || (a.ATC == b.ATC && a.RateBP < b.RateBP)
	})
	for i := range out.QAP {
		out.QAP[i].Seq = i + 1
	}

	// Remittances for the first two months, and the 1601-EQ arithmetic.
	for i := 0; i < 2; i++ {
		for j := range l.Remittances {
			if l.Remittances[j].Month == months[i] {
				r := l.Remittances[j]
				out.Months[i].Remitted = &r
				out.TotalRemitted += r.Amount
			}
		}
		month, due := out.Months[i], out.Deadlines[i]
		switch {
		case month.Remitted == nil && month.Withheld > 0 && asOf > due.Effective:
			out.Flags = append(out.Flags, Flag{Level: "bad", Subject: "0619-E " + month.Month,
				Message: fmt.Sprintf("₱%s was withheld in %s and no remittance is recorded. The 0619-E was due on %s.", month.Withheld, month.Month, due.Effective)})
		case month.Remitted != nil && month.Remitted.Amount != month.Withheld:
			out.Flags = append(out.Flags, Flag{Level: "warn", Subject: "0619-E " + month.Month,
				Message: fmt.Sprintf("₱%s was remitted for %s but the ledger shows ₱%s withheld. The difference carries into the 1601-EQ.", month.Remitted.Amount, month.Month, month.Withheld)})
		}
	}
	out.StillDue = out.TotalWithheld - out.TotalRemitted

	// Certificates, by payee name.
	dueBy := out.Deadlines[2].Effective
	for key, line := range certLines {
		certs[key.payee].Lines = append(certs[key.payee].Lines, *line)
	}
	for _, cert := range certs {
		sort.Slice(cert.Lines, func(i, j int) bool { return cert.Lines[i].ATC < cert.Lines[j].ATC })
		cert.DueBy = dueBy
		for _, issue := range l.Issued {
			if issue.PayeeID == cert.Payee.ID && issue.Year == q.Year && issue.Q == q.Q {
				cert.IssuedOn = issue.IssuedOn
			}
		}
		cert.Overdue = cert.IssuedOn == "" && asOf > dueBy
		if cert.Overdue {
			out.Flags = append(out.Flags, Flag{Level: "bad", Subject: "2307 · " + cert.PayeeName,
				Message: fmt.Sprintf("The certificate for %s was due to the payee by %s and is not marked as issued.", q, dueBy)})
		}
		if cert.Payee.TIN == "" {
			out.Flags = append(out.Flags, Flag{Level: "bad", Subject: cert.PayeeName,
				Message: "No TIN is on file for this payee. The alphalist and the 2307 both need it."})
		}
		out.Certificates = append(out.Certificates, *cert)
	}
	sort.Slice(out.Certificates, func(i, j int) bool {
		a, b := out.Certificates[i], out.Certificates[j]
		return a.PayeeName < b.PayeeName || (a.PayeeName == b.PayeeName && a.Payee.ID < b.Payee.ID)
	})

	if len(out.Payments) > 0 && (l.Payor.TIN == "" || l.Payor.Name == "") {
		out.Flags = append(out.Flags, Flag{Level: "warn", Subject: "Payor",
			Message: "The payor's name or TIN is not filled in. Every return and certificate carries both."})
	}
	sort.SliceStable(out.Flags, func(i, j int) bool { return out.Flags[i].Level < out.Flags[j].Level })
	return out
}

// paymentFlags checks one payment against the rate book and the payee's
// profile. These are the misratings the tool exists to catch.
func paymentFlags(p Payment, payee Payee, rate Rate) []Flag {
	var out []Flag
	subject := fmt.Sprintf("%s · %s · %s", p.Date, payee.Name(), p.ATC)
	switch {
	case p.Withheld < p.Expected:
		out = append(out, Flag{Level: "bad", Subject: subject,
			Message: fmt.Sprintf("₱%s was withheld where %s of ₱%s is ₱%s: ₱%s short. A payor answers for tax it should have withheld.",
				p.Withheld, FormatBP(p.RateBP), p.Income, p.Expected, p.Expected-p.Withheld)})
	case p.Withheld > p.Expected:
		out = append(out, Flag{Level: "warn", Subject: subject,
			Message: fmt.Sprintf("₱%s was withheld where %s of ₱%s is ₱%s: ₱%s over.",
				p.Withheld, FormatBP(p.RateBP), p.Income, p.Expected, p.Withheld-p.Expected)})
	}
	if rate.Tier != Flat {
		want, why := payee.Profile().Tier()
		if want == Higher && rate.Tier == Lower {
			out = append(out, Flag{Level: "bad", Subject: subject,
				Message: "This is the lower-rate code, but " + why + "."})
		}
		if want == Lower && rate.Tier == Higher {
			out = append(out, Flag{Level: "warn", Subject: subject,
				Message: "This is the higher-rate code, but the payee's details point to the lower rate: " + why + "."})
		}
	}
	return out
}
