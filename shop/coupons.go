package main

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
)

// POST /api/coupons/{code}/use   {"customer_id": 7}
// A customer may use each coupon once.
func (s *server) useCoupon(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	var req struct {
		CustomerID int64 `json:"customer_id"`
	}
	if !decode(w, r, &req) {
		return
	}
	ctx := r.Context()

	var percent int
	err := s.db.QueryRow(ctx, `SELECT percent FROM coupons WHERE code = $1`, code).Scan(&percent)
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "COUPON_NOT_FOUND", "No such coupon", "")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}

	var used bool
	err = s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM coupon_uses WHERE code = $1 AND customer_id = $2)`,
		code, req.CustomerID).Scan(&used)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if used {
		writeProblem(w, http.StatusConflict, "COUPON_ALREADY_USED", "You have already used this coupon", "")
		return
	}
	if _, err := s.db.Exec(ctx, `INSERT INTO coupon_uses (code, customer_id) VALUES ($1, $2)`, code, req.CustomerID); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"code": code, "percent": percent})
}
