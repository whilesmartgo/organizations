package organizations

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
)

// Organization is a space whose members share the application's records.
type Organization struct {
	ID        string    `json:"id" db:",ulid"`
	OwnerType string    `json:"owner_type"`
	OwnerID   string    `json:"owner_id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Owner returns who the organization belongs to.
func (w Organization) Owner() Owner { return Owner{Type: w.OwnerType, ID: w.OwnerID} }

// Member is a user's place in an organization.
type Member struct {
	ID             int64     `json:"-"`
	OrganizationID string    `json:"organization_id"`
	UserID         string    `json:"user_id"`
	Role           string    `json:"role"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// TableName names the members table.
func (Member) TableName() string { return "organization_members" }

// Created is dispatched after an organization is created.
type Created struct{ Organization Organization }

// Joined is dispatched after a user becomes a member.
type Joined struct{ Member Member }

// Left is dispatched after a member leaves or is removed.
type Left struct{ Member Member }

// Transferred is dispatched after the owner role moves to another member.
type Transferred struct {
	OrganizationID string
	PreviousUserID string
	UserID         string
}

// Create makes an organization whose owner role actor holds. A nil owner makes
// actor the owner record; another owner needs Config.AuthorizeOwner to
// allow it.
func (w *Organizations) Create(ctx context.Context, actor, name string, owner *Owner) (Organization, error) {
	name = strings.TrimSpace(name)
	if actor == "" || name == "" || len(name) > 255 {
		return Organization{}, ErrInput
	}
	self := Owner{Type: w.cfg.UserOwnerType, ID: actor}
	if owner == nil {
		owner = &self
	}
	if owner.Type == "" || owner.ID == "" || len(owner.Type) > 64 || len(owner.ID) > 128 {
		return Organization{}, ErrInput
	}
	var created Organization
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if *owner != self {
			if w.cfg.AuthorizeOwner == nil {
				return ErrForbidden
			}
			if err := w.cfg.AuthorizeOwner(ctx, actor, *owner); err != nil {
				return err
			}
		}
		created = Organization{OwnerType: owner.Type, OwnerID: owner.ID, Name: name}
		if err := model.Create(ctx, &created); err != nil {
			return err
		}
		member := Member{OrganizationID: created.ID, UserID: actor, Role: w.ownerRole()}
		if err := model.Create(ctx, &member); err != nil {
			return err
		}
		if err := event.Dispatch(ctx, Created{Organization: created}); err != nil {
			return err
		}

		return event.Dispatch(ctx, Joined{Member: member})
	})

	return created, err
}

// Get returns organization id when user is a member of it.
func (w *Organizations) Get(ctx context.Context, user, id string) (Organization, error) {
	if _, err := w.Role(ctx, id, user); err != nil {
		return Organization{}, err
	}
	found, err := model.Find[Organization](ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Organization{}, ErrNotFound
	}

	return found, err
}

// ForUser returns the organizations user is a member of, oldest first.
func (w *Organizations) ForUser(ctx context.Context, user string) ([]Organization, error) {
	ids, err := db.Table("organization_members").Where("user_id", "=", user).Pluck[string](ctx, "organization_id")
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return []Organization{}, nil
	}

	return model.Query[Organization]().WhereIn("id", ids).OrderBy("created_at").OrderBy("id").Get(ctx)
}

// Role returns user's role in organization id, or ErrNotFound when they aren't
// a member.
func (w *Organizations) Role(ctx context.Context, id, user string) (string, error) {
	member, err := w.member(ctx, id, user, false)
	if errors.Is(err, ErrMember) {
		return "", ErrNotFound
	}

	return member.Role, err
}

// Members returns organization id's members when actor is one of them.
func (w *Organizations) Members(ctx context.Context, actor, id string) ([]Member, error) {
	if _, err := w.Role(ctx, id, actor); err != nil {
		return nil, err
	}

	return model.Query[Member]().Where("organization_id", "=", id).OrderBy("id").Get(ctx)
}

// Rename changes organization id's name. Managers may rename.
func (w *Organizations) Rename(ctx context.Context, actor, id, name string) error {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 255 {
		return ErrInput
	}
	if err := w.requireManager(ctx, id, actor); err != nil {
		return err
	}
	_, err := model.Query[Organization]().Where("id", "=", id).Update(ctx, map[string]any{"name": name, "updated_at": date.Now(ctx)})

	return err
}

