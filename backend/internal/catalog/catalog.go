package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrNotFound    = errors.New("not found")
	ErrConflict    = errors.New("conflict")
	ErrValidation  = errors.New("validation error")
	ErrUnavailable = errors.New("product unavailable or insufficient stock")
)

type Product struct {
	ID                string          `json:"id"`
	BusinessID        string          `json:"businessId"`
	Name              string          `json:"name"`
	Description       string          `json:"description"`
	PriceKobo         int64           `json:"priceKobo"`
	DiscountKobo      int64           `json:"discountKobo"`
	ImageURL          string          `json:"imageUrl"`
	Category          string          `json:"category"`
	Tags              json.RawMessage `json:"tags"`
	IsAvailable       bool            `json:"isAvailable"`
	StockQuantity     *int            `json:"stockQuantity"`
	LowStockThreshold *int            `json:"lowStockThreshold"`
	LowStock          bool            `json:"lowStock"`
	VoxyNote          string          `json:"voxyNote,omitempty"`
	CreatedAt         time.Time       `json:"createdAt"`
	UpdatedAt         time.Time       `json:"updatedAt"`
}

func (p *Product) computeLowStock() {
	p.LowStock = p.StockQuantity != nil && p.LowStockThreshold != nil &&
		*p.StockQuantity <= *p.LowStockThreshold
}

// Public strips internal agent notes.
func (p Product) Public() Product {
	p.VoxyNote = ""
	return p
}

type ProductInput struct {
	Name              string          `json:"name"`
	Description       string          `json:"description"`
	PriceKobo         int64           `json:"priceKobo"`
	DiscountKobo      int64           `json:"discountKobo"`
	ImageURL          string          `json:"imageUrl"`
	Category          string          `json:"category"`
	Tags              json.RawMessage `json:"tags"`
	IsAvailable       *bool           `json:"isAvailable"`
	StockQuantity     *int            `json:"stockQuantity"`
	LowStockThreshold *int            `json:"lowStockThreshold"`
	VoxyNote          string          `json:"voxyNote"`
}

type ProductPatch struct {
	Name              *string         `json:"name"`
	Description       *string         `json:"description"`
	PriceKobo         *int64          `json:"priceKobo"`
	DiscountKobo      *int64          `json:"discountKobo"`
	ImageURL          *string         `json:"imageUrl"`
	Category          *string         `json:"category"`
	Tags              json.RawMessage `json:"tags"`
	IsAvailable       *bool           `json:"isAvailable"`
	StockQuantity     *int            `json:"stockQuantity"`
	ClearStock        bool            `json:"clearStockQuantity"`
	LowStockThreshold *int            `json:"lowStockThreshold"`
	VoxyNote          *string         `json:"voxyNote"`
}

