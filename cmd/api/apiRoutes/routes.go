package apiRoutes

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi"
	apihandler "github.com/jofosuware/small-business-management-app/cmd/api/apiHandler"
)

func Routes(token string) (http.Handler, error) {
	if len(token) < 32 {
		return nil, errors.New("API_TOKEN must be at least 32 characters")
	}

	mux := chi.NewRouter()
	mux.Route("/api", func(mux chi.Router) {
		mux.Use(bearerTokenAuth(token))
		Register(mux)
	})
	return mux, nil
}

func Register(mux chi.Router) {
	mux.Post("/customer-debt/{id}", apihandler.Repo.CustomerDebt)
	mux.Get("/owing-today", apihandler.Repo.CustomerOwingToday)
	mux.Get("/list-products/{page}", apihandler.Repo.ListProductByPage)
	mux.Get("/list-customers/{page}", apihandler.Repo.ListCustomersByPage)
	mux.Get("/list-payments/{page}", apihandler.Repo.ListPaymentsByPage)
	mux.Get("/list-purchases/{page}", apihandler.Repo.ListPurchasesByPage)
}

func bearerTokenAuth(token string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := r.Header.Get("Authorization")
			const prefix = "Bearer "
			provided := ""
			if strings.HasPrefix(header, prefix) {
				provided = strings.TrimPrefix(header, prefix)
			}
			if len(provided) != len(token) || subtle.ConstantTimeCompare([]byte(provided), []byte(token)) != 1 {
				w.Header().Set("WWW-Authenticate", "Bearer")
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