// Delete removes organization id with its members and invitations. Only the
// owner may delete.
func (w *Organizations) Delete(ctx context.Context, actor, id string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		member, err := w.member(ctx, id, actor, true)
		if errors.Is(err, ErrMember) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if member.Role != w.ownerRole() {
			return ErrForbidden
		}
		for _, table := range []string{"organization_invitations", "organization_members"} {
			if _, err := db.Table(table).Where("organization_id", "=", id).Delete(ctx); err != nil {
				return err
			}
		}
		_, err = db.Table("organizations").Where("id", "=", id).Delete(ctx)

		return err
	})
}

// SetRole gives user another role in organization id. Managers may change
// members whose role is below their own, to a role no higher than their
// own. The owner role moves only with Transfer.
func (w *Organizations) SetRole(ctx context.Context, actor, id, user, role string) error {
	if !slices.Contains(w.cfg.Roles, role) {
		return ErrInput
	}
	if role == w.ownerRole() {
		return ErrOwner
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		acting, target, err := w.pair(ctx, id, actor, user)
		if err != nil {
			return err
		}
		if target.Role == w.ownerRole() {
			return ErrOwner
		}
		if !w.manages(acting.Role) || !w.above(acting.Role, target.Role) || w.above(role, acting.Role) {
			return ErrForbidden
		}

		return model.Update(ctx, &target, map[string]any{"role": role})
	})
}

// Remove takes user out of organization id. Members may remove themselves;
// managers may remove members whose role is below their own. The owner
// must transfer ownership before leaving.
func (w *Organizations) Remove(ctx context.Context, actor, id, user string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		acting, target, err := w.pair(ctx, id, actor, user)
		if err != nil {
			return err
		}
		if target.Role == w.ownerRole() {
			return ErrOwner
		}
		if actor != user && (!w.manages(acting.Role) || !w.above(acting.Role, target.Role)) {
			return ErrForbidden
		}
		if err := model.Delete(ctx, &target); err != nil {
			return err
		}

		return event.Dispatch(ctx, Left{Member: target})
	})
}

// Transfer moves the owner role from actor to user, another member, and
// gives actor the next role down.
func (w *Organizations) Transfer(ctx context.Context, actor, id, user string) error {
	if actor == user {
		return ErrInput
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		acting, target, err := w.pair(ctx, id, actor, user)
		if err != nil {
			return err
		}
		if acting.Role != w.ownerRole() {
			return ErrForbidden
		}
		if err := model.Update(ctx, &acting, map[string]any{"role": w.cfg.Roles[1]}); err != nil {
			return err
		}
		if err := model.Update(ctx, &target, map[string]any{"role": w.ownerRole()}); err != nil {
			return err
		}

		return event.Dispatch(ctx, Transferred{OrganizationID: id, PreviousUserID: actor, UserID: user})
	})
}

func (w *Organizations) ownerRole() string { return w.cfg.Roles[0] }

func (w *Organizations) manages(role string) bool { return slices.Contains(w.cfg.Managers, role) }

// above reports whether role a outranks role b.
func (w *Organizations) above(a, b string) bool {
	return slices.Index(w.cfg.Roles, a) < slices.Index(w.cfg.Roles, b)
}

func (w *Organizations) requireManager(ctx context.Context, id, actor string) error {
	role, err := w.Role(ctx, id, actor)
	if err != nil {
		return err
	}
	if !w.manages(role) {
		return ErrForbidden
	}

	return nil
}

func (w *Organizations) member(ctx context.Context, id, user string, lock bool) (Member, error) {
	if id == "" || user == "" {
		return Member{}, ErrMember
	}
	query := model.Query[Member]().Where("organization_id", "=", id).Where("user_id", "=", user)
	if lock {
		query = query.LockForUpdate()
	}
	member, err := query.First(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return Member{}, ErrMember
	}

	return member, err
}

// pair locks the acting member and the member they act on. An actor who
// isn't a member sees ErrNotFound; a target who isn't one, ErrMember.
func (w *Organizations) pair(ctx context.Context, id, actor, user string) (Member, Member, error) {
	acting, err := w.member(ctx, id, actor, true)
	if errors.Is(err, ErrMember) {
		return Member{}, Member{}, ErrNotFound
	}
	if err != nil {
		return Member{}, Member{}, err
	}
	if actor == user {
		return acting, acting, nil
	}
	target, err := w.member(ctx, id, user, true)

	return acting, target, err
}
