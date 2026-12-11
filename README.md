# Organizations

Organizations with members, roles and email invitations for a [Laravel for Go](https://laravel.com/go/docs) application. An organization can own other records, such as [workspaces](https://github.com/whilesmartgo/workspaces).

Works on PostgreSQL, MySQL, MariaDB and SQLite.

## Install

```shell
go get github.com/whilesmartgo/organizations
```

List `organizations.New()` in `Packages` in `bootstrap/app.go`. It adds its migrations to `migrate`.

## Settings

| Variable | Default | Meaning |
| --- | --- | --- |
| `ORGANIZATIONS_ROLES` | `owner,admin,member` | Roles from most to least powerful. The first is the owner role. |
| `ORGANIZATIONS_MANAGERS` | `owner,admin` | Roles that may invite, change and remove members |
| `ORGANIZATIONS_USER_KEY` | `id` | The type of your users' primary key: `id`, `uuid`, `ulid` or `string` |
| `ORGANIZATIONS_USER_TABLE` | `users` | The users table that members reference. Empty leaves out the foreign key. |
| `ORGANIZATIONS_INVITATION_TTL` | `168h` | How long an invitation link works |

The migrations read the user settings when they first run, so set them before migrating. Changing them later needs a migration of your own.

`Config.AuthorizeOwner` decides whether a user may create an organization that belongs to something other than themselves, such as an account of your application. Without it, users can only create organizations they own themselves. `Config.AuthorizeAcceptance` may refuse an invitation, for example when a plan's seats are full.

## Ownership and roles

An organization belongs to an owner record: by default the user who created it, or a record of your application. Separately, exactly one member holds the owner role.

- The owner role moves only with `Transfer`, which gives the previous owner the next role down.
- The owner can't leave, be removed or be demoted until they transfer.
- Managers change and remove members whose role is below their own, and grant roles no higher than their own.
- Any member may leave.
- Only the owner deletes the organization.

Someone who isn't a member gets `ErrNotFound` for an organization, the same as for one that doesn't exist.

## Invitations

```go
invitation, token, err := organizations.From(r).Invite(r, actor, organizationID, "dan@example.com", "member")
```

Put `token` in the link you email, or listen for the `organizations.Invited` event, which carries it. Only a digest of the token is stored. Inviting an address again replaces its pending invitation, so only the newest link works.

To accept, pass the signed-in user as your authentication knows them:

```go
member, err := w.Accept(r, token, organizations.Principal{UserID: id, Email: email, EmailVerified: verified})
```

The email must be verified and match the invitation. Each invitation works once. Someone who is already a member keeps their role. `Peek` shows which organization a token is for before the user signs in, and `Decline` and `Revoke` end an invitation.

## Events

`Created`, `Joined`, `Left`, `Transferred` and `Invited` are dispatched inside the change's transaction.

## Errors

Handlers may return the errors with `web.Fail`. They answer with [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457) problem details whose `code` is stable: `organization_not_found`, `organization_forbidden`, `organization_owner_required`, `organization_member_not_found`, `invitation_invalid`, `email_unverified` and `invalid_organization_input`.

## Tests

`go test ./...` runs on SQLite in memory. `make test` runs the suite on SQLite, PostgreSQL 17 and MySQL 8.4 in Docker.
