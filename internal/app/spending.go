package app

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"
)

type spendingGroup struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
	Count int     `json:"count"`
}
type spendingResult struct {
	Total      float64         `json:"total"`
	Count      int             `json:"count"`
	Currency   string          `json:"currency"`
	Categories []spendingGroup `json:"categories"`
	Merchants  []spendingGroup `json:"merchants"`
	Currencies []string        `json:"currencies"`
	Banks      []string        `json:"banks"`
}

func spendingCategory(primary, detailed, overridden string) string {
	if overridden != "" && overridden != primary {
		return overridden
	}
	switch detailed {
	case "FOOD_AND_DRINK_FAST_FOOD":
		return "Fast food"
	case "FOOD_AND_DRINK_RESTAURANT", "FOOD_AND_DRINK_COFFEE", "FOOD_AND_DRINK_BEER_WINE_AND_LIQUOR":
		return "Restaurants & cafes"
	case "FOOD_AND_DRINK_GROCERIES":
		return "Groceries"
	case "TRANSPORTATION_GAS":
		return "Gas"
	case "RENT_AND_UTILITIES_RENT":
		return "Rent"
	case "RENT_AND_UTILITIES_GAS_AND_ELECTRICITY", "RENT_AND_UTILITIES_INTERNET_AND_CABLE", "RENT_AND_UTILITIES_WATER", "RENT_AND_UTILITIES_TELEPHONE":
		return "Utilities"
	}
	switch primary {
	case "FOOD_AND_DRINK":
		return "Food & drink"
	case "RENT_AND_UTILITIES":
		return "Rent & utilities"
	case "TRANSPORTATION":
		return "Transportation"
	case "GENERAL_MERCHANDISE":
		return "Shopping"
	case "GENERAL_SERVICES":
		return "Services"
	case "PERSONAL_CARE":
		return "Personal care"
	case "ENTERTAINMENT":
		return "Entertainment"
	case "TRAVEL":
		return "Travel"
	case "MEDICAL":
		return "Health"
	case "":
		return "Uncategorized"
	default:
		return strings.ToLower(strings.ReplaceAll(primary, "_", " "))
	}
}

func (a *App) spending(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, "GET") {
		return
	}
	period := r.URL.Query().Get("period")
	now := time.Now()
	start := ""
	switch period {
	case "month":
		start = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).Format("2006-01-02")
	case "30d":
		start = now.AddDate(0, 0, -29).Format("2006-01-02")
	case "year":
		start = time.Date(now.Year(), 1, 1, 0, 0, 0, 0, now.Location()).Format("2006-01-02")
	case "all", "":
	default:
		http.Error(w, "invalid period", 400)
		return
	}
	bankRows, err := a.db.Query("SELECT DISTINCT institution FROM items WHERE environment='production' OR NOT EXISTS (SELECT 1 FROM items WHERE environment='production') ORDER BY institution COLLATE NOCASE")
	if err != nil {
		http.Error(w, "Could not load banks", 500)
		return
	}
	banks := []string{}
	for bankRows.Next() {
		var bank string
		if err := bankRows.Scan(&bank); err != nil {
			bankRows.Close()
			http.Error(w, "Could not load banks", 500)
			return
		}
		banks = append(banks, bank)
	}
	if err := bankRows.Err(); err != nil {
		bankRows.Close()
		http.Error(w, "Could not load banks", 500)
		return
	}
	bankRows.Close()
	bank := r.URL.Query().Get("bank")
	rows, err := a.db.Query("SELECT t.name,COALESCE(t.merchant,''),t.amount,COALESCE(t.category,''),COALESCE(t.raw_json,'{}') FROM transactions t LEFT JOIN items i ON i.id=t.item_id WHERE (i.environment='production' OR NOT EXISTS (SELECT 1 FROM items WHERE environment='production')) AND t.pending=0 AND t.amount>0 AND t.date>=? AND t.date<=? AND (?='' OR i.institution=?) AND NOT EXISTS (SELECT 1 FROM spending_exclusions e WHERE e.transaction_id=t.id) AND NOT EXISTS (SELECT 1 FROM reconciliation_pairs rp WHERE rp.status='confirmed' AND (rp.first_id=t.id OR rp.second_id=t.id)) AND NOT EXISTS (SELECT 1 FROM reimbursement_pairs b WHERE b.status='confirmed' AND b.expense_id=t.id)", start, now.Format("2006-01-02"), bank, bank)
	if err != nil {
		http.Error(w, "Could not load spending", 500)
		return
	}
	defer rows.Close()
	type record struct {
		category, merchant, currency string
		amount                       float64
	}
	records := []record{}
	currencies := map[string]bool{}
	for rows.Next() {
		var name, merchant, category, raw string
		var amount float64
		if err = rows.Scan(&name, &merchant, &amount, &category, &raw); err != nil {
			http.Error(w, "Could not load spending", 500)
			return
		}
		var p struct {
			Currency   string `json:"iso_currency_code"`
			Unofficial string `json:"unofficial_currency_code"`
			PFC        struct {
				Primary  string `json:"primary"`
				Detailed string `json:"detailed"`
			} `json:"personal_finance_category"`
		}
		json.Unmarshal([]byte(raw), &p)
		if strings.HasPrefix(p.PFC.Primary, "TRANSFER_") || p.PFC.Primary == "LOAN_PAYMENTS" || strings.EqualFold(category, "transfer") {
			continue
		}
		currency := p.Currency
		if currency == "" {
			currency = p.Unofficial
		}
		if currency == "" {
			currency = "Unknown"
		}
		currencies[currency] = true
		if merchant == "" {
			merchant = name
		}
		records = append(records, record{spendingCategory(p.PFC.Primary, p.PFC.Detailed, category), merchant, currency, amount})
	}
	if err = rows.Err(); err != nil {
		http.Error(w, "Could not load spending", 500)
		return
	}
	codes := []string{}
	for c := range currencies {
		codes = append(codes, c)
	}
	sort.Strings(codes)
	currency := r.URL.Query().Get("currency")
	if currency == "" {
		currency = "CAD"
		if !currencies[currency] && len(codes) > 0 {
			currency = codes[0]
		}
	}
	result := spendingResult{Currency: currency, Categories: []spendingGroup{}, Merchants: []spendingGroup{}, Currencies: codes, Banks: banks}
	cats := map[string]*spendingGroup{}
	merchants := map[string]*spendingGroup{}
	selected := r.URL.Query().Get("category")
	for _, rec := range records {
		if rec.currency != currency {
			continue
		}
		result.Total += rec.amount
		result.Count++
		g := cats[rec.category]
		if g == nil {
			g = &spendingGroup{Name: rec.category}
			cats[rec.category] = g
		}
		g.Value += rec.amount
		g.Count++
		if selected != "" && selected != rec.category {
			continue
		}
		m := merchants[rec.merchant]
		if m == nil {
			m = &spendingGroup{Name: rec.merchant}
			merchants[rec.merchant] = m
		}
		m.Value += rec.amount
		m.Count++
	}
	for _, g := range cats {
		result.Categories = append(result.Categories, *g)
	}
	for _, g := range merchants {
		result.Merchants = append(result.Merchants, *g)
	}
	sort.Slice(result.Categories, func(i, j int) bool { return result.Categories[i].Value > result.Categories[j].Value })
	sort.Slice(result.Merchants, func(i, j int) bool { return result.Merchants[i].Value > result.Merchants[j].Value })
	writeJSON(w, result)
}
