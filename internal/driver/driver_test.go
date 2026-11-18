package driver

import "testing"

func TestConnectSQLReturnsErrorWhenPostgresIsUnavailable(t *testing.T) {
	_, err := ConnectSQL("postgres://127.0.0.1:1/test?sslmode=disable")
	if err == nil {
		t.Fatal("ConnectSQL succeeded with an unavailable database")
	}
}
