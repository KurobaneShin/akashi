package claims

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type RecallLog struct {
	Mode    string
	Input   RecallInput
	Checked []Checked
}

func (s Store) LogRecall(ctx context.Context, entry RecallLog) error {
	recallID, at := "r"+newID()[1:], time.Now().UnixNano()
	return withTx(ctx, s.DB, func(tx *sql.Tx) error {
		insert := func(claimID, verdict any, reason string) error {
			_, err := tx.ExecContext(ctx, `
insert into recall_log (recall_id, at_ns, mode, session_id, project, query, claim_id, verdict, reason)
values (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				recallID, at, entry.Mode, entry.Input.SessionID, entry.Input.Project, entry.Input.Query, claimID, verdict, reason)
			if err != nil {
				return fmt.Errorf("insert recall log: %w", err)
			}
			return nil
		}
		if len(entry.Checked) == 0 {
			return insert(nil, nil, "")
		}
		for i := range entry.Checked {
			c := entry.Checked[i]
			if err := insert(c.Claim.ID, string(c.Verdict.Status), c.Verdict.Reason); err != nil {
				return err
			}
		}
		return nil
	})
}
