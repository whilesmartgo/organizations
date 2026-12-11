package organizations_test

import (
	"errors"
	org "github.com/whilesmartgo/organizations"
	"testing"
)

func TestStandaloneOrganization(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()
	store := org.Store{DB: db}
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	id, err := store.Create(ctx, "alice", "Publisher")
	if err != nil {
		t.Fatal(err)
	}
	if role, err := store.Role(ctx, id, "alice"); err != nil || role != "owner" {
		t.Fatal(role, err)
	}
	if _, err := store.CreateOwned(ctx, "alice", "Other", org.Owner{Type: "team", ID: "design"}); !errors.Is(err, org.ErrOwnerAccess) {
		t.Fatal(err)
	}
}
