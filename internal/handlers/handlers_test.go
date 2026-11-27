package handlers

import (
	"bytes"
	"encoding/gob"
	"errors"
	"html/template"
	"image"
	"image/color"
	"image/png"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/alexedwards/scs/v2"
	"github.com/go-chi/chi"
	"github.com/jofosuware/small-business-management-app/internal/config"
	"github.com/jofosuware/small-business-management-app/internal/driver"
	"github.com/jofosuware/small-business-management-app/internal/models"
	"github.com/jofosuware/small-business-management-app/internal/render"
	"github.com/jofosuware/small-business-management-app/internal/repository"
	"golang.org/x/crypto/bcrypt"
)

var handlerTestTemplateCache map[string]*template.Template

func TestMain(m *testing.M) {
	gob.Register(models.User{})
	gob.Register(models.Product{})
	gob.Register([]models.Product{})
	gob.Register(models.Customer{})
	gob.Register(models.Witness{})
	gob.Register(models.Item{})
	gob.Register(models.Payments{})
	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		os.Exit(1)
	}
	if err := os.Chdir(filepath.Join(filepath.Dir(currentFile), "..", "..")); err != nil {
		os.Exit(1)
	}
	var err error
	handlerTestTemplateCache, err = render.CreateTemplateCache()
	if err != nil {
		os.Exit(1)
	}
	os.Exit(m.Run())
}

type handlerTestDB struct {
	repository.DatabaseRepo
	created           bool
	err               error
	user              models.User
	product           models.Product
	customer          models.Customer
	witness           models.Witness
	item              models.Item
	users             []models.User
	products          []models.Product
	customers         []models.Customer
	paymentRows       []models.Payments
	purchaseRows      []models.Purchases
	username          string
	debts             []models.Item
	debtPayments      []models.Payments
	paymentCompleted  bool
	paymentErr        error
	creditSales       int
	payments          int
	purchases         int
	insertedProducts  int
	updatedProducts   int
	deletedProducts   int
	increasedQuantity int
	insertedUsers     int
	resetUsers        int
	insertedCustomers int
	updatedCustomers  int
	insertedWitnesses int
	updatedWitnesses  int
	updatedItems      int
	page              int
}

func (db *handlerTestDB) CreateInitialSuperuser(user models.User) (bool, error) {
	db.user = user
	return db.created, db.err
}

func (db *handlerTestDB) RecordCreditSale(models.Item) (models.Item, error) {
	db.creditSales++
	return db.item, db.err
}

func (db *handlerTestDB) RecordPayment(payment models.Payments) (bool, error) {
	db.payments++
	db.paymentRows = append(db.paymentRows, payment)
	return db.paymentCompleted, firstHandlerTestError(db.paymentErr, db.err)
}

func (db *handlerTestDB) RecordPurchase(models.Purchases) error {
	db.purchases++
	return db.err
}

func (db *handlerTestDB) Authenticate(string, string) (models.User, error) {
	return db.user, db.err
}

func (db *handlerTestDB) FetchUser(string) (models.User, error) {
	return db.user, db.err
}

func (db *handlerTestDB) InsertUser(user models.User) (int, error) {
	db.user = user
	db.insertedUsers++
	return 1, db.err
}

func (db *handlerTestDB) ResetUser(user models.User) error {
	db.user = user
	db.resetUsers++
	return db.err
}

func (db *handlerTestDB) InsertProduct(product models.Product) (models.Product, error) {
	db.product = product
	db.insertedProducts++
	return product, db.err
}

func (db *handlerTestDB) UpdateProduct(product models.Product) error {
	db.product = product
	db.updatedProducts++
	return db.err
}

func (db *handlerTestDB) FetchProduct(string) (models.Product, error) {
	return db.product, db.err
}

func (db *handlerTestDB) FetchProductByPage(page int) ([]models.Product, error) {
	db.page = page
	return db.products, db.err
}

func (db *handlerTestDB) DeleteProduct(string) error {
	db.deletedProducts++
	return db.err
}

func (db *handlerTestDB) IncreaseQuantity(product models.Product) error {
	db.product = product
	db.increasedQuantity++
	return db.err
}

func (db *handlerTestDB) FetchAllProduct() ([]models.Product, error) {
	return db.products, db.err
}

func (db *handlerTestDB) FetchCustomer(string) (models.Customer, error) {
	return db.customer, db.err
}

func (db *handlerTestDB) InsertCustomer(customer models.Customer) error {
	db.customer = customer
	db.insertedCustomers++
	return db.err
}

func (db *handlerTestDB) UpdateCustomer(customer models.Customer) error {
	db.customer = customer
	db.updatedCustomers++
	return db.err
}

func (db *handlerTestDB) FetchWitness(string) (models.Witness, error) {
	return db.witness, db.err
}

func (db *handlerTestDB) InsertWitnessData(witness models.Witness) (models.Witness, error) {
	db.witness = witness
	db.insertedWitnesses++
	return witness, db.err
}

func (db *handlerTestDB) UpdateWitness(witness models.Witness) error {
	db.witness = witness
	db.updatedWitnesses++
	return db.err
}

func (db *handlerTestDB) UpdateCreditSale(item models.Item) (models.Item, error) {
	db.item = item
	db.updatedItems++
	return item, db.err
}

func (db *handlerTestDB) FetchCustomersByPage(page int) ([]models.Customer, error) {
	db.page = page
	return db.customers, db.err
}

func (db *handlerTestDB) FetchPaymentsByPage(page int) ([]models.Payments, error) {
	db.page = page
	return db.paymentRows, db.err
}

func (db *handlerTestDB) FetchPurchaseByPage(page int) ([]models.Purchases, error) {
	db.page = page
	return db.purchaseRows, db.err
}

func (db *handlerTestDB) FetchUserById(int) (string, error) {
	return db.username, db.err
}

func (db *handlerTestDB) FetchAllUsers() ([]models.User, error) {
	return db.users, db.err
}

func (db *handlerTestDB) CustomerDebt(string) ([]models.Item, error) {
	return db.debts, db.err
}

