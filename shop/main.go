// LabShop API.
// Two copies of this program run at the same time (shop-1 and shop-2),
// behind the same address and on the same PostgreSQL database.
package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type server struct {
	db       *pgxpool.Pool
	instance string
}

func main() {
	health := flag.Bool("healthcheck", false, "check /ready and exit")
	flag.Parse()
	port := env("PORT", "8081")
	if *health {
		os.Exit(healthcheck(port))
	}

	ctx := context.Background()
	db, err := pgxpool.New(ctx, env("DB_URL", "postgres://labshop:labshop@localhost:5432/shop"))
	if err != nil {
		log.Fatal(err)
	}
	if err := migrate(ctx, db); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	s := &server{db: db, instance: env("INSTANCE", "shop")}
	go s.runLabelPrinter(ctx)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /ready", s.ready)
	mux.HandleFunc("POST /api/orders", s.createOrder)
	mux.HandleFunc("POST /api/giftcards/{code}/redeem", s.redeemGiftCard)
	mux.HandleFunc("POST /api/coupons/{code}/use", s.useCoupon)
	mux.HandleFunc("GET /api/products/{id}", s.getProduct)
	mux.HandleFunc("PUT /api/products/{id}/price", s.updatePrice)
	mux.HandleFunc("POST /api/points/transfers", s.transferPoints)
	mux.HandleFunc("POST /api/pickups", s.bookPickup)

	log.Printf("%s listening on :%s", s.instance, port)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}

func (s *server) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), time.Second)
	defer cancel()
	if err := s.db.Ping(ctx); err != nil {
		http.Error(w, "database not ready", http.StatusServiceUnavailable)
		return
	}
	w.Write([]byte("ok\n"))
}

func env(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

func healthcheck(port string) int {
	c := http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get("http://localhost:" + port + "/ready")
	if err != nil || resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
