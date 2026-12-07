import threading

from fastapi import APIRouter
from pydantic import BaseModel

from db import pool, problem

router = APIRouter()

# redeem_lock lets one redemption run at a time, so two requests can never
# spend the same balance.
redeem_lock = threading.Lock()


class RedeemRequest(BaseModel):
    amount: int


@router.post("/api/giftcards/{code}/redeem")
def redeem_gift_card(code: str, req: RedeemRequest):
    if req.amount <= 0:
        return problem(422, "INVALID_AMOUNT", "Amount must be positive")

    with redeem_lock:
        with pool.connection() as conn, conn.transaction():
            row = conn.execute("SELECT initial_amount FROM gift_cards WHERE code = %s", (code,)).fetchone()
            if row is None:
                return problem(404, "CARD_NOT_FOUND", "No such gift card")
            initial = row[0]
            spent = conn.execute(
                "SELECT coalesce(sum(amount), 0) FROM gift_card_redemptions WHERE code = %s", (code,)
            ).fetchone()[0]
            balance = initial - spent
            if balance < req.amount:
                return problem(422, "INSUFFICIENT_BALANCE", "Not enough balance on the card")
            conn.execute("INSERT INTO gift_card_redemptions (code, amount) VALUES (%s, %s)", (code, req.amount))
    return {"balance": balance - req.amount}
