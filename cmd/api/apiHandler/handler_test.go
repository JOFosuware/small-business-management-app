package apihandler

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi"
	"github.com/jofosuware/small-business-management-app/internal/models"
	"github.com/jofosuware/small-business-management-app/internal/repository"
)

type apiTestDB struct {
	repository.DatabaseRepo
	debts              []models.Item
	payments           []models.Payments
	customer           models.Customer
	due                []models.Customer
	debtsByCustomer    map[string][]models.Item
	paymentsByCustomer map[string][]models.Payments
	products           []models.Product
	customers          []models.Customer
	paymentRows        []models.Payments
	purchaseRows       []models.Purchases
	username           string
	deleteUsersErr     error
	lastPage           int
	err                error
	customerErr        error
	debtErr            error
	paymentsErr        error
	dueErr             error
}

func (db *apiTestDB) CustomerDebt(customerID string) ([]models.Item, error) {
	if debts, ok := db.debtsByCustomer[customerID]; ok {
		return debts, firstAPITestError(db.debtErr, db.err)
	}
	return db.debts, firstAPITestError(db.debtErr, db.err)
}

func (db *apiTestDB) CustomerPayment(customerID string) ([]models.Payments, error) {
	if payments, ok := db.paymentsByCustomer[customerID]; ok {
		return payments, firstAPITestError(db.paymentsErr, db.err)
	}
	return db.payments, firstAPITestError(db.paymentsErr, db.err)
}

func (db *apiTestDB) FetchCustomer(string) (models.Customer, error) {
	return db.customer, firstAPITestError(db.customerErr, db.err)
}

func (db *apiTestDB) CustomersOwingToday() ([]models.Customer, error) {
	return db.due, firstAPITestError(db.dueErr, db.err)
}

func firstAPITestError(primary, fallback error) error {
	if primary != nil {
		return primary
	}
	return fallback
}

func (db *apiTestDB) FetchProductByPage(page int) ([]models.Product, error) {
	db.lastPage = page
	return db.products, db.err
}

func (db *apiTestDB) FetchCustomersByPage(page int) ([]models.Customer, error) {
	db.lastPage = page
	return db.customers, db.err
}

func (db *apiTestDB) FetchPaymentsByPage(page int) ([]models.Payments, error) {
	db.lastPage = page
	return db.paymentRows, db.err
}

func (db *apiTestDB) FetchPurchaseByPage(page int) ([]models.Purchases, error) {
	db.lastPage = page
	return db.purchaseRows, db.err
}

func (db *apiTestDB) FetchUserById(int) (string, error) {
	return db.username, db.err
}

func (db *apiTestDB) DeleteUsers() error {
	return db.deleteUsersErr
}

func apiTestRepository(db *apiTestDB) *Repository {
	return &Repository{
		DB:       db,
		ErrorLog: log.New(io.Discard, "", 0),
		InfoLog:  log.New(io.Discard, "", 0),
	}
}

func TestCalcCustomerDebt(t *testing.T) {
	tests := []struct {
		name        string
		customerID  string
		debts       []models.Item
		payments    []models.Payments
		wantBalance float64
		wantErr     bool
		err         error
	}{
		{
			name:        "subtract payments",
			customerID:  "C-1",
			debts:       []models.Item{{Balance: 100.12}, {Balance: 40}},
			payments:    []models.Payments{{Amount: 25.12}},
			wantBalance: 115,
		},
		{
			name:       "clamp overpayment to zero",
			customerID: "C-1",
			debts:      []models.Item{{Balance: 40}},
			payments:   []models.Payments{{Amount: 50}},
		},
		{name: "missing customer identifier", wantErr: true},
		{name: "no credit sales", customerID: "C-1", wantErr: true},
		{name: "repository failure", customerID: "C-1", err: errors.New("database unavailable"), wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := apiTestRepository(&apiTestDB{
				debts: test.debts, payments: test.payments, err: test.err,
			})
			got, err := repo.CalcCustomerDebt(test.customerID)
			if (err != nil) != test.wantErr {
				t.Fatalf("CalcCustomerDebt() error = %v, wantErr %v", err, test.wantErr)
			}
			if got != test.wantBalance {
				t.Errorf("CalcCustomerDebt() = %v, want %v", got, test.wantBalance)
			}
		})
	}
}

