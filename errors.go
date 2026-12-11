package organizations

import (
	"errors"
	"net/http"

	"github.com/whilesmartgo/apicontract"
	"go.laravel.com/web"
)

// Error is an organization failure with an HTTP status and a stable problem
// code.
type Error struct {
	status int
	code   string
	text   string
}

func (e *Error) Error() string { return e.text }

// StatusCode is the HTTP status the error answers with.
func (e *Error) StatusCode() int { return e.status }

// Code is the stable problem code.
func (e *Error) Code() string { return e.code }

var (
	// ErrNotFound is an organization the actor isn't a member of, or one that
	// doesn't exist. The two look the same so outsiders learn nothing.
	ErrNotFound = &Error{http.StatusNotFound, "organization_not_found", "No organization with that ID is visible to you."}
	// ErrForbidden is an action the actor's role doesn't allow.
	ErrForbidden = &Error{http.StatusForbidden, "organization_forbidden", "Your role in this organization does not allow this."}
	// ErrOwner is a change that would leave the organization without exactly
	// one owner, such as removing or demoting the owner. Use Transfer.
	ErrOwner = &Error{http.StatusConflict, "organization_owner_required", "An organization keeps exactly one owner; transfer ownership first."}
	// ErrMember is a change to someone who isn't a member.
	ErrMember = &Error{http.StatusNotFound, "organization_member_not_found", "That user is not a member of this organization."}
	// ErrInvitation is an invitation that is unknown, expired, used,
	// revoked or meant for another email address.
	ErrInvitation = &Error{http.StatusNotFound, "invitation_invalid", "The invitation is invalid, expired or meant for another address."}
	// ErrUnverified is an acceptance from a user whose email isn't verified.
	ErrUnverified = &Error{http.StatusForbidden, "email_unverified", "Verify your email address before accepting an invitation."}
	// ErrInput is an empty name, an unknown role or an invalid email.
	ErrInput = &Error{http.StatusUnprocessableEntity, "invalid_organization_input", "The name, role or email address is not valid."}
)

// Problem returns err as an RFC 9457 problem response when it is a
// organization error, and nil otherwise.
func Problem(err error) *web.Response {
	var e *Error
	if !errors.As(err, &e) {
		return nil
	}

	return web.JSON(apicontract.NewProblem(e.status, e.code, e.text)).
		WithStatus(e.status).
		WithHeader("Content-Type", apicontract.ProblemContentType)
}
