package portfolio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// QuoteData represents a normalized daily closing quote from any external market data source.
type QuoteData struct {
	Symbol        string
	TradeDate     time.Time
	Open          decimal.Decimal
	High          decimal.Decimal
	Low           decimal.Decimal
	Close         decimal.Decimal
	PrevClose     decimal.Decimal
	ChangePercent decimal.Decimal
	Volume        int64
	Source        string
}

// MarketQuoteProvider abstracts external stock quote APIs (TWSE, TPEx, Yahoo, Finnhub).
type MarketQuoteProvider interface {
	Name() string
	FetchQuotes(ctx context.Context, symbols []string) ([]QuoteData, error)
}

// FXRateData represents a currency exchange rate (1 Base = Rate Quote).
type FXRateData struct {
	BaseCurrency  string
	QuoteCurrency string
	RateDate      time.Time
	Rate          decimal.Decimal
}

// FXRateProvider abstracts external FX rate sources.
type FXRateProvider interface {
	Name() string
	FetchRates(ctx context.Context) ([]FXRateData, error)
}

// FallbackMarketProvider tries primary first and seamlessly falls back to secondary on failure.
type FallbackMarketProvider struct {
	Primary   MarketQuoteProvider
	Secondary MarketQuoteProvider
}

func (f *FallbackMarketProvider) Name() string {
	return fmt.Sprintf("%s->%s", f.Primary.Name(), f.Secondary.Name())
}

func (f *FallbackMarketProvider) FetchQuotes(ctx context.Context, symbols []string) ([]QuoteData, error) {
	if len(symbols) == 0 {
		return nil, nil
	}
	quotes, err := f.Primary.FetchQuotes(ctx, symbols)
	if err == nil && len(quotes) > 0 {
		return quotes, nil
	}
	if f.Secondary == nil {
		return nil, err
	}
	return f.Secondary.FetchQuotes(ctx, symbols)
}

// YahooChartProvider fetches latest daily OHLCV quotes from Yahoo Finance v8 Chart API.
type YahooChartProvider struct {
	Client  *http.Client
	BaseURL string
}

func NewYahooChartProvider() *YahooChartProvider {
	return &YahooChartProvider{
		Client:  &http.Client{Timeout: 10 * time.Second},
		BaseURL: "https://query1.finance.yahoo.com/v8/finance/chart",
	}
}

func (p *YahooChartProvider) Name() string { return "YAHOO" }

func (p *YahooChartProvider) FetchQuotes(ctx context.Context, symbols []string) ([]QuoteData, error) {
	out := make([]QuoteData, 0, len(symbols))
	var firstErr error

	for _, sym := range symbols {
		url := fmt.Sprintf("%s/%s?range=5d&interval=1d", strings.TrimRight(p.BaseURL, "/"), sym)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			firstErr = err
			continue
		}
		req.Header.Set("User-Agent", "Aurelia/1.0")

		resp, err := p.Client.Do(req)
		if err != nil {
			firstErr = err
			continue
		}

		var payload struct {
			Chart struct {
				Result []struct {
					Meta struct {
						RegularMarketPrice float64 `json:"regularMarketPrice"`
						ChartPreviousClose float64 `json:"chartPreviousClose"`
						RegularMarketTime  int64   `json:"regularMarketTime"`
					} `json:"meta"`
				} `json:"result"`
			} `json:"chart"`
		}
		decodeErr := json.NewDecoder(resp.Body).Decode(&payload)
		_ = resp.Body.Close()

		if resp.StatusCode >= 400 || decodeErr != nil || len(payload.Chart.Result) == 0 {
			firstErr = fmt.Errorf("yahoo fetch %s failed (status=%d)", sym, resp.StatusCode)
			continue
		}

		meta := payload.Chart.Result[0].Meta
		if meta.RegularMarketPrice <= 0 {
			continue
		}
		closeDec := decimal.NewFromFloat(meta.RegularMarketPrice).Round(4)
		prevDec := decimal.NewFromFloat(meta.ChartPreviousClose).Round(4)
		chg := decimal.Zero
		if prevDec.IsPositive() {
			chg = closeDec.Sub(prevDec).Div(prevDec).Mul(decimal.NewFromInt(100)).Round(4)
		}
		tradeDate := time.Unix(meta.RegularMarketTime, 0).UTC()
		tradeDate = time.Date(tradeDate.Year(), tradeDate.Month(), tradeDate.Day(), 0, 0, 0, 0, time.UTC)

		out = append(out, QuoteData{
			Symbol:        sym,
			TradeDate:     tradeDate,
			Open:          closeDec,
			High:          closeDec,
			Low:           closeDec,
			Close:         closeDec,
			PrevClose:     prevDec,
			ChangePercent: chg,
			Source:        "YAHOO",
		})
	}

	if len(out) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}

// FinnhubProvider fetches US stock quotes via Finnhub free-tier REST API.
type FinnhubProvider struct {
	APIKey  string
	Client  *http.Client
	BaseURL string
}

