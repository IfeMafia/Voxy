package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/ifemafia/voxy/backend/internal/auth"
	"github.com/ifemafia/voxy/backend/internal/businesses"
	"github.com/ifemafia/voxy/backend/internal/catalog"
	"github.com/ifemafia/voxy/backend/internal/uploads"
)

// Dependencies wires Sprint 1 modules into the router. Any nil service
// makes its routes return 503 instead of pretending to work.
type Dependencies struct {
	Auth           *auth.Service
	Businesses     *businesses.Service
	Catalog        *catalog.Service
	Uploads        uploads.Storage
	UploadMaxBytes int64
}

type claimsKey struct{}

func claimsFrom(r *http.Request) (auth.Claims, bool) {
	claims, ok := r.Context().Value(claimsKey{}).(auth.Claims)
	return claims, ok
}

func (d Dependencies) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.Auth == nil {
			writeError(w, r, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "auth is not configured")
			return
		}
		header := r.Header.Get("Authorization")
		token, found := strings.CutPrefix(header, "Bearer ")
		if !found || strings.TrimSpace(token) == "" {
			writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "missing bearer token")
			return
		}
		claims, err := d.Auth.Authenticate(r.Context(), strings.TrimSpace(token))
		if err != nil {
			writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "invalid or expired token")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), claimsKey{}, claims)))
	}
}

// optionalAuth attaches claims when a valid token is present and otherwise
// lets the handler serve the public view.
func (d Dependencies) optionalAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.Auth != nil {
			if token, found := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); found {
				if claims, err := d.Auth.Authenticate(r.Context(), strings.TrimSpace(token)); err == nil {
					r = r.WithContext(context.WithValue(r.Context(), claimsKey{}, claims))
				}
			}
		}
		next(w, r)
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil || len(body) == 0 || json.Unmarshal(body, target) != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "request body must be valid JSON")
		return false
	}
	return true
}

func writeServiceError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, auth.ErrValidation), errors.Is(err, businesses.ErrValidation),
		errors.Is(err, catalog.ErrValidation), errors.Is(err, uploads.ErrValidation):
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	case errors.Is(err, auth.ErrUnauthorized):
		writeError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "invalid credentials or code")
	case errors.Is(err, businesses.ErrForbidden):
		writeError(w, r, http.StatusForbidden, "FORBIDDEN", "not allowed for this business")
	case errors.Is(err, auth.ErrNotFound), errors.Is(err, businesses.ErrNotFound),
		errors.Is(err, catalog.ErrNotFound):
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "resource not found")
	case errors.Is(err, auth.ErrConflict), errors.Is(err, businesses.ErrConflict),
		errors.Is(err, catalog.ErrConflict):
		writeError(w, r, http.StatusConflict, "CONFLICT", err.Error())
	case errors.Is(err, catalog.ErrUnavailable):
		writeError(w, r, http.StatusUnprocessableEntity, "UNPROCESSABLE_ENTITY", "product unavailable or insufficient stock")
	case errors.Is(err, uploads.ErrNotConfigured):
		writeError(w, r, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "image storage is not configured")
	default:
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
	}
}

func (d Dependencies) unavailable(w http.ResponseWriter, r *http.Request) {
	writeError(w, r, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "database is not configured")
}

// --- Auth (IFE-61) ---

