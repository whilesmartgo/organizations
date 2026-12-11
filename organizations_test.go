package organizations_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.laravel.com/laraveltest"

	"github.com/whilesmartgo/organizations"
)

// team creates an organization owned by ada with bob as admin and cy as member.
func team(t *testing.T, client *laraveltest.Client) (organizations.Organization, person, person, person) {
	t.Helper()
	ctx := client.Context()
	w := organizations.From(ctx)
	ada, bob, cy := user(t, client, "ada"), user(t, client, "bob"), user(t, client, "cy")
	space := must(w.Create(ctx, ada.id, "Acme", nil))
	for _, invite := range []struct {
		who  person
		role string
	}{{bob, "admin"}, {cy, "member"}} {
		_, token := must2(w.Invite(ctx, ada.id, space.ID, invite.who.email, invite.role))
		must(w.Accept(ctx, token, invite.who.principal()))
	}

	return space, ada, bob, cy
}

func TestTheCreatorOwnsTheOrganization(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	w := organizations.From(ctx)
	ada := user(t, client, "ada")

	created := must(w.Create(ctx, ada.id, "Acme", nil))

	if created.OwnerType != "user" || created.OwnerID != ada.id {
		t.Fatalf("organization %+v", created)
	}
	if role := must(w.Role(ctx, created.ID, ada.id)); role != "owner" {
		t.Fatalf("creator role %q", role)
	}
	if listed := must(w.ForUser(ctx, ada.id)); len(listed) != 1 {
		t.Fatalf("listed %+v", listed)
	}
}

var account = organizations.Owner{Type: "account", ID: "a1"}

func TestAnotherOwnerNeedsTheApplicationsPermission(t *testing.T) {
	client := newApp(t)
	ada := user(t, client, "ada")

	if _, err := organizations.From(client.Context()).Create(client.Context(), ada.id, "Acme", &account); !errors.Is(err, organizations.ErrForbidden) {
		t.Fatalf("without a hook: %v", err)
	}
}

func TestTheApplicationCanAllowAnotherOwner(t *testing.T) {
	client := newApp(t, func(cfg *organizations.Config) {
		cfg.AuthorizeOwner = func(_ context.Context, _ string, owner organizations.Owner) error {
			if owner == account {
				return nil
			}

			return organizations.ErrForbidden
		}
	})
	ctx := client.Context()
	ada := user(t, client, "ada")

	space := must(organizations.From(ctx).Create(ctx, ada.id, "Acme", &account))
	if space.Owner() != account {
		t.Fatalf("owner %+v", space.Owner())
	}
	other := organizations.Owner{Type: "account", ID: "a2"}
	if _, err := organizations.From(ctx).Create(ctx, ada.id, "Other", &other); !errors.Is(err, organizations.ErrForbidden) {
		t.Fatalf("refused owner: %v", err)
	}
}

func TestOutsidersCannotSeeAOrganization(t *testing.T) {
	client := newApp(t)
	space, ada, _, _ := team(t, client)
	eve := user(t, client, "eve")

	client.WithHeader("X-User", ada.id).GetJSON("/api/organizations/"+space.ID).AssertOK().AssertJSONPath("name", "Acme")
	client.WithHeader("X-User", eve.id).GetJSON("/api/organizations/"+space.ID).AssertNotFound().
		AssertHeader("Content-Type", "application/problem+json").
		AssertJSONPath("code", "organization_not_found")
	if _, err := organizations.From(client.Context()).Members(client.Context(), eve.id, space.ID); !errors.Is(err, organizations.ErrNotFound) {
		t.Fatalf("outsider listed members: %v", err)
	}
}

func TestAnInvitationWorksOnceForItsVerifiedAddress(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	w := organizations.From(ctx)
	ada, dan, eve := user(t, client, "ada"), user(t, client, "dan"), user(t, client, "eve")
	space := must(w.Create(ctx, ada.id, "Acme", nil))
	_, token := must2(w.Invite(ctx, ada.id, space.ID, "DAN@example.test", "member"))

	unverified := dan.principal()
	unverified.EmailVerified = false
	if _, err := w.Accept(ctx, token, unverified); !errors.Is(err, organizations.ErrUnverified) {
		t.Fatalf("unverified: %v", err)
	}
	if _, err := w.Accept(ctx, token, eve.principal()); !errors.Is(err, organizations.ErrInvitation) {
		t.Fatalf("other address: %v", err)
	}
	if _, err := w.Accept(ctx, altered(token), dan.principal()); !errors.Is(err, organizations.ErrInvitation) {
		t.Fatalf("altered token: %v", err)
	}
	member := must(w.Accept(ctx, token, dan.principal()))
	if member.Role != "member" || member.UserID != dan.id {
		t.Fatalf("joined %+v", member)
	}
	if _, err := w.Accept(ctx, token, dan.principal()); !errors.Is(err, organizations.ErrInvitation) {
		t.Fatalf("second use: %v", err)
	}
}

