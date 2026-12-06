package main

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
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
