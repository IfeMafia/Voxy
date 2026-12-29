package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ifemafia/voxy/backend/internal/auth"
	"github.com/ifemafia/voxy/backend/internal/businesses"
	"github.com/ifemafia/voxy/backend/internal/catalog"
)

// Postgres implements the Sprint 1 Store interfaces with database/sql
// (pgx stdlib driver). All business-owned queries are business-scoped.
type Postgres struct{ DB *sql.DB }

func NewPostgres(db *sql.DB) *Postgres { return &Postgres{DB: db} }

func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "23505")
}

const userColumns = `id, name, email, password_hash, role, token_version,
	(email_verified_at IS NOT NULL), created_at, updated_at`

func scanUser(row interface{ Scan(...any) error }) (auth.User, error) {
	var user auth.User
	err := row.Scan(&user.ID, &user.Name, &user.Email, &user.PasswordHash, &user.Role,
		&user.TokenVersion, &user.EmailVerified, &user.CreatedAt, &user.UpdatedAt)
	return user, err
}

func (p *Postgres) CreateUserWithBusiness(ctx context.Context, user auth.User, businessName, slug string) (auth.User, auth.BusinessRef, error) {
	tx, err := p.DB.BeginTx(ctx, nil)
	if err != nil {
		return auth.User{}, auth.BusinessRef{}, err
	}
	defer tx.Rollback()
	created, err := scanUser(tx.QueryRowContext(ctx,
		`INSERT INTO users (name, email, password_hash, role) VALUES ($1,$2,$3,$4) RETURNING `+userColumns,
		user.Name, user.Email, user.PasswordHash, user.Role))
	if err != nil {
		if isUniqueViolation(err) {
			return auth.User{}, auth.BusinessRef{}, fmt.Errorf("%w: email already registered", auth.ErrConflict)
		}
		return auth.User{}, auth.BusinessRef{}, err
	}
	var business auth.BusinessRef
	err = tx.QueryRowContext(ctx,
		`INSERT INTO businesses (owner_id, name, slug, email) VALUES ($1,$2,$3,$4)
		 RETURNING id, name, slug, email`,
		created.ID, businessName, slug, created.Email).Scan(&business.ID, &business.Name, &business.Slug, &business.Email)
	if err != nil {
		if isUniqueViolation(err) {
			return auth.User{}, auth.BusinessRef{}, fmt.Errorf("%w: slug already taken", auth.ErrConflict)
		}
		return auth.User{}, auth.BusinessRef{}, err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO business_ai_configs (business_id) VALUES ($1) ON CONFLICT (business_id) DO NOTHING`,
		business.ID); err != nil {
		return auth.User{}, auth.BusinessRef{}, err
	}
	if err := tx.Commit(); err != nil {
		return auth.User{}, auth.BusinessRef{}, err
	}
	return created, business, nil
}

func (p *Postgres) UserByEmail(ctx context.Context, email string) (auth.User, error) {
	user, err := scanUser(p.DB.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE email=$1`, email))
	if errors.Is(err, sql.ErrNoRows) {
		return auth.User{}, auth.ErrNotFound
	}
	return user, err
}

func (p *Postgres) UserByID(ctx context.Context, id string) (auth.User, error) {
	user, err := scanUser(p.DB.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE id=$1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return auth.User{}, auth.ErrNotFound
	}
	return user, err
}

func (p *Postgres) BusinessByOwner(ctx context.Context, ownerID string) (auth.BusinessRef, error) {
	var business auth.BusinessRef
	err := p.DB.QueryRowContext(ctx,
		`SELECT id, name, slug, email FROM businesses WHERE owner_id=$1 ORDER BY created_at LIMIT 1`,
		ownerID).Scan(&business.ID, &business.Name, &business.Slug, &business.Email)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.BusinessRef{}, auth.ErrNotFound
	}
	return business, err
}

