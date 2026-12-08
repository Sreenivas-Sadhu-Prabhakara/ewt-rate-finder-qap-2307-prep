package ewt

import (
	"testing"
	"time"
)

func TestQuarter(t *testing.T) {
	q, err := NewQuarter(2026, 4)
	if err != nil {
		t.Fatal(err)
	}
	if q.Start() != "2026-10-01" || q.End() != "2026-12-31" {
		t.Errorf("Q4 2026 runs %s to %s", q.Start(), q.End())
	}
	if got := q.Months(); got != [3]string{"2026-10", "2026-11", "2026-12"} {
		t.Errorf("months = %v", got)
	}
	if q1, _ := NewQuarter(2028, 1); q1.End() != "2028-03-31" {
		t.Errorf("Q1 2028 ends %s", q1.End())
	}
	for day, want := range map[string]int{"2026-10-01": 0, "2026-11-30": 1, "2026-12-31": 2, "2026-09-30": -1, "2027-01-01": -1} {
		if got := q.monthIndex(day); got != want {
			t.Errorf("monthIndex(%s) = %d, want %d", day, got, want)
		}
	}
	day, _ := ParseDay("2026-08-15")
	if got := QuarterOf(day); got != (Quarter{2026, 3}) {
		t.Errorf("QuarterOf(15 Aug 2026) = %v", got)
	}
	for _, bad := range [][2]int{{2026, 0}, {2026, 5}, {1999, 1}} {
		if _, err := NewQuarter(bad[0], bad[1]); err == nil {
			t.Errorf("NewQuarter(%d, %d) should fail", bad[0], bad[1])
		}
	}
}

func TestDeadlines(t *testing.T) {
	q, _ := NewQuarter(2026, 4)
	got := q.Deadlines()
	want := []struct{ form, statutory, effective string }{
		{"0619-E", "2026-11-10", "2026-11-10"},
		{"0619-E", "2026-12-10", "2026-12-10"},
		{"2307", "2027-01-20", "2027-01-20"},
		{"1601-EQ", "2027-01-31", "2027-02-01"}, // 31 January 2027 is a Sunday
	}
	if len(got) != len(want) {
		t.Fatalf("got %d deadlines", len(got))
	}
	for i, w := range want {
		if got[i].Form != w.form || got[i].Statutory != w.statutory || got[i].Effective != w.effective {
			t.Errorf("deadline %d = %+v, want %+v", i, got[i], w)
		}
	}
	if day, _ := ParseDay("2027-01-31"); day.Weekday() != time.Sunday {
		t.Fatal("the test's own premise is wrong")
	}

	// Q1: February is short, and the 1601-EQ falls on 30 April.
	q1, _ := NewQuarter(2027, 1)
	d := q1.Deadlines()
	if d[0].Statutory != "2027-02-10" || d[1].Statutory != "2027-03-10" || d[2].Statutory != "2027-04-20" || d[3].Statutory != "2027-04-30" {
		t.Errorf("Q1 2027 deadlines = %+v", d)
	}
	// 10 April 2027 is a Saturday: the 0619-E for March does not exist, but
	// the roll is the same rule, so test it on a date that needs it.
	sat, _ := ParseDay("2027-04-10")
	if rollWeekend(sat).Format(dayLayout) != "2027-04-12" {
		t.Errorf("a Saturday should roll to the Monday")
	}
}

func TestRemittanceMonth(t *testing.T) {
	if q, idx, err := RemittanceMonth("2026-11"); err != nil || idx != 1 || q != (Quarter{2026, 4}) {
		t.Errorf("2026-11: %v %d %v", q, idx, err)
	}
	for _, bad := range []string{"2026-12", "2026-03", "2026-13", "nov"} {
		if _, _, err := RemittanceMonth(bad); err == nil {
			t.Errorf("RemittanceMonth(%q) should fail", bad)
		}
	}
}

func TestParseDay(t *testing.T) {
	for _, bad := range []string{"", "2026-02-30", "15/10/2026", "2026-1-5"} {
		if _, err := ParseDay(bad); err == nil {
			t.Errorf("ParseDay(%q) should fail", bad)
		}
	}
}