// Reservation is an inventory hold. Policy (IFE-69): stock is decremented
// from stock_quantity at reserve time so concurrent orders cannot oversell;
// release (cancel/expire) increments it back; commit (order accepted/paid)
// keeps the decrement and does not decrement a second time. Products with
// null stock use the availability toggle only and are not quantity-limited.
type Reservation struct {
	ID         string     `json:"id"`
	BusinessID string     `json:"businessId"`
	ProductID  string     `json:"productId"`
	OrderID    *string    `json:"orderId,omitempty"`
	Quantity   int        `json:"quantity"`
	Status     string     `json:"status"` // held | released | committed
	ExpiresAt  *time.Time `json:"expiresAt,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
}

type ReserveItem struct {
	ProductID string `json:"productId"`
	Quantity  int    `json:"quantity"`
}

// Store methods are always business-scoped: tenant isolation is enforced in
// the query, not by trusting a client-supplied business ID.
type Store interface {
	CreateProduct(ctx context.Context, product Product) (Product, error)
	ProductByID(ctx context.Context, businessID, id string) (Product, error)
	ListProducts(ctx context.Context, businessID string, availableOnly bool) ([]Product, error)
	UpdateProduct(ctx context.Context, product Product) (Product, error)
	DeleteProduct(ctx context.Context, businessID, id string) error
	// Reserve must be atomic: either every item is held or none is, and it
	// must return ErrUnavailable instead of overselling.
	Reserve(ctx context.Context, businessID string, orderID *string, items []ReserveItem, expiresAt *time.Time) ([]Reservation, error)
	Release(ctx context.Context, businessID string, reservationIDs []string) error
	Commit(ctx context.Context, businessID string, reservationIDs []string) error
}

type Service struct{ Store Store }

func validateMoney(price, discount int64) error {
	if price < 0 || discount < 0 || discount > price {
		return fmt.Errorf("%w: priceKobo and discountKobo must be non-negative and discount cannot exceed price", ErrValidation)
	}
	return nil
}

func (s *Service) Create(ctx context.Context, businessID string, in ProductInput) (Product, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return Product{}, fmt.Errorf("%w: name is required", ErrValidation)
	}
	if err := validateMoney(in.PriceKobo, in.DiscountKobo); err != nil {
		return Product{}, err
	}
	if in.StockQuantity != nil && *in.StockQuantity < 0 {
		return Product{}, fmt.Errorf("%w: stockQuantity cannot be negative", ErrValidation)
	}
	if len(in.Tags) > 0 && !json.Valid(in.Tags) {
		return Product{}, fmt.Errorf("%w: tags must be JSON", ErrValidation)
	}
	available := true
	if in.IsAvailable != nil {
		available = *in.IsAvailable
	}
	product, err := s.Store.CreateProduct(ctx, Product{
		BusinessID: businessID, Name: in.Name, Description: in.Description,
		PriceKobo: in.PriceKobo, DiscountKobo: in.DiscountKobo, ImageURL: in.ImageURL,
		Category: strings.TrimSpace(in.Category), Tags: in.Tags, IsAvailable: available,
		StockQuantity: in.StockQuantity, LowStockThreshold: in.LowStockThreshold, VoxyNote: in.VoxyNote,
	})
	if err == nil {
		product.computeLowStock()
	}
	return product, err
}

func (s *Service) Get(ctx context.Context, businessID, id string) (Product, error) {
	product, err := s.Store.ProductByID(ctx, businessID, id)
	if err == nil {
		product.computeLowStock()
	}
	return product, err
}

func (s *Service) List(ctx context.Context, businessID string, availableOnly bool) ([]Product, error) {
	products, err := s.Store.ListProducts(ctx, businessID, availableOnly)
	if err != nil {
		return nil, err
	}
	for i := range products {
		products[i].computeLowStock()
	}
	return products, nil
}

func (s *Service) Update(ctx context.Context, businessID, id string, patch ProductPatch) (Product, error) {
	current, err := s.Store.ProductByID(ctx, businessID, id)
	if err != nil {
		return Product{}, err
	}
	if patch.Name != nil {
		current.Name = strings.TrimSpace(*patch.Name)
		if current.Name == "" {
			return Product{}, fmt.Errorf("%w: name cannot be empty", ErrValidation)
		}
	}
	if patch.Description != nil {
		current.Description = *patch.Description
	}
	if patch.PriceKobo != nil {
		current.PriceKobo = *patch.PriceKobo
	}
	if patch.DiscountKobo != nil {
		current.DiscountKobo = *patch.DiscountKobo
	}
	if err := validateMoney(current.PriceKobo, current.DiscountKobo); err != nil {
		return Product{}, err
	}
	if patch.ImageURL != nil {
		current.ImageURL = *patch.ImageURL
	}
	if patch.Category != nil {
		current.Category = strings.TrimSpace(*patch.Category)
	}
	if len(patch.Tags) > 0 {
		if !json.Valid(patch.Tags) {
			return Product{}, fmt.Errorf("%w: tags must be JSON", ErrValidation)
		}
		current.Tags = patch.Tags
	}
	if patch.IsAvailable != nil {
		current.IsAvailable = *patch.IsAvailable
	}
	if patch.ClearStock {
		current.StockQuantity = nil
	} else if patch.StockQuantity != nil {
		if *patch.StockQuantity < 0 {
			return Product{}, fmt.Errorf("%w: stockQuantity cannot be negative", ErrValidation)
		}
		current.StockQuantity = patch.StockQuantity
	}
	if patch.LowStockThreshold != nil {
		current.LowStockThreshold = patch.LowStockThreshold
	}
	if patch.VoxyNote != nil {
		current.VoxyNote = *patch.VoxyNote
	}
	updated, err := s.Store.UpdateProduct(ctx, current)
	if err == nil {
		updated.computeLowStock()
	}
	return updated, err
}

func (s *Service) SetAvailability(ctx context.Context, businessID, id string, available bool) (Product, error) {
	return s.Update(ctx, businessID, id, ProductPatch{IsAvailable: &available})
}

func (s *Service) Delete(ctx context.Context, businessID, id string) error {
	return s.Store.DeleteProduct(ctx, businessID, id)
}

// Reserve holds stock for an order being created (Sprint 3 orders call this;
// it is intentionally not a public HTTP endpoint).
func (s *Service) Reserve(ctx context.Context, businessID string, orderID *string, items []ReserveItem, ttl time.Duration) ([]Reservation, error) {
	if len(items) == 0 {
		return nil, fmt.Errorf("%w: at least one item is required", ErrValidation)
	}
	seen := map[string]bool{}
	for _, item := range items {
		if item.ProductID == "" || item.Quantity <= 0 {
			return nil, fmt.Errorf("%w: each item needs productId and quantity > 0", ErrValidation)
		}
		if seen[item.ProductID] {
			return nil, fmt.Errorf("%w: duplicate productId in reservation", ErrValidation)
		}
		seen[item.ProductID] = true
	}
	var expiresAt *time.Time
	if ttl > 0 {
		expiry := time.Now().UTC().Add(ttl)
		expiresAt = &expiry
	}
	return s.Store.Reserve(ctx, businessID, orderID, items, expiresAt)
}

func (s *Service) Release(ctx context.Context, businessID string, reservationIDs []string) error {
	if len(reservationIDs) == 0 {
		return fmt.Errorf("%w: reservation ids are required", ErrValidation)
	}
	return s.Store.Release(ctx, businessID, reservationIDs)
}

func (s *Service) Commit(ctx context.Context, businessID string, reservationIDs []string) error {
	if len(reservationIDs) == 0 {
		return fmt.Errorf("%w: reservation ids are required", ErrValidation)
	}
	return s.Store.Commit(ctx, businessID, reservationIDs)
}
