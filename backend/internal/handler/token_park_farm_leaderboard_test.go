//go:build unit

package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestFarmLeaderboardRejectsUnauthenticatedAndUnknownBoard(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, authenticated := range []bool{false, true} {
		router := gin.New()
		if authenticated {
			router.Use(func(c *gin.Context) { c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 123}) })
		}
		router.GET("/farm/leaderboard", NewTokenParkHandler(nil).FarmLeaderboard)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/farm/leaderboard?board=unknown", nil))
		want := http.StatusUnauthorized
		if authenticated {
			want = http.StatusBadRequest
		}
		require.Equal(t, want, response.Code)
	}
}

func TestTokenParkProfileRejectsUnauthenticated(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		router := gin.New()
		handler := NewTokenParkHandler(nil)
		router.GET("/profile", handler.GetProfile)
		router.PUT("/profile", handler.SaveProfile)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(method, "/profile", nil))
		require.Equal(t, http.StatusUnauthorized, response.Code)
	}
}
