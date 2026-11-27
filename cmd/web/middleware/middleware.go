package middleware

import (
	"net/http"

	"github.com/alexedwards/scs/v2"
	"github.com/jofosuware/small-business-management-app/internal/config"
	"github.com/jofosuware/small-business-management-app/internal/helpers"
	"github.com/jofosuware/small-business-management-app/internal/models"
	"github.com/justinas/nosurf"
)

var App config.AppConfig
var Session *scs.SessionManager

// NoSurf adds CSRF protection to all POST requests
func NoSurf(next http.Handler) http.Handler {
	csrfHandler := nosurf.New(next)
	csrfHandler.ExemptPath("/developer")

	csrfHandler.SetBaseCookie(http.Cookie{
		HttpOnly: true,
		Path:     "/",
		Secure:   App.InProduction,
		SameSite: http.SameSiteLaxMode,
	})
	return csrfHandler
}

// SessionLoad loads and saves the session on every request
func SessionLoad(next http.Handler) http.Handler {
	return Session.LoadAndSave(next)
}

func Auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !helpers.IsAuthenticated(r) {
			Session.Put(r.Context(), "error", "Log in first")
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		user, ok := Session.Get(r.Context(), "user").(models.User)
		if ok {
			if user.Password != "" {
				user.Password = ""
				Session.Put(r.Context(), "user", user)
			}
			if user.PasswordResetRequired &&
				(r.Method != http.MethodPost || r.URL.Path != "/admin/resetPassword") {
				Session.Put(r.Context(), "error", "Change your password to continue")
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func Superuser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := Session.Get(r.Context(), "user").(models.User)
		if !ok || user.AccessLevel != "superuser" {
			Session.Put(r.Context(), "error", "Superuser access is required")
			http.Redirect(w, r, "/admin/dashboard", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}
