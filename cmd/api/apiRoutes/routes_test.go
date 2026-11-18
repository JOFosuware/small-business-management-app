package apiRoutes

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRoutesRequireStrongToken(t *testing.T) {
	if _, err := Routes("too-short"); err == nil {
		t.Fatal("expected API_TOKEN validation error")
	}
}

func TestStandaloneAPIRoutesRequireBearerToken(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef"
	handler, err := Routes(token)
	if err != nil {
		t.Fatal(err)
	}

	for _, authorization := range []string{"", "Bearer wrong"} {
		request := httptest.NewRequest(http.MethodGet, "/api/list-products/1", nil)
		request.Header.Set("Authorization", authorization)
		response := httptest.NewRecorder()

		handler.ServeHTTP(response, request)
		if response.Code != http.StatusUnauthorized {
			t.Errorf("authorization %q: got status %d, want %d", authorization, response.Code, http.StatusUnauthorized)
		}
	}
}

func TestBearerTokenAuthAcceptsConfiguredToken(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef"
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler := bearerTokenAuth(token)(next)
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("got status %d, want %d", response.Code, http.StatusNoContent)
	}
}
