package auth

import (
	"net/http"

	"github.com/open-cmi/gobase/pkg/ginparam"
)

// Authenticator extracts and verifies user identity from an HTTP request.
// Returning (nil, nil) indicates the request does not carry credentials for this authenticator.
type Authenticator interface {
	Authenticate(r *http.Request) (*ginparam.UserInfo, error)
}