func TestCustomerDebtHandlerReturnsInstallmentCalculation(t *testing.T) {
	db := &apiTestDB{
		debts: []models.Item{{Balance: 100}}, payments: []models.Payments{{Amount: 10}},
		customer: models.Customer{Months: 3},
	}
	handler := chi.NewRouter()
	handler.Post("/api/customer-debt/{id}", apiTestRepository(db).CustomerDebt)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/customer-debt/C-1", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	var got struct {
		Error   bool    `json:"error"`
		Debt    float64 `json:"debt"`
		Payment float64 `json:"payment"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Error || got.Debt != 90 || got.Payment != 30 {
		t.Errorf("unexpected debt response: %+v", got)
	}
}

func TestCustomerOwingTodaySkipsFullyPaidBalances(t *testing.T) {
	db := &apiTestDB{
		due: []models.Customer{{CustomerId: "C-1", Months: 2}, {CustomerId: "C-2", Months: 3}},
		debtsByCustomer: map[string][]models.Item{
			"C-1": {{Balance: 100}}, "C-2": {{Balance: 100}},
		},
		paymentsByCustomer: map[string][]models.Payments{
			"C-1": {{Amount: 25}}, "C-2": {{Amount: 100}},
		},
	}
	handler := chi.NewRouter()
	handler.Get("/owing-today", apiTestRepository(db).CustomerOwingToday)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/owing-today", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	var got []struct {
		Error    bool            `json:"error"`
		Debt     float64         `json:"debt"`
		Payment  float64         `json:"payment"`
		Customer models.Customer `json:"customer"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d due customers, want 1", len(got))
	}
	if got[0].Error || got[0].Debt != 75 || got[0].Payment != 37.5 || got[0].Customer.CustomerId != "C-1" {
		t.Errorf("unexpected due-customer payload: %+v", got[0])
	}
}

