import logging
import time

from db import INSTANCE, pool

log = logging.getLogger("shop")


def run_label_printer():
    """Prints a shipping label for every PENDING job.
    Each shop instance runs one, so there are two printers."""
    while True:
        try:
            print_batch()
        except Exception as exc:
            log.error("label printer: %s", exc)
        time.sleep(0.05)


def print_batch():
    with pool.connection() as conn:
        ids = [r[0] for r in conn.execute(
            "SELECT id FROM label_jobs WHERE status = 'PENDING' ORDER BY id LIMIT 10"
        )]

        for job_id in ids:
            print_label(conn, job_id)
            conn.execute("UPDATE label_jobs SET status = 'DONE', done_at = now() WHERE id = %s", (job_id,))


def print_label(conn, job_id):
    """Sends one label to the printer. The printer is slow."""
    time.sleep(0.02)
    conn.execute("INSERT INTO labels (job_id, printed_by) VALUES (%s, %s)", (job_id, INSTANCE))
