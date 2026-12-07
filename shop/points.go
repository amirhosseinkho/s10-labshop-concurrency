package main

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
)

// POST /api/points/transfers   {"from": 1, "to": 2, "points": 50}
// Moves loyalty points from one customer to another.
func (s *server) transferPoints(w http.ResponseWriter, r *http.Request) {
	var req struct {
		From   int64 `json:"from"`
		To     int64 `json:"to"`
		Points int64 `json:"points"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Points <= 0 || req.From == req.To {
		writeProblem(w, http.StatusUnprocessableEntity, "INVALID_TRANSFER", "Points must be positive and the customers different", "")
		return
	}
	ctx := r.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer tx.Rollback(ctx)

	var have int64
	err = tx.QueryRow(ctx, `SELECT points FROM customers WHERE id = $1 FOR UPDATE`, req.From).Scan(&have)
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "CUSTOMER_NOT_FOUND", "No such customer", "")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if have < req.Points {
		writeProblem(w, http.StatusUnprocessableEntity, "INSUFFICIENT_POINTS", "Not enough points", "")
		return
	}
	if _, err := tx.Exec(ctx, `UPDATE customers SET points = points - $2 WHERE id = $1`, req.From, req.Points); err != nil {
		internalError(w, r, err)
		return
	}

	var to int64
	err = tx.QueryRow(ctx, `SELECT id FROM customers WHERE id = $1 FOR UPDATE`, req.To).Scan(&to)
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "CUSTOMER_NOT_FOUND", "No such customer", "")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if _, err := tx.Exec(ctx, `UPDATE customers SET points = points + $2 WHERE id = $1`, req.To, req.Points); err != nil {
		internalError(w, r, err)
		return
	}

	if _, err := tx.Exec(ctx, `INSERT INTO point_transfers (from_id, to_id, points) VALUES ($1, $2, $3)`,
		req.From, req.To, req.Points); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"from": req.From, "to": req.To, "points": req.Points})
}
