package auth

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/httpapi"
)

// LockProgram makes sure that the program that u acts through still has its
// access, and keeps it until tx ends. Use it before storing what a program sent.
func (u User) LockProgram(ctx context.Context, tx pgx.Tx) error {
	var ok bool
	err := tx.QueryRow(ctx, `SELECT true FROM oauth_apps WHERE id=$1 AND active FOR UPDATE`, u.Program).Scan(&ok)
	if err == nil {
		err = tx.QueryRow(ctx, `SELECT true FROM oauth_grants WHERE id=$1 AND client=$2 AND account_id=$3 FOR SHARE`, u.GrantID, u.Program, u.AccountID).Scan(&ok)
	}
	if err == pgx.ErrNoRows {
		return httpapi.Fail(401, "The program no longer has access.")
	}
	return err
}
