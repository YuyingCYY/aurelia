package trips

import (
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestSplitEqual_RemainderConservation(t *testing.T) {
	a, b, c := uuid.New(), uuid.New(), uuid.New()

	t.Run("TWD 100 split by 3 conserves exact total 100", func(t *testing.T) {
		total := decimal.RequireFromString("100")
		shares, err := SplitEqual(total, []uuid.UUID{a, b, c}, "TWD")
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if !shares[a].Equal(decimal.RequireFromString("34")) ||
			!shares[b].Equal(decimal.RequireFromString("33")) ||
			!shares[c].Equal(decimal.RequireFromString("33")) {
			t.Fatalf("expected 34/33/33, got %v", shares)
		}
		sum := shares[a].Add(shares[b]).Add(shares[c])
		if !sum.Equal(total) {
			t.Fatalf("sum %s != total %s", sum, total)
		}
	})

	t.Run("USD 10.00 split by 3 conserves exact total 10.00", func(t *testing.T) {
		total := decimal.RequireFromString("10.00")
		shares, err := SplitEqual(total, []uuid.UUID{a, b, c}, "USD")
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if !shares[a].Equal(decimal.RequireFromString("3.34")) ||
			!shares[b].Equal(decimal.RequireFromString("3.33")) ||
			!shares[c].Equal(decimal.RequireFromString("3.33")) {
			t.Fatalf("expected 3.34/3.33/3.33, got %v", shares)
		}
		sum := shares[a].Add(shares[b]).Add(shares[c])
		if !sum.Equal(total) {
			t.Fatalf("sum %s != total %s", sum, total)
		}
	})
}

func TestComputeSettlement_GreedyMinimumCashFlow(t *testing.T) {
	me := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	bob := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	cara := uuid.MustParse("00000000-0000-0000-0000-000000000003")
	dave := uuid.MustParse("00000000-0000-0000-0000-000000000004")

	participants := []ParticipantCalcInfo{
		{ID: me, Name: "我", IsMe: true},
		{ID: bob, Name: "小明", IsMe: false},
		{ID: cara, Name: "小美", IsMe: false},
		{ID: dave, Name: "阿強", IsMe: false},
	}

	t.Run("multi-payer 4-person trip settles in <= N-1 transfers with exact zero net after transfers", func(t *testing.T) {
		// Hotel 8000 paid by Me, split 4 ways (2000 each)
		hotelShares, _ := SplitEqual(decimal.RequireFromString("8000"), []uuid.UUID{me, bob, cara, dave}, "TWD")
		// Dinner 2400 paid by Bob, split 4 ways (600 each)
		dinnerShares, _ := SplitEqual(decimal.RequireFromString("2400"), []uuid.UUID{me, bob, cara, dave}, "TWD")
		// Coffee 400 paid by Cara, split only between Cara & Dave (200 each)
		coffeeShares, _ := SplitEqual(decimal.RequireFromString("400"), []uuid.UUID{cara, dave}, "TWD")

		res := ComputeSettlement(participants, []ExpenseCalcInput{
			{PayerID: me, BaseAmount: decimal.RequireFromString("8000"), Shares: hotelShares},
			{PayerID: bob, BaseAmount: decimal.RequireFromString("2400"), Shares: dinnerShares},
			{PayerID: cara, BaseAmount: decimal.RequireFromString("400"), Shares: coffeeShares},
		}, "TWD")

		if res.TotalExpense != "10800.0000" {
			t.Fatalf("expected total 10800.0000, got %s", res.TotalExpense)
		}
		// Me owed: 2000 + 600 = 2600; paid: 8000; net: +5400
		if res.MyShare != "2600.0000" || res.MyPaid != "8000.0000" || res.MyNetBalance != "5400.0000" {
			t.Fatalf("unexpected my stats: share=%s paid=%s net=%s", res.MyShare, res.MyPaid, res.MyNetBalance)
		}
		if len(res.Transfers) > len(participants)-1 {
			t.Fatalf("greedy settlement must produce <= %d transfers, got %d", len(participants)-1, len(res.Transfers))
		}

		// Verify applying all transfers zeroes out every participant's net balance
		net := make(map[string]decimal.Decimal)
		for _, b := range res.Balances {
			net[b.ParticipantID] = decimal.RequireFromString(b.NetBalance)
		}
		for _, tr := range res.Transfers {
			amt := decimal.RequireFromString(tr.Amount)
			net[tr.FromParticipantID] = net[tr.FromParticipantID].Add(amt)
			net[tr.ToParticipantID] = net[tr.ToParticipantID].Sub(amt)
		}
		for pid, rem := range net {
			if !rem.IsZero() {
				t.Fatalf("participant %s not settled to zero: remaining=%s", pid, rem)
			}
		}
	})

	t.Run("already balanced trip produces zero transfers", func(t *testing.T) {
		s1, _ := SplitEqual(decimal.RequireFromString("1000"), []uuid.UUID{me, bob}, "TWD")
		s2, _ := SplitEqual(decimal.RequireFromString("1000"), []uuid.UUID{me, bob}, "TWD")
		res := ComputeSettlement(participants[:2], []ExpenseCalcInput{
			{PayerID: me, BaseAmount: decimal.RequireFromString("1000"), Shares: s1},
			{PayerID: bob, BaseAmount: decimal.RequireFromString("1000"), Shares: s2},
		}, "TWD")
		if len(res.Transfers) != 0 {
			t.Fatalf("expected 0 transfers for balanced trip, got %+v", res.Transfers)
		}
	})
}
