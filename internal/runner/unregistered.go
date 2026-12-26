package runner

import (
	"github.com/leg100/otf/internal/authz"
	"github.com/leg100/otf/internal/resource"
)

// unregistered describes a runner that is not yet registered.
type unregistered struct {
	// unregistered is a subject only for the purposes of satisfying the
	// token-handling middleware which doesn't call any of the interface
	// methods.
	authz.Subject

	// pool is non-nil if the runner is an agent.
	pool *Pool
}

// CanAccess always returns false because the only thing an unregistered runner
// can do is register, which does not require authorization.
func (*unregistered) CanAccess(resource.Action, resource.Kind, authz.Request) bool {
	return false
}

func (*unregistered) String() string { return "unregistered-runner" }
