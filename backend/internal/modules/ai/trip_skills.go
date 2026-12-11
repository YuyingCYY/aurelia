package ai

import (
	"context"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/YuyingCYY/aurelia/backend/internal/modules/trips"
)

const ToolGetTripsOverview = "get_trips_overview"

// RegisterTripSkills registers the read-only group trips & split-bill analysis skill on ToolRegistry.
// All outputs are automatically scrubbed by StripPII inside ToolRegistry.Execute, and companion names
// are omitted from summaries to protect third-party privacy.
func RegisterTripSkills(reg *ToolRegistry, tripsSvc *trips.Service) {
	if reg == nil || tripsSvc == nil {
		return
	}

	reg.Register(ToolDefinition{
		Name:        ToolGetTripsOverview,
		Description: "唯讀查詢使用者的旅遊與多人分帳歷史統計，包含各趟旅程標題、地點、日期、人數、旅程總花費、使用者本人真實分攤花費 (my_share)、依幣別彙總與是否已入帳至個人帳本。若查無旅遊紀錄則回傳 has_data: false。",
		Parameters: map[string]any{
			"type": "OBJECT",
			"properties": map[string]any{
				"year": map[string]any{
					"type":        "STRING",
					"description": "選填，依年份篩選（例如 2026）；留空則查詢所有年份。",
				},
				"destination": map[string]any{
					"type":        "STRING",
					"description": "選填，依地點或旅程標題關鍵字篩選（例如 東京、日本、台南）。",
				},
				"status": map[string]any{
					"type":        "STRING",
					"description": "選填，狀態篩選：ALL（預設）、ACTIVE（進行中）、SETTLED（已結算）。",
				},
			},
		},
	}, func(ctx context.Context, userID uuid.UUID, args map[string]any) (any, error) {
		filterYear := argString(args, "year")
		filterDest := strings.ToLower(argString(args, "destination"))
		filterStatus := strings.ToUpper(argString(args, "status"))
		if filterStatus == "" {
			filterStatus = "ALL"
		}

		allTrips, err := tripsSvc.ListTrips(ctx, userID)
		if err != nil {
			return nil, err
		}

		type currencyAgg struct {
			totalGroup decimal.Decimal
			myShare    decimal.Decimal
			count      int
		}
		aggByCur := make(map[string]*currencyAgg)
		tripRows := make([]map[string]any, 0, len(allTrips))
		settledCount := 0
		activeCount := 0

		for _, t := range allTrips {
			if filterStatus != "ALL" && t.Status != filterStatus {
				continue
			}
			if filterYear != "" {
				matchesYear := false
				if t.StartDate != nil || t.EndDate != nil {
					if t.StartDate != nil && strings.HasPrefix(*t.StartDate, filterYear) {
						matchesYear = true
					}
					if t.EndDate != nil && strings.HasPrefix(*t.EndDate, filterYear) {
						matchesYear = true
					}
				} else if strings.HasPrefix(t.CreatedAt, filterYear) {
					matchesYear = true
				}
				if !matchesYear {
					continue
				}
			}
			if filterDest != "" {
				haystack := strings.ToLower(t.Title + " " + t.Destination)
				if !strings.Contains(haystack, filterDest) {
					continue
				}
			}

			if t.Status == "SETTLED" {
				settledCount++
			} else {
				activeCount++
			}

			totalDec, _ := decimal.NewFromString(t.TotalExpense)
			myShareDec, _ := decimal.NewFromString(t.MyShare)
			agg, ok := aggByCur[t.BaseCurrency]
			if !ok {
				agg = &currencyAgg{}
				aggByCur[t.BaseCurrency] = agg
			}
			agg.totalGroup = agg.totalGroup.Add(totalDec)
			agg.myShare = agg.myShare.Add(myShareDec)
			agg.count++

			row := map[string]any{
				"title":                     t.Title,
				"destination":               t.Destination,
				"base_currency":             t.BaseCurrency,
				"status":                    t.Status,
				"participant_count":         t.ParticipantCount,
				"expense_count":             t.ExpenseCount,
				"total_expense":             t.TotalExpense,
				"my_share":                  t.MyShare,
				"synced_to_personal_ledger": t.LedgerTransactionID != nil && *t.LedgerTransactionID != "",
			}
			if t.StartDate != nil {
				row["start_date"] = *t.StartDate
			}
			if t.EndDate != nil {
				row["end_date"] = *t.EndDate
			}
			tripRows = append(tripRows, row)
		}

		currencies := make([]string, 0, len(aggByCur))
		for cur := range aggByCur {
			currencies = append(currencies, cur)
		}
		sort.Strings(currencies)

		totalsByCurrency := make([]map[string]any, 0, len(currencies))
		for _, cur := range currencies {
			agg := aggByCur[cur]
			totalsByCurrency = append(totalsByCurrency, map[string]any{
				"currency":            cur,
				"total_group_expense": agg.totalGroup.Round(4).StringFixed(4),
				"my_total_share":      agg.myShare.Round(4).StringFixed(4),
				"trip_count":          agg.count,
			})
		}

		return map[string]any{
			"has_data":           len(tripRows) > 0,
			"filter_year":        filterYear,
			"filter_destination": argString(args, "destination"),
			"filter_status":      filterStatus,
			"trip_count":         len(tripRows),
			"settled_count":      settledCount,
			"active_count":       activeCount,
			"totals_by_currency": totalsByCurrency,
			"trips":              tripRows,
		}, nil
	})
}
