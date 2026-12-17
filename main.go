package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

var (
	ErrInvalidAmount          = errors.New("amount must be greater than zero")
	ErrUnsupportedCurrency    = errors.New("only USD is supported")
	ErrInvalidClientReference = errors.New("invalid client reference")
)

type Payment struct {
	ID              string `json:"id"`
	AmountCents     int64  `json:"amount_cents"`
	Currency        string `json:"currency"`
	Status          string `json:"status"`
	ClientReference string `json:"client_reference"`
}

type PaymentRepository interface {
	Save(ctx context.Context, payment Payment) error
}

type MemoryRepository struct {
	mu       sync.Mutex
	payments map[string]Payment
}

func (r *MemoryRepository) Save(_ context.Context, payment Payment) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.payments[payment.ID] = payment
	return nil
}

type PaymentService struct {
	repository PaymentRepository
}

func (s PaymentService) Create(
	ctx context.Context,
	amountCents int64,
	currency string,
	clientReference string,
) (Payment, error) {
	if amountCents <= 0 {
		return Payment{}, ErrInvalidAmount
	}

	currency = strings.ToUpper(currency)
	if currency != "USD" {
		return Payment{}, ErrUnsupportedCurrency
	}

	id, err := newPaymentID()
	if err != nil {
		return Payment{}, err
	}

	clientReference = strings.TrimSpace(clientReference)
	if clientReference == "" {
		return Payment{}, ErrInvalidClientReference
	}

	payment := Payment{
		ID:              id,
		AmountCents:     amountCents,
		Currency:        currency,
		ClientReference: clientReference,
		Status:          "accepted",
	}

	if err := s.repository.Save(ctx, payment); err != nil {
		return Payment{}, fmt.Errorf("Save Payment, %w:", err)
	}

	return payment, nil
}

type createPaymentRequest struct {
	AmountCents     int64  `json:"amount_cents"`
	Currency        string `json:"currency"`
	ClientReference string `json:"client_reference"`
}

type Handler struct {
	service PaymentService
}

func (h Handler) CreatePayment(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "method not allowed",
		})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	defer r.Body.Close()

	var request createPaymentRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid JSON request",
		})
		return
	}

	payment, err := h.service.Create(
		r.Context(),
		request.AmountCents,
		request.Currency,
		request.ClientReference,
	)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidAmount),
			errors.Is(err, ErrUnsupportedCurrency),
			errors.Is(err, ErrInvalidClientReference):
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": err.Error(),
			})
		default:
			log.Printf("create payment: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"error": "internal server error",
			})
		}
		return
	}

	writeJSON(w, http.StatusCreated, payment)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("encode response: %v", err)
	}
}

func newPaymentID() (string, error) {
	value := make([]byte, 8)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return "pay_" + hex.EncodeToString(value), nil
}

func main() {
	repository := &MemoryRepository{payments: make(map[string]Payment)}
	service := PaymentService{repository: repository}
	handler := Handler{service: service}

	mux := http.NewServeMux()
	mux.HandleFunc("/payments", handler.CreatePayment)

	server := &http.Server{
		Addr:              "127.0.0.1:8080",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Println("payment service listening on http://localhost:8080")
	log.Fatal(server.ListenAndServe())
}
