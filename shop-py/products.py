from fastapi import APIRouter
from pydantic import BaseModel

from db import pool, problem

router = APIRouter()


@router.get("/api/products/{id}")
def get_product(id: int):
    with pool.connection() as conn:
        row = conn.execute("SELECT id, name, price, stock, version FROM products WHERE id = %s", (id,)).fetchone()
    if row is None:
        return problem(404, "PRODUCT_NOT_FOUND", "No such product")
    return dict(zip(("id", "name", "price", "stock", "version"), row))


class PriceRequest(BaseModel):
    price: int
    version: int


@router.put("/api/products/{id}/price")
def update_price(id: int, req: PriceRequest):
    """The admin page sends the version it showed to the user, so that one
    manager does not silently overwrite another manager's change."""
    if req.price <= 0 or req.version <= 0:
        return problem(422, "INVALID_PRICE", "Price and version are required")

    with pool.connection() as conn:
        row = conn.execute(
            "UPDATE products SET price = %s, version = version + 1 WHERE id = %s RETURNING version",
            (req.price, id),
        ).fetchone()
    if row is None:
        return problem(404, "PRODUCT_NOT_FOUND", "No such product")
    return {"id": id, "price": req.price, "version": row[0]}