func (p *Postgres) CreateOTP(ctx context.Context, otp auth.OTP) error {
	_, err := p.DB.ExecContext(ctx,
		`INSERT INTO otp_tokens (user_id, email, purpose, code_hash, expires_at) VALUES ($1,$2,$3,$4,$5)`,
		otp.UserID, otp.Email, otp.Purpose, otp.CodeHash, otp.ExpiresAt)
	return err
}

func (p *Postgres) LatestOTP(ctx context.Context, email, purpose string) (auth.OTP, error) {
	var otp auth.OTP
	var usedAt sql.NullTime
	err := p.DB.QueryRowContext(ctx,
		`SELECT id, user_id, email, purpose, code_hash, expires_at, used_at, created_at
		 FROM otp_tokens WHERE email=$1 AND purpose=$2 ORDER BY created_at DESC LIMIT 1`,
		email, purpose).Scan(&otp.ID, &otp.UserID, &otp.Email, &otp.Purpose, &otp.CodeHash,
		&otp.ExpiresAt, &usedAt, &otp.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.OTP{}, auth.ErrNotFound
	}
	if usedAt.Valid {
		otp.UsedAt = &usedAt.Time
	}
	return otp, err
}

func (p *Postgres) MarkOTPUsed(ctx context.Context, id string, at time.Time) error {
	_, err := p.DB.ExecContext(ctx, `UPDATE otp_tokens SET used_at=$2 WHERE id=$1 AND used_at IS NULL`, id, at)
	return err
}

func (p *Postgres) MarkEmailVerified(ctx context.Context, userID string, at time.Time) error {
	_, err := p.DB.ExecContext(ctx,
		`UPDATE users SET email_verified_at=$2, updated_at=now() WHERE id=$1`, userID, at)
	return err
}

func (p *Postgres) UpdatePassword(ctx context.Context, userID, passwordHash string) error {
	_, err := p.DB.ExecContext(ctx,
		`UPDATE users SET password_hash=$2, token_version=token_version+1, updated_at=now() WHERE id=$1`,
		userID, passwordHash)
	return err
}

func (p *Postgres) BumpTokenVersion(ctx context.Context, userID string) error {
	_, err := p.DB.ExecContext(ctx,
		`UPDATE users SET token_version=token_version+1, updated_at=now() WHERE id=$1`, userID)
	return err
}

const businessColumns = `b.id, COALESCE(b.owner_id::text,''), b.name, b.slug, b.category,
	b.description, b.phone, b.email, b.address, b.opening_hours, b.delivery_info,
	b.policies, b.is_open, b.orders_paused, b.created_at, b.updated_at,
	COALESCE(c.employee_name,'Voxy'), COALESCE(c.greeting,''), COALESCE(c.tone,''),
	COALESCE(c.fallback_message,''), COALESCE(c.escalation_triggers,'[]'::jsonb),
	COALESCE(c.rules,'[]'::jsonb), COALESCE(c.languages,'["en"]'::jsonb),
	COALESCE(c.voice_enabled,false), COALESCE(c.voice_languages,'["en","ig","yo"]'::jsonb)`

func scanBusiness(row interface{ Scan(...any) error }) (businesses.Business, error) {
	var b businesses.Business
	var address, hours, triggers, rules, languages, voiceLanguages []byte
	config := &businesses.AIConfig{}
	err := row.Scan(&b.ID, &b.OwnerID, &b.Name, &b.Slug, &b.Category, &b.Description,
		&b.Phone, &b.Email, &address, &hours, &b.DeliveryInfo, &b.Policies,
		&b.IsOpen, &b.OrdersPaused, &b.CreatedAt, &b.UpdatedAt,
		&config.EmployeeName, &config.Greeting, &config.Tone, &config.FallbackMessage,
		&triggers, &rules, &languages, &config.VoiceEnabled, &voiceLanguages)
	if err != nil {
		return businesses.Business{}, err
	}
	b.Address, b.OpeningHours = json.RawMessage(address), json.RawMessage(hours)
	config.EscalationTriggers = json.RawMessage(triggers)
	config.Rules = json.RawMessage(rules)
	config.Languages = json.RawMessage(languages)
	config.VoiceLanguages = json.RawMessage(voiceLanguages)
	b.AIConfig = config
	return b, nil
}

