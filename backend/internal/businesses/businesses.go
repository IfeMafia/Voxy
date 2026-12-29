package businesses

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ifemafia/voxy/backend/internal/auth"
)

var (
	ErrNotFound   = errors.New("not found")
	ErrConflict   = errors.New("conflict")
	ErrValidation = errors.New("validation error")
	ErrForbidden  = errors.New("forbidden")
)

type AIConfig struct {
	EmployeeName       string          `json:"employeeName"`
	Greeting           string          `json:"greeting"`
	Tone               string          `json:"tone"`
	FallbackMessage    string          `json:"fallbackMessage"`
	EscalationTriggers json.RawMessage `json:"escalationTriggers"`
	Rules              json.RawMessage `json:"rules"`
	Languages          json.RawMessage `json:"languages"`
	VoiceEnabled       bool            `json:"voiceEnabled"`
	VoiceLanguages     json.RawMessage `json:"voiceLanguages"`
}

type Business struct {
	ID           string          `json:"id"`
	OwnerID      string          `json:"ownerId,omitempty"`
	Name         string          `json:"name"`
	Slug         string          `json:"slug"`
	Category     string          `json:"category"`
	Description  string          `json:"description"`
	Phone        string          `json:"phone,omitempty"`
	Email        string          `json:"email,omitempty"`
	Address      json.RawMessage `json:"address"`
	OpeningHours json.RawMessage `json:"openingHours"`
	DeliveryInfo string          `json:"deliveryInfo"`
	Policies     string          `json:"policies"`
	IsOpen       bool            `json:"isOpen"`
	OrdersPaused bool            `json:"ordersPaused"`
	AIConfig     *AIConfig       `json:"aiConfig,omitempty"`
	CreatedAt    time.Time       `json:"createdAt"`
	UpdatedAt    time.Time       `json:"updatedAt"`
}

// Public strips owner/private fields for the storefront view.
func (b Business) Public() Business {
	b.OwnerID = ""
	b.Phone = ""
	b.Email = ""
	b.AIConfig = nil
	return b
}

// Patch uses pointers so absent fields stay untouched.
type Patch struct {
	Name         *string         `json:"name"`
	Slug         *string         `json:"slug"`
	Category     *string         `json:"category"`
	Description  *string         `json:"description"`
	Phone        *string         `json:"phone"`
	Email        *string         `json:"email"`
	Address      json.RawMessage `json:"address"`
	OpeningHours json.RawMessage `json:"openingHours"`
	DeliveryInfo *string         `json:"deliveryInfo"`
	Policies     *string         `json:"policies"`
	IsOpen       *bool           `json:"isOpen"`
	AIConfig     *AIConfig       `json:"aiConfig"`
}

type Store interface {
	BusinessByID(ctx context.Context, id string) (Business, error)
	BusinessBySlug(ctx context.Context, slug string) (Business, error)
	// UpdateBusiness must return ErrConflict when the slug is taken.
	UpdateBusiness(ctx context.Context, business Business) (Business, error)
	SetOrdersPaused(ctx context.Context, businessID string, paused bool) (Business, error)
}

type Service struct{ Store Store }

// requireTenant is the tenant-isolation rule: the business comes from the
// authenticated token, never from a client-supplied ID alone.
func requireTenant(tokenBusinessID, requestedID string) error {
	if tokenBusinessID == "" || requestedID != tokenBusinessID {
		return ErrForbidden
	}
	return nil
}

func (s *Service) GetOwner(ctx context.Context, tokenBusinessID, requestedID string) (Business, error) {
	if err := requireTenant(tokenBusinessID, requestedID); err != nil {
		return Business{}, err
	}
	return s.Store.BusinessByID(ctx, requestedID)
}

func (s *Service) GetPublicBySlug(ctx context.Context, slug string) (Business, error) {
	business, err := s.Store.BusinessBySlug(ctx, strings.ToLower(strings.TrimSpace(slug)))
	if err != nil {
		return Business{}, err
	}
	return business.Public(), nil
}

func (s *Service) Update(ctx context.Context, tokenBusinessID, requestedID string, patch Patch) (Business, error) {
	current, err := s.GetOwner(ctx, tokenBusinessID, requestedID)
	if err != nil {
		return Business{}, err
	}
	if patch.Name != nil {
		current.Name = strings.TrimSpace(*patch.Name)
		if current.Name == "" {
			return Business{}, fmt.Errorf("%w: name cannot be empty", ErrValidation)
		}
	}
	if patch.Slug != nil {
		slug := strings.ToLower(strings.TrimSpace(*patch.Slug))
		if !auth.ValidSlug(slug) {
			return Business{}, fmt.Errorf("%w: slug must be lowercase letters, numbers and single hyphens", ErrValidation)
		}
		current.Slug = slug
	}
	if patch.Category != nil {
		current.Category = strings.TrimSpace(*patch.Category)
	}
	if patch.Description != nil {
		current.Description = *patch.Description
	}
	if patch.Phone != nil {
		current.Phone = strings.TrimSpace(*patch.Phone)
	}
	if patch.Email != nil {
		current.Email = strings.ToLower(strings.TrimSpace(*patch.Email))
	}
	if len(patch.Address) > 0 {
		if !json.Valid(patch.Address) {
			return Business{}, fmt.Errorf("%w: address must be JSON", ErrValidation)
		}
		current.Address = patch.Address
	}
	if len(patch.OpeningHours) > 0 {
		if !json.Valid(patch.OpeningHours) {
			return Business{}, fmt.Errorf("%w: openingHours must be JSON", ErrValidation)
		}
		current.OpeningHours = patch.OpeningHours
	}
	if patch.DeliveryInfo != nil {
		current.DeliveryInfo = *patch.DeliveryInfo
	}
	if patch.Policies != nil {
		current.Policies = *patch.Policies
	}
	if patch.IsOpen != nil {
		current.IsOpen = *patch.IsOpen
	}
	if patch.AIConfig != nil {
		current.AIConfig = patch.AIConfig
	}
	return s.Store.UpdateBusiness(ctx, current)
}

func (s *Service) PauseOrders(ctx context.Context, tokenBusinessID, requestedID string) (Business, error) {
	if err := requireTenant(tokenBusinessID, requestedID); err != nil {
		return Business{}, err
	}
	return s.Store.SetOrdersPaused(ctx, requestedID, true)
}

func (s *Service) ResumeOrders(ctx context.Context, tokenBusinessID, requestedID string) (Business, error) {
	if err := requireTenant(tokenBusinessID, requestedID); err != nil {
		return Business{}, err
	}
	return s.Store.SetOrdersPaused(ctx, requestedID, false)
}
