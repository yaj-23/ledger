package app

import (
	"encoding/json"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"
)

type recurringSuggestion struct {
	Merchant string  `json:"merchant"`
	Bank     string  `json:"bank"`
	Account  string  `json:"account"`
	Currency string  `json:"currency"`
	Amount   float64 `json:"amount"`
	LastDate string  `json:"lastDate"`
	Count    int     `json:"count"`
}
type incomeMonth struct {
	Month string  `json:"month"`
	Total float64 `json:"total"`
}
type incomeSource struct {
	Name  string  `json:"name"`
	Total float64 `json:"total"`
	Count int     `json:"count"`
}
type cadencePoint struct {
	date   time.Time
	amount float64
}

func monthlyRecurring(points []cadencePoint, now time.Time) bool {
	if len(points) < 3 {
		return false
	}
	sort.Slice(points, func(i, j int) bool { return points[i].date.Before(points[j].date) })
	points = points[len(points)-3:]
	if now.Sub(points[2].date) > 75*24*time.Hour || points[2].date.After(now.Add(24*time.Hour)) {
		return false
	}
	for i := 1; i < 3; i++ {
		days := points[i].date.Sub(points[i-1].date).Hours() / 24
		if days < 25 || days > 35 {
			return false
		}
		if math.Abs(points[i].amount-points[i-1].amount) > math.Max(1, points[i-1].amount*.2) {
			return false
		}
	}
	return true
}
func (a *App) insights(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, "GET") {
		return
	}
	now := time.Now()
	start := now.AddDate(-1, 0, 0).Format("2006-01-02")
	end := now.Format("2006-01-02")
	rows, err := a.db.Query(`SELECT t.date,t.name,COALESCE(t.merchant,''),t.amount,COALESCE(t.raw_json,'{}'),COALESCE(t.account_id,''),COALESCE(i.institution,''),COALESCE(ac.name,'') FROM transactions t LEFT JOIN items i ON i.id=t.item_id LEFT JOIN accounts ac ON ac.id=t.account_id WHERE (i.environment='production' OR NOT EXISTS (SELECT 1 FROM items WHERE environment='production')) AND t.pending=0 AND t.date>=? AND t.date<=? AND NOT EXISTS(SELECT 1 FROM spending_exclusions e WHERE e.transaction_id=t.id) AND NOT EXISTS(SELECT 1 FROM reconciliation_pairs rp WHERE rp.status='confirmed' AND (rp.first_id=t.id OR rp.second_id=t.id)) AND NOT EXISTS(SELECT 1 FROM reimbursement_pairs b WHERE b.status='confirmed' AND (b.expense_id=t.id OR b.credit_id=t.id)) ORDER BY t.date`, start, end)
	if err != nil {
		http.Error(w, "Could not load insights", 500)
		return
	}
	defer rows.Close()
	type stream struct {
		merchant, bank, account, currency string
		points                            []cadencePoint
	}
	streams := map[string]*stream{}
	currencies := map[string]bool{}
	type incomeRecord struct {
		month, name, currency string
		value                 float64
	}
	incomes := []incomeRecord{}
	for rows.Next() {
		var date, name, merchant, raw, accountID, bank, account string
		var amount float64
		if rows.Scan(&date, &name, &merchant, &amount, &raw, &accountID, &bank, &account) != nil {
			http.Error(w, "Could not load insights", 500)
			return
		}
		when, e := time.Parse("2006-01-02", date)
		if e != nil {
			continue
		}
		var p struct {
			Currency string `json:"iso_currency_code"`
			PFC      struct {
				Primary string `json:"primary"`
			} `json:"personal_finance_category"`
		}
		if json.Unmarshal([]byte(raw), &p) != nil || p.Currency == "" {
			continue
		}
		if merchant == "" {
			merchant = name
		}
		if merchant == "" {
			continue
		}
		if amount < 0 && p.PFC.Primary == "INCOME" {
			currencies[p.Currency] = true
			incomes = append(incomes, incomeRecord{when.Format("2006-01"), merchant, p.Currency, -amount})
			continue
		}
		if amount <= 0 || strings.HasPrefix(p.PFC.Primary, "TRANSFER_") || p.PFC.Primary == "LOAN_PAYMENTS" || accountID == "" {
			continue
		}
		key := accountID + "\x00" + strings.ToLower(strings.TrimSpace(merchant)) + "\x00" + p.Currency
		s := streams[key]
		if s == nil {
			s = &stream{merchant: merchant, bank: bank, account: account, currency: p.Currency}
			streams[key] = s
		}
		s.points = append(s.points, cadencePoint{when, amount})
	}
	if rows.Err() != nil {
		http.Error(w, "Could not load insights", 500)
		return
	}
	currency := r.URL.Query().Get("currency")
	codes := []string{}
	for c := range currencies {
		codes = append(codes, c)
	}
	sort.Strings(codes)
	if currency == "" {
		currency = "CAD"
		if !currencies[currency] && len(codes) > 0 {
			currency = codes[0]
		}
	}
	monthTotals := map[string]float64{}
	sources := map[string]*incomeSource{}
	for _, v := range incomes {
		if v.currency != currency {
			continue
		}
		monthTotals[v.month] += v.value
		s := sources[v.name]
		if s == nil {
			s = &incomeSource{Name: v.name}
			sources[v.name] = s
		}
		s.Total += v.value
		s.Count++
	}
	months := []incomeMonth{}
	for month, total := range monthTotals {
		months = append(months, incomeMonth{month, total})
	}
	sort.Slice(months, func(i, j int) bool { return months[i].Month > months[j].Month })
	sourceList := []incomeSource{}
	for _, s := range sources {
		sourceList = append(sourceList, *s)
	}
	sort.Slice(sourceList, func(i, j int) bool { return sourceList[i].Total > sourceList[j].Total })
	recurring := []recurringSuggestion{}
	for _, s := range streams {
		if monthlyRecurring(s.points, now) {
			last := s.points[len(s.points)-1]
			recurring = append(recurring, recurringSuggestion{s.merchant, s.bank, s.account, s.currency, last.amount, last.date.Format("2006-01-02"), len(s.points)})
		}
	}
	sort.Slice(recurring, func(i, j int) bool { return recurring[i].LastDate > recurring[j].LastDate })
	writeJSON(w, map[string]any{"currency": currency, "currencies": codes, "incomeMonths": months, "incomeSources": sourceList, "recurring": recurring})
}
