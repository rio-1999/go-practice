package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"
)

type ListItemsResponse struct {
	Items      []Item `json:"items"`
	NextCursor *int64 `json:"next_cursor,omitempty"`
	HasMore    bool   `json:"has_more"`
}

// ItemHandler は具体型(*PostgresItemRepository)ではなく interface(ItemRepository) を持つ（DIの心臓部）
type ItemHandler struct {
	repo ItemRepository
}

func NewItemHandler(repo ItemRepository) *ItemHandler {
	return &ItemHandler{repo: repo}
}

func (h *ItemHandler) Health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := h.repo.Ping(ctx); err != nil {
		log.Println("health err:", err)
		http.Error(w, `{"status":"ng"}`, http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"status": "ok"}`))
}

func (h *ItemHandler) CreateItem(w http.ResponseWriter, r *http.Request) {
	var req Item
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}

	if req.Name == "" || req.Price < 0 || req.Category == "" {
		http.Error(w, "invalid data", http.StatusBadRequest)
		return
	}

	if err := h.repo.Create(r.Context(), &req); err != nil {
		http.Error(w, `{"status":"ng"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(req)
}

func (h *ItemHandler) GetItem(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	item, err := h.repo.FindByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			http.Error(w, "Not Found", http.StatusNotFound)
			return
		}
		http.Error(w, `{"status":"ng"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(item)
}

func (h *ItemHandler) ListItems(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	category := q.Get("category")

	var cursorInt int64
	if cursor := q.Get("cursor"); cursor != "" {
		var err error
		cursorInt, err = strconv.ParseInt(cursor, 10, 64)
		if err != nil || cursorInt <= 0 {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
	}

	limitInt := 20
	if limit := q.Get("limit"); limit != "" {
		var err error
		limitInt, err = strconv.Atoi(limit)
		if err != nil || limitInt <= 0 || limitInt > 100 {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
	}

	items, err := h.repo.List(r.Context(), category, cursorInt, limitInt)
	if err != nil {
		http.Error(w, `{"status":"ng"}`, http.StatusInternalServerError)
		return
	}

	var nextCursor *int64
	hasMore := false
	if len(items) > limitInt {
		hasMore = true
		items = items[:limitInt]
		lastID := items[len(items)-1].ID
		nextCursor = &lastID
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(ListItemsResponse{
		Items:      items,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	})
}

// TODO: PurchaseItem を実装してみてください！
// 1. r.PathValue("id") を int64 にパース（不正なら 400 Bad Request）
// 2. h.repo.Purchase(r.Context(), id) を呼ぶ
// 3. エラー分岐：
//   - errors.Is(err, ErrNotFound)   -> 404 Not Found
//   - errors.Is(err, ErrOutOfStock) -> 409 Conflict
//   - それ以外                      -> 500 Internal Server Error
//
// 4. 成功時：200 OK で {"status":"purchased", "remaining_stock": res.RemainingStock, "order_id": res.OrderID, "created_at": res.CreatedAt} を JSON で返す
func (h *ItemHandler) PurchaseItem(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)

	if err != nil || id <= 0 {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}

	res, err := h.repo.Purchase(r.Context(), id)

	if err != nil {

		if errors.Is(err, ErrNotFound) {
			http.Error(w, "Not Found", http.StatusNotFound)
			return
		}

		if errors.Is(err, ErrOutOfStock) {
			http.Error(w, "out of stock", http.StatusConflict)
			return
		}

		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]any{
		"status":          "purchased",
		"remaining_stock": res.RemainingStock,
		"order_id":        res.OrderID,
		"created_at":      res.CreatedAt,
	})
}
