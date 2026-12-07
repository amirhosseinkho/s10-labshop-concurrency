package main

import (
	"errors"
	"net/http"
	"sync"

	"github.com/jackc/pgx/v5"
)

// redeemMu lets one redemption run at a time, so two requests can never
// spend the same balance.
var redeemMu sync.Mutex

// POST /api/giftcards/{code}/redeem   {"amount": 10000}
func (s *server) redeemGiftCard(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	var req struct {
		Amount int64 `json:"amount"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Amount <= 0 {
		writeProblem(w, http.StatusUnprocessableEntity, "INVALID_AMOUNT", "Amount must be positive", "")
		return
	}

	redeemMu.Lock()
	defer redeemMu.Unlock()

	ctx := r.Context()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		internalError(w, r, err)
		return
	}
	defer tx.Rollback(ctx)

	var initial int64
	err = tx.QueryRow(ctx, `SELECT initial_amount FROM gift_cards WHERE code = $1`, code).Scan(&initial)
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "CARD_NOT_FOUND", "No such gift card", "")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	var spent int64
	err = tx.QueryRow(ctx, `SELECT coalesce(sum(amount), 0) FROM gift_card_redemptions WHERE code = $1`, code).Scan(&spent)
	if err != nil {
		internalError(w, r, err)
		return
	}
	balance := initial - spent
	if balance < req.Amount {
		writeProblem(w, http.StatusUnprocessableEntity, "INSUFFICIENT_BALANCE", "Not enough balance on the card", "")
		return
	}
	if _, err := tx.Exec(ctx, `INSERT INTO gift_card_redemptions (code, amount) VALUES ($1, $2)`, code, req.Amount); err != nil {
		internalError(w, r, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"balance": balance - req.Amount})
}
