from fastapi import APIRouter
from pydantic import BaseModel

from db import pool, problem

router = APIRouter()


class UseCouponRequest(BaseModel):
    customer_id: int


@router.post("/api/coupons/{code}/use", status_code=201)
def use_coupon(code: str, req: UseCouponRequest):
    """A customer may use each coupon once."""
    with pool.connection() as conn:
        row = conn.execute("SELECT percent FROM coupons WHERE code = %s", (code,)).fetchone()
        if row is None:
            return problem(404, "COUPON_NOT_FOUND", "No such coupon")
        percent = row[0]

        used = conn.execute(
            "SELECT EXISTS (SELECT 1 FROM coupon_uses WHERE code = %s AND customer_id = %s)",
            (code, req.customer_id),
        ).fetchone()[0]
        if used:
            return problem(409, "COUPON_ALREADY_USED", "You have already used this coupon")
        conn.execute("INSERT INTO coupon_uses (code, customer_id) VALUES (%s, %s)", (code, req.customer_id))
    return {"code": code, "percent": percent}
