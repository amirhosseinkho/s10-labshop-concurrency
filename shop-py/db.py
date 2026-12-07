import os

from fastapi.responses import JSONResponse
from psycopg_pool import ConnectionPool

INSTANCE = os.environ.get("INSTANCE", "shop")

# autocommit=True: every statement is its own transaction, like pgx's db.Exec.
# For a real transaction, use `with conn.transaction():`.
pool = ConnectionPool(
    os.environ.get("DB_URL", "postgresql://labshop:labshop@localhost:5432/shop"),
    min_size=30,
    max_size=30,
    kwargs={"autocommit": True},
    open=False,
)


def problem(status: int, code: str, title: str, detail: str = "") -> JSONResponse:
    """An RFC 9457 Problem Details body with the project's error code."""
    body = {
        "type": "https://labshop.example/problems/" + code,
        "title": title,
        "status": status,
        "code": code,
    }
    if detail:
        body["detail"] = detail
    return JSONResponse(body, status_code=status, media_type="application/problem+json")
