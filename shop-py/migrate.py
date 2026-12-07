import logging
from pathlib import Path

from db import pool

log = logging.getLogger("shop")
MIGRATIONS = Path(__file__).parent / "migrations"


def migrate():
    """Applies every file in migrations/ that has not run yet, in name order.

    A file runs once: to change the schema, add a new file, do not edit an old one.
    shop-1 and shop-2 start at the same moment, so both would try to run the same
    files. An advisory lock lets only one of them in at a time.
    """
    with pool.connection() as conn:
        conn.execute("SELECT pg_advisory_lock(4242)")
        try:
            conn.execute("""CREATE TABLE IF NOT EXISTS schema_migrations (
                name       text PRIMARY KEY,
                applied_at timestamptz NOT NULL DEFAULT now())""")
            for path in sorted(MIGRATIONS.glob("*.sql")):
                name = "migrations/" + path.name
                done = conn.execute(
                    "SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE name = %s)", (name,)
                ).fetchone()[0]
                if done:
                    continue
                with conn.transaction():
                    try:
                        conn.execute(path.read_text(encoding="utf-8"))
                    except Exception as exc:
                        raise RuntimeError(f"migrate: {name}: {exc}") from exc
                    conn.execute("INSERT INTO schema_migrations (name) VALUES (%s)", (name,))
                log.info("applied %s", name)
        finally:
            conn.execute("SELECT pg_advisory_unlock(4242)")
