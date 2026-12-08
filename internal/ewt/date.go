package ewt

import (
	"fmt"
	"strings"
	"time"
)

const dayLayout = "2006-01-02"

// ParseDay checks that a date is a real calendar day written YYYY-MM-DD.
func ParseDay(raw string) (time.Time, error) {
	t, err := time.Parse(dayLayout, strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}, fmt.Errorf("%q is not a date written YYYY-MM-DD", raw)
	}
	return t, nil
}

// Today is the local calendar day.
func Today() string { return time.Now().Format(dayLayout) }

// Quarter is a calendar quarter. Withholding tax returns run on calendar
// quarters whatever the payor's own accounting year is.
type Quarter struct {
	Year int `json:"year"`
	Q    int `json:"q"`
}

// NewQuarter validates a year and a quarter number.
func NewQuarter(year, q int) (Quarter, error) {
	if year < 2000 || year > 2200 {
		return Quarter{}, fmt.Errorf("%d is not a year this tool will work on", year)
	}
	if q < 1 || q > 4 {
		return Quarter{}, fmt.Errorf("quarter %d is not 1, 2, 3 or 4", q)
	}
	return Quarter{Year: year, Q: q}, nil
}

// QuarterOf is the quarter a day falls in.
func QuarterOf(day time.Time) Quarter {
	return Quarter{Year: day.Year(), Q: (int(day.Month())-1)/3 + 1}
}

func (q Quarter) String() string { return fmt.Sprintf("Q%d %d", q.Q, q.Year) }

func (q Quarter) first() time.Time {
	return time.Date(q.Year, time.Month((q.Q-1)*3+1), 1, 0, 0, 0, 0, time.UTC)
}

// Start and End are the first and last day of the quarter.
func (q Quarter) Start() string { return q.first().Format(dayLayout) }
func (q Quarter) End() string   { return q.first().AddDate(0, 3, -1).Format(dayLayout) }

// Months are the three months of the quarter as YYYY-MM.
func (q Quarter) Months() [3]string {
	var out [3]string
	for i := range out {
		out[i] = q.first().AddDate(0, i, 0).Format("2006-01")
	}
	return out
}

// monthIndex is 0, 1 or 2 for a day inside the quarter and -1 outside it.
func (q Quarter) monthIndex(day string) int {
	for i, m := range q.Months() {
		if strings.HasPrefix(day, m) {
			return i
		}
	}
	return -1
}

// Deadline is one thing the payor owes the BIR or the payee for a quarter.
type Deadline struct {
	Form   string `json:"form"`
	What   string `json:"what"`
	Period string `json:"period"`
	// Statutory is the date the rule names. Effective is that date moved to
	// the Monday when it lands on a weekend. Public holidays also move a
	// deadline and this tool does not know them.
	Statutory string `json:"statutory"`
	Effective string `json:"effective"`
}

func rollWeekend(t time.Time) time.Time {
	switch t.Weekday() {
	case time.Saturday:
		return t.AddDate(0, 0, 2)
	case time.Sunday:
		return t.AddDate(0, 0, 1)
	}
	return t
}

func deadline(form, what, period string, t time.Time) Deadline {
	return Deadline{Form: form, What: what, Period: period,
		Statutory: t.Format(dayLayout), Effective: rollWeekend(t).Format(dayLayout)}
}

// Deadlines lists what falls due for the quarter, for a payor filing manually
// or through eBIRForms. eFPS filers have staggered dates for 0619-E by
// industry group; those are not modelled.
//
//   - 0619-E for each of the first two months: the 10th of the next month.
//   - 1601-EQ with the QAP: the last day of the month after the quarter.
//   - 2307 to each payee: the 20th day after the quarter closes.
func (q Quarter) Deadlines() []Deadline {
	first := q.first()
	months := q.Months()
	after := first.AddDate(0, 3, 0) // first day of the month after the quarter
	return []Deadline{
		deadline("0619-E", "Monthly remittance of expanded withholding tax", months[0], first.AddDate(0, 1, 9)),
		deadline("0619-E", "Monthly remittance of expanded withholding tax", months[1], first.AddDate(0, 2, 9)),
		deadline("2307", "Certificates of creditable tax withheld, to each payee", q.String(), after.AddDate(0, 0, 19)),
		deadline("1601-EQ", "Quarterly remittance return, with the QAP attached", q.String(), after.AddDate(0, 1, -1)),
	}
}

// RemittanceMonth says whether a YYYY-MM month is one a 0619-E is filed for:
// the first or second month of its quarter. The third month's tax is remitted
// on the 1601-EQ itself.
func RemittanceMonth(month string) (Quarter, int, error) {
	t, err := time.Parse("2006-01", strings.TrimSpace(month))
	if err != nil {
		return Quarter{}, 0, fmt.Errorf("%q is not a month written YYYY-MM", month)
	}
	q := QuarterOf(t)
	idx := (int(t.Month()) - 1) % 3
	if idx == 2 {
		return q, idx, fmt.Errorf("%s is the last month of %s: its tax is remitted on the 1601-EQ, not on a 0619-E", month, q)
	}
	return q, idx, nil
}
