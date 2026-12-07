// Concurrency checks for the LabShop exercise. race.sh runs this program in a
// container next to shop-1, shop-2 and the database. Do not change it.
//
// Every check sends many requests at the same moment, half to shop-1 and half
// to shop-2, then reads the database to see whether a business rule broke.
// A race does not show up on every run, so most checks repeat a few rounds.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	db     *pgxpool.Pool
	shops  = []string{env("SHOP1_URL", "http://shop-1:8081"), env("SHOP2_URL", "http://shop-2:8081")}
	client = &http.Client{
		Timeout:   30 * time.Second,
		Transport: &http.Transport{MaxIdleConns: 400, MaxIdleConnsPerHost: 200},
	}
	run = fmt.Sprintf("%x", rand.Uint32()) // makes test data of this run unique
)

type check struct {
	id       string
	title    string
	optional bool
	fn       func(ctx context.Context) error
}

var checks = []check{
	{"CON-1", "Two customers buy the last cup", false, checkOversell},
	{"CON-2", "A gift card spent twice", false, checkGiftCard},
	{"CON-3", "A coupon used twice", false, checkCoupon},
	{"CON-4", "A price change silently lost", false, checkPrice},
	{"CON-5", "Point transfers fail with 500", false, checkPoints},
	{"CON-6", "Every label printed twice", false, checkLabels},
	{"CON-7", "Four pickup slots out of three (optional)", true, checkPickups},
}

func main() {
	only := ""
	if len(os.Args) > 1 {
		only = strings.ToUpper(os.Args[1])
	}
	ctx := context.Background()
	var err error
	db, err = pgxpool.New(ctx, env("DB_URL", "postgres://labshop:labshop@db:5432/shop"))
	if err != nil {
		fmt.Println("cannot reach the database:", err)
		os.Exit(1)
	}
	for _, u := range shops {
		if !waitReady(u, 90*time.Second) {
			fmt.Printf("%s is not answering /ready. Look at: docker compose logs shop-1 shop-2\n", u)
			os.Exit(1)
		}
	}

	fmt.Println()
	fmt.Println("LabShop concurrency checks (shop-1 and shop-2 on one database)")
	fmt.Println()
	passed, required, failed := 0, 0, 0
	optional := ""
	for _, c := range checks {
		if only != "" && c.id != only {
			continue
		}
		start := time.Now()
		err := c.fn(ctx)
		took := time.Since(start).Round(100 * time.Millisecond)
		if err == nil {
			fmt.Printf("PASS  %s  %s  (%s)\n", c.id, c.title, took)
		} else {
			fmt.Printf("FAIL  %s  %s  (%s)\n        -> %s\n", c.id, c.title, took, wrap(err.Error()))
		}
		if c.optional {
			optional = map[bool]string{true: "passes", false: "does not pass yet"}[err == nil]
			continue
		}
		required++
		if err == nil {
			passed++
		} else {
			failed++
		}
	}
	fmt.Println()
	if only == "" {
		fmt.Printf("%d of %d required problems pass.", passed, required)
		if optional != "" {
			fmt.Printf(" CON-7 (optional) %s.", optional)
		}
		fmt.Println()
	} else if required+len(optional) == 0 {
		fmt.Println("No such problem. Use CON-1 ... CON-7.")
		os.Exit(2)
	}
	if failed > 0 || (only == "CON-7" && optional != "passes") {
		os.Exit(1)
	}
}

// ------------------------------------------------------------------ CON-1

func checkOversell(ctx context.Context) error {
	for round := 1; round <= 3; round++ {
		var pid int64
		if err := db.QueryRow(ctx, `INSERT INTO products (name, price, stock) VALUES ($1, 50000, 10) RETURNING id`,
			"check-cup-"+run).Scan(&pid); err != nil {
			return err
		}
		res := burst(40, func(i int) reply {
			return call(i, "POST", "/api/orders", map[string]any{"product_id": pid, "qty": 1, "customer_id": 1000 + i})
		})
		var stock, orders int
		db.QueryRow(ctx, `SELECT stock FROM products WHERE id = $1`, pid).Scan(&stock)
		db.QueryRow(ctx, `SELECT count(*) FROM orders WHERE product_id = $1`, pid).Scan(&orders)
		db.Exec(ctx, `DELETE FROM orders WHERE product_id = $1`, pid)
		db.Exec(ctx, `DELETE FROM products WHERE id = $1`, pid)

		if bad := res.other(201, "", 409, "OUT_OF_STOCK"); bad != "" {
			return fmt.Errorf("every answer should be 201 or 409 OUT_OF_STOCK, but %s", bad)
		}
		if ok := res.count(201, ""); ok != 10 || orders != 10 || stock != 0 {
			return fmt.Errorf("round %d: 10 cups in stock and 40 customers ordered one each at the same moment: "+
				"%d orders were accepted, the orders table has %d rows and stock is now %d. "+
				"Want 10 accepted, 10 rows and stock 0.", round, ok, orders, stock)
		}
	}
	return nil
}

