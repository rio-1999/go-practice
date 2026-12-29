package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type mockItemRepository struct {
	purchaseFunc func(ctx context.Context, id int64) (PurchaseResult, error)
}

func (m *mockItemRepository) Ping(ctx context.Context) error {
	return nil
}

func (m *mockItemRepository) Create(ctx context.Context, item *Item) error {
	return nil
}

func (m *mockItemRepository) FindByID(ctx context.Context, id int64) (Item, error) {
	return Item{}, nil
}

func (m *mockItemRepository) List(ctx context.Context, category string, cursor int64, limit int) ([]Item, error) {
	return nil, nil
}

func (m *mockItemRepository) Purchase(ctx context.Context, id int64) (PurchaseResult, error) {
	return m.purchaseFunc(ctx, id)
}

func TestPurchaseItem(t *testing.T) {
	now := time.Date(2026, 12, 29, 17, 0, 0, 0, time.UTC)

	tests := []struct {
		name         string
		purchaseFunc func(ctx context.Context, id int64) (PurchaseResult, error)
		wantStatus   int
	}{
		{
			name: "正常購入",
			purchaseFunc: func(ctx context.Context, id int64) (PurchaseResult, error) {
				return PurchaseResult{
					RemainingStock: 9,
					OrderID:        100,
					CreatedAt:      now,
				}, nil
			},
			wantStatus: http.StatusOK,
		},
		{
			name: "商品が存在しない (ErrNotFound)",
			purchaseFunc: func(ctx context.Context, id int64) (PurchaseResult, error) {
				return PurchaseResult{}, ErrNotFound
			},
			wantStatus: http.StatusNotFound,
		},
		{
			name: "在庫切れ (ErrOutOfStock)",
			purchaseFunc: func(ctx context.Context, id int64) (PurchaseResult, error) {
				return PurchaseResult{}, ErrOutOfStock
			},
			wantStatus: http.StatusConflict,
		},
		{
			name: "DB障害 (db connection lost)",
			purchaseFunc: func(ctx context.Context, id int64) (PurchaseResult, error) {
				return PurchaseResult{}, errors.New("db connection lost")
			},
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockItemRepository{
				purchaseFunc: tt.purchaseFunc,
			}
			h := NewItemHandler(mock)

			req := httptest.NewRequest(http.MethodPost, "/items/1/purchase", nil)
			req.SetPathValue("id", "1")
			rec := httptest.NewRecorder()

			h.PurchaseItem(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status code = %d, want %d (body: %s)", rec.Code, tt.wantStatus, rec.Body.String())
			}

			if tt.wantStatus == http.StatusOK {
				var body map[string]any
				if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
					t.Fatalf("failed to decode response body: %v", err)
				}
				if body["status"] != "purchased" {
					t.Errorf("status = %v, want %q", body["status"], "purchased")
				}
			}
		})
	}
}
