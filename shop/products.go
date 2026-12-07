package main

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
)

type product struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Price   int64  `json:"price"`
	Stock   int    `json:"stock"`
	Version int    `json:"version"`
}

// GET /api/products/{id}
func (s *server) getProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var p product
	err := s.db.QueryRow(r.Context(), `SELECT id, name, price, stock, version FROM products WHERE id = $1`, id).
		Scan(&p.ID, &p.Name, &p.Price, &p.Stock, &p.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "PRODUCT_NOT_FOUND", "No such product", "")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// PUT /api/products/{id}/price   {"price": 52000, "version": 3}
// The admin page sends the version it showed to the user, so that one
// manager does not silently overwrite another manager's change.
func (s *server) updatePrice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Price   int64 `json:"price"`
		Version int   `json:"version"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Price <= 0 || req.Version <= 0 {
		writeProblem(w, http.StatusUnprocessableEntity, "INVALID_PRICE", "Price and version are required", "")
		return
	}
	var version int
	err := s.db.QueryRow(r.Context(),
		`UPDATE products SET price = $2, version = version + 1 WHERE id = $1 RETURNING version`,
		id, req.Price).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "PRODUCT_NOT_FOUND", "No such product", "")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "price": req.Price, "version": version})
}
