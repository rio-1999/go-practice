package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type mockItemRepository struct {
	purchaseFunc func(ctx context.Context, id int64) (PurchaseResult, error)
	updateFunc   func(ctx context.Context, item *Item) error
	deleteFunc   func(ctx context.Context, id int64) error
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

func (m *mockItemRepository) Update(ctx context.Context, item *Item) error {
	return m.updateFunc(ctx, item)
}

func (m *mockItemRepository) Delete(ctx context.Context, id int64) error {
	return m.deleteFunc(ctx, id)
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

func TestUpdateItem(t *testing.T) {

	tests := []struct {
		name       string
		updateFunc func(ctx context.Context, item *Item) error
		wantStatus int
	}{
		{
			name: "正常更新",
			updateFunc: func(ctx context.Context, item *Item) error {
				return nil
			},
			wantStatus: http.StatusOK,
		},
		{
			name: "商品が存在しない (ErrNotFound)",
			updateFunc: func(ctx context.Context, item *Item) error {
				return ErrNotFound
			},
			wantStatus: http.StatusNotFound,
		},
		{
			name: "DB障害 (db connection lost)",
			updateFunc: func(ctx context.Context, item *Item) error {
				return errors.New("db connection lost")
			},
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockItemRepository{
				updateFunc: tt.updateFunc,
			}
			h := NewItemHandler(mock)

			body := strings.NewReader(`{"name":"updated","price":500,"category":"book"}`)
			req := httptest.NewRequest(http.MethodPut, "/items/1", body)
			req.SetPathValue("id", "1")
			rec := httptest.NewRecorder()

			h.UpdateItem(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status code = %d, want %d (body: %s)", rec.Code, tt.wantStatus, rec.Body.String())
			}

			if tt.wantStatus == http.StatusOK {
				var got Item
				if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
					t.Fatalf("failed to decode response body: %v", err)
				}
				if got.ID != 1 {
					t.Errorf("ID = %d, want 1", got.ID)
				}
				if got.Name != "updated" {
					t.Errorf("Name = %q, want %q", got.Name, "updated")
				}
			}
		})
	}
}

func TestDeleteItem(t *testing.T) {

	tests := []struct {
		name       string
		deleteFunc func(ctx context.Context, id int64) error
		wantStatus int
	}{
		{
			name: "正常削除",
			deleteFunc: func(ctx context.Context, id int64) error {
				return nil
			},
			wantStatus: http.StatusNoContent,
		},
		{
			name: "商品が存在しない (ErrNotFound)",
			deleteFunc: func(ctx context.Context, id int64) error {
				return ErrNotFound
			},
			wantStatus: http.StatusNotFound,
		},
		{
			name: "DB障害 (db connection lost)",
			deleteFunc: func(ctx context.Context, id int64) error {
				return errors.New("db connection lost")
			},
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockItemRepository{
				deleteFunc: tt.deleteFunc,
			}
			h := NewItemHandler(mock)

			req := httptest.NewRequest(http.MethodDelete, "/items/1", nil)
			req.SetPathValue("id", "1")
			rec := httptest.NewRecorder()

			h.DeleteItem(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status code = %d, want %d (body: %s)", rec.Code, tt.wantStatus, rec.Body.String())
			}
		})
	}
}