func TestListProductByPageDefaultsPageAndRoundsPrice(t *testing.T) {
	db := &apiTestDB{products: []models.Product{{Serial: "P-1", Price: 1.239}}}
	handler := chi.NewRouter()
	handler.Get("/list-products/{page}", apiTestRepository(db).ListProductByPage)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/list-products/0", nil))

	if response.Code != http.StatusOK || db.lastPage != 1 {
		t.Fatalf("status = %d, requested page = %d", response.Code, db.lastPage)
	}
	var got struct {
		Error    bool             `json:"error"`
		Products []models.Product `json:"products"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Error || len(got.Products) != 1 || got.Products[0].Price != 1.24 {
		t.Fatalf("unexpected product page: %+v", got)
	}
}

func TestListCustomersByPageEncodesImages(t *testing.T) {
	db := &apiTestDB{customers: []models.Customer{{CustomerId: "C-1", CustImage: []byte{1, 2, 3}}}}
	handler := chi.NewRouter()
	handler.Get("/list-customers/{page}", apiTestRepository(db).ListCustomersByPage)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/list-customers/2", nil))

	if response.Code != http.StatusOK || db.lastPage != 2 {
		t.Fatalf("status = %d, requested page = %d", response.Code, db.lastPage)
	}
	var got struct {
		Error     bool              `json:"error"`
		Customers []models.Customer `json:"customers"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Error || len(got.Customers) != 1 || got.Customers[0].CustImgString != "AQID" {
		t.Fatalf("unexpected customer page response: %+v", got)
	}
}

func TestListPaymentsByPageRoundsAmountsAndIncludesOperator(t *testing.T) {
	db := &apiTestDB{
		paymentRows: []models.Payments{{Amount: 12.345, UserId: 7}},
		username:    "cashier",
	}
	handler := chi.NewRouter()
	handler.Get("/list-payments/{page}", apiTestRepository(db).ListPaymentsByPage)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/list-payments/3", nil))

	if response.Code != http.StatusOK || db.lastPage != 3 {
		t.Fatalf("status = %d, requested page = %d", response.Code, db.lastPage)
	}
	var got struct {
		Error    bool              `json:"error"`
		User     string            `json:"user"`
		Payments []models.Payments `json:"payments"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Error || got.User != "cashier" || len(got.Payments) != 1 || got.Payments[0].Amount != 12.35 {
		t.Fatalf("unexpected payment page response: %+v", got)
	}
}

func TestListPurchasesByPageRoundsAmounts(t *testing.T) {
	db := &apiTestDB{purchaseRows: []models.Purchases{{Serial: "P-1", Amount: 3.456}}}
	handler := chi.NewRouter()
	handler.Get("/list-purchases/{page}", apiTestRepository(db).ListPurchasesByPage)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/list-purchases/4", nil))

	if response.Code != http.StatusOK || db.lastPage != 4 {
		t.Fatalf("status = %d, requested page = %d", response.Code, db.lastPage)
	}
	var got struct {
		Error     bool               `json:"error"`
		Purchases []models.Purchases `json:"purchases"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Error || len(got.Purchases) != 1 || got.Purchases[0].Amount != 3.46 {
		t.Fatalf("unexpected purchase page response: %+v", got)
	}
}

func TestCustomerDebtHandlerReturnsErrorsForMissingAndPaidCustomers(t *testing.T) {
	tests := []struct {
		name string
		db   *apiTestDB
	}{
		{
			name: "customer has no debt",
			db:   &apiTestDB{},
		},
		{
			name: "customer record cannot be loaded",
			db: &apiTestDB{
				debts:       []models.Item{{Balance: 10}},
				customerErr: errors.New("customer unavailable"),
			},
		},
		{
			name: "customer has completed installments",
			db: &apiTestDB{
				debts:    []models.Item{{Balance: 10}},
				customer: models.Customer{Months: 0},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := chi.NewRouter()
			router.Post("/api/customer-debt/{id}", apiTestRepository(test.db).CustomerDebt)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/customer-debt/C-1", nil))

			var body struct {
				Error   bool   `json:"error"`
				Message string `json:"message"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if !body.Error || body.Message == "" {
				t.Fatalf("expected a descriptive error payload, got %+v", body)
			}
			if response.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("content type = %q", response.Header().Get("Content-Type"))
			}
		})
	}
}

func TestCustomerOwingTodayReturnsServerErrorWhenDataCannotBeCalculated(t *testing.T) {
	tests := []struct {
		name string
		db   *apiTestDB
	}{
		{name: "due customers unavailable", db: &apiTestDB{dueErr: errors.New("database unavailable")}},
		{
			name: "customer balance unavailable",
			db: &apiTestDB{
				due:     []models.Customer{{CustomerId: "C-1"}},
				debtErr: errors.New("database unavailable"),
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := chi.NewRouter()
			router.Get("/owing-today", apiTestRepository(test.db).CustomerOwingToday)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/owing-today", nil))
			if response.Code != http.StatusInternalServerError {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusInternalServerError)
			}
		})
	}
}

func TestPagedAPIHandlersReturnErrorForEmptyAndFailedPages(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		handler func(*Repository) http.HandlerFunc
	}{
		{"products", "/page/{page}", func(repo *Repository) http.HandlerFunc { return repo.ListProductByPage }},
		{"customers", "/page/{page}", func(repo *Repository) http.HandlerFunc { return repo.ListCustomersByPage }},
		{"payments", "/page/{page}", func(repo *Repository) http.HandlerFunc { return repo.ListPaymentsByPage }},
		{"purchases", "/page/{page}", func(repo *Repository) http.HandlerFunc { return repo.ListPurchasesByPage }},
	}
	for _, test := range tests {
		for _, fail := range []bool{false, true} {
			name := "empty"
			db := &apiTestDB{}
			if fail {
				name = "repository error"
				db.err = errors.New("database unavailable")
			}
			t.Run(test.name+"/"+name, func(t *testing.T) {
				router := chi.NewRouter()
				router.Get(test.path, test.handler(apiTestRepository(db)))
				response := httptest.NewRecorder()
				router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/page/1", nil))
				var payload struct {
					Error   bool   `json:"error"`
					Message string `json:"message"`
				}
				if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
					t.Fatal(err)
				}
				if !payload.Error || payload.Message == "" {
					t.Fatalf("expected error payload, got %+v", payload)
				}
			})
		}
	}
}

func TestSystemExpiresReportsUserDeletionResult(t *testing.T) {
	tests := []struct {
		name        string
		err         error
		wantError   bool
		wantMessage string
	}{
		{name: "deletes users", wantMessage: "Users deleted"},
		{name: "reports database failure", err: errors.New("database unavailable"), wantError: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := apiTestRepository(&apiTestDB{deleteUsersErr: test.err})
			response := httptest.NewRecorder()
			repo.SystemExpires(response, httptest.NewRequest(http.MethodPost, "/system-expires", nil))
			var body struct {
				Error   bool   `json:"error"`
				Message string `json:"message"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Error != test.wantError || body.Message != test.wantMessage {
				t.Fatalf("unexpected result: %+v", body)
			}
		})
	}
}
