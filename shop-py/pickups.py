from fastapi import APIRouter
from pydantic import BaseModel

from db import pool, problem

router = APIRouter()

MAX_ACTIVE_PICKUPS = 3


class PickupRequest(BaseModel):
    customer_id: int
    slot: str


@router.post("/api/pickups", status_code=201)
def book_pickup(req: PickupRequest):
    """Books a pickup slot. A customer may hold at most three ACTIVE slots."""
    with pool.connection() as conn, conn.transaction():
        row = conn.execute("SELECT name FROM customers WHERE id = %s", (req.customer_id,)).fetchone()
        if row is None:
            return problem(404, "CUSTOMER_NOT_FOUND", "No such customer")
        name = row[0]
        active = conn.execute(
            "SELECT count(*) FROM pickups WHERE customer_id = %s AND status = 'ACTIVE'", (req.customer_id,)
        ).fetchone()[0]
        if active >= MAX_ACTIVE_PICKUPS:
            return problem(409, "TOO_MANY_PICKUPS", "You already hold three pickup slots")
        pickup_id = conn.execute(
            "INSERT INTO pickups (customer_id, slot) VALUES (%s, %s) RETURNING id", (req.customer_id, req.slot)
        ).fetchone()[0]
    return {"pickup_id": pickup_id, "customer": name}