func TestResendingOrRevokingEndsTheEarlierLink(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	w := organizations.From(ctx)
	ada, dan := user(t, client, "ada"), user(t, client, "dan")
	space := must(w.Create(ctx, ada.id, "Acme", nil))

	_, first := must2(w.Invite(ctx, ada.id, space.ID, dan.email, "member"))
	second, latest := must2(w.Invite(ctx, ada.id, space.ID, dan.email, "member"))
	if _, err := w.Accept(ctx, first, dan.principal()); !errors.Is(err, organizations.ErrInvitation) {
		t.Fatalf("replaced link: %v", err)
	}
	if err := w.Revoke(ctx, ada.id, second.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Accept(ctx, latest, dan.principal()); !errors.Is(err, organizations.ErrInvitation) {
		t.Fatalf("revoked link: %v", err)
	}
	if pending := must(w.Invitations(ctx, ada.id, space.ID)); len(pending) != 0 {
		t.Fatalf("pending %+v", pending)
	}
}

func TestInvitationsExpire(t *testing.T) {
	client := newApp(t).Freeze()
	ctx := client.Context()
	w := organizations.From(ctx)
	ada, dan := user(t, client, "ada"), user(t, client, "dan")
	space := must(w.Create(ctx, ada.id, "Acme", nil))
	_, token := must2(w.Invite(ctx, ada.id, space.ID, dan.email, "member"))

	client.Travel(7 * 24 * time.Hour)
	if _, err := w.Accept(ctx, token, dan.principal()); !errors.Is(err, organizations.ErrInvitation) {
		t.Fatalf("expired: %v", err)
	}
}

func TestAcceptingKeepsAnExistingMembersRole(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	w := organizations.From(ctx)
	space, ada, bob, _ := team(t, client)
	_, token := must2(w.Invite(ctx, ada.id, space.ID, bob.email, "member"))

	member := must(w.Accept(ctx, token, bob.principal()))
	if member.Role != "admin" {
		t.Fatalf("role became %q", member.Role)
	}
}

func TestRolesLimitWhoChangesWhom(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	w := organizations.From(ctx)
	space, ada, bob, cy := team(t, client)
	other := user(t, client, "bob2")
	_, token := must2(w.Invite(ctx, ada.id, space.ID, other.email, "admin"))
	must(w.Accept(ctx, token, other.principal()))

	for name, err := range map[string]error{
		"member invites":        second(w.Invite(ctx, cy.id, space.ID, "x@example.test", "member")),
		"invite as owner":       second(w.Invite(ctx, ada.id, space.ID, "x@example.test", "owner")),
		"admin changes admin":   w.SetRole(ctx, bob.id, space.ID, other.id, "member"),
		"member changes member": w.SetRole(ctx, cy.id, space.ID, cy.id, "admin"),
		"make another owner":    w.SetRole(ctx, ada.id, space.ID, bob.id, "owner"),
		"demote the owner":      w.SetRole(ctx, bob.id, space.ID, ada.id, "member"),
		"remove the owner":      w.Remove(ctx, bob.id, space.ID, ada.id),
		"owner leaves":          w.Remove(ctx, ada.id, space.ID, ada.id),
		"admin removes admin":   w.Remove(ctx, bob.id, space.ID, other.id),
		"member removes member": w.Remove(ctx, cy.id, space.ID, other.id),
		"non-owner transfers":   w.Transfer(ctx, bob.id, space.ID, cy.id),
		"non-owner deletes":     w.Delete(ctx, bob.id, space.ID),
		"member renames":        w.Rename(ctx, cy.id, space.ID, "Mine"),
	} {
		want := map[string]error{
			"invite as owner": organizations.ErrOwner, "make another owner": organizations.ErrOwner,
			"demote the owner": organizations.ErrOwner, "remove the owner": organizations.ErrOwner,
			"owner leaves": organizations.ErrOwner,
		}[name]
		if want == nil {
			want = organizations.ErrForbidden
		}
		if !errors.Is(err, want) {
			t.Errorf("%s: got %v, want %v", name, err, want)
		}
	}

	if err := w.SetRole(ctx, bob.id, space.ID, cy.id, "admin"); err != nil {
		t.Fatalf("admin promotes member to admin: %v", err)
	}
	if err := w.Remove(ctx, cy.id, space.ID, cy.id); err != nil {
		t.Fatalf("member leaves: %v", err)
	}
	if err := w.Rename(ctx, bob.id, space.ID, "Acme Inc"); err != nil {
		t.Fatalf("admin renames: %v", err)
	}
}

func TestTransferMovesTheOwnerRole(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	w := organizations.From(ctx)
	space, ada, bob, _ := team(t, client)

	if err := w.Transfer(ctx, ada.id, space.ID, bob.id); err != nil {
		t.Fatal(err)
	}
	if role := must(w.Role(ctx, space.ID, bob.id)); role != "owner" {
		t.Fatalf("new owner role %q", role)
	}
	if role := must(w.Role(ctx, space.ID, ada.id)); role != "admin" {
		t.Fatalf("previous owner role %q", role)
	}
	if err := w.Remove(ctx, ada.id, space.ID, ada.id); err != nil {
		t.Fatalf("previous owner leaves: %v", err)
	}
}

func TestTheOwnerDeletesTheOrganization(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	w := organizations.From(ctx)
	space, ada, bob, _ := team(t, client)

	if err := w.Delete(ctx, ada.id, space.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Get(ctx, bob.id, space.ID); !errors.Is(err, organizations.ErrNotFound) {
		t.Fatalf("deleted organization: %v", err)
	}
	client.AssertDatabaseCount("organization_members", 0)
}

func second[A, B any](_ A, _ B, err error) error { return err }

func altered(token string) string {
	last := "a"
	if token[len(token)-1] == 'a' {
		last = "b"
	}

	return token[:len(token)-1] + last
}
