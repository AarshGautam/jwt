package distribution

import (
	"fmt"
	"math"
	"sort"

	"fairrate/blockchain/pkg/types"
)

// ComputeShareDays reconstructs ownership intervals and returns each investor's
// share-days within the rental period. share-days = shares held × days held.
//
// Intervals are half-open [start, end). Days are computed as fractional
// durations (end - start) / 86400 so sub-day transfers are supported.
func ComputeShareDays(period types.RentalPeriod, intervals []types.OwnershipInterval) ([]types.ShareDay, float64, error) {
	if period.EndTime <= period.StartTime {
		return nil, 0, fmt.Errorf("invalid rental period: end %d <= start %d", period.EndTime, period.StartTime)
	}
	periodDays := float64(period.EndTime-period.StartTime) / 86400.0

	// Clamp intervals to the rental period and compute per-investor share-days.
	acc := make(map[string]float64)
	for _, iv := range intervals {
		if iv.PropertyID != period.PropertyID {
			continue
		}
		start := iv.StartTime
		if start < period.StartTime {
			start = period.StartTime
		}
		end := iv.EndTime
		if end > period.EndTime {
			end = period.EndTime
		}
		if end <= start {
			continue
		}
		days := float64(end-start) / 86400.0
		acc[iv.InvestorID] += float64(iv.Shares) * days
	}

	shareDays := make([]types.ShareDay, 0, len(acc))
	total := 0.0
	for investorID, sd := range acc {
		shareDays = append(shareDays, types.ShareDay{InvestorID: investorID, ShareDays: sd})
		total += sd
	}
	sort.Slice(shareDays, func(i, j int) bool {
		return shareDays[i].InvestorID < shareDays[j].InvestorID
	})
	return shareDays, total, nil
}

// Allocate distributes netRent (integer monetary units, cents) proportionally
// to each investor's share-days using the largest-remainder method for
// deterministic rounding so allocations sum exactly to netRent.
func Allocate(period types.RentalPeriod, shareDays []types.ShareDay) ([]types.Allocation, error) {
	if period.NetRent < 0 {
		return nil, fmt.Errorf("negative net rent: %d", period.NetRent)
	}
	total := 0.0
	for _, sd := range shareDays {
		total += sd.ShareDays
	}
	if total <= 0 {
		return nil, nil // nothing to distribute
	}

	netRent := float64(period.NetRent)
	exact := make([]float64, len(shareDays))
	floors := make([]int64, len(shareDays))
	remainders := make([]float64, len(shareDays))
	sumFloors := int64(0)

	for i, sd := range shareDays {
		exact[i] = netRent * sd.ShareDays / total
		floors[i] = int64(math.Floor(exact[i]))
		remainders[i] = exact[i] - float64(floors[i])
		sumFloors += floors[i]
	}

	// Distribute the remaining units to the largest remainders, breaking ties
	// deterministically by investor id (already sorted ascending).
	remaining := int64(netRent) - sumFloors
	order := sortSliceByRemainder(shareDays, remainders)
	for i := int64(0); i < remaining; i++ {
		idx := int(i % int64(len(order)))
		floors[order[idx]]++
	}

	allocations := make([]types.Allocation, len(shareDays))
	for i, sd := range shareDays {
		allocations[i] = types.Allocation{
			InvestorID: sd.InvestorID,
			PropertyID: period.PropertyID,
			ShareDays:  sd.ShareDays,
			Amount:     floors[i],
		}
	}
	sort.Slice(allocations, func(i, j int) bool {
		return allocations[i].InvestorID < allocations[j].InvestorID
	})
	return allocations, nil
}

// sortSliceByRemainder returns indices sorted by remainder descending, then investor id ascending.
func sortSliceByRemainder(shareDays []types.ShareDay, remainders []float64) []int {
	idx := make([]int, len(shareDays))
	for i := range idx {
		idx[i] = i
	}
	sort.Slice(idx, func(i, j int) bool {
		if remainders[idx[i]] != remainders[idx[j]] {
			return remainders[idx[i]] > remainders[idx[j]]
		}
		return shareDays[idx[i]].InvestorID < shareDays[idx[j]].InvestorID
	})
	return idx
}

// ReferenceScenario reproduces the documented worked example:
// $3,000 over 30 days: 20 shares × 10 days, 20 shares × 20 days, 80 shares × 30 days
// → 200, 400, 2,400 share-days → $200, $400, $2,400 allocations.
func ReferenceScenario() ([]types.Allocation, error) {
	period := types.RentalPeriod{
		PropertyID: "prop-1",
		StartTime:  0,
		EndTime:    30 * 86400,
		GrossRent:  300000, // $3,000 in cents
		Expenses:   0,
		NetRent:    300000,
	}
	investors := []string{"inv-a", "inv-b", "inv-c"}
	intervals := []types.OwnershipInterval{
		{PropertyID: "prop-1", InvestorID: investors[0], Shares: 20, StartTime: 0, EndTime: 10 * 86400},
		{PropertyID: "prop-1", InvestorID: investors[1], Shares: 20, StartTime: 0, EndTime: 20 * 86400},
		{PropertyID: "prop-1", InvestorID: investors[2], Shares: 80, StartTime: 0, EndTime: 30 * 86400},
	}
	shareDays, _, err := ComputeShareDays(period, intervals)
	if err != nil {
		return nil, err
	}
	return Allocate(period, shareDays)
}