func (p *Postgres) BusinessByID(ctx context.Context, id string) (businesses.Business, error) {
	business, err := scanBusiness(p.DB.QueryRowContext(ctx,
		`SELECT `+businessColumns+` FROM businesses b
		 LEFT JOIN business_ai_configs c ON c.business_id=b.id WHERE b.id=$1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return businesses.Business{}, businesses.ErrNotFound
	}
	return business, err
}

func (p *Postgres) BusinessBySlug(ctx context.Context, slug string) (businesses.Business, error) {
	business, err := scanBusiness(p.DB.QueryRowContext(ctx,
		`SELECT `+businessColumns+` FROM businesses b
		 LEFT JOIN business_ai_configs c ON c.business_id=b.id WHERE b.slug=$1`, slug))
	if errors.Is(err, sql.ErrNoRows) {
		return businesses.Business{}, businesses.ErrNotFound
	}
	return business, err
}

func jsonOr(raw json.RawMessage, fallback string) []byte {
	if len(raw) == 0 {
		return []byte(fallback)
	}
	return raw
}

func (p *Postgres) UpdateBusiness(ctx context.Context, b businesses.Business) (businesses.Business, error) {
	tx, err := p.DB.BeginTx(ctx, nil)
	if err != nil {
		return businesses.Business{}, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx,
		`UPDATE businesses SET name=$2, slug=$3, category=$4, description=$5, phone=$6,
		 email=$7, address=$8, opening_hours=$9, delivery_info=$10, policies=$11,
		 is_open=$12, updated_at=now() WHERE id=$1`,
		b.ID, b.Name, b.Slug, b.Category, b.Description, b.Phone, b.Email,
		jsonOr(b.Address, `{}`), jsonOr(b.OpeningHours, `{}`), b.DeliveryInfo, b.Policies, b.IsOpen)
	if err != nil {
		if isUniqueViolation(err) {
			return businesses.Business{}, fmt.Errorf("%w: slug already taken", businesses.ErrConflict)
		}
		return businesses.Business{}, err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return businesses.Business{}, businesses.ErrNotFound
	}
	if b.AIConfig != nil {
		c := b.AIConfig
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO business_ai_configs (business_id, employee_name, greeting, tone,
			 fallback_message, escalation_triggers, rules, languages, voice_enabled, voice_languages)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
			 ON CONFLICT (business_id) DO UPDATE SET employee_name=EXCLUDED.employee_name,
			 greeting=EXCLUDED.greeting, tone=EXCLUDED.tone,
			 fallback_message=EXCLUDED.fallback_message,
			 escalation_triggers=EXCLUDED.escalation_triggers, rules=EXCLUDED.rules,
			 languages=EXCLUDED.languages, voice_enabled=EXCLUDED.voice_enabled,
			 voice_languages=EXCLUDED.voice_languages, updated_at=now()`,
			b.ID, c.EmployeeName, c.Greeting, c.Tone, c.FallbackMessage,
			jsonOr(c.EscalationTriggers, `[]`), jsonOr(c.Rules, `[]`),
			jsonOr(c.Languages, `["en"]`), c.VoiceEnabled,
			jsonOr(c.VoiceLanguages, `["en","ig","yo"]`)); err != nil {
			return businesses.Business{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return businesses.Business{}, err
	}
	return p.BusinessByID(ctx, b.ID)
}

func (p *Postgres) SetOrdersPaused(ctx context.Context, businessID string, paused bool) (businesses.Business, error) {
	result, err := p.DB.ExecContext(ctx,
		`UPDATE businesses SET orders_paused=$2, updated_at=now() WHERE id=$1`, businessID, paused)
	if err != nil {
		return businesses.Business{}, err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return businesses.Business{}, businesses.ErrNotFound
	}
	return p.BusinessByID(ctx, businessID)
}

const productColumns = `id, business_id, name, description, price_kobo, discount_kobo,
	image_url, category, tags, is_available, stock_quantity, low_stock_threshold,
	voxy_note, created_at, updated_at`

func scanProduct(row interface{ Scan(...any) error }) (catalog.Product, error) {
	var product catalog.Product
	var tags []byte
	var stock, threshold sql.NullInt64
	err := row.Scan(&product.ID, &product.BusinessID, &product.Name, &product.Description,
		&product.PriceKobo, &product.DiscountKobo, &product.ImageURL, &product.Category,
		&tags, &product.IsAvailable, &stock, &threshold, &product.VoxyNote,
		&product.CreatedAt, &product.UpdatedAt)
	if err != nil {
		return catalog.Product{}, err
	}
	product.Tags = json.RawMessage(tags)
	if stock.Valid {
		value := int(stock.Int64)
		product.StockQuantity = &value
	}
	if threshold.Valid {
		value := int(threshold.Int64)
		product.LowStockThreshold = &value
	}
	return product, nil
}

func (p *Postgres) CreateProduct(ctx context.Context, product catalog.Product) (catalog.Product, error) {
	return scanProduct(p.DB.QueryRowContext(ctx,
		`INSERT INTO products (business_id, name, description, price_kobo, discount_kobo,
		 image_url, category, tags, is_available, stock_quantity, low_stock_threshold, voxy_note)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING `+productColumns,
		product.BusinessID, product.Name, product.Description, product.PriceKobo,
		product.DiscountKobo, product.ImageURL, product.Category, jsonOr(product.Tags, `[]`),
		product.IsAvailable, product.StockQuantity, product.LowStockThreshold, product.VoxyNote))
}

func (p *Postgres) ProductByID(ctx context.Context, businessID, id string) (catalog.Product, error) {
	product, err := scanProduct(p.DB.QueryRowContext(ctx,
		`SELECT `+productColumns+` FROM products WHERE business_id=$1 AND id=$2`, businessID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return catalog.Product{}, catalog.ErrNotFound
	}
	return product, err
}

func (p *Postgres) ListProducts(ctx context.Context, businessID string, availableOnly bool) ([]catalog.Product, error) {
	rows, err := p.DB.QueryContext(ctx,
		`SELECT `+productColumns+` FROM products
		 WHERE business_id=$1 AND (NOT $2 OR is_available) ORDER BY created_at DESC`,
		businessID, availableOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	products := []catalog.Product{}
	for rows.Next() {
		product, err := scanProduct(rows)
		if err != nil {
			return nil, err
		}
		products = append(products, product)
	}
	return products, rows.Err()
}

func (p *Postgres) UpdateProduct(ctx context.Context, product catalog.Product) (catalog.Product, error) {
	updated, err := scanProduct(p.DB.QueryRowContext(ctx,
		`UPDATE products SET name=$3, description=$4, price_kobo=$5, discount_kobo=$6,
		 image_url=$7, category=$8, tags=$9, is_available=$10, stock_quantity=$11,
		 low_stock_threshold=$12, voxy_note=$13, updated_at=now()
		 WHERE business_id=$1 AND id=$2 RETURNING `+productColumns,
		product.BusinessID, product.ID, product.Name, product.Description, product.PriceKobo,
		product.DiscountKobo, product.ImageURL, product.Category, jsonOr(product.Tags, `[]`),
		product.IsAvailable, product.StockQuantity, product.LowStockThreshold, product.VoxyNote))
	if errors.Is(err, sql.ErrNoRows) {
		return catalog.Product{}, catalog.ErrNotFound
	}
	return updated, err
}

func (p *Postgres) DeleteProduct(ctx context.Context, businessID, id string) error {
	result, err := p.DB.ExecContext(ctx,
		`DELETE FROM products WHERE business_id=$1 AND id=$2`, businessID, id)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return catalog.ErrNotFound
	}
	return nil
}

// Reserve locks product rows (SELECT ... FOR UPDATE) inside one transaction
// and decrements stock at hold time, so concurrent orders cannot oversell.
func (p *Postgres) Reserve(ctx context.Context, businessID string, orderID *string, items []catalog.ReserveItem, expiresAt *time.Time) ([]catalog.Reservation, error) {
	tx, err := p.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for _, item := range items {
		var available bool
		var stock sql.NullInt64
		err := tx.QueryRowContext(ctx,
			`SELECT is_available, stock_quantity FROM products
			 WHERE business_id=$1 AND id=$2 FOR UPDATE`, businessID, item.ProductID).
			Scan(&available, &stock)
		if errors.Is(err, sql.ErrNoRows) || !available ||
			(stock.Valid && stock.Int64 < int64(item.Quantity)) {
			return nil, catalog.ErrUnavailable
		}
		if err != nil {
			return nil, err
		}
	}
	reservations := make([]catalog.Reservation, 0, len(items))
	for _, item := range items {
		if _, err := tx.ExecContext(ctx,
			`UPDATE products SET stock_quantity = stock_quantity - $3, updated_at=now()
			 WHERE business_id=$1 AND id=$2 AND stock_quantity IS NOT NULL`,
			businessID, item.ProductID, item.Quantity); err != nil {
			return nil, err
		}
		var reservation catalog.Reservation
		var expiry sql.NullTime
		err := tx.QueryRowContext(ctx,
			`INSERT INTO inventory_reservations (business_id, product_id, order_id, quantity, status, expires_at)
			 VALUES ($1,$2,$3,$4,'held',$5)
			 RETURNING id, business_id, product_id, quantity, status, expires_at, created_at`,
			businessID, item.ProductID, orderID, item.Quantity, expiresAt).
			Scan(&reservation.ID, &reservation.BusinessID, &reservation.ProductID,
				&reservation.Quantity, &reservation.Status, &expiry, &reservation.CreatedAt)
		if err != nil {
			return nil, err
		}
		reservation.OrderID = orderID
		if expiry.Valid {
			reservation.ExpiresAt = &expiry.Time
		}
		reservations = append(reservations, reservation)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return reservations, nil
}

func (p *Postgres) Release(ctx context.Context, businessID string, reservationIDs []string) error {
	tx, err := p.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range reservationIDs {
		var productID, status string
		var quantity int
		err := tx.QueryRowContext(ctx,
			`SELECT product_id, quantity, status FROM inventory_reservations
			 WHERE business_id=$1 AND id=$2 FOR UPDATE`, businessID, id).
			Scan(&productID, &quantity, &status)
		if errors.Is(err, sql.ErrNoRows) {
			return catalog.ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != "held" {
			continue // idempotent release
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE products SET stock_quantity = stock_quantity + $3, updated_at=now()
			 WHERE business_id=$1 AND id=$2 AND stock_quantity IS NOT NULL`,
			businessID, productID, quantity); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE inventory_reservations SET status='released' WHERE id=$1`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (p *Postgres) Commit(ctx context.Context, businessID string, reservationIDs []string) error {
	for _, id := range reservationIDs {
		result, err := p.DB.ExecContext(ctx,
			`UPDATE inventory_reservations SET status='committed'
			 WHERE business_id=$1 AND id=$2 AND status='held'`, businessID, id)
		if err != nil {
			return err
		}
		if affected, _ := result.RowsAffected(); affected == 0 {
			// Already committed/released is a no-op only if it exists.
			var exists bool
			if err := p.DB.QueryRowContext(ctx,
				`SELECT EXISTS(SELECT 1 FROM inventory_reservations WHERE business_id=$1 AND id=$2)`,
				businessID, id).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return catalog.ErrNotFound
			}
		}
	}
	return nil
}
