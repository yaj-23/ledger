package app

import (
	"database/sql"
	"fmt"
	"net"
	"net/http"
	"os"
	"testing"
	"time"
)

// Manual UI fixture uses synthetic records and never opens the user's database.
func TestSyntheticUIFixture(t *testing.T) {
	if os.Getenv("LEDGER_TEST_UI") != "1" {
		t.Skip("opt-in UI fixture")
	}
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	a := &App{db: db}
	if err = a.migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO items(id,institution,environment,token_key,created_at) VALUES(1,'Demo Bank','sandbox','key','today'); INSERT INTO accounts(id,item_id,name) VALUES('a',1,'Demo Checking')`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 340; i++ {
		_, err = db.Exec("INSERT INTO transactions(id,item_id,account_id,date,name,merchant,amount,raw_json) VALUES(?,1,'a',?,?,?,?,?)", fmt.Sprint(i), time.Now().Format("2006-01-02"), fmt.Sprintf("Example %03d", i%45), fmt.Sprintf("Example %03d", i%45), float64(i+1), `{"iso_currency_code":"CAD","personal_finance_category":{"primary":"FOOD_AND_DRINK","detailed":"FOOD_AND_DRINK_FAST_FOOD"}}`)
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err = db.Exec(`INSERT INTO accounts(id,item_id,name,mask) VALUES('b',1,'Demo Savings','1234')`); err != nil {
		t.Fatal(err)
	}
	for _, v := range []struct {
		id, account, name string
		amount            float64
	}{{"credit1", "a", "INTERAC e-Transfer received", -50}, {"credit2", "b", "Payroll", -100}, {"credit3", "b", "e transfer received", -75}} {
		if _, err = db.Exec("INSERT INTO transactions(id,item_id,account_id,date,name,amount,raw_json) VALUES(?,1,?,?,?,?,?)", v.id, v.account, time.Now().Format("2006-01-02"), v.name, v.amount, `{"iso_currency_code":"CAD"}`); err != nil {
			t.Fatal(err)
		}
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	origin := "http://" + l.Addr().String()
	base := a.Handler()
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != l.Addr().String() || (r.Method != "GET" && r.Header.Get("Origin") != origin) {
			http.Error(w, "forbidden", 403)
			return
		}
		r.Host = "127.0.0.1:8787"
		if r.Method != "GET" {
			r.Header.Set("Origin", "http://127.0.0.1:8787")
		}
		base.ServeHTTP(w, r)
	})}
	defer server.Close()
	go server.Serve(l)
	t.Logf("Synthetic fixture: %s/", origin)
	time.Sleep(2 * time.Minute)
}
