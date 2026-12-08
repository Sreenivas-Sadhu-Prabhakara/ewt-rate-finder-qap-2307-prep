package ewt

import (
	"strings"
	"testing"
)

func TestBuiltinTableIsWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for _, r := range BuiltinRates() {
		if seen[r.ATC] {
			t.Errorf("%s appears twice", r.ATC)
		}
		seen[r.ATC] = true
		checked, err := NormaliseRate(r)
		if err != nil {
			t.Errorf("%s: %v", r.ATC, err)
		}
		if checked.Payee != r.Payee {
			t.Errorf("%s is filed under %s payees", r.ATC, r.Payee)
		}
	}
	for _, n := range Natures() {
		if n.Key == OtherNature {
			continue
		}
		found := false
		for _, r := range BuiltinRates() {
			found = found || r.Nature == n.Key
		}
		if !found {
			t.Errorf("nature %q has no rate", n.Key)
		}
	}
}

// The figures below were read off the schedule named in ScheduleSource. If one
// of these fails, the table has drifted from the form.
func TestBuiltinTableAgainstTheSchedule(t *testing.T) {
	want := map[string]struct {
		bp   int
		tier Tier
	}{
		"WI010": {500, Lower}, "WI011": {1000, Higher}, "WC010": {1000, Lower}, "WC011": {1500, Higher},
		"WI050": {500, Lower}, "WC051": {1500, Higher}, "WI090": {500, Lower}, "WI091": {1000, Higher},
		"WI100": {500, Flat}, "WC100": {500, Flat}, "WI120": {200, Flat}, "WC120": {200, Flat},
		"WI139": {500, Lower}, "WI140": {1000, Higher}, "WC139": {1000, Lower}, "WC140": {1500, Higher},
		"WI151": {500, Lower}, "WI150": {1000, Higher}, "WC151": {1000, Lower}, "WC150": {1500, Higher},
		"WI158": {100, Flat}, "WC158": {100, Flat}, "WI160": {200, Flat}, "WC160": {200, Flat},
		"WI515": {500, Lower}, "WI516": {1000, Higher}, "WC515": {1000, Lower}, "WC516": {1500, Higher},
		"WI610": {100, Flat}, "WC610": {100, Flat},
	}
	got := map[string]Rate{}
	for _, r := range BuiltinRates() {
		got[r.ATC] = r
	}
	for atc, w := range want {
		if got[atc].BP != w.bp || got[atc].Tier != w.tier {
			t.Errorf("%s = %d bp %q, want %d bp %q", atc, got[atc].BP, got[atc].Tier, w.bp, w.tier)
		}
	}
	if _, ok := got["WC090"]; ok {
		t.Error("directors' fees have no corporate code on the schedule")
	}
}