// ------------------------------------------------------------------ CON-2

func checkGiftCard(ctx context.Context) error {
	// The card holds exactly one purchase, so the first request on shop-1 and
	// the first on shop-2 (each behind its own mutex) collide at once.
	for round := 1; round <= 5; round++ {
		code := fmt.Sprintf("CHK-%s-%d", run, round)
		if _, err := db.Exec(ctx, `INSERT INTO gift_cards (code, initial_amount) VALUES ($1, 50000)`, code); err != nil {
			return err
		}
		res := burst(20, func(i int) reply {
			return call(i, "POST", "/api/giftcards/"+code+"/redeem", map[string]any{"amount": 50000})
		})
		var spent int64
		db.QueryRow(ctx, `SELECT coalesce(sum(amount), 0) FROM gift_card_redemptions WHERE code = $1`, code).Scan(&spent)
		db.Exec(ctx, `DELETE FROM gift_card_redemptions WHERE code = $1`, code)
		db.Exec(ctx, `DELETE FROM gift_cards WHERE code = $1`, code)

		if bad := res.other(200, "", 422, "INSUFFICIENT_BALANCE"); bad != "" {
			return fmt.Errorf("every answer should be 200 or 422 INSUFFICIENT_BALANCE, but %s", bad)
		}
		if ok := res.count(200, ""); ok != 1 || spent != 50000 {
			return fmt.Errorf("round %d: a card of 50,000 got 20 purchases of 50,000 at the same moment, "+
				"10 on shop-1 and 10 on shop-2: %d were accepted and %s rials were spent (balance %s). "+
				"Want 1 accepted and balance 0. Each instance had its own mutex.",
				round, ok, money(spent), money(50000-spent))
		}
	}
	return nil
}

// ------------------------------------------------------------------ CON-3

func checkCoupon(ctx context.Context) error {
	for round := 1; round <= 3; round++ {
		code := fmt.Sprintf("C%s%d", strings.ToUpper(run), round)
		if _, err := db.Exec(ctx, `INSERT INTO coupons (code, percent) VALUES ($1, 10)`, code); err != nil {
			return err
		}
		res := burst(20, func(i int) reply {
			return call(i, "POST", "/api/coupons/"+code+"/use", map[string]any{"customer_id": 7})
		})
		other := call(0, "POST", "/api/coupons/"+code+"/use", map[string]any{"customer_id": 8})
		var rows int
		db.QueryRow(ctx, `SELECT count(*) FROM coupon_uses WHERE code = $1 AND customer_id = 7`, code).Scan(&rows)
		db.Exec(ctx, `DELETE FROM coupon_uses WHERE code = $1`, code)
		db.Exec(ctx, `DELETE FROM coupons WHERE code = $1`, code)

		if bad := res.other(201, "", 409, "COUPON_ALREADY_USED"); bad != "" {
			return fmt.Errorf("every answer should be 201 or 409 COUPON_ALREADY_USED, but %s", bad)
		}
		if ok := res.count(201, ""); ok != 1 || rows != 1 {
			return fmt.Errorf("round %d: customer 7 used one coupon 20 times at the same moment: "+
				"%d uses were accepted and coupon_uses has %d rows for that customer. Want exactly 1.", round, ok, rows)
		}
		if other.status != 201 {
			return fmt.Errorf("after customer 7, customer 8 could not use the same coupon (got %s). "+
				"The rule is once per customer, not once per coupon.", other)
		}
	}
	return nil
}

// ------------------------------------------------------------------ CON-4

