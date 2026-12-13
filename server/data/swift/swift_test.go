package swift

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/ncw/swift"
	"github.com/stretchr/testify/require"
)

// fakeSwift answers v1 auth requests, and container requests with the given status codes
func fakeSwift(t *testing.T, headStatus int, putStatus int) (backend *Backend, puts *int32) {
	puts = new(int32)
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	mux.HandleFunc("/auth", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Storage-Url", server.URL+"/storage")
		w.Header().Set("X-Auth-Token", "token")
	})
	mux.HandleFunc("/storage/plik", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodHead:
			w.Header().Set("X-Container-Bytes-Used", "0")
			w.Header().Set("X-Container-Object-Count", "0")
			w.WriteHeader(headStatus)
		case http.MethodPut:
			atomic.AddInt32(puts, 1)
			w.WriteHeader(putStatus)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})

	config := NewConfig(nil)
	config.UserName = "user"
	config.ApiKey = "key"
	config.AuthUrl = server.URL + "/auth"
	config.AuthVersion = 1
	config.Retries = 1
	return NewBackend(config), puts
}

func TestAuthExistingContainer(t *testing.T) {
	// The provider refuses container creation, but the container is already there
	backend, puts := fakeSwift(t, http.StatusNoContent, http.StatusForbidden)

	require.NoError(t, backend.auth())
	require.NotNil(t, backend.connection)
	require.Zero(t, atomic.LoadInt32(puts), "an existing container must not be created again")
}

func TestAuthMissingContainer(t *testing.T) {
	backend, puts := fakeSwift(t, http.StatusNotFound, http.StatusCreated)

	require.NoError(t, backend.auth())
	require.NotNil(t, backend.connection)
	require.EqualValues(t, 1, atomic.LoadInt32(puts))
}

func TestAuthContainerCreationRefused(t *testing.T) {
	backend, puts := fakeSwift(t, http.StatusNotFound, http.StatusForbidden)

	// Every call must report the error, not only the first one
	for i := 1; i <= 2; i++ {
		require.ErrorIs(t, backend.auth(), swift.Forbidden)
		require.Nil(t, backend.connection)
		require.EqualValues(t, i, atomic.LoadInt32(puts))
	}
}
