package distribution

import (
	"testing"

	"fairrate/blockchain/pkg/types"
)

func TestReferenceScenario(t *testing.T) {
	got, err := ReferenceScenario()
	if err != nil {
		t.Fatalf("ReferenceScenario: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 allocations, got %d", len(got))
	}
	expected := map[string]int64{
		"inv-a": 20000, // $200.00 in cents
		"inv-b": 40000, // $400.00 in cents
		"inv-c": 240000, // $2,400.00 in cents
	}
	total := int64(0)
	for _, a := range got {
		want, ok := expected[a.InvestorID]
		if !ok {
			t.Fatalf("unexpected investor %s", a.InvestorID)
		}
		if a.Amount != want {
			t.Errorf("investor %s: amount %d != expected %d", a.InvestorID, a.Amount, want)
		}
		total += a.Amount
	}
	if total != 300000 {
		t.Errorf("total allocation %d != net rent 300000", total)
	}
}

func TestAllocateSumsToNetRent(t *testing.T) {
	period := types.RentalPeriod{
		PropertyID: "prop-1",
		StartTime:  0,
		EndTime:    30 * 86400,
		GrossRent:  100000, // $1,000
		Expenses:   0,
		NetRent:    100000,
	}
	intervals := []types.OwnershipInterval{
		{PropertyID: "prop-1", InvestorID: "a", Shares: 1, StartTime: 0, EndTime: 30 * 86400},
		{PropertyID: "prop-1", InvestorID: "b", Shares: 1, StartTime: 0, EndTime: 30 * 86400},
		{PropertyID: "prop-1", InvestorID: "c", Shares: 1, StartTime: 0, EndTime: 30 * 86400},
	}
	shareDays, _, err := ComputeShareDays(period, intervals)
	if err != nil {
		t.Fatalf("ComputeShareDays: %v", err)
	}
	allocs, err := Allocate(period, shareDays)
	if err != nil {
		t.Fatalf("Allocate: %v", err)
	}
	total := int64(0)
	for _, a := range allocs {
		total += a.Amount
	}
	if total != period.NetRent {
		t.Errorf("allocations sum %d != net rent %d", total, period.NetRent)
	}
}

func TestShareDaysPartialDays(t *testing.T) {
	period := types.RentalPeriod{
		PropertyID: "prop-1",
		StartTime:  0,
		EndTime:    10 * 86400, // 10 days
		NetRent:    1000,
	}
	// Investor holds 10 shares for the full 10 days = 100 share-days.
	intervals := []types.OwnershipInterval{
		{PropertyID: "prop-1", InvestorID: "a", Shares: 10, StartTime: 0, EndTime: 10 * 86400},
	}
	sd, total, err := ComputeShareDays(period, intervals)
	if err != nil {
		t.Fatalf("ComputeShareDays: %v", err)
	}
	if len(sd) != 1 || sd[0].ShareDays != 100 {
		t.Errorf("expected 100 share-days, got %+v total=%v", sd, total)
	}
	if total != 100 {
		t.Errorf("expected total 100, got %v", total)
	}
}
