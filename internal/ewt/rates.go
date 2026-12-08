package ewt

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// PayeeKind is what the second letter of an ATC says: WI for an individual
// payee, WC for a corporation or any other non-individual.
type PayeeKind string

const (
	Individual    PayeeKind = "individual"
	NonIndividual PayeeKind = "nonindividual"
)

// ParsePayeeKind reads a payee kind from the interface or a data file.
func ParsePayeeKind(raw string) (PayeeKind, error) {
	switch PayeeKind(strings.ToLower(strings.TrimSpace(raw))) {
	case Individual:
		return Individual, nil
	case NonIndividual:
		return NonIndividual, nil
	}
	return "", fmt.Errorf("%q is not \"individual\" or \"nonindividual\"", raw)
}

// Tier separates the two rates most professional and commission payments
// carry. The lower rate has to be earned: see Profile.Tier.
type Tier string

const (
	Flat   Tier = ""
	Lower  Tier = "lower"
	Higher Tier = "higher"
)

// Nature is a kind of income payment, as the ATC schedule groups them.
type Nature struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Covers is the schedule's own wording, or close to it.
	Covers string `json:"covers"`
	// Caveat is a condition the tool cannot test for you.
	Caveat string `json:"caveat,omitempty"`
	// TopAgentOnly marks the two catch-all items only a top withholding agent
	// withholds under.
	TopAgentOnly bool `json:"topAgentOnly,omitempty"`
}

// OtherNature is where an ATC the user adds goes when it fits no built-in group.
const OtherNature = "other"

var natures = []Nature{
	{Key: "professional", Label: "Professional fees",
		Covers: "Professionals — lawyers, CPAs, engineers and the like."},
	{Key: "consultant", Label: "Management and technical consultants",
		Covers: "Management and technical consultants."},
	{Key: "bookkeeping", Label: "Business and bookkeeping agents",
		Covers: "Business and bookkeeping agents and agencies."},
	{Key: "contractor", Label: "Contractors",
		Covers: "Income payments to certain contractors — general engineering, general building and specialty contractors, and the other contractors the regulations list (security, janitorial, messengerial, printing, advertising, transport, labour-only and similar service contractors).",
		Caveat: "Whether a supplier is one of the listed contractors is a reading of the regulations, not of this tool."},
	{Key: "rental", Label: "Rentals",
		Covers: "Gross rental or lease of real property used in business the payor has no title to or equity in; of personal property in excess of ₱10,000 annually; poles, satellites, transmission facilities and billboards.",
		Caveat: "The ₱10,000 annual floor for personal property is not tracked here: leave such a payment out until the floor is passed."},
	{Key: "broker", Label: "Brokers' and agents' commissions",
		Covers: "Gross commissions or service fees of customs, insurance, stock, immigration and commercial brokers, fees of agents of professional entertainers, and real estate service practitioners."},
	{Key: "salesrep", Label: "Sales representatives' commissions",
		Covers: "Commissions, rebates, discounts and similar considerations paid or granted to independent or exclusive sales representatives and marketing agents and sub-agents, including of multi-level marketing companies."},
	{Key: "director", Label: "Directors' fees (non-employee)",
		Covers: "Fees of directors who are not employees of the company."},
	{Key: "medical", Label: "Medical practitioners, paid by a hospital, clinic or HMO",
		Covers: "Professional fees paid to medical practitioners — doctors of medicine, doctors of veterinary science and dentists — by hospitals and clinics, or paid directly by HMOs and similar establishments."},
	{Key: "entertainer", Label: "Professional entertainers",
		Covers: "Professional entertainers such as actors and actresses, singers, lyricists, composers and emcees."},
	{Key: "talent", Label: "Other talent fees",
		Covers: "Other recipients of talent fees."},
	{Key: "insurance-agent", Label: "Insurance agents and adjusters",
		Covers: "Insurance agents and insurance adjusters."},
	{Key: "agricultural", Label: "Agricultural products",
		Covers: "Income payments to suppliers of agricultural products in excess of a cumulative ₱300,000 within the same taxable year.",
		Caveat: "The cumulative ₱300,000 is not tracked here: enter only the part of a payment that is over it."},
	{Key: "twa-goods", Label: "Goods bought by a top withholding agent", TopAgentOnly: true,
		Covers: "Income payments made by top withholding agents to their local or resident suppliers of goods, other than those covered by other rates of withholding tax."},
	{Key: "twa-services", Label: "Services bought by a top withholding agent", TopAgentOnly: true,
		Covers: "Income payments made by top withholding agents to their local or resident suppliers of services, other than those covered by other rates of withholding tax."},
	{Key: OtherNature, Label: "Other — an ATC you added yourself",
		Covers: "Anything the built-in table does not carry. Add the ATC and its rate from the current BIR schedule under Rate book."},
}

// Natures lists the payment kinds in the order the interface shows them.
func Natures() []Nature { return append([]Nature(nil), natures...) }

func natureByKey(key string) (Nature, bool) {
	for _, n := range natures {
		if n.Key == key {
			return n, true
		}
	}
	return Nature{}, false
}

