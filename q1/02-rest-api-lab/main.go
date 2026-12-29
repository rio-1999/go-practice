package main

import (
	"database/sql"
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
	db.SetMaxIdleConns(25)
	db.SetConnMaxLifetime(5 * time.Minute)
	db.SetConnMaxIdleTime(1 * time.Minute)

	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatal(err)
	}
	log.Println("Connected to PostgreSQL")

	// DI（依存性注入）：Repository → Handler を組み立てる
	repo := NewPostgresItemRepository(db)
	handler := NewItemHandler(repo)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", handler.Health)
	mux.HandleFunc("POST /items", handler.CreateItem)
	mux.HandleFunc("GET /items/{id}", handler.GetItem)
	mux.HandleFunc("GET /items", handler.ListItems)
	mux.HandleFunc("POST /items/{id}/purchase", handler.PurchaseItem)
	mux.HandleFunc("PUT /items/{id}", handler.UpdateItem)
	mux.HandleFunc("Delete /items/{id}", handler.DeleteItem)

	log.Println("Listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}
