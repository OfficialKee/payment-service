package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type failingRepository struct{}

func (failingRepository) Save(context.Context, Payment) error {
	return errors.New("simulated storage failure")
}

func TestCreatePaymentStorageFailure(t *testing.T) {
	handler := Handler{
		service: PaymentService{repository: failingRepository{}},
	}
	body := `{"amount_cents":1250,"currency":"USD","client_reference":"invoice_demo_001"}`
	req := httptest.NewRequest(http.MethodPost, "/payments", strings.NewReader(body))
	rec := httptest.NewRecorder()

	handler.CreatePayment(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"error":"internal server error"}` {
		t.Errorf("unexpected response body: %s", got)
	}
}

func TestInvalidJSON(t *testing.T) {
	handler := Handler{
		service: PaymentService{repository: failingRepository{}},
	}
	req := httptest.NewRequest(http.MethodPost, "/payments", strings.NewReader("invalid json"))
	rec := httptest.NewRecorder()

	handler.CreatePayment(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"error":"invalid JSON request"}` {
		t.Errorf("unexpected response body: %s", got)
	}
}

func TestInvalidClientReference(t *testing.T) {
	handler := Handler{
		service: PaymentService{repository: failingRepository{}},
	}
	body := `{"amount_cents":1250,"currency":"USD","client_reference":" "}`
	req := httptest.NewRequest(http.MethodPost, "/payments", strings.NewReader(body))
	rec := httptest.NewRecorder()

	handler.CreatePayment(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}

	if got := strings.TrimSpace(rec.Body.String()); got != `{"error":"invalid client reference"}` {
		t.Errorf("unexpected response body: %s", got)
	}
}