func (d Dependencies) signup(w http.ResponseWriter, r *http.Request) {
	if d.Auth == nil {
		d.unavailable(w, r)
		return
	}
	var in struct {
		Name         string `json:"name"`
		Email        string `json:"email"`
		Password     string `json:"password"`
		BusinessName string `json:"businessName"`
		Slug         string `json:"slug"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	name := in.BusinessName
	if name == "" {
		name = in.Name
	}
	result, err := d.Auth.Signup(r.Context(), in.Name, in.Email, in.Password, name, in.Slug)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusCreated, result)
}

func (d Dependencies) login(w http.ResponseWriter, r *http.Request) {
	if d.Auth == nil {
		d.unavailable(w, r)
		return
	}
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	result, err := d.Auth.Login(r.Context(), in.Email, in.Password)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, result)
}

func (d Dependencies) me(w http.ResponseWriter, r *http.Request) {
	claims, _ := claimsFrom(r)
	user, business, err := d.Auth.Me(r.Context(), claims.Subject)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	user.PasswordHash = ""
	writeJSON(w, r, http.StatusOK, map[string]any{"user": user, "business": business})
}

func (d Dependencies) forgotPassword(w http.ResponseWriter, r *http.Request) {
	if d.Auth == nil {
		d.unavailable(w, r)
		return
	}
	var in struct {
		Email string `json:"email"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	_ = d.Auth.ForgotPassword(r.Context(), in.Email)
	writeJSON(w, r, http.StatusOK, map[string]any{
		"message": "if that email is registered, a reset code has been sent",
	})
}

func (d Dependencies) resetPassword(w http.ResponseWriter, r *http.Request) {
	if d.Auth == nil {
		d.unavailable(w, r)
		return
	}
	var in struct {
		Email       string `json:"email"`
		Code        string `json:"code"`
		OTP         string `json:"otp"`
		NewPassword string `json:"newPassword"`
		Password    string `json:"password"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	code, password := in.Code, in.NewPassword
	if code == "" {
		code = in.OTP
	}
	if password == "" {
		password = in.Password
	}
	if err := d.Auth.ResetPassword(r.Context(), in.Email, code, password); err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"message": "password reset; log in again"})
}

func (d Dependencies) verifyOTP(w http.ResponseWriter, r *http.Request) {
	if d.Auth == nil {
		d.unavailable(w, r)
		return
	}
	var in struct {
		Email string `json:"email"`
		Code  string `json:"code"`
		OTP   string `json:"otp"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	code := in.Code
	if code == "" {
		code = in.OTP
	}
	if err := d.Auth.VerifyOTP(r.Context(), in.Email, code); err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"message": "email verified"})
}

func (d Dependencies) changePassword(w http.ResponseWriter, r *http.Request) {
	claims, _ := claimsFrom(r)
	var in struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := d.Auth.ChangePassword(r.Context(), claims.Subject, in.CurrentPassword, in.NewPassword); err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"message": "password changed; log in again"})
}

func (d Dependencies) logout(w http.ResponseWriter, r *http.Request) {
	claims, _ := claimsFrom(r)
	if err := d.Auth.Logout(r.Context(), claims.Subject); err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"message": "logged out"})
}

// --- Businesses (IFE-62) ---

func (d Dependencies) getBusiness(w http.ResponseWriter, r *http.Request) {
	if d.Businesses == nil {
		d.unavailable(w, r)
		return
	}
	claims, _ := claimsFrom(r)
	business, err := d.Businesses.GetOwner(r.Context(), claims.BusinessID, r.PathValue("id"))
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, business)
}

func (d Dependencies) getBusinessBySlug(w http.ResponseWriter, r *http.Request) {
	if d.Businesses == nil {
		d.unavailable(w, r)
		return
	}
	business, err := d.Businesses.GetPublicBySlug(r.Context(), r.PathValue("slug"))
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, business)
}

func (d Dependencies) updateBusiness(w http.ResponseWriter, r *http.Request) {
	if d.Businesses == nil {
		d.unavailable(w, r)
		return
	}
	claims, _ := claimsFrom(r)
	var patch businesses.Patch
	if !decodeJSON(w, r, &patch) {
		return
	}
	business, err := d.Businesses.Update(r.Context(), claims.BusinessID, r.PathValue("id"), patch)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, business)
}

func (d Dependencies) pauseOrders(w http.ResponseWriter, r *http.Request) {
	d.setPaused(w, r, true)
}

func (d Dependencies) resumeOrders(w http.ResponseWriter, r *http.Request) {
	d.setPaused(w, r, false)
}

func (d Dependencies) setPaused(w http.ResponseWriter, r *http.Request, paused bool) {
	if d.Businesses == nil {
		d.unavailable(w, r)
		return
	}
	claims, _ := claimsFrom(r)
	var business businesses.Business
	var err error
	if paused {
		business, err = d.Businesses.PauseOrders(r.Context(), claims.BusinessID, r.PathValue("id"))
	} else {
		business, err = d.Businesses.ResumeOrders(r.Context(), claims.BusinessID, r.PathValue("id"))
	}
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, business)
}

// --- Catalog (IFE-66) ---

// businessSubresource serves GET /businesses/by-slug/{slug} (public) and
// GET /businesses/{businessId}/products (owner) which overlap in the mux.
func (d Dependencies) businessSubresource(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("id") == "by-slug" {
		r.SetPathValue("slug", r.PathValue("rest"))
		d.getBusinessBySlug(w, r)
		return
	}
	if r.PathValue("rest") == "products" {
		d.requireAuth(d.listBusinessProducts)(w, r)
		return
	}
	writeError(w, r, http.StatusNotFound, "NOT_FOUND", "route not found")
}

