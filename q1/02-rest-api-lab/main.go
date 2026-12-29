package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {

	dsn := "postgres://postgres:password@localhost:5432/lab?sslmode=disable"
	db, err := sql.Open("pgx", dsn)

	if err != nil {
		log.Fatal(err)
	}

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(25)                 // デフォルトは2。MaxOpenより小さすぎると頻繁に切断→TIME_WAIT増
	db.SetConnMaxLifetime(5 * time.Minute) // 古い接続を定期的に張り替え（DB/LB切断対策）
	db.SetConnMaxIdleTime(1 * time.Minute) // 暇な接続を解放

	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatal(err)
	}

	log.Println("Connected to PostgreSQL")

	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if err := db.PingContext(ctx); err != nil {
			log.Println("health err:", err)
			http.Error(w, `{"status":"ng"}`, http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status": "ok"}`))
	})
	log.Println("Listening on :8080")

	mux.HandleFunc("POST /items", func(w http.ResponseWriter, r *http.Request) {

		var req Item
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}

		if req.Name == "" || req.Price < 0 || req.Category == "" {
			http.Error(w, "invalid data", http.StatusBadRequest)
			return
		}

		if err := db.QueryRowContext(
			r.Context(),
			"INSERT INTO items(name, price, category)VALUES($1, $2, $3) RETURNING id, created_at, updated_at", req.Name, req.Price, req.Category).Scan(&req.ID, &req.CreatedAt, &req.UpdatedAt); err != nil {
			http.Error(w, `{"status":"ng"}`, http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(req)

	})

	mux.HandleFunc("GET /items/{id}", func(w http.ResponseWriter, r *http.Request) {
		idStr := r.PathValue("id")
		id, err := strconv.ParseInt(idStr, 10, 64)

		if err != nil || id <= 0 {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}

		var item Item
		if err := db.QueryRowContext(
			r.Context(),
			"SELECT id, name, price, category, created_at, updated_at FROM items WHERE id = $1",
			id,
		).Scan(
			&item.ID, &item.Name, &item.Price, &item.Category, &item.CreatedAt, &item.UpdatedAt,
		); err != nil {

			if errors.Is(err, sql.ErrNoRows) {
				http.Error(w, "Not Found", http.StatusNotFound)
				return
			}

			http.Error(w, `{"status":"ng"}`, http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(item)

	})

	mux.HandleFunc("GET /items", func(w http.ResponseWriter, r *http.Request) {
		items := []Item{}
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

		query := "SELECT id, name, price, category, created_at, updated_at FROM items"

		conditions := []string{}
		args := []any{}

		if category != "" {
			args = append(args, category)
			conditions = append(conditions, fmt.Sprintf("category = $%d", len(args)))
		}
		if cursorInt > 0 {
			args = append(args, cursorInt)
			conditions = append(conditions, fmt.Sprintf("id < $%d", len(args)))
		}

		if len(conditions) > 0 {
			query += " WHERE " + strings.Join(conditions, " AND ")
		}

		args = append(args, limitInt+1)
		query += fmt.Sprintf(" ORDER BY id DESC LIMIT $%d", len(args))

		rows, err := db.QueryContext(
			r.Context(),
			query,
			args...,
		)

		if err != nil {
			http.Error(w, `{"status":"ng"}`, http.StatusInternalServerError)
			return
		}

		defer rows.Close()

		for rows.Next() {
			var item Item
			if err := rows.Scan(&item.ID, &item.Name, &item.Price, &item.Category, &item.CreatedAt, &item.UpdatedAt); err != nil {
				http.Error(w, `{"status":"ng"}`, http.StatusInternalServerError)
				return
			}
			items = append(items, item)
		}

		if err := rows.Err(); err != nil {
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

		json.NewEncoder(w).Encode(
			ListItemsResponse{
				Items:      items,
				NextCursor: nextCursor,
				HasMore:    hasMore,
			},
		)

	})

	mux.HandleFunc(
		"POST /items/{id}/purchase",
		func(w http.ResponseWriter, r *http.Request) {
			idStr := r.PathValue("id")
			id, err := strconv.ParseInt(idStr, 10, 64)

			if err != nil || id <= 0 {
				http.Error(w, `invalid request`, http.StatusBadRequest)
				return
			}

			tx, err := db.BeginTx(r.Context(), nil)

			if err != nil {
				http.Error(w, `internal server error`, http.StatusInternalServerError)
				return
			}

			defer tx.Rollback()

			getQuery := "SELECT stock FROM items WHERE id = $1 FOR UPDATE"

			var stock int
			err = tx.QueryRowContext(
				r.Context(),
				getQuery,
				id,
			).Scan(&stock)

			if err != nil {

				if errors.Is(err, sql.ErrNoRows) {
					http.Error(w, `Not Found`, http.StatusNotFound)
					return
				}

				http.Error(w, `internal server error`, http.StatusInternalServerError)
				return
			}

			if stock <= 0 {
				http.Error(w, `out of stock`, http.StatusConflict)
				return
			}

			boughtItemCount := 1
			afterBoughtStock := stock - boughtItemCount

			if afterBoughtStock < 0 {
				http.Error(w, `out of stock`, http.StatusBadRequest)
				return
			}

			updateItemsQuery := "UPDATE items SET stock = $1 WHERE id = $2"
			if _, err := tx.ExecContext(r.Context(), updateItemsQuery, afterBoughtStock, id); err != nil {
				http.Error(w, `internal server error`, http.StatusInternalServerError)
				return
			}

			insertOrdersQuery := "INSERT INTO orders (item_id) VALUES ($1) RETURNING id, created_at"

			var orderID int64
			var createdAt time.Time
			if err := tx.QueryRowContext(r.Context(), insertOrdersQuery, id).Scan(&orderID, &createdAt); err != nil {
				http.Error(w, `internal server error`, http.StatusInternalServerError)
				return
			}

			if err := tx.Commit(); err != nil {
				http.Error(w, `internal server error`, http.StatusInternalServerError)
				return
			}

			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]any{
				"status":          "purchased",
				"remaining_stock": afterBoughtStock,
				"order_id":        orderID,
				"created_at":      createdAt,
			})

		},
	)

	log.Fatal(http.ListenAndServe(":8080", mux))
}

type Item struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Price     int       `json:"price"`
	Category  string    `json:"category"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ListItemsResponse struct {
	Items      []Item `json:"items"`
	NextCursor *int64 `json:"next_cursor,omitempty"`
	HasMore    bool   `json:"has_more"`
}