func checkPrice(ctx context.Context) error {
	var pid int64
	if err := db.QueryRow(ctx, `INSERT INTO products (name, price, stock) VALUES ($1, 50000, 100) RETURNING id`,
		"check-price-"+run).Scan(&pid); err != nil {
		return err
	}
	defer db.Exec(ctx, `DELETE FROM products WHERE id = $1`, pid)
	path := fmt.Sprintf("/api/products/%d", pid)

	for round := 1; round <= 5; round++ {
		got := call(0, "GET", path, nil)
		var p struct {
			Price   int64 `json:"price"`
			Version int   `json:"version"`
		}
		if got.status != 200 || json.Unmarshal(got.body, &p) != nil {
			return fmt.Errorf("GET %s did not work: %s", path, got)
		}
		prices := []int64{60000 + int64(round), 70000 + int64(round)}
		res := burst(2, func(i int) reply {
			return call(i, "PUT", path+"/price", map[string]any{"price": prices[i], "version": p.Version})
		})
		if bad := res.other(200, "", 409, "VERSION_CONFLICT"); bad != "" {
			return fmt.Errorf("every answer should be 200 or 409 VERSION_CONFLICT, but %s", bad)
		}
		if ok := res.count(200, ""); ok != 1 {
			return fmt.Errorf("round %d: two managers loaded version %d and both saved a new price at the same moment; "+
				"%d of the two saves were accepted. Want 1 accepted and 1 x 409 VERSION_CONFLICT, "+
				"so the second manager learns the price changed under them.", round, p.Version, ok)
		}
		stale := call(0, "PUT", path+"/price", map[string]any{"price": 99999, "version": p.Version})
		if stale.status != 409 || stale.code() != "VERSION_CONFLICT" {
			return fmt.Errorf("a save with an old version (%d) should get 409 VERSION_CONFLICT, got %s", p.Version, stale)
		}
		var price int64
		var version int
		db.QueryRow(ctx, `SELECT price, version FROM products WHERE id = $1`, pid).Scan(&price, &version)
		winner := prices[0]
		if res[1].status == 200 {
			winner = prices[1]
		}
		if version != p.Version+1 || price != winner {
			return fmt.Errorf("round %d: after one accepted save the row should have version %d and price %d, "+
				"it has version %d and price %d", round, p.Version+1, winner, version, price)
		}
	}
	return nil
}

// ------------------------------------------------------------------ CON-5

func checkPoints(ctx context.Context) error {
	for round := 1; round <= 2; round++ {
		var a, b int64
		db.QueryRow(ctx, `INSERT INTO customers (name, points) VALUES ($1, 1000) RETURNING id`, "check-a-"+run).Scan(&a)
		db.QueryRow(ctx, `INSERT INTO customers (name, points) VALUES ($1, 1000) RETURNING id`, "check-b-"+run).Scan(&b)
		res := burst(60, func(i int) reply {
			from, to := a, b
			if i%2 == 1 {
				from, to = b, a
			}
			return call(i/2, "POST", "/api/points/transfers", map[string]any{"from": from, "to": to, "points": 1})
		})
		var pa, pb int64
		var moves int
		db.QueryRow(ctx, `SELECT points FROM customers WHERE id = $1`, a).Scan(&pa)
		db.QueryRow(ctx, `SELECT points FROM customers WHERE id = $1`, b).Scan(&pb)
		db.QueryRow(ctx, `SELECT count(*) FROM point_transfers WHERE from_id IN ($1, $2)`, a, b).Scan(&moves)
		db.Exec(ctx, `DELETE FROM point_transfers WHERE from_id IN ($1, $2)`, a, b)
		db.Exec(ctx, `DELETE FROM customers WHERE id IN ($1, $2)`, a, b)

		if ok := res.count(200, ""); ok != 60 {
			return fmt.Errorf("round %d: 30 transfers A->B and 30 transfers B->A of 1 point ran at the same moment "+
				"(both customers had 1000 points): only %d of 60 succeeded; %s. "+
				"Look for the reason in: docker compose logs shop-1 shop-2", round, ok, res.other(200, ""))
		}
		if pa+pb != 2000 || moves != 60 {
			return fmt.Errorf("round %d: points were created or lost: A has %d, B has %d (want 2000 together), "+
				"%d transfer rows (want 60)", round, pa, pb, moves)
		}
	}
	return nil
}

// ------------------------------------------------------------------ CON-6

func checkLabels(ctx context.Context) error {
	batch := "check-" + run
	if _, err := db.Exec(ctx, `INSERT INTO label_jobs (batch) SELECT $1 FROM generate_series(1, 100)`, batch); err != nil {
		return err
	}
	defer func() {
		db.Exec(ctx, `DELETE FROM labels WHERE job_id IN (SELECT id FROM label_jobs WHERE batch = $1)`, batch)
		db.Exec(ctx, `DELETE FROM label_jobs WHERE batch = $1`, batch)
	}()
	deadline := time.Now().Add(60 * time.Second)
	for {
		var left int
		db.QueryRow(ctx, `SELECT count(*) FROM label_jobs WHERE batch = $1 AND status <> 'DONE'`, batch).Scan(&left)
		if left == 0 {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("100 label jobs were queued and %d are still not DONE after 60 s. "+
				"Are both printers running? docker compose logs shop-1 shop-2", left)
		}
		time.Sleep(250 * time.Millisecond)
	}
	var labels, twice, printers int
	db.QueryRow(ctx, `SELECT count(*), count(DISTINCT printed_by) FROM labels l JOIN label_jobs j ON j.id = l.job_id
	                  WHERE j.batch = $1`, batch).Scan(&labels, &printers)
	db.QueryRow(ctx, `SELECT count(*) FROM (SELECT l.job_id FROM labels l JOIN label_jobs j ON j.id = l.job_id
	                  WHERE j.batch = $1 GROUP BY l.job_id HAVING count(*) > 1) t`, batch).Scan(&twice)
	if labels != 100 || twice > 0 {
		return fmt.Errorf("100 label jobs were queued: %d labels came out and %d jobs were printed more than once. "+
			"Want exactly one label per job.", labels, twice)
	}
	if printers < 2 {
		return fmt.Errorf("all 100 labels came from one printer. Both shop instances should share the work.")
	}
	return nil
}

