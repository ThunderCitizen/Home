package transitclosing

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type backupFingerprint struct {
	Rows int64  `json:"rows"`
	Hash string `json:"multiset_hash_sum"`
}

func backupFingerprintTable(ctx context.Context, db *pgxpool.Pool, table, predicate string) (backupFingerprint, error) {
	var f backupFingerprint
	err := db.QueryRow(ctx, "SELECT count(*),coalesce(sum(hashtextextended(to_jsonb(t)::text,0)::numeric),0)::text FROM "+table+" t WHERE "+predicate).Scan(&f.Rows, &f.Hash)
	return f, err
}