func NewFinnhubProvider(apiKey string) *FinnhubProvider {
	return &FinnhubProvider{
		APIKey:  apiKey,
		Client:  &http.Client{Timeout: 10 * time.Second},
		BaseURL: "https://finnhub.io/api/v1/quote",
	}
}

func (p *FinnhubProvider) Name() string { return "FINNHUB" }

func (p *FinnhubProvider) FetchQuotes(ctx context.Context, symbols []string) ([]QuoteData, error) {
	if strings.TrimSpace(p.APIKey) == "" {
		return nil, errors.New("FINNHUB_API_KEY not configured")
	}
	out := make([]QuoteData, 0, len(symbols))
	var firstErr error
	for _, sym := range symbols {
		url := fmt.Sprintf("%s?symbol=%s&token=%s", strings.TrimRight(p.BaseURL, "/"), sym, p.APIKey)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			firstErr = err
			continue
		}
		resp, err := p.Client.Do(req)
		if err != nil {
			firstErr = err
			continue
		}
		var body struct {
			C  float64 `json:"c"`
			H  float64 `json:"h"`
			L  float64 `json:"l"`
			O  float64 `json:"o"`
			PC float64 `json:"pc"`
			DP float64 `json:"dp"`
			T  int64   `json:"t"`
		}
		decodeErr := json.NewDecoder(resp.Body).Decode(&body)
		_ = resp.Body.Close()
		if resp.StatusCode >= 400 || decodeErr != nil || body.C <= 0 {
			firstErr = fmt.Errorf("finnhub fetch %s failed (status=%d)", sym, resp.StatusCode)
			continue
		}
		td := time.Unix(body.T, 0).UTC()
		td = time.Date(td.Year(), td.Month(), td.Day(), 0, 0, 0, 0, time.UTC)
		out = append(out, QuoteData{
			Symbol:        sym,
			TradeDate:     td,
			Open:          decimal.NewFromFloat(body.O).Round(4),
			High:          decimal.NewFromFloat(body.H).Round(4),
			Low:           decimal.NewFromFloat(body.L).Round(4),
			Close:         decimal.NewFromFloat(body.C).Round(4),
			PrevClose:     decimal.NewFromFloat(body.PC).Round(4),
			ChangePercent: decimal.NewFromFloat(body.DP).Round(4),
			Source:        "FINNHUB",
		})
	}
	if len(out) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}

// OpenERFXProvider fetches daily public exchange rates (USD/TWD, JPY/TWD, EUR/TWD).
type OpenERFXProvider struct {
	Client  *http.Client
	BaseURL string
}

func NewOpenERFXProvider() *OpenERFXProvider {
	return &OpenERFXProvider{
		Client:  &http.Client{Timeout: 10 * time.Second},
		BaseURL: "https://open.er-api.com/v6/latest/USD",
	}
}

func (p *OpenERFXProvider) Name() string { return "OPEN_ER_API" }

func (p *OpenERFXProvider) FetchRates(ctx context.Context) ([]FXRateData, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.BaseURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := p.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("fx api returned status %d", resp.StatusCode)
	}

	var payload struct {
		Rates map[string]float64 `json:"rates"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	usdToTwdRaw := payload.Rates["TWD"]
	if usdToTwdRaw <= 0 {
		return nil, errors.New("missing TWD rate in FX response")
	}
	usdToTwd := decimal.NewFromFloat(usdToTwdRaw).Round(6)
	today := time.Now().UTC()
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)

	rates := []FXRateData{
		{BaseCurrency: "USD", QuoteCurrency: "TWD", RateDate: today, Rate: usdToTwd},
	}
	for _, code := range []string{"JPY", "EUR"} {
		if r := payload.Rates[code]; r > 0 {
			cross := usdToTwd.Div(decimal.NewFromFloat(r)).Round(6)
			rates = append(rates, FXRateData{
				BaseCurrency:  code,
				QuoteCurrency: "TWD",
				RateDate:      today,
				Rate:          cross,
			})
		}
	}
	return rates, nil
}

// IsPriceStale returns true when the latest trade date is more than 3 weekdays (trading days)
// behind referenceTime (per docs/05 Stale Data Indicator).
func IsPriceStale(tradeDate, referenceTime time.Time) bool {
	td := time.Date(tradeDate.Year(), tradeDate.Month(), tradeDate.Day(), 0, 0, 0, 0, time.UTC)
	ref := time.Date(referenceTime.Year(), referenceTime.Month(), referenceTime.Day(), 0, 0, 0, 0, time.UTC)
	if !ref.After(td) {
		return false
	}
	tradingDays := 0
	for cur := td.AddDate(0, 0, 1); !cur.After(ref); cur = cur.AddDate(0, 0, 1) {
		wd := cur.Weekday()
		if wd != time.Saturday && wd != time.Sunday {
			tradingDays++
		}
	}
	return tradingDays > 3
}
