//go:build unit

package web

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestIsFingerprintedEmbeddedAssetPath(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		path string
		want bool
	}{
		{name: "fingerprinted_js", path: "assets/index-AbCd1234.js", want: true},
		{name: "fingerprinted_css", path: "assets/app-a1B2c3D4.css", want: true},
		{name: "portrait_poster", path: "assets/gpt-wangshu-poster-B8YUmKoL.webp", want: true},
		{name: "unhashed_video", path: "assets/claude-rite.mp4", want: false},
		{name: "fingerprinted_url_safe_hash", path: "assets/app-aB1-2_Cd.css", want: true},
		{name: "nested_fingerprinted_asset", path: "assets/vendor/chunk-AbCd1234.js", want: true},
		{name: "leading_slash_fingerprinted_asset", path: "/assets/index-AbCd1234.js", want: true},
		{name: "unhashed_asset", path: "assets/index.js", want: false},
		{name: "short_suffix", path: "assets/index-abc123.js", want: false},
		{name: "logo", path: "logo.png", want: false},
		{name: "favicon", path: "favicon.ico", want: false},
		{name: "fingerprint_outside_assets", path: "downloads/index-AbCd1234.js", want: false},
		{name: "index_html", path: "index.html", want: false},
		{name: "spa_route", path: "dashboard", want: false},
		{name: "assets_prefix_only", path: "assets", want: false},
		{name: "similar_name", path: "assets-backup/x.js", want: false},
		{name: "empty", path: "", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, isFingerprintedEmbeddedAssetPath(tc.path))
		})
	}
}

func TestApplyStaticAssetCacheHeaders(t *testing.T) {
	t.Parallel()

	t.Run("sets_immutable_cache_for_fingerprinted_asset", func(t *testing.T) {
		t.Parallel()
		header := make(http.Header)
		applyStaticAssetCacheHeaders(header, "assets/index-AbCd1234.js")
		assert.Equal(t, staticAssetsCacheControl, header.Get("Cache-Control"))
	})

	for _, path := range []string{"assets/index.js", "logo.png", "favicon.ico", "index.html", "assets/portrait.mp4"} {
		path := path
		t.Run("skips_"+path, func(t *testing.T) {
			t.Parallel()
			header := make(http.Header)
			applyStaticAssetCacheHeaders(header, path)
			assert.Empty(t, header.Get("Cache-Control"))
			assert.Empty(t, header.Get("ETag"))
		})
	}

	t.Run("nil_header_is_noop", func(t *testing.T) {
		t.Parallel()
		assert.NotPanics(t, func() {
			applyStaticAssetCacheHeaders(nil, "assets/index-AbCd1234.js")
		})
	})
}

func TestEmbeddedVideoRangeCache(t *testing.T) {
	t.Parallel()
	const file = "assets/gpt-rite-BtXVgGz_.mp4"
	serve := func(ifRange string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/"+file, nil)
		req.Header.Set("Range", "bytes=3-")
		if ifRange != "" {
			req.Header.Set("If-Range", ifRange)
		}
		w := httptest.NewRecorder()
		applyStaticAssetCacheHeaders(w.Header(), file)
		http.ServeContent(w, req, file, time.Time{}, bytes.NewReader([]byte("abcdef")))
		return w
	}
	first := serve("")
	assert.Equal(t, http.StatusPartialContent, first.Code)
	assert.Equal(t, staticAssetsCacheControl, first.Header().Get("Cache-Control"))
	assert.Equal(t, `"BtXVgGz_"`, first.Header().Get("ETag"))
	resume := serve(first.Header().Get("ETag"))
	assert.Equal(t, http.StatusPartialContent, resume.Code)
	assert.Equal(t, "bytes 3-5/6", resume.Header().Get("Content-Range"))
	assert.Equal(t, "def", resume.Body.String())
	stale := serve(`"old-hash"`)
	assert.Equal(t, http.StatusOK, stale.Code)
	assert.Equal(t, "abcdef", stale.Body.String())
}
