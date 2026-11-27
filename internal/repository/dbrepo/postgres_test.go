package dbrepo

import (
	"database/sql/driver"
	"math"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jofosuware/small-business-management-app/internal/models"
	"golang.org/x/crypto/bcrypt"
)

func newMockRepository(t *testing.T) (*postgresDBRepo, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		mock.ExpectClose()
		if err := db.Close(); err != nil {
			t.Errorf("close mock database: %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("verify database expectations: %v", err)
		}
	})
	return &postgresDBRepo{DB: db}, mock
}

func TestCreateInitialSuperuserCommitsOnlyForEmptyUserTable(t *testing.T) {
	t.Run("creates the first account", func(t *testing.T) {
		repo, mock := newMockRepository(t)
		user := models.User{
			FirstName: "Ada", LastName: "Lovelace", Username: "ada", Password: "hashed",
			AccessLevel: "superuser", Image: []byte{1, 2}, CreatedAt: time.Now(), UpdatedAt: time.Now(),
		}
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta("select pg_advisory_xact_lock(805306368, 1)")).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectQuery(regexp.QuoteMeta("select exists(select 1 from users)")).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
		mock.ExpectExec(regexp.QuoteMeta(
			`insert into users (first_name, last_name, user_name, password, user_image, access_level, created_at, updated_at)
		 values ($1, $2, $3, $4, $5, $6, $7, $8)`,
		)).WithArgs(user.FirstName, user.LastName, user.Username, user.Password, user.Image,
			user.AccessLevel, user.CreatedAt, user.UpdatedAt).
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()

		created, err := repo.CreateInitialSuperuser(user)
		if err != nil || !created {
			t.Fatalf("CreateInitialSuperuser() = %t, %v; want true, nil", created, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("refuses bootstrap when any account exists", func(t *testing.T) {
		repo, mock := newMockRepository(t)
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta("select pg_advisory_xact_lock(805306368, 1)")).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectQuery(regexp.QuoteMeta("select exists(select 1 from users)")).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
		mock.ExpectRollback()

		created, err := repo.CreateInitialSuperuser(models.User{Username: "attacker"})
		if err != nil || created {
			t.Fatalf("CreateInitialSuperuser() = %t, %v; want false, nil", created, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}

func TestUserRepositoryMethods(t *testing.T) {
	t.Run("fetch user and authenticate password", func(t *testing.T) {
		repo, mock := newMockRepository(t)
		hash, err := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
		if err != nil {
			t.Fatal(err)
		}
		createdAt := time.Now()
		updatedAt := createdAt.Add(time.Minute)
		rows := sqlmock.NewRows([]string{
			"id", "first_name", "last_name", "user_name", "password", "access_level",
			"password_reset_required", "user_image", "created_at", "updated_at",
		}).AddRow(3, "Ada", "Lovelace", "ada", string(hash), "superuser", false,
			[]byte{1, 2}, createdAt, updatedAt)
		mock.ExpectQuery(`select\s+id, first_name, last_name, user_name, password, access_level, password_reset_required,\s+user_image, created_at, updated_at\s+from users where user_name = \$1`).
			WithArgs("ada").WillReturnRows(rows)

		user, err := repo.Authenticate("ada", "correct-password")
		if err != nil {
			t.Fatal(err)
		}
		if user.ID != 3 || user.Username != "ada" || user.AccessLevel != "superuser" ||
			user.PasswordResetRequired || string(user.Image) != string([]byte{1, 2}) {
			t.Fatalf("unexpected authenticated user: %+v", user)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("rejects incorrect password", func(t *testing.T) {
		repo, mock := newMockRepository(t)
		hash, err := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
		if err != nil {
			t.Fatal(err)
		}
		mock.ExpectQuery(`select\s+id, first_name, last_name, user_name, password, access_level, password_reset_required,\s+user_image, created_at, updated_at\s+from users where user_name = \$1`).
			WithArgs("ada").
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "first_name", "last_name", "user_name", "password", "access_level",
				"password_reset_required", "user_image", "created_at", "updated_at",
			}).AddRow(3, "Ada", "Lovelace", "ada", string(hash), "user", false, nil, time.Now(), time.Now()))
		if _, err := repo.Authenticate("ada", "wrong-password"); err == nil {
			t.Fatal("Authenticate accepted an incorrect password")
		}
	})

	t.Run("insert and reset user", func(t *testing.T) {
		repo, mock := newMockRepository(t)
		user := models.User{
			FirstName: "Ada", LastName: "Lovelace", Username: "ada", Password: "hash",
			AccessLevel: "user", Image: []byte{4}, CreatedAt: time.Now(), UpdatedAt: time.Now(),
		}
		user.PasswordResetRequired = true
		mock.ExpectQuery(`insert into users \(first_name, last_name, user_name,\s+password, user_image, access_level, password_reset_required, created_at, updated_at\)\s+values \(\$1, \$2, \$3, \$4, \$5, \$6, \$7, \$8, \$9\) returning id`).
			WithArgs(user.FirstName, user.LastName, user.Username, user.Password, user.Image,
				user.AccessLevel, user.PasswordResetRequired, user.CreatedAt, user.UpdatedAt).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(4))
		id, err := repo.InsertUser(user)
		if err != nil || id != 4 {
			t.Fatalf("InsertUser() = %d, %v; want 4, nil", id, err)
		}

		mock.ExpectExec(`update users\s+set password = \$1, password_reset_required = false, updated_at = \$2\s+where id = \$3`).
			WithArgs("new-hash", sqlmock.AnyArg(), 4).
			WillReturnResult(sqlmock.NewResult(0, 1))
		if err := repo.ResetUser(models.User{ID: 4, Password: "new-hash"}); err != nil {
			t.Fatal(err)
		}

		mock.ExpectExec(`update users\s+set password = \$1, password_reset_required = false, updated_at = \$2\s+where id = \$3`).
			WithArgs("missing-hash", sqlmock.AnyArg(), 999).
			WillReturnResult(sqlmock.NewResult(0, 0))
		if err := repo.ResetUser(models.User{ID: 999, Password: "missing-hash"}); err == nil {
			t.Fatal("ResetUser succeeded when no user was updated")
		}
	})
}

func TestProductRepositoryCRUDAndPagination(t *testing.T) {
	repo, mock := newMockRepository(t)
	product := models.Product{
		ID: 2, Serial: "P-1", Name: "Widget", Description: "Description",
		Price: 3.5, Units: 4, UserId: 7,
	}
	mock.ExpectQuery(`insert into products \(serial, name, description, price, units, user_id, created_at, updated_at\)\s+values \(\$1, \$2, \$3, \$4, \$5, \$6, \$7, \$8\)\s+returning id, serial, name, description, price, units, user_id`).
		WithArgs(product.Serial, product.Name, product.Description, product.Price, product.Units, product.UserId, sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id", "serial", "name", "description", "price", "units", "user_id"}).
			AddRow(product.ID, product.Serial, product.Name, product.Description, product.Price, product.Units, product.UserId))
	inserted, err := repo.InsertProduct(product)
	if err != nil || inserted.ID != product.ID || inserted.Serial != product.Serial {
		t.Fatalf("InsertProduct() = %+v, %v", inserted, err)
	}

	mock.ExpectQuery(regexp.QuoteMeta("select id, serial, name, description, price, units from products where serial = $1")).
		WithArgs(product.Serial).
		WillReturnRows(sqlmock.NewRows([]string{"id", "serial", "name", "description", "price", "units"}).
			AddRow(product.ID, product.Serial, product.Name, product.Description, product.Price, product.Units))
	fetched, err := repo.FetchProduct(product.Serial)
	if err != nil || fetched.ID != product.ID || fetched.Units != product.Units {
		t.Fatalf("FetchProduct() = %+v, %v", fetched, err)
	}

	mock.ExpectExec(`update\s+products set name = \$1, description = \$2, price = \$3, units = \$4, user_id = \$5,\s+updated_at = \$6\s+where\s+id = \$7`).
		WithArgs(product.Name, product.Description, product.Price, product.Units, product.UserId, sqlmock.AnyArg(), product.ID).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.UpdateProduct(product); err != nil {
		t.Fatal(err)
	}
	mock.ExpectExec(`update\s+products set units = units - \$1, user_id = \$2, updated_at = \$3\s+where\s+serial = \$4`).
		WithArgs(product.Units, product.UserId, sqlmock.AnyArg(), product.Serial).WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.DecreaseQuantity(product); err != nil {
		t.Fatal(err)
	}
	mock.ExpectExec(`update\s+products set units = units \+ \$1, user_id = \$2, updated_at = \$3\s+where\s+serial = \$4`).
		WithArgs(product.Units, product.UserId, sqlmock.AnyArg(), product.Serial).WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.IncreaseQuantity(product); err != nil {
		t.Fatal(err)
	}
	mock.ExpectExec(regexp.QuoteMeta("delete from products where serial = $1")).
		WithArgs(product.Serial).WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.DeleteProduct(product.Serial); err != nil {
		t.Fatal(err)
	}

	productRows := func() *sqlmock.Rows {
		return sqlmock.NewRows([]string{"id", "serial", "name", "description", "price", "units", "user_id", "created_at", "updated_at"}).
			AddRow(product.ID, product.Serial, product.Name, product.Description, product.Price, product.Units, product.UserId, time.Now(), time.Now())
	}
	mock.ExpectQuery(regexp.QuoteMeta("select * from products")).WillReturnRows(productRows())
	all, err := repo.FetchAllProduct()
	if err != nil || len(all) != 1 || all[0].Serial != "P-1" {
		t.Fatalf("FetchAllProduct() = %+v, %v", all, err)
	}
	mock.ExpectQuery(regexp.QuoteMeta("select * from products order by serial limit $1 offset $2")).
		WithArgs(6, 6).WillReturnRows(productRows())
	paged, err := repo.FetchProductByPage(2)
	if err != nil || len(paged) != 1 || paged[0].ID != product.ID {
		t.Fatalf("FetchProductByPage() = %+v, %v", paged, err)
	}
}

func TestCustomerAndWitnessRepositoryMethods(t *testing.T) {
	repo, mock := newMockRepository(t)
	now := time.Now()
	customer := models.Customer{
		ID: 1, CustomerId: "C-1", IDType: "passport", FirstName: "Ada", LastName: "Lovelace",
		HouseAddress: "1 Main Street", Phone: 1234567, Status: "on_contract", Location: "Accra",
		Landmark: "Market", Agreement: "Agreed", Months: 6, UserId: 7,
		CustImage: []byte{1}, CardImage: []byte{2}, CreatedAt: now, UpdatedAt: now,
	}
	customerColumns := []string{
		"id", "customer_id", "id_type", "first_name", "last_name", "house_address", "phone",
		"contract_status", "location", "landmark", "agreement", "months", "user_id",
		"created_at", "updated_at", "cust_image", "card_image",
	}
	mock.ExpectQuery(`select\s+id, customer_id, id_type, first_name, last_name, house_address, phone, contract_status,\s+location, landmark, agreement, months, user_id, created_at, updated_at, cust_image, card_image\s+from\s+customers where customer_id = \$1`).
		WithArgs(customer.CustomerId).
		WillReturnRows(sqlmock.NewRows(customerColumns).AddRow(
			customer.ID, customer.CustomerId, customer.IDType, customer.FirstName, customer.LastName,
			customer.HouseAddress, customer.Phone, customer.Status, customer.Location, customer.Landmark,
			customer.Agreement, customer.Months, customer.UserId, customer.CreatedAt, customer.UpdatedAt,
			customer.CustImage, customer.CardImage,
		))
	fetched, err := repo.FetchCustomer(customer.CustomerId)
	if err != nil || fetched.CustomerId != customer.CustomerId || fetched.Months != 6 ||
		string(fetched.CustImage) != string(customer.CustImage) {
		t.Fatalf("FetchCustomer() = %+v, %v", fetched, err)
	}

	mock.ExpectExec(`insert into customers\s+\(customer_id, cust_image, id_type, card_image, first_name, last_name, house_address, phone, location,\s+landmark, contract_status, months, agreement, user_id, created_at, updated_at, next_payment_date\)\s+values\s+\(\$1, \$2, \$3, \$4, \$5, \$6, \$7, \$8, \$9, \$10, \$11, \$12, \$13, \$14, \$15, \$16,\s+\$15::date \+ INTERVAL '1 month'\)`).
		WithArgs(customer.CustomerId, customer.CustImage, customer.IDType, customer.CardImage,
			customer.FirstName, customer.LastName, customer.HouseAddress, customer.Phone,
			customer.Location, customer.Landmark, customer.Status, customer.Months, customer.Agreement,
			customer.UserId, sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.InsertCustomer(customer); err != nil {
		t.Fatal(err)
	}

	mock.ExpectExec(`update\s+customers set customer_id = \$1, id_type = \$2, first_name = \$3, last_name = \$4,\s+house_address = \$5, phone = \$6, location = \$7, landmark= \$8, contract_status = \$9, agreement = \$10,\s+user_id = \$11, updated_at = \$12, cust_image = \$13, card_image = \$14, months = \$15\s+where\s+customer_id = \$16`).
		WithArgs(customer.CustomerId, customer.IDType, customer.FirstName, customer.LastName,
			customer.HouseAddress, customer.Phone, customer.Location, customer.Landmark, customer.Status,
			customer.Agreement, customer.UserId, sqlmock.AnyArg(), customer.CustImage, customer.CardImage,
			customer.Months, customer.CustomerId).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.UpdateCustomer(customer); err != nil {
		t.Fatal(err)
	}
	mock.ExpectExec(`update customers set contract_status = \$1, user_id = \$2, updated_at = \$3 where customer_id = \$4`).
		WithArgs(customer.Status, customer.UserId, sqlmock.AnyArg(), customer.CustomerId).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.UpdateContactStatus(customer); err != nil {
		t.Fatal(err)
	}

	witness := models.Witness{
		ID: 2, CustomerId: "C-1", FirstName: "Grace", LastName: "Hopper", Phone: 2345678,
		Terms: "Agreed", Image: []byte{3}, UserId: 7, CreatedAt: now, UpdatedAt: now,
	}
	witnessColumns := []string{"id", "customer_id", "first_name", "last_name", "phone", "terms", "user_id", "created_at", "updated_at"}
	mock.ExpectQuery(`select\s+id, customer_id, first_name, last_name, phone, terms, user_id, created_at, updated_at\s+from\s+witness where customer_id = \$1`).
		WithArgs(witness.CustomerId).
		WillReturnRows(sqlmock.NewRows(witnessColumns).AddRow(
			witness.ID, witness.CustomerId, witness.FirstName, witness.LastName, witness.Phone,
			witness.Terms, witness.UserId, witness.CreatedAt, witness.UpdatedAt,
		))
	fetchedWitness, err := repo.FetchWitness(witness.CustomerId)
	if err != nil || fetchedWitness.ID != witness.ID || fetchedWitness.FirstName != witness.FirstName {
		t.Fatalf("FetchWitness() = %+v, %v", fetchedWitness, err)
	}
	mock.ExpectQuery(`insert into witness\s+\(customer_id, first_name, last_name, phone, terms, witness_image, user_id, created_at, updated_at\)\s+values\s+\(\$1, \$2, \$3, \$4, \$5, \$6, \$7, \$8, \$9\)\s+returning\s+id, customer_id, first_name, last_name, phone, terms, witness_image`).
		WithArgs(witness.CustomerId, witness.FirstName, witness.LastName, witness.Phone,
			witness.Terms, witness.Image, witness.UserId, sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id", "customer_id", "first_name", "last_name", "phone", "terms", "witness_image"}).
			AddRow(witness.ID, witness.CustomerId, witness.FirstName, witness.LastName, witness.Phone, witness.Terms, witness.Image))
	insertedWitness, err := repo.InsertWitnessData(witness)
	if err != nil || insertedWitness.ID != witness.ID || string(insertedWitness.Image) != string(witness.Image) {
		t.Fatalf("InsertWitnessData() = %+v, %v", insertedWitness, err)
	}
	mock.ExpectExec(`update\s+witness set first_name = \$1, last_name = \$2, phone = \$3, terms = \$4, witness_image = \$5,\s+user_id = \$6, updated_at = \$7\s+where\s+customer_id = \$8`).
		WithArgs(witness.FirstName, witness.LastName, witness.Phone, witness.Terms, witness.Image,
			witness.UserId, sqlmock.AnyArg(), witness.CustomerId).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.UpdateWitness(witness); err != nil {
		t.Fatal(err)
	}
}

func TestCreditItemAndPaymentRepositoryMethods(t *testing.T) {
	repo, mock := newMockRepository(t)
	item := models.Item{
		CustomerId: "C-1", Serial: "P-1", Price: 10, Quantity: 2, Deposit: 5, Balance: 15, UserId: 7,
	}
	mock.ExpectExec(`insert into\s+purchased_oncredit\s+\(customer_id, serial, price, quantity, deposit, balance, user_id, created_at, updated_at\)\s+values\s+\(\$1, \$2, \$3, \$4, \$5, \$6, \$7, \$8, \$9\)`).
		WithArgs(item.CustomerId, item.Serial, item.Price, item.Quantity, item.Deposit, item.Balance,
			item.UserId, sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.InsertItem(item); err != nil {
		t.Fatal(err)
	}
	mock.ExpectExec(`update\s+purchased_oncredit set serial = \$1, price = \$2, quantity = \$3,\s+deposit = \$4, balance = \$5, user_id = \$6, updated_at = \$7\s+where\s+customer_id = \$8\s+AND\s+serial = \$9`).
		WithArgs(item.Serial, item.Price, item.Quantity, item.Deposit, item.Balance,
			item.UserId, sqlmock.AnyArg(), item.CustomerId, item.Serial).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.UpdateItem(item); err != nil {
		t.Fatal(err)
	}
	mock.ExpectExec(`update\s+purchased_oncredit set\s+customer_id = \$1, deposit = \$2, balance = \$3, user_id = \$4, updated_at = \$5\s+where\s+customer_id = \$6\s+AND\s+serial = \$7`).
		WithArgs(item.CustomerId, item.Deposit, item.Balance, item.UserId, sqlmock.AnyArg(), item.CustomerId, item.Serial).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.UpdateBalance(item); err != nil {
		t.Fatal(err)
	}

	mock.ExpectQuery(`SELECT\s+customer_id, serial, price, quantity, deposit, balance\s+FROM\s+purchased_oncredit\s+WHERE\s+customer_id = \$1`).
		WithArgs(item.CustomerId).
		WillReturnRows(sqlmock.NewRows([]string{"customer_id", "serial", "price", "quantity", "deposit", "balance"}).
			AddRow(item.CustomerId, item.Serial, item.Price, item.Quantity, item.Deposit, item.Balance))
	debts, err := repo.CustomerDebt(item.CustomerId)
	if err != nil || len(debts) != 1 || debts[0].Balance != item.Balance {
		t.Fatalf("CustomerDebt() = %+v, %v", debts, err)
	}

	payment := models.Payments{CustomerId: "C-1", Month: "January", Amount: 5, UserId: 7}
	mock.ExpectExec(`insert into\s+payments\s+\(customer_id, month, amount, payment_date, user_id, created_at, updated_at\)\s+values\s+\(\$1, \$2, \$3, \$4, \$5, \$6, \$7\)`).
		WithArgs(payment.CustomerId, payment.Month, payment.Amount, sqlmock.AnyArg(), payment.UserId,
			sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.InsertPayment(payment); err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery(`SELECT\s+customer_id, month, amount, payment_date, created_at, updated_at\s+FROM\s+payments\s+WHERE\s+customer_id = \$1`).
		WithArgs(payment.CustomerId).
		WillReturnRows(sqlmock.NewRows([]string{"customer_id", "month", "amount", "payment_date", "created_at", "updated_at"}).
			AddRow(payment.CustomerId, payment.Month, payment.Amount, time.Now(), time.Now(), time.Now()))
	payments, err := repo.CustomerPayment(payment.CustomerId)
	if err != nil || len(payments) != 1 || payments[0].Amount != payment.Amount {
		t.Fatalf("CustomerPayment() = %+v, %v", payments, err)
	}
}

func TestRepositoryListAndLookupMethods(t *testing.T) {
	repo, mock := newMockRepository(t)
	now := time.Now()

	customerColumns := []string{
		"customer_id", "first_name", "last_name", "phone", "house_address", "location",
		"landmark", "contract_status", "months", "user_id", "created_at", "updated_at",
	}
	customerRow := []driver.Value{"C-1", "Ada", "Lovelace", 1234567, "1 Main Street",
		"Accra", "Market", "on_contract", 6, 7, now, now}
	mock.ExpectQuery(`select\s+customer_id, first_name, last_name,phone, house_address, location, landmark,\s+contract_status, months, user_id, created_at, updated_at\s+from customers order by customer_id`).
		WillReturnRows(sqlmock.NewRows(customerColumns).AddRow(customerRow...))
	customers, err := repo.FetchAllCustomers()
	if err != nil || len(customers) != 1 || customers[0].CustomerId != "C-1" {
		t.Fatalf("FetchAllCustomers() = %+v, %v", customers, err)
	}

	customerPageColumns := []string{
		"customer_id", "cust_image", "first_name", "last_name", "phone", "house_address", "location",
		"landmark", "contract_status", "months", "user_id", "created_at", "updated_at",
	}
	mock.ExpectQuery(`select\s+customer_id, cust_image, first_name, last_name,phone, house_address, location, landmark,\s+contract_status, months, user_id, created_at, updated_at\s+from customers order by customer_id limit \$1 offset \$2`).
		WithArgs(6, 6).
		WillReturnRows(sqlmock.NewRows(customerPageColumns).AddRow(
			"C-1", []byte{1}, "Ada", "Lovelace", 1234567, "1 Main Street", "Accra", "Market",
			"on_contract", 6, 7, now, now,
		))
	customerPage, err := repo.FetchCustomersByPage(2)
	if err != nil || len(customerPage) != 1 || string(customerPage[0].CustImage) != string([]byte{1}) {
		t.Fatalf("FetchCustomersByPage() = %+v, %v", customerPage, err)
	}

	mock.ExpectQuery(`select customer_id, month, amount, payment_date, user_id from payments`).
		WillReturnRows(sqlmock.NewRows([]string{"customer_id", "month", "amount", "payment_date", "user_id"}).
			AddRow("C-1", "January", 10.0, now, 7))
	allPayments, err := repo.FetchAllPayment()
	if err != nil || len(allPayments) != 1 || allPayments[0].UserId != 7 {
		t.Fatalf("FetchAllPayment() = %+v, %v", allPayments, err)
	}
	mock.ExpectQuery(`select\s+customer_id, month, amount, payment_date, user_id, created_at, updated_at\s+from payments order by customer_id limit \$1 offset \$2`).
		WithArgs(2, 2).
		WillReturnRows(sqlmock.NewRows([]string{"customer_id", "month", "amount", "payment_date", "user_id", "created_at", "updated_at"}).
			AddRow("C-1", "January", 10.0, now, 7, now, now))
	paymentPage, err := repo.FetchPaymentsByPage(2)
	if err != nil || len(paymentPage) != 1 || paymentPage[0].Amount != 10 {
		t.Fatalf("FetchPaymentsByPage() = %+v, %v", paymentPage, err)
	}

	mock.ExpectQuery(`select serial, quantity, user_id, created_at from purchases`).
		WillReturnRows(sqlmock.NewRows([]string{"serial", "quantity", "user_id", "created_at"}).
			AddRow("P-1", 2, 7, now))
	allPurchases, err := repo.FetchAllPurchase()
	if err != nil || len(allPurchases) != 1 || allPurchases[0].Quantity != 2 {
		t.Fatalf("FetchAllPurchase() = %+v, %v", allPurchases, err)
	}
	mock.ExpectQuery(`select serial, quantity, user_id, updated_at\s+from purchases order by serial limit \$1 offset \$2`).
		WithArgs(2, 2).
		WillReturnRows(sqlmock.NewRows([]string{"serial", "quantity", "user_id", "updated_at"}).
			AddRow("P-1", 2, 7, now))
	purchasePage, err := repo.FetchPurchaseByPage(2)
	if err != nil || len(purchasePage) != 1 || purchasePage[0].Serial != "P-1" {
		t.Fatalf("FetchPurchaseByPage() = %+v, %v", purchasePage, err)
	}

	mock.ExpectQuery(`select\s+first_name, last_name, user_name, access_level, created_at from users`).
		WillReturnRows(sqlmock.NewRows([]string{"first_name", "last_name", "user_name", "access_level", "created_at"}).
			AddRow("Ada", "Lovelace", "ada", "superuser", now))
	users, err := repo.FetchAllUsers()
	if err != nil || len(users) != 1 || users[0].Username != "ada" {
		t.Fatalf("FetchAllUsers() = %+v, %v", users, err)
	}
	mock.ExpectQuery(`select user_name from users where id=\$1`).
		WithArgs(7).WillReturnRows(sqlmock.NewRows([]string{"user_name"}).AddRow("ada"))
	username, err := repo.FetchUserById(7)
	if err != nil || username != "ada" {
		t.Fatalf("FetchUserById() = %q, %v", username, err)
	}

	mock.ExpectQuery(`select customer_id, first_name, last_name, phone, house_address, location, landmark,\s+contract_status, months, user_id, created_at, updated_at\s+from customers\s+where contract_status = 'on_contract' and next_payment_date <= current_date\s+order by next_payment_date, customer_id`).
		WillReturnRows(sqlmock.NewRows(customerColumns).AddRow(customerRow...))
	dueCustomers, err := repo.CustomersOwingToday()
	if err != nil || len(dueCustomers) != 1 || dueCustomers[0].CustomerId != "C-1" {
		t.Fatalf("CustomersOwingToday() = %+v, %v", dueCustomers, err)
	}
}

func TestPurchaseAndMaintenanceRepositoryMethods(t *testing.T) {
	repo, mock := newMockRepository(t)
	purchase := models.Purchases{Serial: "P-1", Quantity: 2, Amount: 12.5, UserId: 7}
	mock.ExpectQuery(`insert into purchases\s+\(serial, quantity, amount, user_id, created_at, updated_at\)\s+values\s+\(\$1, \$2, \$3, \$4, \$5, \$6\)\s+returning id`).
		WithArgs(purchase.Serial, purchase.Quantity, purchase.Amount, purchase.UserId, sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(15))
	id, err := repo.InsertPurchase(purchase)
	if err != nil || id != 15 {
		t.Fatalf("InsertPurchase() = %d, %v", id, err)
	}

	mock.ExpectExec(regexp.QuoteMeta("delete from purchases where id = $1")).
		WithArgs(15).WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.DeletePurchase(15); err != nil {
		t.Fatal(err)
	}

	mock.ExpectExec(regexp.QuoteMeta("delete from users where user_name <> 'jofosuware'")).
		WillReturnResult(sqlmock.NewResult(0, 2))
	if err := repo.DeleteUsers(); err != nil {
		t.Fatal(err)
	}

	mock.ExpectQuery(regexp.QuoteMeta("SELECT table_name FROM information_schema.tables WHERE table_schema = 'public'")).
		WillReturnRows(sqlmock.NewRows([]string{"table_name"}).AddRow("products").AddRow("customers"))
	tables, err := repo.ListTables()
	if err != nil || len(tables) != 2 || tables[0] != "products" || tables[1] != "customers" {
		t.Fatalf("ListTables() = %v, %v", tables, err)
	}

	mock.ExpectExec(regexp.QuoteMeta("DROP TABLE products CASCADE")).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(regexp.QuoteMeta("DROP TABLE customers CASCADE")).
		WillReturnResult(sqlmock.NewResult(0, 0))
	if err := repo.DropTables([]string{"products", "customers"}); err != nil {
		t.Fatal(err)
	}
}

func TestRepositoryConstructorsRetainDatabase(t *testing.T) {
	repo, mock := newMockRepository(t)
	constructed := NewDB(repo.DB)
	postgresRepo, ok := constructed.(*postgresDBRepo)
	if !ok || postgresRepo.DB != repo.DB {
		t.Fatal("NewDB did not preserve the database connection")
	}

	constructed = NewPostgresRepo(repo.DB, nil)
	postgresRepo, ok = constructed.(*postgresDBRepo)
	if !ok || postgresRepo.DB != repo.DB {
		t.Fatal("NewPostgresRepo did not preserve the database connection")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRecordCreditSaleCalculatesAmountsAndCommitsStockUpdate(t *testing.T) {
	repo, mock := newMockRepository(t)
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("select contract_status from customers where customer_id = $1 for update")).
		WithArgs("C-1").WillReturnRows(sqlmock.NewRows([]string{"contract_status"}).AddRow("on_contract"))
	mock.ExpectQuery(regexp.QuoteMeta("select price from products where serial = $1 for update")).
		WithArgs("P-1").WillReturnRows(sqlmock.NewRows([]string{"price"}).AddRow(19.995))
	mock.ExpectExec(`update products\s+set units = units - \$1, user_id = \$2, updated_at = \$3\s+where serial = \$4 and units >= \$1`).
		WithArgs(2, 7, sqlmock.AnyArg(), "P-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`insert into purchased_oncredit\s+\(customer_id, serial, price, quantity, deposit, balance, user_id, created_at, updated_at\)\s+values \(\$1, \$2, \$3, \$4, \$5, \$6, \$7, \$8, \$9\)\s+returning id`).
		WithArgs("C-1", "P-1", 19.995, 2, 10.01, 29.98, 7, sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(31))
	mock.ExpectCommit()

	item, err := repo.RecordCreditSale(models.Item{
		CustomerId: "C-1", Serial: "P-1", Quantity: 2, Deposit: 10.006, UserId: 7,
	})
	if err != nil {
		t.Fatal(err)
	}
	if item.ID != 31 || item.Price != 19.995 || item.Total != 39.99 ||
		item.Deposit != 10.01 || item.Balance != 29.98 {
		t.Fatalf("unexpected recorded sale: %+v", item)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRecordCreditSaleRollsBackOnInactiveContract(t *testing.T) {
	repo, mock := newMockRepository(t)
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("select contract_status from customers where customer_id = $1 for update")).
		WithArgs("C-1").WillReturnRows(sqlmock.NewRows([]string{"contract_status"}).AddRow("off_contract"))
	mock.ExpectRollback()

	_, err := repo.RecordCreditSale(models.Item{CustomerId: "C-1", Serial: "P-1", Quantity: 1})
	if err == nil {
		t.Fatal("RecordCreditSale accepted a customer without an active contract")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateCreditSaleLocksAndUpdatesSelectedCreditSale(t *testing.T) {
	repo, mock := newMockRepository(t)
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("select contract_status from customers where customer_id = $1 for update")).
		WithArgs("C-1").WillReturnRows(sqlmock.NewRows([]string{"contract_status"}).AddRow("on_contract"))
	mock.ExpectQuery(regexp.QuoteMeta(
		`select serial, quantity from purchased_oncredit
		 where customer_id = $1 and id = $2 for update`,
	)).WithArgs("C-1", 8).
		WillReturnRows(sqlmock.NewRows([]string{"serial", "quantity"}).AddRow("P-1", 2))
	mock.ExpectQuery(regexp.QuoteMeta("select price, units from products where serial = $1 for update")).
		WithArgs("P-1").WillReturnRows(sqlmock.NewRows([]string{"price", "units"}).AddRow(10.0, 1))
	mock.ExpectQuery(regexp.QuoteMeta("select price, units from products where serial = $1 for update")).
		WithArgs("P-2").WillReturnRows(sqlmock.NewRows([]string{"price", "units"}).AddRow(5.0, 10))
	mock.ExpectExec(`update products set units = units \+ \$1, user_id = \$2, updated_at = \$3\s+where serial = \$4`).
		WithArgs(2, 7, sqlmock.AnyArg(), "P-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`update products set units = units - \$1, user_id = \$2, updated_at = \$3\s+where serial = \$4 and units >= \$1`).
		WithArgs(4, 7, sqlmock.AnyArg(), "P-2").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`update purchased_oncredit\s+set serial = \$1, price = \$2, quantity = \$3, deposit = \$4, balance = \$5,\s+user_id = \$6, updated_at = \$7\s+where customer_id = \$8 and id = \$9`).
		WithArgs("P-2", 5.0, 4, 10.0, 10.0, 7, sqlmock.AnyArg(), "C-1", 8).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	item, err := repo.UpdateCreditSale(models.Item{
		ID: 8, CustomerId: "C-1", Serial: "P-2", Quantity: 4, Deposit: 10, UserId: 7,
	})
	if err != nil {
		t.Fatal(err)
	}
	if item.ID != 8 || item.Serial != "P-2" || item.Price != 5 || item.Total != 20 || item.Balance != 10 {
		t.Fatalf("unexpected updated sale: %+v", item)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRecordPaymentValidatesAndCommitsInstallment(t *testing.T) {
	repo, mock := newMockRepository(t)
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("select contract_status from customers where customer_id = $1 for update")).
		WithArgs("C-1").WillReturnRows(sqlmock.NewRows([]string{"contract_status"}).AddRow("on_contract"))
	mock.ExpectQuery(regexp.QuoteMeta(
		`select coalesce((select sum(balance) from purchased_oncredit where customer_id = $1), 0),
			        coalesce((select sum(amount) from payments where customer_id = $1), 0)`,
	)).WithArgs("C-1").
		WillReturnRows(sqlmock.NewRows([]string{"item_balance", "payments"}).AddRow(100.0, 0.0))
	mock.ExpectExec(regexp.QuoteMeta(
		`insert into payments
			 (customer_id, month, amount, payment_date, user_id, created_at, updated_at)
			 values ($1, $2, $3, $4, $5, $6, $7)`,
	)).WithArgs("C-1", "January", 100.0, sqlmock.AnyArg(), 7, sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(regexp.QuoteMeta(
		`update customers
			 set months = greatest(months - 1, 0),
			     next_payment_date = coalesce(next_payment_date, current_date) + interval '1 month',
			     contract_status = case when $1 then 'off_contract' else contract_status end,
			     user_id = $2, updated_at = $3
			 where customer_id = $4`,
	)).WithArgs(true, 7, sqlmock.AnyArg(), "C-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	completed, err := repo.RecordPayment(models.Payments{CustomerId: "C-1", Month: "January", Amount: 100, UserId: 7})
	if err != nil || !completed {
		t.Fatalf("RecordPayment() = %t, %v; want true, nil", completed, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRecordPaymentRejectsInvalidAmountsWithoutOpeningTransaction(t *testing.T) {
	repo, mock := newMockRepository(t)
	for _, amount := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		if _, err := repo.RecordPayment(models.Payments{CustomerId: "C-1", Amount: amount}); err == nil {
			t.Errorf("RecordPayment accepted amount %v", amount)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRecordPurchaseCalculatesCostAndCommitsInventory(t *testing.T) {
	repo, mock := newMockRepository(t)
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("select price from products where serial = $1 for update")).
		WithArgs("P-1").WillReturnRows(sqlmock.NewRows([]string{"price"}).AddRow(4.567))
	mock.ExpectExec(`update products\s+set units = units - \$1, user_id = \$2, updated_at = \$3\s+where serial = \$4 and units >= \$1`).
		WithArgs(3, 7, sqlmock.AnyArg(), "P-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(
		`insert into purchases (serial, quantity, amount, user_id, created_at, updated_at)
			 values ($1, $2, $3, $4, $5, $6)`,
	)).WithArgs("P-1", 3, 13.7, 7, sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	err := repo.RecordPurchase(models.Purchases{Serial: "P-1", Quantity: 3, UserId: 7})
	if err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRecordPurchaseRejectsInvalidQuantityBeforeTransaction(t *testing.T) {
	repo, mock := newMockRepository(t)
	if err := repo.RecordPurchase(models.Purchases{Serial: "P-1", Quantity: 0}); err == nil {
		t.Fatal("RecordPurchase accepted a non-positive quantity")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
