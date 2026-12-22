package accounts

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/observability"
	"github.com/strelov1/freehire/internal/platform/pgerr"
)

// CreateExternalAccount creates an account with no email and binds its identity in
// one transaction. It never performs an email lookup or claims an existing account.
func (r *QueriesRepository) CreateExternalAccount(ctx context.Context, provider, providerUserID string) (int64, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := r.q.WithTx(tx)
	created, err := q.CreateUser(ctx, db.CreateUserParams{
		Email:         "",
		PasswordHash:  pgtype.Text{},
		EmailVerified: false,
	})
	if err != nil {
		return 0, err
	}
	if err := q.CreateUserIdentity(ctx, db.CreateUserIdentityParams{
		Provider:       provider,
		ProviderUserID: providerUserID,
		UserID:         created.ID,
	}); err != nil {
		if pgerr.IsUniqueViolation(err) {
			return 0, ErrIdentityConflict
		}
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		if pgerr.IsUniqueViolation(err) {
			return 0, ErrIdentityConflict
		}
		return 0, err
	}
	observability.RecordRegistration()
	return created.ID, nil
}