func (db *handlerTestDB) CustomerPayment(string) ([]models.Payments, error) {
	return db.debtPayments, db.err
}

func firstHandlerTestError(primary, fallback error) error {
	if primary != nil {
		return primary
	}
	return fallback
}

func handlerTestRepo(db repository.DatabaseRepo) *Repository {
	session := scs.New()
	app := &config.AppConfig{
		TemplateCache: handlerTestTemplateCache,
		UseCache:      true,
		Session:       session,
		ErrorLog:      log.New(io.Discard, "", 0),
		InfoLog:       log.New(io.Discard, "", 0),
	}
	render.NewRenderer(app)
	return &Repository{
		App: app,
		DB:  db,
	}
}

func TestNewRepoAndNewHandlersConfigureRepository(t *testing.T) {
	app := &config.AppConfig{}
	repo := NewRepo(app, &driver.DB{})
	if repo.App != app || repo.DB == nil {
		t.Fatal("NewRepo did not retain application and database configuration")
	}
	NewHandlers(repo)
	if Repo != repo {
		t.Fatal("NewHandlers did not set the package repository")
	}
}

func TestPostDeveloperRequiresSetupToken(t *testing.T) {
	t.Setenv("SETUP_TOKEN", "0123456789abcdef0123456789abcdef")
	db := &handlerTestDB{}
	handler := handlerTestRepo(db)
	response := httptest.NewRecorder()
	handler.PostDeveloper(response, httptest.NewRequest(http.MethodPost, "/developer", nil))

	if response.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusForbidden)
	}
	if db.user.Username != "" {
		t.Fatal("repository was called without a valid setup token")
	}
}

func TestPostDeveloperCreatesSuperuserWithSetupToken(t *testing.T) {
	const setupToken = "0123456789abcdef0123456789abcdef"
	t.Setenv("SETUP_TOKEN", setupToken)
	db := &handlerTestDB{created: true}
	handler := handlerTestRepo(db)
	form := url.Values{
		"firstname": {"Ada"}, "lastname": {"Lovelace"},
		"username": {"ada"}, "password": {"a-strong-password"},
	}
	request := httptest.NewRequest(http.MethodPost, "/developer", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("X-Setup-Token", setupToken)
	response := httptest.NewRecorder()
	handler.PostDeveloper(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body: %s", response.Code, http.StatusCreated, response.Body.String())
	}
	if db.user.Username != "ada" || db.user.AccessLevel != "superuser" {
		t.Fatalf("unexpected initial user: %+v", db.user)
	}
	if db.user.Password == "a-strong-password" || db.user.Password == "" {
		t.Fatal("initial user password was not hashed")
	}
}

func TestPostDeveloperReportsExistingAccount(t *testing.T) {
	t.Setenv("SETUP_TOKEN", "0123456789abcdef0123456789abcdef")
	db := &handlerTestDB{created: false}
	handler := handlerTestRepo(db)
	form := url.Values{
		"firstname": {"Ada"}, "lastname": {"Lovelace"},
		"username": {"ada"}, "password": {"a-strong-password"},
	}
	request := httptest.NewRequest(http.MethodPost, "/developer", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("X-Setup-Token", "0123456789abcdef0123456789abcdef")
	response := httptest.NewRecorder()
	handler.PostDeveloper(response, request)

	if response.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusForbidden)
	}
	if response.Body.String() != "initial setup is blocked because the configured database already contains a user account\n" {
		t.Fatalf("unexpected setup rejection message: %q", response.Body.String())
	}
}

func TestPostDeveloperRejectsInvalidCredentialsAndRepositoryFailure(t *testing.T) {
	const setupToken = "0123456789abcdef0123456789abcdef"
	t.Setenv("SETUP_TOKEN", setupToken)
	tests := []struct {
		name       string
		fields     url.Values
		dbErr      error
		wantStatus int
	}{
		{
			name:       "short password",
			fields:     url.Values{"firstname": {"Ada"}, "lastname": {"Lovelace"}, "username": {"ada"}, "password": {"short"}},
			wantStatus: http.StatusBadRequest,
		},
		{
			name: "repository error",
			fields: url.Values{
				"firstname": {"Ada"}, "lastname": {"Lovelace"}, "username": {"ada"},
				"password": {"a-strong-password"},
			},
			dbErr:      errors.New("database unavailable"),
			wantStatus: http.StatusInternalServerError,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			db := &handlerTestDB{created: true, err: test.dbErr}
			repo := handlerTestRepo(db)
			request := httptest.NewRequest(http.MethodPost, "/developer", strings.NewReader(test.fields.Encode()))
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			request.Header.Set("X-Setup-Token", setupToken)
			response := httptest.NewRecorder()
			repo.PostDeveloper(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", response.Code, test.wantStatus)
			}
		})
	}
}

func TestParseMultipartFormEnforcesTotalRequestLimit(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("upload", "too-large.bin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(bytes.Repeat([]byte("x"), maxMultipartRequestSize)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	handler := handlerTestRepo(&handlerTestDB{})
	request := httptest.NewRequest(http.MethodPost, "/", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()

	if handler.parseMultipartForm(response, request, "/") {
		t.Fatal("oversized request was accepted")
	}
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusRequestEntityTooLarge)
	}
}

func TestParseMultipartFormCleansTemporaryUploads(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("upload", "large.bin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(bytes.Repeat([]byte("x"), (1<<20)+1)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	handler := handlerTestRepo(&handlerTestDB{})
	request := httptest.NewRequest(http.MethodPost, "/", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	tempDir := t.TempDir()
	t.Setenv("TMPDIR", tempDir)
	t.Setenv("TMP", tempDir)
	t.Setenv("TEMP", tempDir)
	if !handler.parseMultipartForm(response, request, "/") {
		t.Fatalf("valid multipart request was rejected: %s", response.Body.String())
	}
	opened, err := request.MultipartForm.File["upload"][0].Open()
	if err != nil {
		t.Fatal(err)
	}
	if err := opened.Close(); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(tempDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("multipart parser did not spill large upload to disk")
	}
	handler.cleanupMultipartForm(request)
	files, err = os.ReadDir(tempDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Fatalf("multipart temporary files were not cleaned up: %v", files)
	}
}

func serveAsLoggedInUser(t *testing.T, repo *Repository, request *http.Request, handler http.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	return serveAsUser(t, repo, request, handler, models.User{ID: 1, AccessLevel: "user"})
}

func serveAsUser(t *testing.T, repo *Repository, request *http.Request, handler http.HandlerFunc, user models.User) *httptest.ResponseRecorder {
	t.Helper()
	session := repo.App.Session
	wrapped := session.LoadAndSave(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session.Put(r.Context(), "user_id", 1)
		session.Put(r.Context(), "user", user)
		handler.ServeHTTP(w, r)
	}))
	response := httptest.NewRecorder()
	wrapped.ServeHTTP(response, request)
	return response
}

