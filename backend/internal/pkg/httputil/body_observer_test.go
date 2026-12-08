package httputil

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRequestBodyObserverDecodedAndPreread(t *testing.T) {
	for _, mode := range []string{"plain", "gzip", "preread", "lenient"} {
		t.Run(mode, func(t *testing.T) {
			raw := []byte("{\"input\":\"original\"}")
			var input io.Reader = bytes.NewReader(raw)
			if mode == "gzip" {
				var compressed bytes.Buffer
				w := gzip.NewWriter(&compressed)
				_, err := w.Write(raw)
				require.NoError(t, err)
				require.NoError(t, w.Close())
				input = &compressed
			}
			req := httptest.NewRequest(http.MethodPost, "/v1/messages", input)
			if mode == "gzip" {
				req.Header.Set("Content-Encoding", "gzip")
			}
			if mode == "preread" {
				req.Body = NewPrereadBody(raw)
			}
			var observed []byte
			req = req.WithContext(WithRequestBodyObserver(req.Context(), func(body []byte) { observed = body }))
			var got []byte
			var err error
			if mode == "lenient" {
				got, err = ReadLenientJSONRequestBodyWithPrealloc(req, 4096)
			} else {
				got, err = ReadRequestBodyWithPrealloc(req)
			}
			require.NoError(t, err)
			require.Equal(t, raw, got)
			require.Equal(t, raw, observed)
		})
	}
}
func TestRequestBodyObserverDoesNotObserveFailedRead(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader("private-partial"))
	called := false
	req = req.WithContext(WithRequestBodyObserver(ctx, func([]byte) { called = true }))
	_, err := ReadRequestBodyWithPrealloc(req)
	require.ErrorIs(t, err, context.Canceled)
	require.False(t, called)
}
