package main

import (
	"context"
	"log"
	"time"
)

// runLabelPrinter prints a shipping label for every PENDING job.
// Each shop instance runs one, so there are two printers.
func (s *server) runLabelPrinter(ctx context.Context) {
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for range tick.C {
		if err := s.printBatch(ctx); err != nil {
			log.Printf("label printer: %v", err)
		}
	}
}

func (s *server) printBatch(ctx context.Context) error {
	rows, err := s.db.Query(ctx, `SELECT id FROM label_jobs WHERE status = 'PENDING' ORDER BY id LIMIT 10`)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for _, id := range ids {
		if err := s.printLabel(ctx, id); err != nil {
			return err
		}
		if _, err := s.db.Exec(ctx, `UPDATE label_jobs SET status = 'DONE', done_at = now() WHERE id = $1`, id); err != nil {
			return err
		}
	}
	return nil
}

// printLabel sends one label to the printer. The printer is slow.
func (s *server) printLabel(ctx context.Context, jobID int64) error {
	time.Sleep(20 * time.Millisecond)
	_, err := s.db.Exec(ctx, `INSERT INTO labels (job_id, printed_by) VALUES ($1, $2)`, jobID, s.instance)
	return err
}