func newMultipartRequest(t *testing.T, path string, fields map[string]string, files map[string][]byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for name, value := range fields {
		if err := writer.WriteField(name, value); err != nil {
			t.Fatal(err)
		}
	}
	for name, contents := range files {
		file, err := writer.CreateFormFile(name, name+".png")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(contents); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, path, &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return request
}

func testPNG(t *testing.T) []byte {
	t.Helper()
	var buffer bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestPostItemRejectsInvalidQuantityBeforeRepository(t *testing.T) {
	db := &handlerTestDB{}
	repo := handlerTestRepo(db)
	form := url.Values{"cust_id": {"C-1"}, "serial": {"P-1"}, "quantity": {"0"}, "deposit": {"0"}}
	request := httptest.NewRequest(http.MethodPost, "/admin/add-item", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := serveAsLoggedInUser(t, repo, request, repo.PostItem)

	if response.Code != http.StatusSeeOther || db.creditSales != 0 {
		t.Fatalf("status = %d, credit sales recorded = %d", response.Code, db.creditSales)
	}
}

func TestPostPaymentsRejectsInvalidAmountBeforeRepository(t *testing.T) {
	db := &handlerTestDB{}
	repo := handlerTestRepo(db)
	form := url.Values{"customerId": {"C-1"}, "month": {"January"}, "payingamount": {"0"}}
	request := httptest.NewRequest(http.MethodPost, "/admin/pay", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := serveAsLoggedInUser(t, repo, request, repo.PostPayments)

	if response.Code != http.StatusSeeOther || db.payments != 0 {
		t.Fatalf("status = %d, payments recorded = %d", response.Code, db.payments)
	}
}

func TestPostPurchaseRejectsInvalidQuantityBeforeRepository(t *testing.T) {
	db := &handlerTestDB{}
	repo := handlerTestRepo(db)
	form := url.Values{"serial": {"P-1"}, "quantity": {"-2"}}
	request := httptest.NewRequest(http.MethodPost, "/admin/add-purchase", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := serveAsLoggedInUser(t, repo, request, repo.PostPurchase)

	if response.Code != http.StatusSeeOther || db.purchases != 0 {
		t.Fatalf("status = %d, purchases recorded = %d", response.Code, db.purchases)
	}
}

func TestReadHandlersRenderConfiguredTemplates(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		handler func(*Repository, http.ResponseWriter, *http.Request)
		db      *handlerTestDB
	}{
		{"home", "/", (*Repository).Home, &handlerTestDB{}},
		{"dashboard", "/admin/dashboard", (*Repository).Dashboard, &handlerTestDB{}},
		{"user form", "/admin/signup", (*Repository).UserForm, &handlerTestDB{}},
		{"product form", "/admin/add-product", (*Repository).ProductForm, &handlerTestDB{}},
		{"product search", "/admin/search-product", (*Repository).SearchProduct, &handlerTestDB{}},
		{"quantity form", "/admin/increase-qty", (*Repository).IncreaseQtyForm, &handlerTestDB{}},
		{"customer form", "/admin/add-contract", (*Repository).CustomerForm, &handlerTestDB{}},
		{"witness form", "/admin/add-witness", (*Repository).GetWitnessForm, &handlerTestDB{}},
		{"item form", "/admin/add-item", (*Repository).ItemForm, &handlerTestDB{}},
		{"payment form", "/admin/pay", (*Repository).PaymentForm, &handlerTestDB{}},
		{"receipt form", "/admin/generate-receipt", (*Repository).ReceiptPage, &handlerTestDB{}},
		{"purchase form", "/admin/add-purchase", (*Repository).PurchaseForm, &handlerTestDB{}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := handlerTestRepo(test.db)
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			response := httptest.NewRecorder()
			repo.App.Session.LoadAndSave(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				test.handler(repo, w, r)
			})).ServeHTTP(response, request)
			if response.Code != http.StatusOK || response.Body.Len() == 0 {
				t.Fatalf("status = %d, rendered bytes = %d", response.Code, response.Body.Len())
			}
		})
	}
}

func TestEditFormsRenderSessionValues(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		handler func(*Repository, http.ResponseWriter, *http.Request)
	}{
		{"user", "/admin/edit-user", (*Repository).UserForm},
		{"product", "/admin/edit-product", (*Repository).ProductForm},
		{"customer", "/admin/edit-contract", (*Repository).CustomerForm},
		{"witness", "/admin/edit-witness", (*Repository).GetWitnessForm},
		{"item", "/admin/edit-item", (*Repository).ItemForm},
		{"payment", "/admin/edit-payment", (*Repository).PaymentForm},
		{"purchase", "/admin/edit-purchase", (*Repository).PurchaseForm},
		{"delete product form", "/admin/delete-product", (*Repository).SearchProduct},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := handlerTestRepo(&handlerTestDB{})
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			response := httptest.NewRecorder()
			repo.App.Session.LoadAndSave(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch test.name {
				case "user":
					repo.App.Session.Put(r.Context(), "user", models.User{Username: "ada"})
				case "product":
					repo.App.Session.Put(r.Context(), "product", models.Product{Serial: "P-1"})
				case "customer":
					repo.App.Session.Put(r.Context(), "customer", models.Customer{CustomerId: "C-1"})
				case "witness":
					repo.App.Session.Put(r.Context(), "witness", models.Witness{CustomerId: "C-1"})
				case "item":
					repo.App.Session.Put(r.Context(), "item", models.Item{Serial: "P-1", Quantity: 2})
				case "payment":
					repo.App.Session.Put(r.Context(), "payment", models.Payments{CustomerId: "C-1"})
				case "purchase":
					repo.App.Session.Put(r.Context(), "item", models.Item{Serial: "P-1"})
				}
				test.handler(repo, w, r)
			})).ServeHTTP(response, request)
			if response.Code != http.StatusOK || response.Body.Len() == 0 {
				t.Fatalf("status = %d, rendered bytes = %d", response.Code, response.Body.Len())
			}
		})
	}
}