// ------------------------------------------------------------------ CON-7

func checkPickups(ctx context.Context) error {
	for round := 1; round <= 3; round++ {
		var cid int64
		db.QueryRow(ctx, `INSERT INTO customers (name) VALUES ($1) RETURNING id`, "check-pickup-"+run).Scan(&cid)
		res := burst(12, func(i int) reply {
			return call(i, "POST", "/api/pickups", map[string]any{"customer_id": cid, "slot": fmt.Sprintf("slot-%d", i)})
		})
		var active int
		db.QueryRow(ctx, `SELECT count(*) FROM pickups WHERE customer_id = $1 AND status = 'ACTIVE'`, cid).Scan(&active)
		db.Exec(ctx, `DELETE FROM pickups WHERE customer_id = $1`, cid)
		db.Exec(ctx, `DELETE FROM customers WHERE id = $1`, cid)

		if bad := res.other(201, "", 409, "TOO_MANY_PICKUPS"); bad != "" {
			return fmt.Errorf("every answer should be 201 or 409 TOO_MANY_PICKUPS, but %s", bad)
		}
		if ok := res.count(201, ""); ok != 3 || active != 3 {
			return fmt.Errorf("round %d: a new customer booked 12 slots at the same moment: %d were accepted "+
				"and the customer now holds %d active slots. Want 3.", round, ok, active)
		}
	}
	return nil
}

// ------------------------------------------------------------------ helpers

type reply struct {
	status int
	body   []byte
	err    error
}

func (r reply) code() string {
	var p struct {
		Code string `json:"code"`
	}
	json.Unmarshal(r.body, &p)
	return p.Code
}

func (r reply) String() string {
	if r.err != nil {
		return "no answer (" + r.err.Error() + ")"
	}
	b := strings.TrimSpace(string(r.body))
	if len(b) > 90 {
		b = b[:90] + "..."
	}
	return fmt.Sprintf("%d %s", r.status, b)
}

type replies []reply

func (rs replies) count(status int, code string) int {
	n := 0
	for _, r := range rs {
		if r.err == nil && r.status == status && (code == "" || r.code() == code) {
			n++
		}
	}
	return n
}

// other describes the replies that match none of the allowed (status, code) pairs.
func (rs replies) other(allowed ...any) string {
	var first reply
	n := 0
	for _, r := range rs {
		ok := false
		for i := 0; i+1 < len(allowed); i += 2 {
			st, code := allowed[i].(int), allowed[i+1].(string)
			if r.err == nil && r.status == st && (code == "" || r.code() == code) {
				ok = true
			}
		}
		if !ok {
			if n == 0 {
				first = r
			}
			n++
		}
	}
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("%d of %d got something else, for example: %s", n, len(rs), first)
}

// burst runs fn(0..n-1) in n goroutines that all start at the same instant.
func burst(n int, fn func(i int) reply) replies {
	out := make(replies, n)
	start := make(chan struct{})
	var ready, done sync.WaitGroup
	ready.Add(n)
	done.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer done.Done()
			ready.Done()
			<-start
			out[i] = fn(i)
		}()
	}
	ready.Wait()
	close(start)
	done.Wait()
	return out
}

// call sends a request to shop-1 when i is even and to shop-2 when i is odd.
func call(i int, method, path string, body any) reply {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, shops[i%2]+path, rd)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return reply{err: err}
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return reply{status: resp.StatusCode, body: b}
}

func waitReady(base string, max time.Duration) bool {
	end := time.Now().Add(max)
	for time.Now().Before(end) {
		resp, err := client.Get(base + "/ready")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				return true
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	return false
}

func money(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if neg {
		s = "-" + s
	}
	return s
}

func wrap(s string) string {
	var out, line strings.Builder
	for _, w := range strings.Fields(s) {
		if line.Len()+len(w) > 96 {
			out.WriteString(line.String() + "\n           ")
			line.Reset()
		}
		if line.Len() > 0 {
			line.WriteString(" ")
		}
		line.WriteString(w)
	}
	return out.String() + line.String()
}

func env(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}