func (d Dependencies) listBusinessProducts(w http.ResponseWriter, r *http.Request) {
	if d.Catalog == nil {
		d.unavailable(w, r)
		return
	}
	claims, _ := claimsFrom(r)
	if r.PathValue("id") != claims.BusinessID {
		writeError(w, r, http.StatusForbidden, "FORBIDDEN", "not allowed for this business")
		return
	}
	products, err := d.Catalog.List(r.Context(), claims.BusinessID, r.URL.Query().Get("isAvailable") == "true")
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"items": products, "total": len(products)})
}

func (d Dependencies) listPublicProducts(w http.ResponseWriter, r *http.Request) {
	if d.Catalog == nil {
		d.unavailable(w, r)
		return
	}
	businessID := r.URL.Query().Get("businessId")
	if businessID == "" {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "businessId query parameter is required")
		return
	}
	products, err := d.Catalog.List(r.Context(), businessID, r.URL.Query().Get("isAvailable") == "true")
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	public := make([]catalog.Product, len(products))
	for i, product := range products {
		public[i] = product.Public()
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"items": public, "total": len(public)})
}

func (d Dependencies) createProduct(w http.ResponseWriter, r *http.Request) {
	if d.Catalog == nil {
		d.unavailable(w, r)
		return
	}
	claims, _ := claimsFrom(r)
	var in catalog.ProductInput
	if !decodeJSON(w, r, &in) {
		return
	}
	product, err := d.Catalog.Create(r.Context(), claims.BusinessID, in)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusCreated, product)
}

func (d Dependencies) getProduct(w http.ResponseWriter, r *http.Request) {
	if d.Catalog == nil {
		d.unavailable(w, r)
		return
	}
	// Owner view when authenticated for that business; otherwise public
	// view scoped by the businessId query parameter.
	if claims, ok := claimsFrom(r); ok {
		product, err := d.Catalog.Get(r.Context(), claims.BusinessID, r.PathValue("id"))
		if err != nil {
			writeServiceError(w, r, err)
			return
		}
		writeJSON(w, r, http.StatusOK, product)
		return
	}
	businessID := r.URL.Query().Get("businessId")
	if businessID == "" {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "businessId query parameter is required")
		return
	}
	product, err := d.Catalog.Get(r.Context(), businessID, r.PathValue("id"))
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, product.Public())
}

func (d Dependencies) updateProduct(w http.ResponseWriter, r *http.Request) {
	if d.Catalog == nil {
		d.unavailable(w, r)
		return
	}
	claims, _ := claimsFrom(r)
	var patch catalog.ProductPatch
	if !decodeJSON(w, r, &patch) {
		return
	}
	product, err := d.Catalog.Update(r.Context(), claims.BusinessID, r.PathValue("id"), patch)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, product)
}

func (d Dependencies) setAvailability(w http.ResponseWriter, r *http.Request) {
	if d.Catalog == nil {
		d.unavailable(w, r)
		return
	}
	claims, _ := claimsFrom(r)
	var in struct {
		IsAvailable *bool `json:"isAvailable"`
	}
	if !decodeJSON(w, r, &in) || in.IsAvailable == nil {
		if in.IsAvailable == nil {
			writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "isAvailable is required")
		}
		return
	}
	product, err := d.Catalog.SetAvailability(r.Context(), claims.BusinessID, r.PathValue("id"), *in.IsAvailable)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, product)
}

func (d Dependencies) deleteProduct(w http.ResponseWriter, r *http.Request) {
	if d.Catalog == nil {
		d.unavailable(w, r)
		return
	}
	claims, _ := claimsFrom(r)
	if err := d.Catalog.Delete(r.Context(), claims.BusinessID, r.PathValue("id")); err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"message": "product deleted"})
}

func (d Dependencies) uploadImage(w http.ResponseWriter, r *http.Request) {
	maxBytes := d.UploadMaxBytes
	if maxBytes <= 0 {
		maxBytes = 5 << 20
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+(1<<20))
	if err := r.ParseMultipartForm(maxBytes); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "expected multipart form with an image file")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "file field is required")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "could not read uploaded file")
		return
	}
	contentType, err := uploads.ValidateImage(header.Filename, data, maxBytes)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	storage := d.Uploads
	if storage == nil {
		storage = uploads.NotConfigured{}
	}
	url, err := storage.Put(r.Context(), header.Filename, contentType, data)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusCreated, map[string]any{"url": url, "contentType": contentType})
}
