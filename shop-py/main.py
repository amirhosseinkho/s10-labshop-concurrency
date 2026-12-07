# LabShop API, the Python version.
# Two copies of this program run at the same time (shop-1 and shop-2),
# behind the same address and on the same PostgreSQL database.
import os
import sys

PORT = int(os.environ.get("PORT", "8081"))

if "-healthcheck" in sys.argv:
    # Used by Docker every two seconds, so it does not import the whole app.
    import urllib.request
    try:
        urllib.request.urlopen(f"http://localhost:{PORT}/ready", timeout=2)
    except Exception:
        sys.exit(1)
    sys.exit(0)

import logging
import threading
from contextlib import asynccontextmanager

import uvicorn
from fastapi import FastAPI, Request
from fastapi.responses import PlainTextResponse

import coupons
import giftcards
import labels
import orders
import pickups
import points
import products
from db import INSTANCE, pool, problem
from migrate import migrate

logging.basicConfig(level=logging.INFO, format="%(asctime)s %(message)s")
log = logging.getLogger("shop")


@asynccontextmanager
async def lifespan(app):
    pool.open(wait=True)
    migrate()
    threading.Thread(target=labels.run_label_printer, daemon=True).start()
    log.info("%s listening on :%d", INSTANCE, PORT)
    yield
    pool.close()


app = FastAPI(lifespan=lifespan)
for module in (orders, giftcards, coupons, products, points, pickups):
    app.include_router(module.router)


@app.middleware("http")
async def internal_errors(request: Request, call_next):
    """Logs the real error and answers 500 without details."""
    try:
        return await call_next(request)
    except Exception as exc:
        log.error("%s %s: %s", request.method, request.url.path, exc)
        return problem(500, "INTERNAL", "Something went wrong")


@app.get("/ready")
def ready():
    with pool.connection() as conn:
        conn.execute("SELECT 1")
    return PlainTextResponse("ok\n")


if __name__ == "__main__":
    uvicorn.run(app, host="0.0.0.0", port=PORT, access_log=False, log_level="warning")
