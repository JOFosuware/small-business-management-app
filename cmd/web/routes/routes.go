package routes

import (
	"net/http"

	"github.com/go-chi/chi"
	chiMiddleware "github.com/go-chi/chi/middleware"
	"github.com/go-chi/cors"
	"github.com/jofosuware/small-business-management-app/cmd/api/apiRoutes"
	"github.com/jofosuware/small-business-management-app/cmd/web/middleware"
	"github.com/jofosuware/small-business-management-app/internal/config"
	"github.com/jofosuware/small-business-management-app/internal/handlers"
)

func Routes(app *config.AppConfig) http.Handler {
	mux := chi.NewRouter()

	mux.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"https://*", "http://*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token"},
		AllowCredentials: false,
		MaxAge:           300,
	}))

	mux.Use(chiMiddleware.Recoverer)
	mux.Use(middleware.NoSurf)
	mux.Use(middleware.SessionLoad)

	mux.Get("/", handlers.Repo.Home)
	mux.Post("/login", handlers.Repo.PostLogin)
	mux.Post("/logout", handlers.Repo.Logout)
	mux.Post("/developer", handlers.Repo.PostDeveloper)

	fileServer := http.FileServer(http.Dir("./static"))
	mux.Handle("/static/*", http.StripPrefix("/static", fileServer))

	mux.Route("/admin", func(mux chi.Router) {
		mux.Use(middleware.Auth)
		mux.Get("/dashboard", handlers.Repo.Dashboard)

		//Product route
		mux.Get("/add-product", handlers.Repo.ProductForm)
		mux.Post("/add-product", handlers.Repo.AddProduct)
		mux.Get("/search-product", handlers.Repo.SearchProduct)
		mux.Post("/edit-form", handlers.Repo.EditProductForm)
		mux.Get("/edit-product", handlers.Repo.ProductForm)
		mux.Post("/edit-product", handlers.Repo.UpdateProduct)
		mux.Get("/delete-product", handlers.Repo.SearchProduct)
		mux.Post("/delete-product", handlers.Repo.DeleteProduct)
		mux.Get("/increase-qty", handlers.Repo.IncreaseQtyForm)
		mux.Post("/increase-qty", handlers.Repo.PostIncreaseQty)
		mux.Get("/list-products/{page}", handlers.Repo.ListProducts)

		//Contract Route
		mux.Get("/add-contract", handlers.Repo.CustomerForm)
		mux.Post("/add-contract", handlers.Repo.PostCustomer)
		mux.Get("/edit-contract", handlers.Repo.CustomerForm)
		mux.Post("/update-contract", handlers.Repo.UpdateCustomer)
		mux.Get("/add-witness", handlers.Repo.GetWitnessForm)
		mux.Post("/add-witness", handlers.Repo.PostWitness)
		mux.Get("/edit-witness", handlers.Repo.GetWitnessForm)
		mux.Post("/update-witness", handlers.Repo.UpdateWitness)
		mux.Get("/add-item", handlers.Repo.ItemForm)
		mux.Post("/add-item", handlers.Repo.PostItem)
		mux.Get("/edit-item", handlers.Repo.ItemForm)
		mux.Post("/edit-item", handlers.Repo.UpdateItem)
		mux.Get("/pay", handlers.Repo.PaymentForm)
		mux.Post("/pay", handlers.Repo.PostPayments)
		mux.Get("/generate-receipt", handlers.Repo.ReceiptPage)
		mux.Get("/list-customers/{page}", handlers.Repo.ListCustomers)
		mux.Get("/list-payments/{page}", handlers.Repo.ListPayments)

		//Purchase Route
		mux.Get("/add-purchase", handlers.Repo.PurchaseForm)
		mux.Post("/add-purchase", handlers.Repo.PostPurchase)
		mux.Get("/list-purchases/{pages}", handlers.Repo.ListPurchases)

		//Users Route
		mux.With(middleware.Superuser).Post("/signup", handlers.Repo.PostUser)
		mux.With(middleware.Superuser).Get("/signup", handlers.Repo.UserForm)
		mux.With(middleware.Superuser).Get("/edit-user", handlers.Repo.UserForm)
		mux.With(middleware.Superuser).Get("/list-users", handlers.Repo.ListUsers)
		mux.Post("/resetPassword", handlers.Repo.PostReset)

		//Backup and Recovery Route
		mux.With(middleware.Superuser).Get("/backup", handlers.Repo.BackupAndRecovery)
		mux.With(middleware.Superuser).Get("/restore", handlers.Repo.BackupAndRecovery)
		mux.With(middleware.Superuser).Post("/backup", handlers.Repo.BackupAndRecovery)
		mux.With(middleware.Superuser).Post("/restore", handlers.Repo.BackupAndRecovery)
	})

	mux.Route("/api", func(mux chi.Router) {
		mux.Use(middleware.Auth)
		apiRoutes.Register(mux)
	})

	return mux
}