func TestPostLoginAuthenticatesAndRedirects(t *testing.T) {
	db := &handlerTestDB{user: models.User{ID: 9, Username: "ada"}}
	repo := handlerTestRepo(db)
	form := url.Values{"username": {"ada"}, "password": {"correct-password"}}
	request := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()
	repo.App.Session.LoadAndSave(http.HandlerFunc(repo.PostLogin)).ServeHTTP(response, request)

	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/admin/dashboard" {
		t.Fatalf("login response = %d, location %q", response.Code, response.Header().Get("Location"))
	}
}

func TestPostLoginRequiresPasswordResetWithoutStoringPasswordHashInSession(t *testing.T) {
	db := &handlerTestDB{user: models.User{
		ID: 9, Username: "ada", Password: "bcrypt-hash", PasswordResetRequired: true,
	}}
	repo := handlerTestRepo(db)
	form := url.Values{"username": {"ada"}, "password": {"temporary-password"}}
	request := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()
	var sessionUser models.User
	repo.App.Session.LoadAndSave(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		repo.PostLogin(w, r)
		sessionUser, _ = repo.App.Session.Get(r.Context(), "user").(models.User)
	})).ServeHTTP(response, request)

	if response.Code != http.StatusOK || !sessionUser.PasswordResetRequired {
		t.Fatalf("login response = %d, reset required = %t", response.Code, sessionUser.PasswordResetRequired)
	}
	if sessionUser.Password != "" {
		t.Fatal("password hash was stored in the session")
	}
	if !strings.Contains(response.Body.String(), "Change Password") {
		t.Fatal("password reset form was not shown")
	}
}

