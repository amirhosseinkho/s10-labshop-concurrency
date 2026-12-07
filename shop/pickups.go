package main

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
)

const maxActivePickups = 3

// POST /api/pickups   {"customer_id": 7, "slot": "2026-12-08T10:00"}
// Books a pickup slot. A customer may hold at most three ACTIVE slots.
func (s *server) bookPickup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CustomerID int64  `json:"customer_id"`
		Slot       string `json:"slot"`
	}
	if !decode(w, r, &req) {
		return
	}
	ctx := r.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer tx.Rollback(ctx)

	var name string
	err = tx.QueryRow(ctx, `SELECT name FROM customers WHERE id = $1`, req.CustomerID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "CUSTOMER_NOT_FOUND", "No such customer", "")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	var active int
	err = tx.QueryRow(ctx, `SELECT count(*) FROM pickups WHERE customer_id = $1 AND status = 'ACTIVE'`, req.CustomerID).Scan(&active)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if active >= maxActivePickups {
		writeProblem(w, http.StatusConflict, "TOO_MANY_PICKUPS", "You already hold three pickup slots", "")
		return
	}
	var id int64
	err = tx.QueryRow(ctx, `INSERT INTO pickups (customer_id, slot) VALUES ($1, $2) RETURNING id`, req.CustomerID, req.Slot).Scan(&id)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"pickup_id": id, "customer": name})
}
