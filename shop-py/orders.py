from fastapi import APIRouter
from pydantic import BaseModel

from db import pool, problem

router = APIRouter()


class OrderRequest(BaseModel):
    product_id: int
    qty: int
    customer_id: int = 0


@router.post("/api/orders", status_code=201)
def create_order(req: OrderRequest):
    """Takes the items out of stock and records the order."""
    if req.qty <= 0:
        return problem(422, "INVALID_QTY", "Quantity must be positive")

    with pool.connection() as conn, conn.transaction():
        row = conn.execute("SELECT stock FROM products WHERE id = %s", (req.product_id,)).fetchone()
        if row is None:
            return problem(404, "PRODUCT_NOT_FOUND", "No such product")
        stock = row[0]
        if stock < req.qty:
            return problem(409, "OUT_OF_STOCK", "Not enough stock")
        left = stock - req.qty
        conn.execute("UPDATE products SET stock = %s WHERE id = %s", (left, req.product_id))

        order_id = conn.execute(
            "INSERT INTO orders (product_id, qty, customer_id) VALUES (%s, %s, %s) RETURNING id",
            (req.product_id, req.qty, req.customer_id),
        ).fetchone()[0]
    return {"order_id": order_id, "stock_left": left}
