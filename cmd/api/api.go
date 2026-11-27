package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	apihandler "github.com/jofosuware/small-business-management-app/cmd/api/apiHandler"
	"github.com/jofosuware/small-business-management-app/cmd/api/apiRoutes"
	"github.com/jofosuware/small-business-management-app/internal/config"
	"github.com/jofosuware/small-business-management-app/internal/driver"
	"github.com/jofosuware/small-business-management-app/internal/repository/dbrepo"
)

func main() {
	if err := config.LoadEnv(); err != nil {
		log.Fatal(err)
	}

	inProduction := flag.Bool("production", true, "application is in production")
	dbHost := flag.String("dbhost", "localhost", "Database host")
	dbName := flag.String("dbname", "sbma", "Database name")
	dbUser := flag.String("dbuser", "postgres", "Database user")
	dbPass := flag.String("dbpass", os.Getenv("DB_PASSWORD"), "Database password")
	dbPort := flag.Int("dbport", 5432, "Database port")
	dbSSL := flag.String("dbssl", "disable", "Database ssl settings (disable, prefer, require)")
	flag.Parse()

	portNumber := os.Getenv("PORT")
	if portNumber == "" {
		portNumber = "8081"
	}
	apiToken := os.Getenv("API_TOKEN")

	infoLog := log.New(os.Stdout, "INFO\t", log.Ldate|log.Ltime)
	errorLog := log.New(os.Stdout, "ERROR\t", log.Ldate|log.Ltime|log.Lshortfile)

	connectionString, err := config.DatabaseDSN(*inProduction, *dbHost, *dbPort, *dbName, *dbUser, *dbPass, *dbSSL)
	if err != nil {
		log.Fatal(err)
	}
	db, err := driver.ConnectSQL(connectionString)
	if err != nil {
		log.Fatalf("connect to database: %v", err)
	}
	defer db.SQL.Close()

	model := dbrepo.NewDB(db.SQL)
	apihandler.Repo = apihandler.Repository{
		DB:       model,
		InfoLog:  infoLog,
		ErrorLog: errorLog,
	}
	apiHandler, err := apiRoutes.Routes(apiToken)
	if err != nil {
		log.Fatal(err)
	}

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%s", portNumber),
		Handler:           apiHandler,
		IdleTimeout:       30 * time.Second,
		ReadTimeout:       10 * time.Second,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      5 * time.Second,
	}

	infoLog.Printf("Starting API server on port %s", portNumber)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		errorLog.Fatalf("API server failed on port %s: %v", portNumber, err)
	}
}