func TestPostUserCreatesUserWithUniqueTemporaryPassword(t *testing.T) {
	db := &handlerTestDB{}
	repo := handlerTestRepo(db)
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	fields := map[string]string{
		"firstname": "Ada", "lastname": "Lovelace", "username": "ada",
		"accesslevel": "user",
	}
	for name, value := range fields {
		if err := writer.WriteField(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/admin/signup", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := serveAsLoggedInUser(t, repo, request, repo.PostUser)

	if response.Code != http.StatusCreated || db.insertedUsers != 1 {
		t.Fatalf("status = %d, inserted users = %d", response.Code, db.insertedUsers)
	}
	if !db.user.PasswordResetRequired {
		t.Fatal("new user is not required to reset their password")
	}
	if db.user.AccessLevel != "user" || db.user.Username != "ada" {
		t.Fatalf("unexpected inserted user: %+v", db.user)
	}
	if response.Header().Get("Cache-Control") != "no-store, max-age=0" {
		t.Fatalf("cache-control = %q", response.Header().Get("Cache-Control"))
	}
	const marker = `<code id="temporary-password">`
	html := response.Body.String()
	start := strings.Index(html, marker)
	if start < 0 {
		t.Fatal("temporary password was not shown to the administrator")
	}
	start += len(marker)
	end := strings.Index(html[start:], "</code>")
	if end < 0 {
		t.Fatal("temporary password was not closed in the response")
	}
	temporaryPassword := html[start : start+end]
	if len(temporaryPassword) < 12 {
		t.Fatalf("generated temporary password is too short: %d characters", len(temporaryPassword))
	}
	if err := bcrypt.CompareHashAndPassword([]byte(db.user.Password), []byte(temporaryPassword)); err != nil {
		t.Fatal("stored password is not a valid hash of the displayed temporary password")
	}
}

func TestPostUserRejectsMissingRequiredFields(t *testing.T) {
	db := &handlerTestDB{}
	repo := handlerTestRepo(db)
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	fields := map[string]string{
		"firstname": "Ada",
	}
	for name, value := range fields {
		if err := writer.WriteField(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/admin/signup", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := serveAsLoggedInUser(t, repo, request, repo.PostUser)

	if response.Code != http.StatusSeeOther || db.insertedUsers != 0 {
		t.Fatalf("status = %d, inserted users = %d", response.Code, db.insertedUsers)
	}
}

func TestPostResetUpdatesPasswordForSessionUser(t *testing.T) {
	db := &handlerTestDB{}
	repo := handlerTestRepo(db)
	form := url.Values{"password": {"new-secure-password"}, "repeatPassword": {"new-secure-password"}}
	request := httptest.NewRequest(http.MethodPost, "/admin/resetPassword", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := serveAsUser(t, repo, request, repo.PostReset, models.User{ID: 9, Username: "ada", PasswordResetRequired: true})

	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/admin/dashboard" || db.resetUsers != 1 {
		t.Fatalf("status = %d, location = %q, reset count = %d", response.Code, response.Header().Get("Location"), db.resetUsers)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(db.user.Password), []byte("new-secure-password")); err != nil {
		t.Fatal("reset password was not hashed correctly")
	}
	if db.user.Username != "ada" {
		t.Fatalf("reset the wrong user: %+v", db.user)
	}
	if db.user.PasswordResetRequired {
		t.Fatal("password reset did not clear the reset-required flag")
	}
}

func TestPostResetRejectsMismatchedPasswords(t *testing.T) {
	db := &handlerTestDB{}
	repo := handlerTestRepo(db)
	form := url.Values{"password": {"new-secure-password"}, "repeatPassword": {"different-password"}}
	request := httptest.NewRequest(http.MethodPost, "/admin/resetPassword", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := serveAsUser(t, repo, request, repo.PostReset, models.User{ID: 9, Username: "ada", PasswordResetRequired: true})
	if response.Code != http.StatusOK || db.resetUsers != 0 {
		t.Fatalf("status = %d, reset calls = %d", response.Code, db.resetUsers)
	}
}

func TestProductHandlersCreateUpdateIncreaseAndDelete(t *testing.T) {
	t.Run("create", func(t *testing.T) {
		db := &handlerTestDB{}
		repo := handlerTestRepo(db)
		form := url.Values{"serial": {"P-1"}, "name": {"Widget"}, "description": {"A widget"}, "price": {"12.50"}, "stock": {"3"}}
		request := httptest.NewRequest(http.MethodPost, "/admin/add-product", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := serveAsLoggedInUser(t, repo, request, repo.AddProduct)
		if response.Code != http.StatusOK || db.insertedProducts != 1 || db.product.UserId != 1 || db.product.Price != 12.5 {
			t.Fatalf("status = %d, product = %+v, inserts = %d", response.Code, db.product, db.insertedProducts)
		}
	})

	t.Run("update", func(t *testing.T) {
		db := &handlerTestDB{}
		repo := handlerTestRepo(db)
		form := url.Values{"prod_id": {"4"}, "serial": {"P-1"}, "name": {"Widget"}, "description": {"Updated"}, "price": {"13"}, "stock": {"8"}}
		request := httptest.NewRequest(http.MethodPost, "/admin/edit-product", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := serveAsLoggedInUser(t, repo, request, repo.UpdateProduct)
		if response.Code != http.StatusOK || db.updatedProducts != 1 || db.product.ID != 4 || db.product.Units != 8 {
			t.Fatalf("status = %d, product = %+v, updates = %d", response.Code, db.product, db.updatedProducts)
		}
	})

	t.Run("increase quantity", func(t *testing.T) {
		db := &handlerTestDB{product: models.Product{Serial: "P-1"}}
		repo := handlerTestRepo(db)
		form := url.Values{"serial": {"P-1"}, "quantity": {"5"}}
		request := httptest.NewRequest(http.MethodPost, "/admin/increase-qty", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := serveAsLoggedInUser(t, repo, request, repo.PostIncreaseQty)
		if response.Code != http.StatusOK || db.increasedQuantity != 1 || db.product.Units != 5 {
			t.Fatalf("status = %d, product = %+v, updates = %d", response.Code, db.product, db.increasedQuantity)
		}
	})

	t.Run("delete", func(t *testing.T) {
		db := &handlerTestDB{product: models.Product{Serial: "P-1"}}
		repo := handlerTestRepo(db)
		form := url.Values{"serial": {"P-1"}}
		request := httptest.NewRequest(http.MethodPost, "/admin/delete-product", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := serveAsLoggedInUser(t, repo, request, repo.DeleteProduct)
		if response.Code != http.StatusSeeOther || db.deletedProducts != 1 {
			t.Fatalf("status = %d, deletions = %d", response.Code, db.deletedProducts)
		}
	})
}

func TestProductHandlersRejectDuplicatesAndMissingRecords(t *testing.T) {
	t.Run("duplicate product", func(t *testing.T) {
		db := &handlerTestDB{product: models.Product{Serial: "P-1"}}
		repo := handlerTestRepo(db)
		form := url.Values{"serial": {"P-1"}, "name": {"Widget"}, "description": {"A widget"}, "price": {"12.50"}, "stock": {"3"}}
		request := httptest.NewRequest(http.MethodPost, "/admin/add-product", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := serveAsLoggedInUser(t, repo, request, repo.AddProduct)
		if response.Code != http.StatusSeeOther || db.insertedProducts != 0 {
			t.Fatalf("status = %d, insert calls = %d", response.Code, db.insertedProducts)
		}
	})

	t.Run("product not found for quantity update", func(t *testing.T) {
		db := &handlerTestDB{}
		repo := handlerTestRepo(db)
		form := url.Values{"serial": {"P-1"}, "quantity": {"3"}}
		request := httptest.NewRequest(http.MethodPost, "/admin/increase-qty", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := serveAsLoggedInUser(t, repo, request, repo.PostIncreaseQty)
		if response.Code != http.StatusSeeOther || db.increasedQuantity != 0 {
			t.Fatalf("status = %d, increase calls = %d", response.Code, db.increasedQuantity)
		}
	})

	t.Run("delete product not found", func(t *testing.T) {
		db := &handlerTestDB{}
		repo := handlerTestRepo(db)
		form := url.Values{"serial": {"P-1"}}
		request := httptest.NewRequest(http.MethodPost, "/admin/delete-product", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := serveAsLoggedInUser(t, repo, request, repo.DeleteProduct)
		if response.Code != http.StatusSeeOther || db.deletedProducts != 0 {
			t.Fatalf("status = %d, deletion calls = %d", response.Code, db.deletedProducts)
		}
	})
}

func TestPostPaymentsAndPurchaseRecordValidSubmissions(t *testing.T) {
	t.Run("payment", func(t *testing.T) {
		db := &handlerTestDB{customer: models.Customer{CustomerId: "C-1"}, paymentCompleted: true}
		repo := handlerTestRepo(db)
		form := url.Values{"customerId": {"C-1"}, "month": {"January"}, "payingamount": {"₵25.50"}}
		request := httptest.NewRequest(http.MethodPost, "/admin/pay", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := serveAsLoggedInUser(t, repo, request, repo.PostPayments)
		if response.Code != http.StatusOK || db.payments != 1 || len(db.paymentRows) != 1 || db.paymentRows[0].Amount != 25.5 {
			t.Fatalf("status = %d, payment rows = %+v", response.Code, db.paymentRows)
		}
	})

	t.Run("purchase", func(t *testing.T) {
		db := &handlerTestDB{}
		repo := handlerTestRepo(db)
		form := url.Values{"serial": {"P-1"}, "quantity": {"2"}}
		request := httptest.NewRequest(http.MethodPost, "/admin/add-purchase", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := serveAsLoggedInUser(t, repo, request, repo.PostPurchase)
		if response.Code != http.StatusSeeOther || db.purchases != 1 {
			t.Fatalf("status = %d, purchases = %d", response.Code, db.purchases)
		}
	})
}

func TestCalcCustomerDebtSumsBalancesAndPayments(t *testing.T) {
	repo := handlerTestRepo(&handlerTestDB{
		debts:        []models.Item{{Balance: 75.5}, {Balance: 24.5}},
		debtPayments: []models.Payments{{Amount: 20}},
	})
	got, err := repo.CalcCustomerDebt("C-1")
	if err != nil || got != 80 {
		t.Fatalf("CalcCustomerDebt() = %v, %v; want 80, nil", got, err)
	}
}

func TestPostLoginAndPostResetHandleRepositoryErrors(t *testing.T) {
	dbErr := errors.New("database unavailable")
	t.Run("login", func(t *testing.T) {
		db := &handlerTestDB{err: dbErr}
		repo := handlerTestRepo(db)
		form := url.Values{"username": {"ada"}, "password": {"password"}}
		request := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		repo.App.Session.LoadAndSave(http.HandlerFunc(repo.PostLogin)).ServeHTTP(response, request)
		if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/" {
			t.Fatalf("login response = %d, location = %q", response.Code, response.Header().Get("Location"))
		}
	})

	t.Run("password reset", func(t *testing.T) {
		db := &handlerTestDB{err: dbErr}
		repo := handlerTestRepo(db)
		form := url.Values{"password": {"new-secure-password"}, "repeatPassword": {"new-secure-password"}}
		request := httptest.NewRequest(http.MethodPost, "/admin/resetPassword", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := serveAsUser(t, repo, request, repo.PostReset, models.User{ID: 9, Username: "ada", PasswordResetRequired: true})
		if response.Code != http.StatusOK || db.resetUsers != 1 {
			t.Fatalf("status = %d, resets = %d", response.Code, db.resetUsers)
		}
	})
}

func TestPostCustomerCreatesContractWithProcessedImages(t *testing.T) {
	db := &handlerTestDB{}
	repo := handlerTestRepo(db)
	fields := map[string]string{
		"customerId": "C-1", "idtype": "passport", "firstname": "Ada", "lastname": "Lovelace",
		"houseaddress": "1 Main Street", "phone": "1234567", "location": "Accra",
		"landmark": "Market", "months": "6", "agreement": "Agreed",
	}
	pngData := testPNG(t)
	request := newMultipartRequest(t, "/admin/add-contract", fields, map[string][]byte{
		"custPhoto": pngData,
		"cardPhoto": pngData,
	})
	response := serveAsLoggedInUser(t, repo, request, repo.PostCustomer)

	if response.Code != http.StatusOK || db.insertedCustomers != 1 {
		t.Fatalf("status = %d, customer inserts = %d; body: %s", response.Code, db.insertedCustomers, response.Body.String())
	}
	if db.customer.CustomerId != "C-1" || db.customer.UserId != 1 || db.customer.Months != 6 ||
		db.customer.Status != "on_contract" || len(db.customer.CustImage) == 0 || len(db.customer.CardImage) == 0 {
		t.Fatalf("unexpected inserted contract: %+v", db.customer)
	}
}

func TestPostCustomerRejectsInvalidContractLength(t *testing.T) {
	db := &handlerTestDB{}
	repo := handlerTestRepo(db)
	fields := map[string]string{
		"customerId": "C-1", "idtype": "passport", "firstname": "Ada", "lastname": "Lovelace",
		"houseaddress": "1 Main Street", "phone": "1234567", "location": "Accra",
		"landmark": "Market", "months": "0", "agreement": "Agreed",
	}
	pngData := testPNG(t)
	request := newMultipartRequest(t, "/admin/add-contract", fields, map[string][]byte{
		"custPhoto": pngData,
		"cardPhoto": pngData,
	})
	response := serveAsLoggedInUser(t, repo, request, repo.PostCustomer)
	if response.Code != http.StatusSeeOther || db.insertedCustomers != 0 {
		t.Fatalf("status = %d, inserted customers = %d", response.Code, db.insertedCustomers)
	}
}

func TestUpdateCustomerPreservesImagesWhenNoNewUploadsAreProvided(t *testing.T) {
	existing := models.Customer{
		CustomerId: "C-1", CustImage: []byte("customer-image"), CardImage: []byte("card-image"),
	}
	db := &handlerTestDB{customer: existing}
	repo := handlerTestRepo(db)
	fields := map[string]string{
		"cust_id": "17", "customerId": "C-1", "idtype": "passport", "firstname": "Ada",
		"lastname": "Lovelace", "houseaddress": "1 Main Street", "phone": "1234567",
		"location": "Accra", "landmark": "Market", "months": "6", "agreement": "Updated",
	}
	request := newMultipartRequest(t, "/admin/update-contract", fields, nil)
	response := serveAsLoggedInUser(t, repo, request, repo.UpdateCustomer)

	if response.Code != http.StatusOK || db.updatedCustomers != 1 {
		t.Fatalf("status = %d, customer updates = %d; body: %s", response.Code, db.updatedCustomers, response.Body.String())
	}
	if db.customer.ID != 17 || string(db.customer.CustImage) != "customer-image" ||
		string(db.customer.CardImage) != "card-image" || db.customer.UserId != 1 {
		t.Fatalf("existing fields were not retained: %+v", db.customer)
	}
}

func TestPostWitnessCreatesAndUpdateWitnessKeepsExistingImage(t *testing.T) {
	t.Run("create", func(t *testing.T) {
		db := &handlerTestDB{}
		repo := handlerTestRepo(db)
		request := newMultipartRequest(t, "/admin/add-witness", map[string]string{
			"firstname": "Grace", "lastname": "Hopper", "phone": "1234567", "terms": "Agreed",
		}, map[string][]byte{"witnessPhoto": testPNG(t)})
		session := repo.App.Session
		handler := session.LoadAndSave(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			session.Put(r.Context(), "user_id", 1)
			session.Put(r.Context(), "user", models.User{ID: 1})
			session.Put(r.Context(), "customerId", "C-1")
			repo.PostWitness(w, r)
		}))
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK || db.insertedWitnesses != 1 {
			t.Fatalf("status = %d, witness inserts = %d; body: %s", response.Code, db.insertedWitnesses, response.Body.String())
		}
		if db.witness.CustomerId != "C-1" || db.witness.UserId != 1 || len(db.witness.Image) == 0 {
			t.Fatalf("unexpected witness: %+v", db.witness)
		}
	})

	t.Run("update", func(t *testing.T) {
		db := &handlerTestDB{witness: models.Witness{CustomerId: "C-1", Image: []byte("existing-image")}}
		repo := handlerTestRepo(db)
		request := newMultipartRequest(t, "/admin/update-witness", map[string]string{
			"cust_id": "C-1", "firstname": "Grace", "lastname": "Hopper", "phone": "1234567", "terms": "Updated",
		}, nil)
		response := serveAsLoggedInUser(t, repo, request, repo.UpdateWitness)
		if response.Code != http.StatusOK || db.updatedWitnesses != 1 {
			t.Fatalf("status = %d, witness updates = %d; body: %s", response.Code, db.updatedWitnesses, response.Body.String())
		}
		if string(db.witness.Image) != "existing-image" || db.witness.UserId != 1 {
			t.Fatalf("existing witness image or user was lost: %+v", db.witness)
		}
	})
}

func TestUpdateWitnessReportsMissingRecord(t *testing.T) {
	db := &handlerTestDB{err: errors.New("witness not found")}
	repo := handlerTestRepo(db)
	request := newMultipartRequest(t, "/admin/update-witness", map[string]string{
		"cust_id": "C-1", "firstname": "Grace", "lastname": "Hopper", "phone": "1234567", "terms": "Updated",
	}, nil)
	response := serveAsLoggedInUser(t, repo, request, repo.UpdateWitness)
	if response.Code != http.StatusSeeOther || db.updatedWitnesses != 0 {
		t.Fatalf("status = %d, witness updates = %d", response.Code, db.updatedWitnesses)
	}
}

func TestCreditSaleCreationAndUpdatePersistValidatedInputs(t *testing.T) {
	t.Run("create", func(t *testing.T) {
		db := &handlerTestDB{item: models.Item{CustomerId: "C-1", Serial: "P-1", Quantity: 2, Deposit: 10, Balance: 40}}
		repo := handlerTestRepo(db)
		form := url.Values{"cust_id": {"C-1"}, "serial": {"P-1"}, "quantity": {"2"}, "deposit": {"10"}}
		request := httptest.NewRequest(http.MethodPost, "/admin/add-item", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := serveAsLoggedInUser(t, repo, request, repo.PostItem)
		if response.Code != http.StatusOK || db.creditSales != 1 {
			t.Fatalf("status = %d, credit sales = %d; body: %s", response.Code, db.creditSales, response.Body.String())
		}
	})

	t.Run("update", func(t *testing.T) {
		db := &handlerTestDB{}
		repo := handlerTestRepo(db)
		form := url.Values{"cust_id": {"C-1"}, "serial": {"P-1"}, "item_id": {"8"}, "quantity": {"3"}, "deposit": {"12"}}
		request := httptest.NewRequest(http.MethodPost, "/admin/edit-item", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := serveAsLoggedInUser(t, repo, request, repo.UpdateItem)
		if response.Code != http.StatusOK || db.updatedItems != 1 || db.item.ID != 8 || db.item.Quantity != 3 {
			t.Fatalf("status = %d, item = %+v, updates = %d", response.Code, db.item, db.updatedItems)
		}
	})
}

func TestEditAndListHandlersFetchRequestedData(t *testing.T) {
	t.Run("edit product", func(t *testing.T) {
		db := &handlerTestDB{product: models.Product{Serial: "P-1"}}
		repo := handlerTestRepo(db)
		form := url.Values{"serial": {"P-1"}}
		request := httptest.NewRequest(http.MethodPost, "/admin/edit-form", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := serveAsLoggedInUser(t, repo, request, repo.EditProductForm)
		if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/admin/edit-product" {
			t.Fatalf("status = %d, location = %q", response.Code, response.Header().Get("Location"))
		}
	})

	lists := []struct {
		name string
		path string
		db   *handlerTestDB
	}{
		{"products", "/admin/list-products/2", &handlerTestDB{products: []models.Product{{Price: 1.234}}}},
		{"customers", "/admin/list-customers/2", &handlerTestDB{customers: []models.Customer{{UserId: 7}}, username: "operator"}},
		{"payments", "/admin/list-payments/2", &handlerTestDB{paymentRows: []models.Payments{{Amount: 12.345, UserId: 7}}, username: "operator"}},
		{"purchases", "/admin/list-purchases/2", &handlerTestDB{purchaseRows: []models.Purchases{{Amount: 4.567, UserId: 7}}, username: "operator"}},
		{"users", "/admin/list-users", &handlerTestDB{users: []models.User{{Username: "ada"}}}},
	}
	for _, test := range lists {
		t.Run(test.name, func(t *testing.T) {
			repo := handlerTestRepo(test.db)
			router := chi.NewRouter()
			switch test.name {
			case "products":
				router.Get("/admin/list-products/{page}", repo.ListProducts)
			case "customers":
				router.Get("/admin/list-customers/{page}", repo.ListCustomers)
			case "payments":
				router.Get("/admin/list-payments/{page}", repo.ListPayments)
			case "purchases":
				router.Get("/admin/list-purchases/{page}", repo.ListPurchases)
			default:
				router.Get("/admin/list-users", repo.ListUsers)
			}
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			response := httptest.NewRecorder()
			repo.App.Session.LoadAndSave(router).ServeHTTP(response, request)
			if response.Code != http.StatusOK || response.Body.Len() == 0 {
				t.Fatalf("status = %d, rendered bytes = %d", response.Code, response.Body.Len())
			}
			if test.name != "users" && test.db.page != 2 {
				t.Errorf("requested page = %d, want 2", test.db.page)
			}
		})
	}
}

func TestLogoutDestroysSessionAndRedirects(t *testing.T) {
	repo := handlerTestRepo(&handlerTestDB{})
	request := httptest.NewRequest(http.MethodPost, "/logout", nil)
	response := serveAsLoggedInUser(t, repo, request, repo.Logout)
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/" {
		t.Fatalf("status = %d, location = %q", response.Code, response.Header().Get("Location"))
	}
}

func TestListHandlersRenderEmptyAndRepositoryErrorStates(t *testing.T) {
	tests := []struct {
		name string
		path string
		db   *handlerTestDB
	}{
		{"products empty", "/admin/list-products/1", &handlerTestDB{}},
		{"products error", "/admin/list-products/1", &handlerTestDB{err: errors.New("database unavailable")}},
		{"customers empty", "/admin/list-customers/1", &handlerTestDB{}},
		{"customers error", "/admin/list-customers/1", &handlerTestDB{err: errors.New("database unavailable")}},
		{"payments empty", "/admin/list-payments/1", &handlerTestDB{}},
		{"payments error", "/admin/list-payments/1", &handlerTestDB{err: errors.New("database unavailable")}},
		{"purchases empty", "/admin/list-purchases/1", &handlerTestDB{}},
		{"purchases error", "/admin/list-purchases/1", &handlerTestDB{err: errors.New("database unavailable")}},
		{"users empty", "/admin/list-users", &handlerTestDB{}},
		{"users error", "/admin/list-users", &handlerTestDB{err: errors.New("database unavailable")}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := handlerTestRepo(test.db)
			router := chi.NewRouter()
			switch {
			case strings.Contains(test.path, "list-products"):
				router.Get("/admin/list-products/{page}", repo.ListProducts)
			case strings.Contains(test.path, "list-customers"):
				router.Get("/admin/list-customers/{page}", repo.ListCustomers)
			case strings.Contains(test.path, "list-payments"):
				router.Get("/admin/list-payments/{page}", repo.ListPayments)
			case strings.Contains(test.path, "list-purchases"):
				router.Get("/admin/list-purchases/{page}", repo.ListPurchases)
			default:
				router.Get("/admin/list-users", repo.ListUsers)
			}
			response := httptest.NewRecorder()
			repo.App.Session.LoadAndSave(router).ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))
			if response.Code != http.StatusOK || response.Body.Len() == 0 {
				t.Fatalf("status = %d, rendered bytes = %d", response.Code, response.Body.Len())
			}
		})
	}
}

func TestHandlersRejectBadCredentialsAndRecordFailures(t *testing.T) {
	t.Run("bad login form", func(t *testing.T) {
		db := &handlerTestDB{}
		repo := handlerTestRepo(db)
		request := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("username=&password="))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		repo.App.Session.LoadAndSave(http.HandlerFunc(repo.PostLogin)).ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, want rendered form response", response.Code)
		}
	})

	t.Run("duplicate username", func(t *testing.T) {
		db := &handlerTestDB{user: models.User{Username: "ada"}}
		repo := handlerTestRepo(db)
		request := newMultipartRequest(t, "/admin/signup", map[string]string{
			"firstname": "Ada", "lastname": "Lovelace", "username": "ada",
			"password": "secure-password-123", "repeatPassword": "secure-password-123",
			"accesslevel": "user",
		}, nil)
		response := serveAsLoggedInUser(t, repo, request, repo.PostUser)
		if response.Code != http.StatusSeeOther || db.insertedUsers != 0 {
			t.Fatalf("status = %d, inserted users = %d", response.Code, db.insertedUsers)
		}
	})

	t.Run("invalid payment month", func(t *testing.T) {
		db := &handlerTestDB{}
		repo := handlerTestRepo(db)
		form := url.Values{"customerId": {"C-1"}, "month": {"Neveruary"}, "payingamount": {"10"}}
		request := httptest.NewRequest(http.MethodPost, "/admin/pay", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := serveAsLoggedInUser(t, repo, request, repo.PostPayments)
		if response.Code != http.StatusOK || db.payments != 0 {
			t.Fatalf("status = %d, payments = %d", response.Code, db.payments)
		}
	})

	t.Run("payment customer missing", func(t *testing.T) {
		db := &handlerTestDB{err: errors.New("customer not found")}
		repo := handlerTestRepo(db)
		form := url.Values{"customerId": {"C-1"}, "month": {"January"}, "payingamount": {"10"}}
		request := httptest.NewRequest(http.MethodPost, "/admin/pay", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := serveAsLoggedInUser(t, repo, request, repo.PostPayments)
		if response.Code != http.StatusSeeOther || db.payments != 0 {
			t.Fatalf("status = %d, payments = %d", response.Code, db.payments)
		}
	})

	t.Run("payment repository failure", func(t *testing.T) {
		db := &handlerTestDB{paymentErr: errors.New("payment write failed")}
		repo := handlerTestRepo(db)
		form := url.Values{"customerId": {"C-1"}, "month": {"January"}, "payingamount": {"10"}}
		request := httptest.NewRequest(http.MethodPost, "/admin/pay", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := serveAsLoggedInUser(t, repo, request, repo.PostPayments)
		if response.Code != http.StatusSeeOther || db.payments != 1 {
			t.Fatalf("status = %d, payments = %d", response.Code, db.payments)
		}
	})

	t.Run("purchase repository failure", func(t *testing.T) {
		db := &handlerTestDB{err: errors.New("purchase write failed")}
		repo := handlerTestRepo(db)
		form := url.Values{"serial": {"P-1"}, "quantity": {"2"}}
		request := httptest.NewRequest(http.MethodPost, "/admin/add-purchase", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := serveAsLoggedInUser(t, repo, request, repo.PostPurchase)
		if response.Code != http.StatusSeeOther || db.purchases != 1 {
			t.Fatalf("status = %d, purchases = %d", response.Code, db.purchases)
		}
	})
}
