package main

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
)

type orderRequest struct {
	ProductID  int64 `json:"product_id"`
	Qty        int   `json:"qty"`
	CustomerID int64 `json:"customer_id"`
}

// POST /api/orders
// Takes the items out of stock and records the order.
func (s *server) createOrder(w http.ResponseWriter, r *http.Request) {
	var req orderRequest
	if !decode(w, r, &req) {
		return
	}
	if req.Qty <= 0 {
		writeProblem(w, http.StatusUnprocessableEntity, "INVALID_QTY", "Quantity must be positive", "")
		return
	}
	ctx := r.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer tx.Rollback(ctx)

	var stock int
	err = tx.QueryRow(ctx, `SELECT stock FROM products WHERE id = $1`, req.ProductID).Scan(&stock)
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "PRODUCT_NOT_FOUND", "No such product", "")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	if stock < req.Qty {
		writeProblem(w, http.StatusConflict, "OUT_OF_STOCK", "Not enough stock", "")
		return
	}
	left := stock - req.Qty
	if _, err := tx.Exec(ctx, `UPDATE products SET stock = $2 WHERE id = $1`, req.ProductID, left); err != nil {
		internalError(w, r, err)
		return
	}

	var id int64
	err = tx.QueryRow(ctx, `INSERT INTO orders (product_id, qty, customer_id) VALUES ($1, $2, $3) RETURNING id`,
		req.ProductID, req.Qty, req.CustomerID).Scan(&id)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"order_id": id, "stock_left": left})
}
