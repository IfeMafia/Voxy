// Package store implements the module Store interfaces against Postgres
// (production) and in memory (tests and local development checks).
package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/ifemafia/voxy/backend/internal/auth"
	"github.com/ifemafia/voxy/backend/internal/businesses"
	"github.com/ifemafia/voxy/backend/internal/catalog"
)

func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%s-%s-%s-%s-%s", hex.EncodeToString(b[0:4]), hex.EncodeToString(b[4:6]),
		hex.EncodeToString(b[6:8]), hex.EncodeToString(b[8:10]), hex.EncodeToString(b[10:16]))
}

// Memory is a concurrency-safe in-memory store. It mirrors the Postgres
// store's tenant scoping and inventory semantics so service tests exercise
// the same rules; it is not wired up in production.
type Memory struct {
	mu           sync.Mutex
	users        map[string]auth.User
	usersByEmail map[string]string
	businesses   map[string]businesses.Business
	slugIndex    map[string]string
	otps         []auth.OTP
	products     map[string]catalog.Product
	reservations map[string]catalog.Reservation
}

func NewMemory() *Memory {
	return &Memory{
		users: map[string]auth.User{}, usersByEmail: map[string]string{},
		businesses: map[string]businesses.Business{}, slugIndex: map[string]string{},
		products: map[string]catalog.Product{}, reservations: map[string]catalog.Reservation{},
	}
}

func (m *Memory) CreateUserWithBusiness(_ context.Context, user auth.User, businessName, slug string) (auth.User, auth.BusinessRef, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.usersByEmail[user.Email]; exists {
		return auth.User{}, auth.BusinessRef{}, fmt.Errorf("%w: email already registered", auth.ErrConflict)
	}
	if _, exists := m.slugIndex[slug]; exists {
		return auth.User{}, auth.BusinessRef{}, fmt.Errorf("%w: slug already taken", auth.ErrConflict)
	}
	now := time.Now().UTC()
	user.ID, user.CreatedAt, user.UpdatedAt = newID(), now, now
	business := businesses.Business{
		ID: newID(), OwnerID: user.ID, Name: businessName, Slug: slug, Email: user.Email,
		Address: json.RawMessage(`{}`), OpeningHours: json.RawMessage(`{}`),
		IsOpen: true, CreatedAt: now, UpdatedAt: now,
		AIConfig: &businesses.AIConfig{EmployeeName: "Voxy", Languages: json.RawMessage(`["en"]`), VoiceLanguages: json.RawMessage(`["en","ig","yo"]`)},
	}
	m.users[user.ID] = user
	m.usersByEmail[user.Email] = user.ID
	m.businesses[business.ID] = business
	m.slugIndex[slug] = business.ID
	return user, auth.BusinessRef{ID: business.ID, Name: business.Name, Slug: business.Slug, Email: business.Email}, nil
}

func (m *Memory) UserByEmail(_ context.Context, email string) (auth.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.usersByEmail[email]
	if !ok {
		return auth.User{}, auth.ErrNotFound
	}
	return m.users[id], nil
}

func (m *Memory) UserByID(_ context.Context, id string) (auth.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	user, ok := m.users[id]
	if !ok {
		return auth.User{}, auth.ErrNotFound
	}
	return user, nil
}

func (m *Memory) BusinessByOwner(_ context.Context, ownerID string) (auth.BusinessRef, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, business := range m.businesses {
		if business.OwnerID == ownerID {
			return auth.BusinessRef{ID: business.ID, Name: business.Name, Slug: business.Slug, Email: business.Email}, nil
		}
	}
	return auth.BusinessRef{}, auth.ErrNotFound
}

func (m *Memory) CreateOTP(_ context.Context, otp auth.OTP) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	otp.ID, otp.CreatedAt = newID(), time.Now().UTC()
	m.otps = append(m.otps, otp)
	return nil
}

func (m *Memory) LatestOTP(_ context.Context, email, purpose string) (auth.OTP, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := len(m.otps) - 1; i >= 0; i-- {
		if m.otps[i].Email == email && m.otps[i].Purpose == purpose {
			return m.otps[i], nil
		}
	}
	return auth.OTP{}, auth.ErrNotFound
}

func (m *Memory) MarkOTPUsed(_ context.Context, id string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.otps {
		if m.otps[i].ID == id {
			m.otps[i].UsedAt = &at
			return nil
		}
	}
	return auth.ErrNotFound
}

func (m *Memory) MarkEmailVerified(_ context.Context, userID string, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	user, ok := m.users[userID]
	if !ok {
		return auth.ErrNotFound
	}
	user.EmailVerified = true
	m.users[userID] = user
	return nil
}

func (m *Memory) UpdatePassword(_ context.Context, userID, passwordHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	user, ok := m.users[userID]
	if !ok {
		return auth.ErrNotFound
	}
	user.PasswordHash = passwordHash
	user.TokenVersion++
	user.UpdatedAt = time.Now().UTC()
	m.users[userID] = user
	return nil
}

func (m *Memory) BumpTokenVersion(_ context.Context, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	user, ok := m.users[userID]
	if !ok {
		return auth.ErrNotFound
	}
	user.TokenVersion++
	m.users[userID] = user
	return nil
}

func (m *Memory) BusinessByID(_ context.Context, id string) (businesses.Business, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	business, ok := m.businesses[id]
	if !ok {
		return businesses.Business{}, businesses.ErrNotFound
	}
	return business, nil
}

