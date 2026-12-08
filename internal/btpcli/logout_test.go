package btpcli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newLogoutTestClient(t *testing.T, status int, session *Session) (*v2Client, *int) {
	t.Helper()
	calls := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		assert.Equal(t, "/logout/"+cliTargetProtocolVersion, r.URL.Path)
		assert.Equal(t, "sid", r.Header.Get(HeaderCLISessionId))
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	require.NoError(t, err)
	c := NewV2ClientWithHttpClient(srv.Client(), u)
	c.session = session
	return c, &calls
}

func TestLogout(t *testing.T) {
	ctx := context.Background()

	c, calls := newLogoutTestClient(t, http.StatusOK, &Session{SessionId: "sid", Owned: true})
	require.NoError(t, c.Logout(ctx))
	assert.Equal(t, 1, *calls)
	assert.Nil(t, c.session)

	// borrowed btp CLI session: must not be touched
	c, calls = newLogoutTestClient(t, http.StatusOK, &Session{SessionId: "sid"})
	require.NoError(t, c.Logout(ctx))
	assert.Equal(t, 0, *calls)
	assert.NotNil(t, c.session)

	// 401 = server already forgot the session
	c, _ = newLogoutTestClient(t, http.StatusUnauthorized, &Session{SessionId: "sid", Owned: true})
	require.NoError(t, c.Logout(ctx))

	c, _ = newLogoutTestClient(t, http.StatusInternalServerError, &Session{SessionId: "sid", Owned: true})
	require.Error(t, c.Logout(ctx))
}
