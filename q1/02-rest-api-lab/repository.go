package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrNotFound   = errors.New("item not found")
	ErrOutOfStock = errors.New("out of stock")
)

type Item struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Price     int       `json:"price"`
	Category  string    `json:"category"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type PurchaseResult struct {
	RemainingStock int       `json:"remaining_stock"`
	OrderID        int64     `json:"order_id"`
	CreatedAt      time.Time `json:"created_at"`
}

type ItemRepository interface {
	Ping(ctx context.Context) error
	Create(ctx context.Context, item *Item) error
	FindByID(ctx context.Context, id int64) (Item, error)
	List(ctx context.Context, category string, cursor int64, limit int) ([]Item, error)
	Purchase(ctx context.Context, id int64) (PurchaseResult, error)
	Update(ctx context.Context, item *Item) error
	Delete(ctx context.Context, id int64) error
}

type PostgresItemRepository struct {
	db *sql.DB
}

func NewPostgresItemRepository(db *sql.DB) *PostgresItemRepository {
	return &PostgresItemRepository{db: db}
}

func (r *PostgresItemRepository) FindByID(ctx context.Context, id int64) (Item, error) {
	var item Item
	err := r.db.QueryRowContext(
		ctx,
		"SELECT id, name, price, category, created_at, updated_at FROM items WHERE id = $1",
		id,
	).Scan(
		&item.ID, &item.Name, &item.Price, &item.Category, &item.CreatedAt, &item.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Item{}, ErrNotFound
		}
		return Item{}, err
	}
	return item, nil
}

func (r *PostgresItemRepository) Ping(ctx context.Context) error {
	return r.db.PingContext(ctx)
}

func (r *PostgresItemRepository) Create(ctx context.Context, item *Item) error {
	return r.db.QueryRowContext(
		ctx,
		"INSERT INTO items(name, price, category)VALUES($1, $2, $3) RETURNING id, created_at, updated_at", item.Name, item.Price, item.Category,
	).Scan(&item.ID, &item.CreatedAt, &item.UpdatedAt)
}

func (r *PostgresItemRepository) List(ctx context.Context, category string, cursor int64, limit int) ([]Item, error) {

	query := "SELECT id, name, price, category, created_at, updated_at FROM items"

	conditions := []string{}
	args := []any{}

	if category != "" {
		args = append(args, category)
		conditions = append(conditions, fmt.Sprintf("category = $%d", len(args)))
	}
	if cursor > 0 {
		args = append(args, cursor)
		conditions = append(conditions, fmt.Sprintf("id < $%d", len(args)))
	}

	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}

	args = append(args, limit+1)
	query += fmt.Sprintf(" ORDER BY id DESC LIMIT $%d", len(args))

	rows, err := r.db.QueryContext(
		ctx,
		query,
		args...,
	)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	items := []Item{}
	for rows.Next() {
		var item Item
		if err := rows.Scan(&item.ID, &item.Name, &item.Price, &item.Category, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return items, nil
}

func (r *PostgresItemRepository) Purchase(ctx context.Context, id int64) (PurchaseResult, error) {
	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return PurchaseResult{}, err
	}

	defer tx.Rollback()

	getQuery := "SELECT stock FROM items WHERE id = $1 FOR UPDATE"

	var stock int
	err = tx.QueryRowContext(
		ctx,
		getQuery,
		id,
	).Scan(&stock)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return PurchaseResult{}, ErrNotFound
		}
		return PurchaseResult{}, err
	}

	if stock <= 0 {
		return PurchaseResult{}, ErrOutOfStock
	}

	boughtItemCount := 1
	afterBoughtStock := stock - boughtItemCount

	if afterBoughtStock < 0 {
		return PurchaseResult{}, ErrOutOfStock
	}

	updateItemsQuery := "UPDATE items SET stock = $1 WHERE id = $2"
	if _, err := tx.ExecContext(ctx, updateItemsQuery, afterBoughtStock, id); err != nil {
		return PurchaseResult{}, err
	}

	insertOrdersQuery := "INSERT INTO orders (item_id) VALUES ($1) RETURNING id, created_at"

	var orderID int64
	var createdAt time.Time
	if err := tx.QueryRowContext(ctx, insertOrdersQuery, id).Scan(&orderID, &createdAt); err != nil {
		return PurchaseResult{}, err
	}

	if err := tx.Commit(); err != nil {
		return PurchaseResult{}, err
	}

	res := PurchaseResult{
		RemainingStock: afterBoughtStock,
		OrderID:        orderID,
		CreatedAt:      createdAt,
	}

	return res, nil

}

func (r *PostgresItemRepository) Update(ctx context.Context, item *Item) error {

	query := "UPDATE items SET name = $1, price = $2, category = $3, updated_at = NOW() WHERE id = $4 RETURNING created_at, updated_at"

	if err := r.db.QueryRowContext(
		ctx,
		query,
		item.Name,
		item.Price,
		item.Category,
		item.ID,
	).Scan(
		&item.CreatedAt, &item.UpdatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}

		return err
	}

	return nil
}

func (r *PostgresItemRepository) Delete(ctx context.Context, id int64) error {

	query := "DELETE FROM items WHERE id = $1"

	res, err := r.db.ExecContext(
		ctx,
		query,
		id,
	)

	if err != nil {
		return err
	}

	rows, err := res.RowsAffected()

	if err != nil {
		return err
	}

	if rows == 0 {
		return ErrNotFound
	}

	return nil

}

var _ ItemRepository = (*PostgresItemRepository)(nil)
