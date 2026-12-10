package trips

import (
	"errors"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

var (
	ErrNoParticipants      = errors.New("at least one participant is required")
	ErrInvalidAmount       = errors.New("amount must be greater than zero")
	ErrExactShareMismatch  = errors.New("sum of exact shares must equal expense base amount")
)

var zeroDecimalCurrencies = map[string]bool{
	"TWD": true,
	"JPY": true,
	"KRW": true,
	"VND": true,
}

func currencyScale(currency string) int32 {
	if zeroDecimalCurrencies[strings.ToUpper(strings.TrimSpace(currency))] {
		return 0
	}
	return 2
}

// SplitEqual divides total evenly across participantIDs in the smallest unit of currency
// (1 for TWD/JPY/KRW, 0.01 for USD/EUR) and distributes any indivisible remainder one unit
// at a time to the earliest participants so sum(shares) == total with zero rounding drift.
func SplitEqual(total decimal.Decimal, participantIDs []uuid.UUID, currency string) (map[uuid.UUID]decimal.Decimal, error) {
	if !total.IsPositive() {
		return nil, ErrInvalidAmount
	}
	n := len(participantIDs)
	if n == 0 {
		return nil, ErrNoParticipants
	}

	scale := currencyScale(currency)
	factor := decimal.New(1, scale) // 1 or 100
	step := decimal.New(1, -scale)  // 1 or 0.01

	// Work in integer smallest units; preserve exact total if total has extra sub-units.
	totalUnits := total.Mul(factor).Floor()
	countDec := decimal.NewFromInt(int64(n))
	baseUnits := totalUnits.Div(countDec).Floor()
	remUnits := totalUnits.Sub(baseUnits.Mul(countDec)).IntPart()

	// If total had sub-units finer than currencyScale (e.g., FX converted TWD 100.25),
	// keep exact conservation by adding the fractional leftover to the first participant.
	subUnitLeftover := total.Sub(totalUnits.Mul(step))

	shares := make(map[uuid.UUID]decimal.Decimal, n)
	baseShare := baseUnits.Mul(step)
	for i, pid := range participantIDs {
		share := baseShare
		if int64(i) < remUnits {
			share = share.Add(step)
		}
		if i == 0 && !subUnitLeftover.IsZero() {
			share = share.Add(subUnitLeftover)
		}
		shares[pid] = share.Round(4)
	}
	return shares, nil
}

type ParticipantCalcInfo struct {
	ID   uuid.UUID
	Name string
	IsMe bool
}

type ExpenseCalcInput struct {
	PayerID    uuid.UUID
	BaseAmount decimal.Decimal
	Shares     map[uuid.UUID]decimal.Decimal
}

type ParticipantBalance struct {
	ParticipantID string `json:"participant_id"`
	Name          string `json:"name"`
	IsMe          bool   `json:"is_me"`
	TotalPaid     string `json:"total_paid"`
	TotalOwed     string `json:"total_owed"`
	NetBalance    string `json:"net_balance"` // positive = should receive, negative = should pay
}

type SettlementTransfer struct {
	FromParticipantID   string `json:"from_participant_id"`
	FromParticipantName string `json:"from_participant_name"`
	ToParticipantID     string `json:"to_participant_id"`
	ToParticipantName   string `json:"to_participant_name"`
	Amount              string `json:"amount"`
	Currency            string `json:"currency"`
}

type SettlementPreview struct {
	BaseCurrency     string               `json:"base_currency"`
	ParticipantCount int                  `json:"participant_count"`
	ExpenseCount     int                  `json:"expense_count"`
	TotalExpense     string               `json:"total_expense"`
	MyShare          string               `json:"my_share"`
	MyPaid           string               `json:"my_paid"`
	MyNetBalance     string               `json:"my_net_balance"`
	Balances         []ParticipantBalance `json:"balances"`
	Transfers        []SettlementTransfer `json:"transfers"`
}

type balanceNode struct {
	id     uuid.UUID
	name   string
	amount decimal.Decimal // always positive magnitude
}

// ComputeSettlement runs a deterministic Greedy Two-Pointer Minimum Cash Flow algorithm
// using pure shopspring/decimal arithmetic, producing at most N-1 transfers to settle all debts.
func ComputeSettlement(participants []ParticipantCalcInfo, expenses []ExpenseCalcInput, currency string) SettlementPreview {
	paidMap := make(map[uuid.UUID]decimal.Decimal, len(participants))
	owedMap := make(map[uuid.UUID]decimal.Decimal, len(participants))
	nameMap := make(map[uuid.UUID]string, len(participants))
	for _, p := range participants {
		paidMap[p.ID] = decimal.Zero
		owedMap[p.ID] = decimal.Zero
		nameMap[p.ID] = p.Name
	}

	totalExpense := decimal.Zero
	for _, exp := range expenses {
		totalExpense = totalExpense.Add(exp.BaseAmount)
		paidMap[exp.PayerID] = paidMap[exp.PayerID].Add(exp.BaseAmount)
		for pid, share := range exp.Shares {
			owedMap[pid] = owedMap[pid].Add(share)
		}
	}

	balances := make([]ParticipantBalance, 0, len(participants))
	creditors := make([]balanceNode, 0, len(participants))
	debtors := make([]balanceNode, 0, len(participants))

	myShare := decimal.Zero
	myPaid := decimal.Zero
	myNet := decimal.Zero

	for _, p := range participants {
		paid := paidMap[p.ID].Round(4)
		owed := owedMap[p.ID].Round(4)
		net := paid.Sub(owed).Round(4)

		if p.IsMe {
			myShare = owed
			myPaid = paid
			myNet = net
		}

		balances = append(balances, ParticipantBalance{
			ParticipantID: p.ID.String(),
			Name:          p.Name,
			IsMe:          p.IsMe,
			TotalPaid:     paid.StringFixed(4),
			TotalOwed:     owed.StringFixed(4),
			NetBalance:    net.StringFixed(4),
		})

		if net.IsPositive() {
			creditors = append(creditors, balanceNode{id: p.ID, name: p.Name, amount: net})
		} else if net.IsNegative() {
			debtors = append(debtors, balanceNode{id: p.ID, name: p.Name, amount: net.Abs()})
		}
	}

	// Deterministic descending sort by amount, tie-breaking by UUID string
	sortNodes := func(nodes []balanceNode) {
		sort.Slice(nodes, func(i, j int) bool {
			cmp := nodes[i].amount.Cmp(nodes[j].amount)
			if cmp != 0 {
				return cmp > 0
			}
			return nodes[i].id.String() < nodes[j].id.String()
		})
	}
	sortNodes(creditors)
	sortNodes(debtors)

	transfers := make([]SettlementTransfer, 0)
	ci, di := 0, 0
	for ci < len(creditors) && di < len(debtors) {
		cred := &creditors[ci]
		debt := &debtors[di]

		amt := cred.amount
		if debt.amount.LessThan(amt) {
			amt = debt.amount
		}

		if amt.IsPositive() {
			transfers = append(transfers, SettlementTransfer{
				FromParticipantID:   debt.id.String(),
				FromParticipantName: debt.name,
				ToParticipantID:     cred.id.String(),
				ToParticipantName:   cred.name,
				Amount:              amt.Round(4).StringFixed(4),
				Currency:            strings.ToUpper(strings.TrimSpace(currency)),
			})
		}

		cred.amount = cred.amount.Sub(amt)
		debt.amount = debt.amount.Sub(amt)

		if cred.amount.IsZero() {
			ci++
		}
		if debt.amount.IsZero() {
			di++
		}
	}

	return SettlementPreview{
		BaseCurrency:     strings.ToUpper(strings.TrimSpace(currency)),
		ParticipantCount: len(participants),
		ExpenseCount:     len(expenses),
		TotalExpense:     totalExpense.Round(4).StringFixed(4),
		MyShare:          myShare.Round(4).StringFixed(4),
		MyPaid:           myPaid.Round(4).StringFixed(4),
		MyNetBalance:     myNet.Round(4).StringFixed(4),
		Balances:         balances,
		Transfers:        transfers,
	}
}