// Rate is one line of the ATC schedule.
type Rate struct {
	ATC    string    `json:"atc"`
	Nature string    `json:"nature"`
	Payee  PayeeKind `json:"payee"`
	Tier   Tier      `json:"tier"`
	// BP is the rate in basis points: 100 is 1%.
	BP int `json:"bp"`
	// Custom marks a line the user added or changed; it is set by the book,
	// never stored.
	Custom bool `json:"custom,omitempty"`
}

// ScheduleSource names where the built-in table was read from, so that anyone
// checking it knows which printing to compare against.
const ScheduleSource = "Schedule of Alphanumeric Tax Codes printed on BIR Form No. 1601-EQ, January 2019 (ENCS)"

// two builds the four lines of a two-rate nature: individuals at 5% and 10%,
// non-individuals at 10% and 15%.
func two(nature, iLow, iHigh, cLow, cHigh string) []Rate {
	out := []Rate{
		{ATC: iLow, Nature: nature, Payee: Individual, Tier: Lower, BP: 500},
		{ATC: iHigh, Nature: nature, Payee: Individual, Tier: Higher, BP: 1000},
	}
	if cLow != "" {
		out = append(out,
			Rate{ATC: cLow, Nature: nature, Payee: NonIndividual, Tier: Lower, BP: 1000},
			Rate{ATC: cHigh, Nature: nature, Payee: NonIndividual, Tier: Higher, BP: 1500})
	}
	return out
}

func flat(nature, individual, corporate string, bp int) []Rate {
	return []Rate{
		{ATC: individual, Nature: nature, Payee: Individual, BP: bp},
		{ATC: corporate, Nature: nature, Payee: NonIndividual, BP: bp},
	}
}

// BuiltinRates is the table the tool ships with: the supplier payments a small
// business most often withholds on, read line by line from ScheduleSource. It
// is not the whole schedule, and codes added by later issuances are not in it;
// the rate book lets the user add or correct any line.
func BuiltinRates() []Rate {
	var out []Rate
	for _, group := range [][]Rate{
		two("professional", "WI010", "WI011", "WC010", "WC011"),
		two("entertainer", "WI020", "WI021", "WC020", "WC021"),
		two("consultant", "WI050", "WI051", "WC050", "WC051"),
		two("bookkeeping", "WI060", "WI061", "WC060", "WC061"),
		two("insurance-agent", "WI070", "WI071", "WC070", "WC071"),
		two("talent", "WI080", "WI081", "WC080", "WC081"),
		two("director", "WI090", "WI091", "", ""),
		flat("rental", "WI100", "WC100", 500),
		flat("contractor", "WI120", "WC120", 200),
		two("broker", "WI139", "WI140", "WC139", "WC140"),
		// The schedule numbers these two the other way round: 151 is the
		// lower rate and 150 the higher.
		two("medical", "WI151", "WI150", "WC151", "WC150"),
		flat("twa-goods", "WI158", "WC158", 100),
		flat("twa-services", "WI160", "WC160", 200),
		two("salesrep", "WI515", "WI516", "WC515", "WC516"),
		flat("agricultural", "WI610", "WC610", 100),
	} {
		out = append(out, group...)
	}
	return out
}

var atcPattern = regexp.MustCompile(`^W[IC][0-9]{3}$`)

// NormaliseRate checks a line the user typed and fills in what the code itself
// says: the payee kind is the second letter of the ATC and cannot disagree
// with it.
func NormaliseRate(r Rate) (Rate, error) {
	r.ATC = strings.ToUpper(strings.TrimSpace(r.ATC))
	if !atcPattern.MatchString(r.ATC) {
		return r, fmt.Errorf("%q is not an expanded withholding ATC: they are WI or WC followed by three digits", r.ATC)
	}
	r.Payee = Individual
	if r.ATC[1] == 'C' {
		r.Payee = NonIndividual
	}
	if r.Nature == "" {
		r.Nature = OtherNature
	}
	if _, ok := natureByKey(r.Nature); !ok {
		return r, fmt.Errorf("%q is not a kind of payment this tool knows", r.Nature)
	}
	switch r.Tier {
	case Flat, Lower, Higher:
	default:
		return r, fmt.Errorf("%q is not a tier: leave it empty, or use lower or higher", r.Tier)
	}
	if r.BP <= 0 || r.BP > 10_000 {
		return r, errors.New("the rate has to be more than 0% and no more than 100%")
	}
	r.Custom = false
	return r, nil
}

// MergeRates lays the user's lines over the built-in table. A line with the
// same ATC replaces the built-in one; removing it brings the built-in back.
func MergeRates(custom []Rate) []Rate {
	byATC := map[string]Rate{}
	for _, r := range BuiltinRates() {
		byATC[r.ATC] = r
	}
	for _, r := range custom {
		r.Custom = true
		byATC[r.ATC] = r
	}
	out := make([]Rate, 0, len(byATC))
	for _, r := range byATC {
		out = append(out, r)
	}
	order := map[string]int{}
	for i, n := range natures {
		order[n.Key] = i
	}
	sort.Slice(out, func(i, j int) bool {
		if order[out[i].Nature] != order[out[j].Nature] {
			return order[out[i].Nature] < order[out[j].Nature]
		}
		if out[i].Payee != out[j].Payee {
			return out[i].Payee == Individual
		}
		if out[i].BP != out[j].BP {
			return out[i].BP < out[j].BP
		}
		return out[i].ATC < out[j].ATC
	})
	return out
}

