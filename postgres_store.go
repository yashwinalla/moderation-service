package store

import (
	"context"

	"github.com/hivemindd/moderation-service/internal/moderation"
	"gorm.io/gorm"
)

// Ensure PostgresStore implements ModerationStore interface
var _ moderation.ModerationStore = (*PostgresStore)(nil)

// PostgresStore embeds gorm type to provide extra methods specific to moderation-service.
type PostgresStore struct {
	db *gorm.DB
}

func NewPostgresStore(db *gorm.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

func (s *PostgresStore) InTx(ctx context.Context, f moderation.TxF) error {
	tx := s.db.WithContext(ctx).Begin()
	err := tx.Error
	if err != nil {
		return err
	}
	defer tx.Rollback()
	agg := NewPostgresStore(tx)
	err = f(ctx, agg)
	if err != nil {
		return err
	}
	return tx.Commit().Error
}
