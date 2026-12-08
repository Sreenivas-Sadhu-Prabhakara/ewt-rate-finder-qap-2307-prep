// Package ewt holds the rules and the arithmetic of the payor side of
// Philippine expanded withholding tax: which ATC and rate a payment to a
// supplier falls under, what was withheld against what should have been, what
// goes on the monthly and quarterly remittance returns, and the Quarterly
// Alphalist of Payees and the BIR Form 2307 certificates that follow from the
// same ledger.
//
// Nothing here touches the network or the disk. Money is whole centavos in an
// int64 from the moment it is parsed; no amount is ever a float.
package ewt

import (
	"errors"
	"fmt"
	"strings"
)

// Centavos is an amount of Philippine pesos in whole centavos.
type Centavos int64

// maxAmount keeps every product in this package inside an int64 with room to
// spare: one hundred billion pesos times the largest rate in basis points.
const maxAmount Centavos = 100_000_000_000_00

// ParsePesos reads an amount as a person types it: "1,234.56", "1234.5",
// "₱ 1234". It refuses negatives, a third decimal place and anything that is
// not a number, because a silently truncated amount is a wrong tax.
func ParsePesos(raw string) (Centavos, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "₱")
	s = strings.TrimPrefix(s, "PHP")
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	if s == "" {
		return 0, errors.New("an amount is needed")
	}
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" {
		whole = "0"
	}
	if len(frac) > 2 {
		return 0, fmt.Errorf("%q has more than two decimal places", raw)
	}
	frac += strings.Repeat("0", 2-len(frac))
	var total Centavos
	for _, ch := range whole + frac {
		if ch < '0' || ch > '9' {
			return 0, fmt.Errorf("%q is not an amount in pesos", raw)
		}
		total = total*10 + Centavos(ch-'0')
		if total > maxAmount {
			return 0, fmt.Errorf("%q is larger than this tool will handle", raw)
		}
	}
	return total, nil
}

// Plain writes the amount with two decimals and no separators, for CSV.
func (c Centavos) Plain() string {
	sign := ""
	if c < 0 {
		sign, c = "-", -c
	}
	return fmt.Sprintf("%s%d.%02d", sign, int64(c)/100, int64(c)%100)
}

// String writes the amount with thousands separators: 1,234.56.
func (c Centavos) String() string {
	plain := c.Plain()
	sign := ""
	if strings.HasPrefix(plain, "-") {
		sign, plain = "-", plain[1:]
	}
	whole, frac, _ := strings.Cut(plain, ".")
	var b strings.Builder
	for i, ch := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(ch)
	}
	return sign + b.String() + "." + frac
}

// MulBP is the amount times a rate in basis points (100 = 1%), rounded half up
// to the centavo. Amounts and rates here are never negative.
func (c Centavos) MulBP(bp int) Centavos {
	return Centavos((int64(c)*int64(bp) + 5_000) / 10_000)
}

// NetOfVAT takes an amount that includes VAT at vatBP and returns the amount
// before VAT, rounded half up. Expanded withholding is worked on the income
// payment exclusive of VAT, so an invoice total has to be brought back first.
func (c Centavos) NetOfVAT(vatBP int) Centavos {
	d := int64(10_000 + vatBP)
	return Centavos((int64(c)*10_000 + d/2) / d)
}

// ParsePercent reads a rate such as "1", "1.5" or "15%" into basis points.
func ParsePercent(raw string) (int, error) {
	s := strings.TrimSuffix(strings.TrimSpace(raw), "%")
	c, err := ParsePesos(s) // two decimals of a percent are exactly basis points
	if err != nil {
		return 0, fmt.Errorf("%q is not a percentage", raw)
	}
	if c > 10_000 {
		return 0, fmt.Errorf("%q is more than 100%%", raw)
	}
	return int(c), nil
}

// FormatBP writes basis points as a percentage: 150 is "1.5%".
func FormatBP(bp int) string {
	s := fmt.Sprintf("%d.%02d", bp/100, bp%100)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	return s + "%"
}
