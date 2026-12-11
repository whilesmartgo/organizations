// Package migrations creates the organization tables.
package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// Users describes the application's users table, which members and
// invitations refer to.
type Users struct {
	// Key is the type of the users' primary key: id (big integer), uuid,
	// ulid or string.
	Key string
	// Table is the users table. Empty leaves out the foreign keys.
	Table string
	// Column is the users' primary key column.
	Column string
}

// For returns the package's migrations for an application whose users are
// described by users.
func For(users Users) []db.Migration {
	return []db.Migration{
		{Name: "2026_12_11_130000_create_organizations_table", Run: createOrganizations},
		{Name: "2026_12_11_130001_create_organization_members_table", Run: func(ctx context.Context) error {
			return schema.Create(ctx, "organization_members", func(table *schema.Blueprint) {
				table.ID()
				table.ULID("organization_id")
				userColumn(table, users, "user_id")
				table.String("role").Length(32)
				table.Timestamps()
				table.Unique("organization_id", "user_id")
				table.Index("user_id")
				table.Foreign("organization_id").References("organizations", "id").CascadeOnDelete()
				if users.Table != "" {
					table.Foreign("user_id").References(users.Table, users.Column).CascadeOnDelete()
				}
			})
		}},
		{Name: "2026_12_11_130002_create_organization_invitations_table", Run: func(ctx context.Context) error {
			return schema.Create(ctx, "organization_invitations", func(table *schema.Blueprint) {
				table.ULID("id").Primary()
				table.ULID("organization_id")
				table.String("email")
				table.String("role").Length(32)
				userColumn(table, users, "invited_by")
				table.String("token_digest").Length(64)
				table.Timestamp("expires_at")
				table.Timestamp("accepted_at").Nullable()
				table.Timestamp("declined_at").Nullable()
				table.Timestamp("revoked_at").Nullable()
				table.Timestamps()
				table.Index("organization_id", "email")
				table.Foreign("organization_id").References("organizations", "id").CascadeOnDelete()
			})
		}},
	}
}

func createOrganizations(ctx context.Context) error {
	return schema.Create(ctx, "organizations", func(table *schema.Blueprint) {
		table.ULID("id").Primary()
		table.String("owner_type").Length(64)
		table.String("owner_id").Length(128)
		table.String("name")
		table.Timestamps()
		table.Index("owner_type", "owner_id")
	})
}

func userColumn(table *schema.Blueprint, users Users, name string) {
	switch users.Key {
	case "uuid":
		table.UUID(name)
	case "ulid":
		table.ULID(name)
	case "string":
		table.String(name).Length(128)
	default:
		table.BigInteger(name).Unsigned()
	}
}
