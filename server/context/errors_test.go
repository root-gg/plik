package context

import (
	"bytes"
	"errors"
	"net/http"
	"testing"

	"github.com/root-gg/logger"
	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
)

func TestInternalServerErrorIsLogged(t *testing.T) {
	ctx := &Context{}
	ctx.SetConfig(common.NewConfiguration())
	output := &bytes.Buffer{}
	ctx.SetLogger(logger.NewLogger().SetOutput(output))

	req, err := http.NewRequest("GET", "", nil)
	require.NoError(t, err)

	rr := ctx.NewRecorder(req)
	ctx.InternalServerError("unable to save user", errors.New("disk full"))
	require.Equal(t, "internal server error\n", rr.Body.String(), "users must not get the details")
	require.Contains(t, output.String(), "unable to save user -- disk full -- 500")

	ctx.InternalServerError("missing login", nil)
	require.Contains(t, output.String(), "missing login -- 500")
}
