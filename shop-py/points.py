from fastapi import APIRouter
from pydantic import BaseModel, Field

from db import pool, problem

router = APIRouter()


class TransferRequest(BaseModel):
    from_id: int = Field(alias="from")
    to_id: int = Field(alias="to")
    points: int


@router.post("/api/points/transfers")
def transfer_points(req: TransferRequest):
    """Moves loyalty points from one customer to another."""
    if req.points <= 0 or req.from_id == req.to_id:
        return problem(422, "INVALID_TRANSFER", "Points must be positive and the customers different")

    with pool.connection() as conn, conn.transaction():
        row = conn.execute("SELECT points FROM customers WHERE id = %s FOR UPDATE", (req.from_id,)).fetchone()
        if row is None:
            return problem(404, "CUSTOMER_NOT_FOUND", "No such customer")
        if row[0] < req.points:
            return problem(422, "INSUFFICIENT_POINTS", "Not enough points")
        conn.execute("UPDATE customers SET points = points - %s WHERE id = %s", (req.points, req.from_id))

        row = conn.execute("SELECT id FROM customers WHERE id = %s FOR UPDATE", (req.to_id,)).fetchone()
        if row is None:
            return problem(404, "CUSTOMER_NOT_FOUND", "No such customer")
        conn.execute("UPDATE customers SET points = points + %s WHERE id = %s", (req.points, req.to_id))

        conn.execute(
            "INSERT INTO point_transfers (from_id, to_id, points) VALUES (%s, %s, %s)",
            (req.from_id, req.to_id, req.points),
        )
    return {"from": req.from_id, "to": req.to_id, "points": req.points}