func (m *Memory) BusinessBySlug(_ context.Context, slug string) (businesses.Business, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.slugIndex[slug]
	if !ok {
		return businesses.Business{}, businesses.ErrNotFound
	}
	return m.businesses[id], nil
}

func (m *Memory) UpdateBusiness(_ context.Context, business businesses.Business) (businesses.Business, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	current, ok := m.businesses[business.ID]
	if !ok {
		return businesses.Business{}, businesses.ErrNotFound
	}
	if owner, exists := m.slugIndex[business.Slug]; exists && owner != business.ID {
		return businesses.Business{}, fmt.Errorf("%w: slug already taken", businesses.ErrConflict)
	}
	delete(m.slugIndex, current.Slug)
	m.slugIndex[business.Slug] = business.ID
	business.OwnerID = current.OwnerID
	business.CreatedAt = current.CreatedAt
	business.UpdatedAt = time.Now().UTC()
	m.businesses[business.ID] = business
	return business, nil
}

func (m *Memory) SetOrdersPaused(_ context.Context, businessID string, paused bool) (businesses.Business, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	business, ok := m.businesses[businessID]
	if !ok {
		return businesses.Business{}, businesses.ErrNotFound
	}
	business.OrdersPaused = paused
	business.UpdatedAt = time.Now().UTC()
	m.businesses[businessID] = business
	return business, nil
}

func (m *Memory) CreateProduct(_ context.Context, product catalog.Product) (catalog.Product, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	product.ID, product.CreatedAt, product.UpdatedAt = newID(), now, now
	if len(product.Tags) == 0 {
		product.Tags = json.RawMessage(`[]`)
	}
	m.products[product.ID] = product
	return product, nil
}

func (m *Memory) ProductByID(_ context.Context, businessID, id string) (catalog.Product, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	product, ok := m.products[id]
	if !ok || product.BusinessID != businessID {
		return catalog.Product{}, catalog.ErrNotFound
	}
	return product, nil
}

func (m *Memory) ListProducts(_ context.Context, businessID string, availableOnly bool) ([]catalog.Product, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []catalog.Product{}
	for _, product := range m.products {
		if product.BusinessID != businessID || (availableOnly && !product.IsAvailable) {
			continue
		}
		out = append(out, product)
	}
	return out, nil
}

func (m *Memory) UpdateProduct(_ context.Context, product catalog.Product) (catalog.Product, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	current, ok := m.products[product.ID]
	if !ok || current.BusinessID != product.BusinessID {
		return catalog.Product{}, catalog.ErrNotFound
	}
	product.CreatedAt = current.CreatedAt
	product.UpdatedAt = time.Now().UTC()
	m.products[product.ID] = product
	return product, nil
}

func (m *Memory) DeleteProduct(_ context.Context, businessID, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	product, ok := m.products[id]
	if !ok || product.BusinessID != businessID {
		return catalog.ErrNotFound
	}
	delete(m.products, id)
	return nil
}

// Reserve holds the store lock for the whole check-and-decrement so
// concurrent reservations cannot oversell (mirrors SELECT ... FOR UPDATE).
func (m *Memory) Reserve(_ context.Context, businessID string, orderID *string, items []catalog.ReserveItem, expiresAt *time.Time) ([]catalog.Reservation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, item := range items {
		product, ok := m.products[item.ProductID]
		if !ok || product.BusinessID != businessID || !product.IsAvailable {
			return nil, catalog.ErrUnavailable
		}
		if product.StockQuantity != nil && *product.StockQuantity < item.Quantity {
			return nil, catalog.ErrUnavailable
		}
	}
	now := time.Now().UTC()
	reservations := make([]catalog.Reservation, 0, len(items))
	for _, item := range items {
		product := m.products[item.ProductID]
		if product.StockQuantity != nil {
			remaining := *product.StockQuantity - item.Quantity
			product.StockQuantity = &remaining
			m.products[item.ProductID] = product
		}
		reservation := catalog.Reservation{
			ID: newID(), BusinessID: businessID, ProductID: item.ProductID,
			OrderID: orderID, Quantity: item.Quantity, Status: "held",
			ExpiresAt: expiresAt, CreatedAt: now,
		}
		m.reservations[reservation.ID] = reservation
		reservations = append(reservations, reservation)
	}
	return reservations, nil
}

func (m *Memory) Release(_ context.Context, businessID string, reservationIDs []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, id := range reservationIDs {
		reservation, ok := m.reservations[id]
		if !ok || reservation.BusinessID != businessID {
			return catalog.ErrNotFound
		}
		if reservation.Status != "held" {
			continue // idempotent: releasing twice never double-credits stock
		}
		if product, exists := m.products[reservation.ProductID]; exists && product.StockQuantity != nil {
			restored := *product.StockQuantity + reservation.Quantity
			product.StockQuantity = &restored
			m.products[reservation.ProductID] = product
		}
		reservation.Status = "released"
		m.reservations[id] = reservation
	}
	return nil
}

func (m *Memory) Commit(_ context.Context, businessID string, reservationIDs []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, id := range reservationIDs {
		reservation, ok := m.reservations[id]
		if !ok || reservation.BusinessID != businessID {
			return catalog.ErrNotFound
		}
		if reservation.Status == "held" {
			reservation.Status = "committed" // stock already decremented at reserve
			m.reservations[id] = reservation
		}
	}
	return nil
}
