package organizations

import (
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"errors"
	"strings"
)

//go:embed migration.sql
var migration string

type Owner struct{ Type, ID string }

type Store struct {
	DB             *sql.DB
	AuthorizeOwner func(context.Context, *sql.Tx, string, Owner) error
}

var ErrOwnerAccess = errors.New("owner access denied")

func (s Store) Migrate(ctx context.Context) error {
	for statement := range strings.SplitSeq(migration, ";") {
		if strings.TrimSpace(statement) == "" {
			continue
		}
		if _, err := s.DB.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

func (s Store) Create(ctx context.Context, actor, name string) (string, error) {
	return s.CreateOwned(ctx, actor, name, Owner{Type: "user", ID: actor})
}

func (s Store) CreateOwned(ctx context.Context, actor, name string, owner Owner) (string, error) {
	name = strings.TrimSpace(name)
	if actor == "" || name == "" || strings.TrimSpace(owner.Type) == "" || strings.TrimSpace(owner.ID) == "" {
		return "", errors.New("actor, name and owner are required")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if owner != (Owner{Type: "user", ID: actor}) {
		if s.AuthorizeOwner == nil {
			return "", ErrOwnerAccess
		}
		if err := s.AuthorizeOwner(ctx, tx, actor, owner); err != nil {
			return "", err
		}
	}
	id := rand.Text()
	if _, err := tx.ExecContext(ctx, "INSERT INTO organizations (id,name,owner_type,owner_id) VALUES (?,?,?,?)", id, name, owner.Type, owner.ID); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO organization_members (organization_id,user_id,role) VALUES (?,?,'owner')", id, actor); err != nil {
		return "", err
	}
	if err = tx.Commit(); err != nil {
		return "", err
	}
	return id, nil
}

func (s Store) Role(ctx context.Context, org, user string) (string, error) {
	var role string
	err := s.DB.QueryRowContext(ctx, "SELECT role FROM organization_members WHERE organization_id=? AND user_id=?", org, user).Scan(&role)
	return role, err
}
