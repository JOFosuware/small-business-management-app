package main

import (
	"encoding/gob"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/alexedwards/scs/v2"
	apihandler "github.com/jofosuware/small-business-management-app/cmd/api/apiHandler"
	"github.com/jofosuware/small-business-management-app/cmd/web/middleware"
	"github.com/jofosuware/small-business-management-app/cmd/web/routes"
	"github.com/jofosuware/small-business-management-app/internal/config"
	"github.com/jofosuware/small-business-management-app/internal/driver"
	"github.com/jofosuware/small-business-management-app/internal/handlers"
	"github.com/jofosuware/small-business-management-app/internal/helpers"
	"github.com/jofosuware/small-business-management-app/internal/models"
	"github.com/jofosuware/small-business-management-app/internal/render"
)

var app config.AppConfig
var session *scs.SessionManager
var infoLog *log.Logger
var errorLog *log.Logger

func main() {
	if err := config.LoadEnv(); err != nil {
		log.Fatal(err)
	}

	db, err := run()
	if err != nil {
		log.Fatal(err)
	}
	defer db.SQL.Close()

	portNumber := os.Getenv("PORT")
	if portNumber == "" {
		portNumber = "8080"
	}

	srv := &http.Server{
		Addr:    fmt.Sprintf(":%s", portNumber),
		Handler: routes.Routes(&app),
	}

	infoLog.Printf("Starting web server on port %s", portNumber)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		errorLog.Fatalf("web server failed on port %s: %v", portNumber, err)
	}
}

func run() (*driver.DB, error) {
	gob.Register(models.User{})
	gob.Register(models.Product{})
	gob.Register(models.Customer{})
	gob.Register(models.Witness{})
	gob.Register([]models.Product{})
	gob.Register(models.Item{})
	gob.Register(models.Payments{})

	inProduction := flag.Bool("production", true, "application is in production")
	dbHost := flag.String("dbhost", "localhost", "Database host")
	dbName := flag.String("dbname", "sbma", "Database name")
	dbUser := flag.String("dbuser", "postgres", "Database user")
	dbPass := flag.String("dbpass", os.Getenv("DB_PASSWORD"), "Database password")
	dbPort := flag.Int("dbport", 5432, "Database port")
	dbSSL := flag.String("dbssl", "disable", "Database ssl settings (disable, prefer, require)")
	flag.Parse()

	app.InProduction = *inProduction
	infoLog = log.New(os.Stdout, "INFO\t", log.Ldate|log.Ltime)
	app.InfoLog = infoLog
	errorLog = log.New(os.Stdout, "ERROR\t", log.Ldate|log.Ltime|log.Lshortfile)
	app.ErrorLog = errorLog

	session = scs.New()
	session.Lifetime = 24 * time.Hour
	session.Cookie.Persist = true
	session.Cookie.SameSite = http.SameSiteLaxMode
	session.Cookie.Secure = app.InProduction

	app.Session = session
	middleware.Session = session
	middleware.App.InProduction = app.InProduction

	connectionString, err := config.DatabaseDSN(*inProduction, *dbHost, *dbPort, *dbName, *dbUser, *dbPass, *dbSSL)
	if err != nil {
		return nil, err
	}
	db, err := driver.ConnectSQL(connectionString)
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}

	tc, err := render.CreateTemplateCache()
	if err != nil {
		return nil, fmt.Errorf("create template cache: %w", err)
	}

	app.TemplateCache = tc
	app.UseCache = true

	repo := handlers.NewRepo(&app, db)
	handlers.NewHandlers(repo)
	apihandler.Repo = apihandler.Repository{
		DB:       repo.DB,
		ErrorLog: errorLog,
		InfoLog:  infoLog,
	}
	render.NewRenderer(&app)
	helpers.NewHandlers(&app)

	return db, nil
}
