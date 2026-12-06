package ledger

import (
	"errors"
	"testing"

	"github.com/shopspring/decimal"
)

func TestParsePositiveDecimal_PrecisionAndEdgeCases(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		wantErr bool
	}{
		{"tiny valid", "0.0001", false},
		{"normal", "12500.50", false},
		{"large", "9999999999.9999", false},
		{"zero rejected", "0", true},
		{"negative rejected", "-50.00", true},
		{"non-numeric rejected", "abc", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParsePositiveDecimal(tc.in)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ParsePositiveDecimal(%q) err=%v wantErr=%v", tc.in, err, tc.wantErr)
			}
		})
	}

	// Zero floating-point error verification: 0.1 + 0.2 must equal 0.3000 exactly
	d1, _ := ParsePositiveDecimal("0.1")
	d2, _ := ParsePositiveDecimal("0.2")
	sum := d1.Add(d2)
	if !sum.Equal(decimal.RequireFromString("0.3")) || sum.StringFixed(4) != "0.3000" {
		t.Fatalf("decimal precision error: 0.1 + 0.2 = %s", sum.StringFixed(4))
	}
}

func TestParseDateRange_EdgeCases(t *testing.T) {
	t.Run("non-leap February year_month", func(t *testing.T) {
		s, e, err := ParseDateRange("2026-02", "", "")
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if s.Format("2006-01-02") != "2026-02-01" || e.Format("2006-01-02") != "2026-02-28" {
			t.Fatalf("got %s..%s", s.Format("2006-01-02"), e.Format("2006-01-02"))
		}
	})

	t.Run("leap year February year_month", func(t *testing.T) {
		s, e, err := ParseDateRange("2028-02", "", "")
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if s.Format("2006-01-02") != "2028-02-01" || e.Format("2006-01-02") != "2028-02-29" {
			t.Fatalf("got %s..%s", s.Format("2006-01-02"), e.Format("2006-01-02"))
		}
	})

	t.Run("start_date after end_date returns ErrInvalidDateRange", func(t *testing.T) {
		_, _, err := ParseDateRange("", "2026-12-10", "2026-12-01")
		if !errors.Is(err, ErrInvalidDateRange) {
			t.Fatalf("expected ErrInvalidDateRange, got %v", err)
		}
	})

	t.Run("invalid calendar date 2026-02-30 returns ErrInvalidDateRange", func(t *testing.T) {
		_, _, err := ParseDateRange("", "2026-02-30", "")
		if !errors.Is(err, ErrInvalidDateRange) {
			t.Fatalf("expected ErrInvalidDateRange, got %v", err)
		}
	})
}