func find(t *testing.T, q Query) Finding {
	t.Helper()
	if q.CasualPurchase == 0 {
		q.CasualPurchase = DefaultParams().CasualPurchase
	}
	f, err := Find(MergeRates(nil), q)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestFindTwoRatePayments(t *testing.T) {
	cases := []struct {
		name    string
		nature  string
		profile Profile
		atc     string
		tax     Centavos
	}{
		{"CPA with a sworn declaration under 3M", "professional",
			Profile{Kind: Individual, SwornDeclaration: true}, "WI010", 100000},
		{"same CPA, no declaration on file", "professional",
			Profile{Kind: Individual}, "WI011", 200000},
		{"VAT-registered individual is on 10% regardless", "professional",
			Profile{Kind: Individual, SwornDeclaration: true, VATRegistered: true}, "WI011", 200000},
		{"individual over 3M", "professional",
			Profile{Kind: Individual, SwornDeclaration: true, OverThreshold: true}, "WI011", 200000},
		{"law firm under 720k with declaration", "professional",
			Profile{Kind: NonIndividual, SwornDeclaration: true}, "WC010", 200000},
		{"VAT registration does not move a corporation", "professional",
			Profile{Kind: NonIndividual, SwornDeclaration: true, VATRegistered: true}, "WC010", 200000},
		{"corporation over 720k", "consultant",
			Profile{Kind: NonIndividual, SwornDeclaration: true, OverThreshold: true}, "WC051", 300000},
		{"clinic paying a doctor: 151 is the lower code", "medical",
			Profile{Kind: Individual, SwornDeclaration: true}, "WI151", 100000},
		{"clinic paying a doctor with no declaration: 150", "medical",
			Profile{Kind: Individual}, "WI150", 200000},
		{"sales agent", "salesrep", Profile{Kind: Individual, SwornDeclaration: true}, "WI515", 100000},
	}
	for _, c := range cases {
		f := find(t, Query{Nature: c.nature, Profile: c.profile, Amount: 2000000})
		if !f.Withhold || f.Rate == nil || f.Rate.ATC != c.atc || f.Tax != c.tax || f.Net != 2000000-c.tax {
			t.Errorf("%s: got %+v rate %+v, want %s and tax %s", c.name, f, f.Rate, c.atc, c.tax)
		}
		if len(f.Reasons) == 0 {
			t.Errorf("%s: a two-rate answer should say why", c.name)
		}
	}
}

func TestFindFlatPayments(t *testing.T) {
	f := find(t, Query{Nature: "rental", Profile: Profile{Kind: NonIndividual}, Amount: 5000000})
	if f.Rate.ATC != "WC100" || f.Tax != 250000 {
		t.Errorf("rent: %+v", f)
	}
	f = find(t, Query{Nature: "contractor", Profile: Profile{Kind: Individual}, Amount: 3333333})
	if f.Rate.ATC != "WI120" || f.Tax != 66667 {
		t.Errorf("contractor: %+v", f)
	}
}

func TestFindTopWithholdingAgentItems(t *testing.T) {
	supplier := Profile{Kind: NonIndividual}
	// Not a top withholding agent: the item does not reach the payment.
	f := find(t, Query{Nature: "twa-goods", Profile: supplier, Amount: 5000000})
	if f.Withhold || f.Tax != 0 || f.Net != 5000000 {
		t.Errorf("a payor that is not a top agent should not withhold: %+v", f)
	}
	// Top agent, casual purchase under the floor: nothing.
	f = find(t, Query{Nature: "twa-goods", Profile: supplier, Amount: 999999, TopAgent: true})
	if f.Withhold {
		t.Errorf("a casual purchase of 9,999.99 should not be withheld on: %+v", f)
	}
	// Exactly at the floor: covered.
	f = find(t, Query{Nature: "twa-goods", Profile: supplier, Amount: 1000000, TopAgent: true})
	if !f.Withhold || f.Rate.ATC != "WC158" || f.Tax != 10000 {
		t.Errorf("a single purchase of 10,000.00: %+v", f)
	}
	// Regular supplier: covered whatever the size.
	supplier.RegularSupplier = true
	f = find(t, Query{Nature: "twa-services", Profile: supplier, Amount: 50000, TopAgent: true})
	if !f.Withhold || f.Rate.ATC != "WC160" || f.Tax != 1000 {
		t.Errorf("regular supplier of services: %+v", f)
	}
}

func TestFindErrors(t *testing.T) {
	if _, err := Find(MergeRates(nil), Query{Nature: "nonsense", Profile: Profile{Kind: Individual}}); err == nil {
		t.Error("an unknown nature should fail")
	}
	// Directors' fees have no corporate code.
	if _, err := Find(MergeRates(nil), Query{Nature: "director", Profile: Profile{Kind: NonIndividual}}); err == nil {
		t.Error("directors' fees to a corporation should fail")
	}
	// Nothing is under "other" until the user adds it.
	if _, err := Find(MergeRates(nil), Query{Nature: OtherNature, Profile: Profile{Kind: Individual}}); err == nil {
		t.Error("the other group starts empty")
	}
}

func TestCustomRatesOverlayTheBuiltins(t *testing.T) {
	custom := []Rate{
		{ATC: "WC120", Nature: "contractor", Payee: NonIndividual, BP: 300},
		{ATC: "WI999", Nature: OtherNature, Payee: Individual, BP: 50},
	}
	merged := MergeRates(custom)
	if len(merged) != len(BuiltinRates())+1 {
		t.Fatalf("merged has %d lines", len(merged))
	}
	f, err := Find(merged, Query{Nature: "contractor", Profile: Profile{Kind: NonIndividual}, Amount: 100000})
	if err != nil || f.Rate.BP != 300 || !f.Rate.Custom || f.Tax != 3000 {
		t.Errorf("override not applied: %+v %v", f, err)
	}
	f, err = Find(merged, Query{Nature: OtherNature, Profile: Profile{Kind: Individual}, Amount: 100000})
	if err != nil || f.Rate.ATC != "WI999" || f.Tax != 500 {
		t.Errorf("custom code not found: %+v %v", f, err)
	}
}

func TestNormaliseRate(t *testing.T) {
	r, err := NormaliseRate(Rate{ATC: " wc820 ", BP: 50})
	if err != nil || r.ATC != "WC820" || r.Payee != NonIndividual || r.Nature != OtherNature {
		t.Errorf("got %+v, %v", r, err)
	}
	bad := []Rate{
		{ATC: "WB010", BP: 100}, {ATC: "WI01", BP: 100}, {ATC: "WI010", BP: 0}, {ATC: "WI010", BP: 10001},
		{ATC: "WI010", BP: 100, Nature: "nope"}, {ATC: "WI010", BP: 100, Tier: "middle"},
	}
	for _, r := range bad {
		if _, err := NormaliseRate(r); err == nil {
			t.Errorf("%+v should be refused", r)
		}
	}
}

func TestTierReasonsNameTheRightLimit(t *testing.T) {
	_, why := Profile{Kind: NonIndividual, SwornDeclaration: true, OverThreshold: true}.Tier()
	if !strings.Contains(why, "720,000") {
		t.Errorf("a corporation's limit is 720,000: %q", why)
	}
	_, why = Profile{Kind: Individual, SwornDeclaration: true, OverThreshold: true}.Tier()
	if !strings.Contains(why, "3,000,000") {
		t.Errorf("an individual's limit is 3,000,000: %q", why)
	}
}
