package ewt

import (
	"encoding/csv"
	"io"
	"strconv"
	"strings"
)

// cell guards a spreadsheet against a name that begins like a formula: a
// supplier called "=SUM(...)" must arrive as text.
func cell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// WriteQAPCSV writes the alphalist in the column order of the QAP: one row per
// payee and ATC, the three months side by side, then the quarter totals. It is
// a worksheet to encode from or check against — not the DAT file the BIR's
// validation module takes.
func WriteQAPCSV(w io.Writer, report QuarterReport) error {
	out := csv.NewWriter(w)
	header := []string{"Seq No", "TIN", "Branch Code", "Registered Name (Non-Individual)",
		"Last Name", "First Name", "Middle Name", "ATC", "Nature of Payment", "Tax Rate"}
	for _, m := range report.Months {
		header = append(header, m.Month+" Income Payment", m.Month+" Tax Withheld")
	}
	header = append(header, "Total Income Payment", "Total Tax Withheld")
	if err := out.Write(header); err != nil {
		return err
	}
	for _, r := range report.QAP {
		row := []string{strconv.Itoa(r.Seq), r.TIN, r.Branch, cell(r.RegisteredName),
			cell(r.LastName), cell(r.FirstName), cell(r.MiddleName), r.ATC, r.Nature, FormatBP(r.RateBP)}
		for i := range r.Income {
			row = append(row, r.Income[i].Plain(), r.Withheld[i].Plain())
		}
		row = append(row, r.TotalIncome.Plain(), r.TotalWithheld.Plain())
		if err := out.Write(row); err != nil {
			return err
		}
	}
	total := []string{"", "", "", "", "", "", "", "", "TOTAL", ""}
	for _, m := range report.Months {
		total = append(total, m.Income.Plain(), m.Withheld.Plain())
	}
	total = append(total, report.TotalIncome.Plain(), report.TotalWithheld.Plain())
	if err := out.Write(total); err != nil {
		return err
	}
	out.Flush()
	return out.Error()
}

// WritePaymentsCSV writes the quarter's payments, one per row, with what the
// rate book expected beside what was withheld.
func WritePaymentsCSV(w io.Writer, report QuarterReport) error {
	out := csv.NewWriter(w)
	if err := out.Write([]string{"Date", "Payee", "ATC", "Reference", "Income Payment (ex-VAT)",
		"Tax Rate", "Expected Tax", "Tax Withheld", "Difference", "Note"}); err != nil {
		return err
	}
	for _, p := range report.Payments {
		if err := out.Write([]string{p.Date, cell(p.PayeeName), p.ATC, cell(p.Reference), p.Income.Plain(),
			FormatBP(p.RateBP), p.Expected.Plain(), p.Withheld.Plain(), (p.Withheld - p.Expected).Plain(), cell(p.Note)}); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}
