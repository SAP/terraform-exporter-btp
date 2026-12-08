package btpcli

import (
	"sync"
)

type v2LoggedInUser struct {
	Username string
	Email    string
	Issuer   string
}

type Session struct {
	GlobalAccountSubdomain string
	SessionId              string
	IdentityProvider       string
	LoggedInUser           *v2LoggedInUser
	// Owned is true when this client created the server session (and so may end it),
	// false when it was borrowed from the btp CLI.
	Owned bool

	sync.Mutex
}
