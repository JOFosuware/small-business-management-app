package middleware

import (
	"encoding/gob"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/alexedwards/scs/v2"
	"github.com/jofosuware/small-business-management-app/internal/config"
	"github.com/jofosuware/small-business-management-app/internal/helpers"
	"github.com/jofosuware/small-business-management-app/internal/models"
	"github.com/justinas/nosurf"
)

func init() {
	gob.Register(models.User{})
}

func TestNoSurfUsesTemplateTokenField(t *testing.T) {
	App.InProduction = false
	getResponse := httptest.NewRecorder()
	var token string
	protected := NoSurf(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			token = nosurf.Token(r)
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	protected.ServeHTTP(getResponse, httptest.NewRequest(http.MethodGet, "/", nil))
	if token == "" {
		t.Fatal("GET did not provide a CSRF token")
	}

	values := url.Values{"csrf_token": {token}}
	postRequest := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(values.Encode()))
	postRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, cookie := range getResponse.Result().Cookies() {
		postRequest.AddCookie(cookie)
	}
	postResponse := httptest.NewRecorder()
	protected.ServeHTTP(postResponse, postRequest)

	if postResponse.Code != http.StatusNoContent {
		t.Fatalf("POST with template csrf_token returned %d, want %d", postResponse.Code, http.StatusNoContent)
	}
}

func TestNoSurfRejectsPostWithoutToken(t *testing.T) {
	App.InProduction = false
	protected := NoSurf(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	response := httptest.NewRecorder()
	protected.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/", nil))

	if response.Code != http.StatusBadRequest {
		t.Fatalf("POST without token returned %d, want %d", response.Code, http.StatusBadRequest)
	}
}

func TestAuthRedirectsUnauthenticatedRequest(t *testing.T) {
	session := scs.New()
	Session = session
	helpers.NewHandlers(&config.AppConfig{Session: session})

	called := false
	handler := session.LoadAndSave(Auth(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		called = true
	})))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/admin", nil))

	if called {
		t.Fatal("protected handler ran without authentication")
	}
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/" {
		t.Fatalf("unauthenticated response = %d, location %q", response.Code, response.Header().Get("Location"))
	}
}

func TestAuthRequiresPasswordResetBeforeProtectedRoutes(t *testing.T) {
	tests := []struct {
		name        string
		method      string
		path        string
		wantAllowed bool
	}{
		{name: "dashboard", method: http.MethodGet, path: "/admin/dashboard"},
		{name: "API", method: http.MethodGet, path: "/api/list-customers/1"},
		{name: "reset post", method: http.MethodPost, path: "/admin/resetPassword", wantAllowed: true},
		{name: "reset get", method: http.MethodGet, path: "/admin/resetPassword"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			session := scs.New()
			Session = session
			helpers.NewHandlers(&config.AppConfig{Session: session})

			called := false
			protected := Auth(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				called = true
			}))
			handler := session.LoadAndSave(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				session.Put(r.Context(), "user_id", 1)
				session.Put(r.Context(), "user", models.User{
					ID: 1, Password: "old-password-hash", PasswordResetRequired: true,
				})
				protected.ServeHTTP(w, r)
				user, _ := session.Get(r.Context(), "user").(models.User)
				if user.Password != "" {
					t.Error("password hash remained in the session")
				}
			}))
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(test.method, test.path, nil))

			if called != test.wantAllowed {
				t.Fatalf("protected handler called = %t, want %t", called, test.wantAllowed)
			}
			if test.wantAllowed && response.Code != http.StatusOK {
				t.Fatalf("allowed reset response = %d, want %d", response.Code, http.StatusOK)
			}
			if !test.wantAllowed &&
				(response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/") {
				t.Fatalf("blocked response = %d, location %q; want redirect to login", response.Code, response.Header().Get("Location"))
			}
		})
	}
}

func TestSuperuserRequiresSuperuserRole(t *testing.T) {
	for _, test := range []struct {
		name string
		user models.User
	}{
		{name: "missing user"},
		{name: "regular user", user: models.User{AccessLevel: "user"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			session := scs.New()
			Session = session
			called := false
			protected := Superuser(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				called = true
			}))
			handler := session.LoadAndSave(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if test.user.AccessLevel != "" {
					session.Put(r.Context(), "user", test.user)
				}
				protected.ServeHTTP(w, r)
			}))
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/admin/users", nil))

			if called {
				t.Fatal("protected handler ran for a non-superuser")
			}
			if response.Code != http.StatusSeeOther {
				t.Fatalf("status = %d, want redirect", response.Code)
			}
		})
	}
}

func TestSuperuserAllowsSuperuser(t *testing.T) {
	session := scs.New()
	Session = session
	called := false
	protected := Superuser(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))
	handler := session.LoadAndSave(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session.Put(r.Context(), "user", models.User{AccessLevel: "superuser"})
		protected.ServeHTTP(w, r)
	}))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/admin/users", nil))

	if !called || response.Code != http.StatusNoContent {
		t.Fatalf("superuser request status = %d, handler called = %t", response.Code, called)
	}
}
