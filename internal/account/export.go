package account

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// userKeyedColumnsSQL finds every (table, column) with a foreign key to users(id), so a table added later is
// exported (and deleted by the cascade) without a code change.
const userKeyedColumnsSQL = `
SELECT kcu.table_name, kcu.column_name
FROM information_schema.table_constraints tc
JOIN information_schema.key_column_usage kcu
  ON kcu.constraint_name = tc.constraint_name AND kcu.constraint_schema = tc.constraint_schema
JOIN information_schema.constraint_column_usage ccu
  ON ccu.constraint_name = tc.constraint_name AND ccu.constraint_schema = tc.constraint_schema
WHERE tc.constraint_type = 'FOREIGN KEY' AND tc.table_schema = 'public'
  AND ccu.table_schema = 'public' AND ccu.table_name = 'users' AND ccu.column_name = 'id'
ORDER BY kcu.table_name, kcu.column_name`

// exportDenylist names, per table, the columns that never leave the database. One place, so the rule is not
// repeated per query: api_tokens.hash would let anyone holding the file probe for a leaked token. Every hash column
// is listed (the refresh token hashes and the authorization code hash too), and so is the client's OAuth state and the
// subject key of both AI tables (the one-way abuse-prevention identifier of the account), and the admin's sealed
// second-factor secret (a credential, never handed out).
var exportDenylist = map[string][]string{
	"admin_second_factors": {"secret_sealed"},
	"api_tokens":           {"hash", "refresh_hash", "previous_refresh_hash"},
	"oauth_requests":       {"code_hash", "state"},
	"ai_usage":             {"subject_key"},
	"ai_rankings":          {"subject_key"},
}

type tableColumn struct{ table, column string }

// Export returns everything stored about the user as one JSON document:
// {"exported_at", "user": {...}, "<table>": [rows...]}. It reads one consistent snapshot.
// ponytail: one json_agg per table, built in memory; page it if a user's data ever outgrows memory.
func (s *Service) Export(ctx context.Context, userID uuid.UUID) ([]byte, error) {
	tx, err := s.cfg.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("begin: %w", err)
	}

	defer func() { _ = tx.Rollback(ctx) }()

	cols, err := userKeyedColumns(ctx, tx)
	if err != nil {
		return nil, err
	}

	doc := map[string]any{"exported_at": time.Now().UTC().Format(time.RFC3339)}

	var user json.RawMessage
	if err = tx.QueryRow(ctx, "SELECT to_json(u) FROM users u WHERE u.id = $1", userID).Scan(&user); err != nil {
		return nil, fmt.Errorf("read user: %w", err)
	}

	doc["user"] = user

	for _, c := range cols {
		rows, listErr := listRows(ctx, tx, c, userID)
		if listErr != nil {
			return nil, listErr
		}

		doc[c.table] = rows
	}

	return json.Marshal(doc)
}

func userKeyedColumns(ctx context.Context, tx pgx.Tx) ([]tableColumn, error) {
	rows, err := tx.Query(ctx, userKeyedColumnsSQL)
	if err != nil {
		return nil, fmt.Errorf("list user tables: %w", err)
	}

	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (tableColumn, error) {
		var c tableColumn

		return c, r.Scan(&c.table, &c.column)
	})
}

func listRows(ctx context.Context, tx pgx.Tx, c tableColumn, userID uuid.UUID) (json.RawMessage, error) {
	// Identifiers come from the catalogue, never from a request, and are quoted anyway.
	query := fmt.Sprintf(
		"SELECT coalesce(json_agg(to_jsonb(t) - $2::text[]), '[]'::json) FROM %s t WHERE t.%s = $1",
		pgx.Identifier{c.table}.Sanitize(), pgx.Identifier{c.column}.Sanitize(),
	)

	deny := exportDenylist[c.table]
	if deny == nil {
		deny = []string{}
	}

	var out json.RawMessage
	if err := tx.QueryRow(ctx, query, userID, deny).Scan(&out); err != nil {
		return nil, fmt.Errorf("export %s: %w", c.table, err)
	}

	return out, nil
}
