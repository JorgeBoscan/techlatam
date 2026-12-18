package store

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"
)

// Written by hand: sqlc cannot read the result columns of take_rate_pair (migration 00034), a plpgsql function.

const takeRatePair = `SELECT granted, binding FROM take_rate_pair(
    $1::text, $2::uuid, $3::text, $4::uuid, $5::timestamptz, $6::int, $7::int, $8::int)`

// TakeRatePairParams are the arguments of take_rate_pair: a token's counter and its user's counter in one window.
type TakeRatePairParams struct {
	TokenKind   string
	TokenID     pgtype.UUID
	UserKind    string
	UserID      pgtype.UUID
	WindowStart pgtype.Timestamptz
	N           int32
	TokenCap    int32
	UserCap     int32
}

// TakeRatePairRow is what was granted and which budget ran out first: "" when nothing was cut, "token" or "user".
type TakeRatePairRow struct {
	Granted int32
	Binding string
}

// TakeRatePair takes up to N units from the token's window and the user's window in one atomic call (one round trip):
// the grant is the smallest of N and what each has left, added to both.
func (q *Queries) TakeRatePair(ctx context.Context, arg TakeRatePairParams) (TakeRatePairRow, error) {
	row := q.db.QueryRow(ctx, takeRatePair,
		arg.TokenKind, arg.TokenID, arg.UserKind, arg.UserID, arg.WindowStart, arg.N, arg.TokenCap, arg.UserCap)

	var i TakeRatePairRow

	err := row.Scan(&i.Granted, &i.Binding)

	return i, err
}
