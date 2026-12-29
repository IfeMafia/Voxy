package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"net/smtp"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")
	ErrValidation   = errors.New("validation error")
	ErrUnauthorized = errors.New("unauthorized")
)

const (
	PurposeEmailVerify   = "email_verify"
	PurposePasswordReset = "password_reset"
)

type User struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Email         string    `json:"email"`
	PasswordHash  string    `json:"-"`
	Role          string    `json:"role"`
	TokenVersion  int       `json:"-"`
	EmailVerified bool      `json:"emailVerified"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type BusinessRef struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Slug  string `json:"slug"`
	Email string `json:"email"`
}

type OTP struct {
	ID        string
	UserID    string
	Email     string
	Purpose   string
	CodeHash  string
	ExpiresAt time.Time
	UsedAt    *time.Time
	CreatedAt time.Time
}

// Store is implemented by the Postgres store in production and by the
// in-memory store in tests. Implementations must enforce unique email and
// unique business slug, returning ErrConflict on violation.
type Store interface {
	CreateUserWithBusiness(ctx context.Context, user User, businessName, slug string) (User, BusinessRef, error)
	UserByEmail(ctx context.Context, email string) (User, error)
	UserByID(ctx context.Context, id string) (User, error)
	BusinessByOwner(ctx context.Context, ownerID string) (BusinessRef, error)
	CreateOTP(ctx context.Context, otp OTP) error
	LatestOTP(ctx context.Context, email, purpose string) (OTP, error)
	MarkOTPUsed(ctx context.Context, id string, at time.Time) error
	MarkEmailVerified(ctx context.Context, userID string, at time.Time) error
	// UpdatePassword also bumps token version, revoking existing tokens.
	UpdatePassword(ctx context.Context, userID, passwordHash string) error
	BumpTokenVersion(ctx context.Context, userID string) error
}

// Mailer delivers OTP codes. Implementations must never log the code.
type Mailer interface {
	SendOTP(ctx context.Context, email, purpose, code string) error
}

// LogMailer is the no-provider stub: it records that a code was issued
// without recording the code itself.
type LogMailer struct{}

func (LogMailer) SendOTP(_ context.Context, email, purpose, _ string) error {
	slog.Info("otp issued (no mail provider configured)", "email", email, "purpose", purpose)
	return nil
}

// SMTPMailer sends OTP codes through a configured SMTP server.
type SMTPMailer struct {
	Host, Port, Username, Password, From string
}

func (m SMTPMailer) SendOTP(_ context.Context, email, purpose, code string) error {
	subject := "Your Voxy verification code"
	if purpose == PurposePasswordReset {
		subject = "Your Voxy password reset code"
	}
	body := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nYour Voxy code is %s. It expires shortly and can be used once. If you did not request it, ignore this email.\r\n", m.From, email, subject, code)
	var auth smtp.Auth
	if m.Username != "" {
		auth = smtp.PlainAuth("", m.Username, m.Password, m.Host)
	}
	return smtp.SendMail(net.JoinHostPort(m.Host, m.Port), auth, m.From, []string{email}, []byte(body))
}

type Claims struct {
	Subject    string `json:"sub"`
	BusinessID string `json:"business_id"`
	Email      string `json:"email"`
	Role       string `json:"role"`
	TokenVer   int    `json:"tv"`
	Issuer     string `json:"iss"`
	IssuedAt   int64  `json:"iat"`
	ExpiresAt  int64  `json:"exp"`
	ID         string `json:"jti"`
}

type Result struct {
	Token    string      `json:"token"`
	User     User        `json:"user"`
	Business BusinessRef `json:"business"`
}

type Service struct {
	Store  Store
	Secret string
	Issuer string
	TTL    time.Duration
	Mailer Mailer
	Now    func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) mailer() Mailer {
	if s.Mailer != nil {
		return s.Mailer
	}
	return LogMailer{}
}

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func Slugify(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	lastDash := true
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func ValidSlug(slug string) bool {
	return len(slug) >= 3 && len(slug) <= 80 && slugPattern.MatchString(slug)
}

func normalizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if _, err := mail.ParseAddress(email); err != nil {
		return "", fmt.Errorf("%w: a valid email is required", ErrValidation)
	}
	return email, nil
}

func validatePassword(password string) error {
	if len(password) < 8 {
		return fmt.Errorf("%w: password must be at least 8 characters", ErrValidation)
	}
	return nil
}

func (s *Service) Signup(ctx context.Context, name, email, password, businessName, slug string) (Result, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return Result{}, err
	}
	if err := validatePassword(password); err != nil {
		return Result{}, err
	}
	name = strings.TrimSpace(name)
	businessName = strings.TrimSpace(businessName)
	if businessName == "" {
		businessName = name
	}
	if businessName == "" {
		return Result{}, fmt.Errorf("%w: business name is required", ErrValidation)
	}
	slug = strings.ToLower(strings.TrimSpace(slug))
	if slug == "" {
		slug = Slugify(businessName)
	}
	if !ValidSlug(slug) {
		return Result{}, fmt.Errorf("%w: slug must be lowercase letters, numbers and single hyphens", ErrValidation)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return Result{}, err
	}
	user, business, err := s.Store.CreateUserWithBusiness(ctx, User{Name: name, Email: email, PasswordHash: string(hash), Role: "owner"}, businessName, slug)
	if err != nil {
		return Result{}, err
	}
	// Best-effort verification code; signup itself already succeeded.
	_ = s.issueOTP(ctx, user, PurposeEmailVerify, 10*time.Minute)
	return s.result(user, business)
}

func (s *Service) Login(ctx context.Context, email, password string) (Result, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return Result{}, ErrUnauthorized
	}
	user, err := s.Store.UserByEmail(ctx, email)
	if err != nil {
		// Spend comparable time so login does not reveal registered emails.
		_ = bcrypt.CompareHashAndPassword([]byte("$2a$10$invalidinvalidinvalidinvalidinvalidinvalidinvalidinv"), []byte(password))
		return Result{}, ErrUnauthorized
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return Result{}, ErrUnauthorized
	}
	business, err := s.Store.BusinessByOwner(ctx, user.ID)
	if err != nil {
		return Result{}, err
	}
	return s.result(user, business)
}

func (s *Service) Me(ctx context.Context, userID string) (User, BusinessRef, error) {
	user, err := s.Store.UserByID(ctx, userID)
	if err != nil {
		return User{}, BusinessRef{}, err
	}
	business, err := s.Store.BusinessByOwner(ctx, user.ID)
	return user, business, err
}

// ForgotPassword always succeeds from the caller's point of view so the
// endpoint cannot be used to enumerate registered emails.
func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	email, err := normalizeEmail(email)
	if err != nil {
		return nil
	}
	user, err := s.Store.UserByEmail(ctx, email)
	if err != nil {
		return nil
	}
	return s.issueOTP(ctx, user, PurposePasswordReset, 15*time.Minute)
}

func (s *Service) ResetPassword(ctx context.Context, email, code, newPassword string) error {
	if err := validatePassword(newPassword); err != nil {
		return err
	}
	user, err := s.consumeOTP(ctx, email, PurposePasswordReset, code)
	if err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.Store.UpdatePassword(ctx, user.ID, string(hash))
}

func (s *Service) VerifyOTP(ctx context.Context, email, code string) error {
	user, err := s.consumeOTP(ctx, email, PurposeEmailVerify, code)
	if err != nil {
		return err
	}
	return s.Store.MarkEmailVerified(ctx, user.ID, s.now())
}

func (s *Service) ChangePassword(ctx context.Context, userID, current, newPassword string) error {
	if err := validatePassword(newPassword); err != nil {
		return err
	}
	user, err := s.Store.UserByID(ctx, userID)
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(current)) != nil {
		return ErrUnauthorized
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.Store.UpdatePassword(ctx, user.ID, string(hash))
}

// Logout revokes every outstanding token for the user (token version bump).
func (s *Service) Logout(ctx context.Context, userID string) error {
	return s.Store.BumpTokenVersion(ctx, userID)
}

func (s *Service) issueOTP(ctx context.Context, user User, purpose string, ttl time.Duration) error {
	var raw [4]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return err
	}
	code := fmt.Sprintf("%06d", (int(raw[0])<<16|int(raw[1])<<8|int(raw[2]))%1000000)
	hash, err := bcrypt.GenerateFromPassword([]byte(code), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if err := s.Store.CreateOTP(ctx, OTP{
		UserID: user.ID, Email: user.Email, Purpose: purpose,
		CodeHash: string(hash), ExpiresAt: s.now().Add(ttl),
	}); err != nil {
		return err
	}
	return s.mailer().SendOTP(ctx, user.Email, purpose, code)
}

func (s *Service) consumeOTP(ctx context.Context, email, purpose, code string) (User, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return User{}, ErrUnauthorized
	}
	otp, err := s.Store.LatestOTP(ctx, email, purpose)
	if err != nil || otp.UsedAt != nil || s.now().After(otp.ExpiresAt) {
		return User{}, ErrUnauthorized
	}
	if bcrypt.CompareHashAndPassword([]byte(otp.CodeHash), []byte(strings.TrimSpace(code))) != nil {
		return User{}, ErrUnauthorized
	}
	if err := s.Store.MarkOTPUsed(ctx, otp.ID, s.now()); err != nil {
		return User{}, err
	}
	return s.Store.UserByID(ctx, otp.UserID)
}

func (s *Service) result(user User, business BusinessRef) (Result, error) {
	token, err := s.issueToken(user, business)
	if err != nil {
		return Result{}, err
	}
	user.PasswordHash = ""
	return Result{Token: token, User: user, Business: business}, nil
}

func (s *Service) issueToken(user User, business BusinessRef) (string, error) {
	now := s.now()
	ttl := s.TTL
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	claims := Claims{
		Subject: user.ID, BusinessID: business.ID, Email: user.Email, Role: user.Role,
		TokenVer: user.TokenVersion, Issuer: s.Issuer,
		IssuedAt: now.Unix(), ExpiresAt: now.Add(ttl).Unix(), ID: hex.EncodeToString(raw[:]),
	}
	header, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	signing := b64(header) + "." + b64(payload)
	return signing + "." + b64(s.sign(signing)), nil
}

// Authenticate verifies signature, issuer, expiry, and token version so
// logout/password changes revoke outstanding tokens immediately.
func (s *Service) Authenticate(ctx context.Context, token string) (Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Claims{}, ErrUnauthorized
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(signature, s.sign(parts[0]+"."+parts[1])) {
		return Claims{}, ErrUnauthorized
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Claims{}, ErrUnauthorized
	}
	var claims Claims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return Claims{}, ErrUnauthorized
	}
	if claims.Issuer != s.Issuer || claims.Subject == "" || claims.BusinessID == "" ||
		s.now().Unix() >= claims.ExpiresAt {
		return Claims{}, ErrUnauthorized
	}
	user, err := s.Store.UserByID(ctx, claims.Subject)
	if err != nil || user.TokenVersion != claims.TokenVer {
		return Claims{}, ErrUnauthorized
	}
	return claims, nil
}

func (s *Service) sign(value string) []byte {
	mac := hmac.New(sha256.New, []byte(s.Secret))
	mac.Write([]byte(value))
	return mac.Sum(nil)
}

func b64(data []byte) string { return base64.RawURLEncoding.EncodeToString(data) }
