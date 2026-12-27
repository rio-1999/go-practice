package main

import (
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

	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatal(err)
	}

	log.Println("Connected to PostgreSQL")

	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		if err := db.PingContext(r.Context()); err != nil {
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

		category := r.URL.Query().Get("category")

		var cursorInt int64
		if cursor := r.URL.Query().Get("cursor"); cursor != "" {
			var err error
			cursorInt, err = strconv.ParseInt(cursor, 10, 64)
			if err != nil || cursorInt <= 0 {
				http.Error(w, "invalid request", http.StatusBadRequest)
				return
			}
		}

		limitInt := 20
		if limit := r.URL.Query().Get("limit"); limit != "" {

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
