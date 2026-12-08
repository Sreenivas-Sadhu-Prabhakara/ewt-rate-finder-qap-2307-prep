package ewt

import "testing"

func TestParsePesos(t *testing.T) {
	good := map[string]Centavos{
		"0": 0, "1": 100, "1.5": 150, "1.05": 105, "1,234.56": 123456, " ₱ 20,000 ": 2000000,
		".5": 50, "33333.33": 3333333, "PHP 10": 1000,
	}
	for in, want := range good {
		got, err := ParsePesos(in)
		if err != nil || got != want {
			t.Errorf("ParsePesos(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "  ", "-5", "1.234", "abc", "1e3", "1.2.3", "999999999999999999"} {
		if got, err := ParsePesos(in); err == nil {
			t.Errorf("ParsePesos(%q) = %d, want an error", in, got)
		}
	}
}

func TestFormat(t *testing.T) {
	cases := []struct {
		c             Centavos
		plain, pretty string
	}{
		{0, "0.00", "0.00"}, {5, "0.05", "0.05"}, {123456, "1234.56", "1,234.56"},
		{100000000, "1000000.00", "1,000,000.00"}, {-650000, "-6500.00", "-6,500.00"}, {99999, "999.99", "999.99"},
	}
	for _, c := range cases {
		if c.c.Plain() != c.plain || c.c.String() != c.pretty {
			t.Errorf("%d: got %q and %q, want %q and %q", c.c, c.c.Plain(), c.c.String(), c.plain, c.pretty)
		}
	}
}

func TestMulBPRoundsHalfUpToTheCentavo(t *testing.T) {
	cases := []struct {
		amount Centavos
		bp     int
		want   Centavos
	}{
		{2000000, 500, 100000},  // 5% of 20,000.00
		{3333333, 200, 66667},   // 2% of 33,333.33 = 666.6666
		{10, 500, 1},            // 5% of 0.10 = 0.005, half goes up
		{9, 500, 0},             // 0.0045 goes down
		{8000000, 1000, 800000}, // 10% of 80,000.00
		{1234567, 150, 18519},   // 1.5% of 12,345.67 = 185.185
		{maxAmount, 10000, maxAmount},
	}
	for _, c := range cases {
		if got := c.amount.MulBP(c.bp); got != c.want {
			t.Errorf("%d at %d bp = %d, want %d", c.amount, c.bp, got, c.want)
		}
	}
}

func TestNetOfVAT(t *testing.T) {
	if got := Centavos(112000).NetOfVAT(1200); got != 100000 {
		t.Errorf("1,120.00 less 12%% VAT = %s, want 1,000.00", got)
	}
	if got := Centavos(10000).NetOfVAT(1200); got != 8929 { // 89.2857
		t.Errorf("100.00 less 12%% VAT = %s, want 89.29", got)
	}
}

func TestPercent(t *testing.T) {
	good := map[string]int{"1": 100, "1.5": 150, "15%": 1500, "0.5": 50, "100": 10000}
	for in, want := range good {
		if got, err := ParsePercent(in); err != nil || got != want {
			t.Errorf("ParsePercent(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "101", "1.234", "five"} {
		if _, err := ParsePercent(in); err == nil {
			t.Errorf("ParsePercent(%q) should fail", in)
		}
	}
	for bp, want := range map[int]string{100: "1%", 150: "1.5%", 1500: "15%", 50: "0.5%", 1025: "10.25%"} {
		if got := FormatBP(bp); got != want {
			t.Errorf("FormatBP(%d) = %q, want %q", bp, got, want)
		}
	}
}
