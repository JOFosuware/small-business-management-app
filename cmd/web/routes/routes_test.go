package routes

import (
	"encoding/gob"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alexedwards/scs/v2"
	"github.com/jofosuware/small-business-management-app/cmd/web/middleware"
	"github.com/jofosuware/small-business-management-app/internal/config"
	"github.com/jofosuware/small-business-management-app/internal/helpers"
	"github.com/jofosuware/small-business-management-app/internal/models"
)

func init() {
	gob.Register(models.User{})
}

func setupRouteTest(t *testing.T) (*scs.SessionManager, http.Handler) {
	t.Helper()
	session := scs.New()
	middleware.Session = session
	middleware.App = config.AppConfig{InProduction: false}
	helpers.NewHandlers(&config.AppConfig{Session: session})
	return session, Routes(&config.AppConfig{Session: session})
}

func TestProtectedRoutesRequireAuthentication(t *testing.T) {
	_, handler := setupRouteTest(t)
	for _, path := range []string{"/admin/dashboard", "/api/list-customers/1"} {
		t.Run(path, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
			if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/" {
				t.Fatalf("status = %d, location = %q; want redirect to login", response.Code, response.Header().Get("Location"))
			}
		})
	}
}

func TestSuperuserRoutesRejectRegularUsers(t *testing.T) {
	session, handler := setupRouteTest(t)
	seed := session.LoadAndSave(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session.Put(r.Context(), "user_id", 5)
		session.Put(r.Context(), "user", models.User{ID: 5, AccessLevel: "user"})
		w.WriteHeader(http.StatusNoContent)
	}))
	seedResponse := httptest.NewRecorder()
	seed.ServeHTTP(seedResponse, httptest.NewRequest(http.MethodGet, "/seed", nil))

	request := httptest.NewRequest(http.MethodGet, "/admin/signup", nil)
	for _, cookie := range seedResponse.Result().Cookies() {
		request.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/admin/dashboard" {
		t.Fatalf("status = %d, location = %q; want superuser redirect", response.Code, response.Header().Get("Location"))
	}
}

func TestProtectedPostRequiresCSRFToken(t *testing.T) {
	_, handler := setupRouteTest(t)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/admin/pay", nil))

	if response.Code != http.StatusBadRequest {
		t.Fatalf("POST without CSRF token returned %d, want %d", response.Code, http.StatusBadRequest)
	}
}
