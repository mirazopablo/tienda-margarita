package repository

import "testing"

func TestComputeBulkPrice(t *testing.T) {
	// +15% on $100.00 (10000 cents) with rounding step $100 (10000 cents) -> $100 -> $115 rounded to $100 = $100? Wait: 11500 / 10000 = 1.15 -> 10000; on $85.00 (8500) + 15% = 9775 -> 10000.
	got := ComputeBulkPrice(850000, 15, 10000) // $8.500 + 15% = $9.775 -> redondeado a $100 = $9.800 (980000)
	if got != 980000 {
		t.Fatalf("expected 980000, got %d", got)
	}

	// No rounding step (step 0)
	got = ComputeBulkPrice(10000, 10, 0)
	if got != 11000 {
		t.Fatalf("expected 11000, got %d", got)
	}

	// Negative delta never drops below 0
	got = ComputeBulkPrice(1000, -90, 100)
	if got != 100 {
		t.Fatalf("expected 100, got %d", got)
	}
}