// Profile is what the payor knows about a payee that decides the rate.
type Profile struct {
	Kind PayeeKind
	// VATRegistered puts an individual on the higher rate whatever they earn.
	VATRegistered bool
	// SwornDeclaration: the payee has given the payor a sworn declaration of
	// gross receipts for the year. Without it the lower rate is not available.
	SwornDeclaration bool
	// OverThreshold: the payee's gross income for the year is over ₱3,000,000
	// (individual) or ₱720,000 (non-individual).
	OverThreshold bool
	// RegularSupplier: six or more transactions with the payor in the current
	// or the previous year. Only matters to a top withholding agent.
	RegularSupplier bool
}

// Tier is the rate a two-rate payment falls on, and why.
func (p Profile) Tier() (Tier, string) {
	limit := "₱3,000,000"
	if p.Kind == NonIndividual {
		limit = "₱720,000"
	}
	switch {
	case p.Kind == Individual && p.VATRegistered:
		return Higher, "the payee is a VAT-registered individual, which puts them on the higher rate regardless of amount"
	case p.OverThreshold:
		return Higher, "the payee's gross income for the year is over " + limit
	case !p.SwornDeclaration:
		return Higher, "no sworn declaration of gross receipts is on file, so the lower rate is not available"
	}
	return Lower, "gross income for the year is declared, under oath, at " + limit + " or less"
}

// Query is one question to the rate finder.
type Query struct {
	Nature  string
	Profile Profile
	// Amount is the income payment, exclusive of VAT.
	Amount Centavos
	// TopAgent: the payor has been named a top withholding agent by the BIR.
	TopAgent bool
	// CasualPurchase is the single-purchase amount at which a top withholding
	// agent withholds even from a supplier that is not a regular one.
	CasualPurchase Centavos
}

// Finding is the finder's answer.
type Finding struct {
	// Withhold is false when the rule simply does not reach this payment.
	Withhold bool     `json:"withhold"`
	Rate     *Rate    `json:"rate,omitempty"`
	Nature   Nature   `json:"nature"`
	Base     Centavos `json:"base"`
	Tax      Centavos `json:"tax"`
	Net      Centavos `json:"net"`
	Reasons  []string `json:"reasons"`
}

// Find picks the ATC and rate for a payment and works the tax on it.
func Find(rates []Rate, q Query) (Finding, error) {
	nature, ok := natureByKey(q.Nature)
	if !ok {
		return Finding{}, fmt.Errorf("%q is not a kind of payment this tool knows", q.Nature)
	}
	out := Finding{Nature: nature, Base: q.Amount, Net: q.Amount, Reasons: []string{}}

	if nature.TopAgentOnly {
		if !q.TopAgent {
			out.Reasons = append(out.Reasons, "Only a top withholding agent withholds under this item, and the payor is not marked as one. If no other item covers the payment, nothing is withheld.")
			return out, nil
		}
		if !q.Profile.RegularSupplier && q.Amount < q.CasualPurchase {
			out.Reasons = append(out.Reasons, fmt.Sprintf("The supplier is not a regular one and this single purchase is under ₱%s, so it is a casual purchase and nothing is withheld.", q.CasualPurchase))
			return out, nil
		}
		if q.Profile.RegularSupplier {
			out.Reasons = append(out.Reasons, "The supplier is a regular one (six or more transactions this year or last), so every payment is covered whatever its size.")
		} else {
			out.Reasons = append(out.Reasons, fmt.Sprintf("Not a regular supplier, but a single purchase of ₱%s or more is covered.", q.CasualPurchase))
		}
	}

	var candidates []Rate
	for _, r := range rates {
		if r.Nature == q.Nature && r.Payee == q.Profile.Kind {
			candidates = append(candidates, r)
		}
	}
	if len(candidates) == 0 {
		return out, fmt.Errorf("the rate book has no ATC for %s paid to a payee of this kind", strings.ToLower(nature.Label))
	}

	want := Flat
	tiered := false
	for _, r := range candidates {
		tiered = tiered || r.Tier != Flat
	}
	if tiered {
		var why string
		want, why = q.Profile.Tier()
		out.Reasons = append(out.Reasons, strings.ToUpper(why[:1])+why[1:]+".")
	}
	var chosen *Rate
	for i := range candidates {
		if candidates[i].Tier == want {
			chosen = &candidates[i]
			break
		}
	}
	if chosen == nil {
		chosen = &candidates[len(candidates)-1] // the highest rate is the safe default
	}

	out.Withhold = true
	out.Rate = chosen
	out.Tax = q.Amount.MulBP(chosen.BP)
	out.Net = q.Amount - out.Tax
	return out, nil
}
