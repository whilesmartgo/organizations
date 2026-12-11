# Organizations

Run Store.Migrate with the application SQL connection. Create assigns the authenticated user as owner. CreateOwned accepts an owner type and ID. For another owner, the host must configure AuthorizeOwner to check the actor’s authority in the creation transaction.

An organization represents a group. Its owner and its members are separate from the organization itself.

## Tests

Run `make test` with Docker Compose. Each run starts a fresh MySQL 8.4 database and executes this package’s Go tests.
