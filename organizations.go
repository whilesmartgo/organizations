// Package organizations gives a Laravel for Go application organizations with
// members, roles and email invitations.
package organizations

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/web"

	"github.com/whilesmartgo/organizations/migrations"
)

// Owner is the record an organization belongs to: a user, or something the application
// defines, such as an account.
type Owner struct {
	Type string
	ID   string
}

// Principal is the signed-in user who accepts or declines an invitation, as
// the application's authentication knows them.
type Principal struct {
	UserID        string
	Email         string
	EmailVerified bool
}

// Config is the package's settings.
type Config struct {
	// Roles lists member roles from most to least powerful. The first is
	// the owner role, which exactly one member holds and only Transfer
	// moves. ORGANIZATIONS_ROLES sets it; the default is owner,admin,member.
	Roles []string
	// Managers are the roles that may invite, change and remove members.
	// ORGANIZATIONS_MANAGERS sets it; the default is owner,admin.
	Managers []string
	// UserKey is the type of the application's user IDs: id, uuid, ulid or
	// string. ORGANIZATIONS_USER_KEY sets it; the default is id.
	UserKey string
	// UserTable is the users table, which member rows reference. Empty
	// leaves out the foreign key. ORGANIZATIONS_USER_TABLE sets it; the
	// default is users.
	UserTable string
	// UserColumn is the users table's primary key. The default is id.
	UserColumn string
	// UserOwnerType is the owner type of organizations a user owns themselves. The default
	// is user.
	UserOwnerType string
	// InvitationTTL is how long an invitation link works.
	// ORGANIZATIONS_INVITATION_TTL sets it; the default is 168h.
	InvitationTTL time.Duration
	// AuthorizeOwner decides whether actor may create an organization for an
	// owner other than themselves. Without it, users can only create
	// organizations they own themselves.
	AuthorizeOwner func(ctx context.Context, actor string, owner Owner) error
	// AuthorizeAcceptance, when set, runs before an invitation is accepted
	// and may refuse it, for example when the organization's plan is full.
	AuthorizeAcceptance func(ctx context.Context, invitation Invitation, principal Principal) error
}

// Organizations is the package. Install it with laravel.Options.Packages.
type Organizations struct {
	configure []func(cfg *Config)
	cfg       Config
}

// New returns the package. Each configure function changes the settings
// read from the environment.
func New(configure ...func(cfg *Config)) *Organizations {
	return &Organizations{configure: configure}
}

// Register installs the package in an application.
func (w *Organizations) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		Roles:         listOr(env.List("ORGANIZATIONS_ROLES"), []string{"owner", "admin", "member"}),
		Managers:      listOr(env.List("ORGANIZATIONS_MANAGERS"), []string{"owner", "admin"}),
		UserKey:       env.String("ORGANIZATIONS_USER_KEY", "id"),
		UserTable:     env.String("ORGANIZATIONS_USER_TABLE", "users"),
		UserColumn:    "id",
		UserOwnerType: "user",
		InvitationTTL: env.Value("ORGANIZATIONS_INVITATION_TTL", 7*24*time.Hour, time.ParseDuration),
	}
	for _, change := range w.configure {
		change(&cfg)
	}
	if err := check(cfg); err != nil {
		return err
	}
	w.cfg = cfg
	app.Services(w)
	app.Migrations(migrations.For(migrations.Users{Key: cfg.UserKey, Table: cfg.UserTable, Column: cfg.UserColumn})...)
	app.Errors(web.Errors{Render: func(_ *web.Request, err error) *web.Response { return Problem(err) }})

	return nil
}

// From returns the Organizations that ctx's application installed.
func From(ctx context.Context) *Organizations {
	return laravel.ServicesOf[*Organizations](ctx)
}

func check(cfg Config) error {
	switch {
	case len(cfg.Roles) < 2:
		return errors.New("organizations: configure at least an owner role and one other role")
	case len(slices.Compact(slices.Sorted(slices.Values(cfg.Roles)))) != len(cfg.Roles):
		return errors.New("organizations: a role is listed twice")
	case !slices.Contains(cfg.Managers, cfg.Roles[0]):
		return fmt.Errorf("organizations: the owner role %q must be a manager", cfg.Roles[0])
	case !slices.Contains([]string{"id", "uuid", "ulid", "string"}, cfg.UserKey):
		return fmt.Errorf("organizations: ORGANIZATIONS_USER_KEY %q must be id, uuid, ulid or string", cfg.UserKey)
	case cfg.InvitationTTL <= 0:
		return errors.New("organizations: ORGANIZATIONS_INVITATION_TTL must be positive")
	case cfg.UserOwnerType == "":
		return errors.New("organizations: the user owner type may not be empty")
	}
	for _, role := range append(slices.Clone(cfg.Roles), cfg.Managers...) {
		if role == "" || len(role) > 32 {
			return fmt.Errorf("organizations: role %q must be 1 to 32 bytes", role)
		}
	}
	for _, manager := range cfg.Managers {
		if !slices.Contains(cfg.Roles, manager) {
			return fmt.Errorf("organizations: manager role %q isn't one of the roles", manager)
		}
	}

	return nil
}

func listOr(values, fallback []string) []string {
	if len(values) == 0 {
		return fallback
	}

	return values
}
