package middleware

import (
	"net/http"
	"testing"

	"github.com/root-gg/utils"
	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
	"github.com/root-gg/plik/server/context"
)

func TestPaginate(t *testing.T) {
	after := common.NewPagingQuery().WithLimit(1).WithOrder("asc").WithAfterCursor("after")
	before := common.NewPagingQuery().WithLimit(1).WithOrder("asc").WithBeforeCursor("before")

	for _, test := range []struct {
		name     string
		params   string
		header   string
		expected *common.PagingQuery
		err      string
	}{
		{name: "default", expected: common.NewPagingQuery().WithLimit(20)},
		{name: "after", params: "limit=1&order=asc&after=after", expected: after},
		{name: "before", params: "limit=1&order=asc&before=before", expected: before},
		{name: "header", header: utils.Sdump(after), expected: after},
		{name: "invalid header", header: "blah blah blah", err: "invalid paging header"},
		{name: "negative limit", params: "limit=-1", err: "invalid limit"},
		{name: "limit not a number", params: "limit=limit", err: "invalid limit"},
		{name: "invalid order", params: "order=blah", err: "invalid order"},
		{name: "both cursors", params: "before=before&after=after", err: "both before and after cursors set"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := newTestingContext(common.NewConfiguration())
			req, err := http.NewRequest("GET", "/something?"+test.params, nil)
			require.NoError(t, err)
			req.Header.Set("X-Plik-Paging", test.header)

			rr := ctx.NewRecorder(req)
			Paginate(ctx, common.DummyHandler).ServeHTTP(rr, req)
			if test.err != "" {
				context.TestBadRequest(t, rr, test.err)
				return
			}
			context.TestOK(t, rr)
			require.Equal(t, test.expected, ctx.GetPagingQuery())
		})
	}
}
