package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/ifemafia/voxy/backend/internal/auth"
	"github.com/ifemafia/voxy/backend/internal/businesses"
	"github.com/ifemafia/voxy/backend/internal/catalog"
	"github.com/ifemafia/voxy/backend/internal/config"
	"github.com/ifemafia/voxy/backend/internal/store"
	"github.com/ifemafia/voxy/backend/internal/uploads"
)

type captureMailer struct {
	mu    sync.Mutex
	codes map[string]string
}

func (m *captureMailer) SendOTP(_ context.Context, email, purpose, code string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.codes == nil {
		m.codes = map[string]string{}
	}
	m.codes[email+"/"+purpose] = code
	return nil
}

func (m *captureMailer) code(email, purpose string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.codes[email+"/"+purpose]
}

type sprint1Fixture struct {
	handler http.Handler
	memory  *store.Memory
	mailer  *captureMailer
	catalog *catalog.Service
}

func newSprint1Fixture() sprint1Fixture {
	memory := store.NewMemory()
	mailer := &captureMailer{}
	catalogService := &catalog.Service{Store: memory}
	handler := NewRouterWithDeps(config.Config{Environment: "test", AllowedOrigins: []string{"http://localhost:3000"}}, Dependencies{
		Auth: &auth.Service{
			Store: memory, Secret: "test-secret-at-least-32-characters-long",
			Issuer: "voxy", Mailer: mailer,
		},
		Businesses:     &businesses.Service{Store: memory},
		Catalog:        catalogService,
		Uploads:        uploads.NotConfigured{},
		UploadMaxBytes: 5 << 20,
	})
	return sprint1Fixture{handler: handler, memory: memory, mailer: mailer, catalog: catalogService}
}

func (f sprint1Fixture) request(t *testing.T, method, path, token string, body any) (int, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	var envelope struct {
		Data  map[string]any `json:"data"`
		Error *apiError      `json:"error"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&envelope)
	if rec.Code >= 400 && envelope.Error == nil {
		t.Fatalf("%s %s status %d without structured error", method, path, rec.Code)
	}
	return rec.Code, envelope.Data
}

func (f sprint1Fixture) signup(t *testing.T, email, slug string) (string, string) {
	t.Helper()
	status, data := f.request(t, http.MethodPost, "/api/v1/auth/signup", "", map[string]any{
		"name": "Owner", "email": email, "password": "SecurePassword123!",
		"businessName": "Voxy Test Kitchen", "slug": slug,
	})
	if status != http.StatusCreated {
		t.Fatalf("signup status = %d, data=%v", status, data)
	}
	token, _ := data["token"].(string)
	business, _ := data["business"].(map[string]any)
	businessID, _ := business["id"].(string)
	if token == "" || businessID == "" {
		t.Fatalf("signup missing token/business: %v", data)
	}
	return token, businessID
}

func TestAuthFlowOTPResetAndLogoutRevocation(t *testing.T) {
	f := newSprint1Fixture()
	token, _ := f.signup(t, "owner@example.com", "voxy-test-kitchen")

	if status, _ := f.request(t, http.MethodGet, "/api/v1/auth/me", token, nil); status != http.StatusOK {
		t.Fatalf("me status = %d", status)
	}
	if status, _ := f.request(t, http.MethodPost, "/api/v1/auth/login", "", map[string]any{
		"email": "owner@example.com", "password": "wrong-password",
	}); status != http.StatusUnauthorized {
		t.Fatalf("bad login status = %d", status)
	}
	// Duplicate email and duplicate slug both conflict.
	if status, _ := f.request(t, http.MethodPost, "/api/v1/auth/signup", "", map[string]any{
		"email": "owner@example.com", "password": "SecurePassword123!", "businessName": "Other", "slug": "other-slug",
	}); status != http.StatusConflict {
		t.Fatalf("duplicate email status = %d", status)
	}
	if status, _ := f.request(t, http.MethodPost, "/api/v1/auth/signup", "", map[string]any{
		"email": "second@example.com", "password": "SecurePassword123!", "businessName": "Other", "slug": "voxy-test-kitchen",
	}); status != http.StatusConflict {
		t.Fatalf("duplicate slug status = %d", status)
	}

	verifyCode := f.mailer.code("owner@example.com", auth.PurposeEmailVerify)
	if verifyCode == "" {
		t.Fatal("verification OTP was not issued")
	}
	if status, _ := f.request(t, http.MethodPost, "/api/v1/auth/verify-otp", "", map[string]any{
		"email": "owner@example.com", "code": verifyCode,
	}); status != http.StatusOK {
		t.Fatalf("verify otp status = %d", status)
	}
	// OTP is single-use.
	if status, _ := f.request(t, http.MethodPost, "/api/v1/auth/verify-otp", "", map[string]any{
		"email": "owner@example.com", "code": verifyCode,
	}); status != http.StatusUnauthorized {
		t.Fatalf("reused otp status = %d", status)
	}

	if status, _ := f.request(t, http.MethodPost, "/api/v1/auth/forgot-password", "", map[string]any{
		"email": "owner@example.com",
	}); status != http.StatusOK {
		t.Fatalf("forgot status = %d", status)
	}
	resetCode := f.mailer.code("owner@example.com", auth.PurposePasswordReset)
	if status, _ := f.request(t, http.MethodPost, "/api/v1/auth/reset-password", "", map[string]any{
		"email": "owner@example.com", "code": resetCode, "newPassword": "NewSecurePassword123!",
	}); status != http.StatusOK {
		t.Fatalf("reset status = %d", status)
	}
	// Reset revokes the old token.
	if status, _ := f.request(t, http.MethodGet, "/api/v1/auth/me", token, nil); status != http.StatusUnauthorized {
		t.Fatalf("old token after reset status = %d", status)
	}
	status, data := f.request(t, http.MethodPost, "/api/v1/auth/login", "", map[string]any{
		"email": "owner@example.com", "password": "NewSecurePassword123!",
	})
	if status != http.StatusOK {
		t.Fatalf("login after reset status = %d", status)
	}
	newToken, _ := data["token"].(string)
	if status, _ := f.request(t, http.MethodPost, "/api/v1/auth/logout", newToken, nil); status != http.StatusOK {
		t.Fatalf("logout status = %d", status)
	}
	if status, _ := f.request(t, http.MethodGet, "/api/v1/auth/me", newToken, nil); status != http.StatusUnauthorized {
		t.Fatalf("token after logout status = %d", status)
	}
}

func TestBusinessTenantIsolationAndPublicSlug(t *testing.T) {
	f := newSprint1Fixture()
	tokenA, businessA := f.signup(t, "a@example.com", "kitchen-a")
	_, businessB := f.signup(t, "b@example.com", "kitchen-b")

	if status, _ := f.request(t, http.MethodGet, "/api/v1/businesses/"+businessB, tokenA, nil); status != http.StatusForbidden {
		t.Fatalf("cross-tenant business read status = %d", status)
	}
	if status, _ := f.request(t, http.MethodPatch, "/api/v1/businesses/"+businessA, tokenA, map[string]any{
		"slug": "kitchen-b",
	}); status != http.StatusConflict {
		t.Fatalf("slug conflict status = %d", status)
	}
	status, data := f.request(t, http.MethodPatch, "/api/v1/businesses/"+businessA, tokenA, map[string]any{
		"description": "Smoky jollof", "deliveryInfo": "Lekki only",
		"openingHours": map[string]any{"mon": "09:00-22:00"},
		"aiConfig":     map[string]any{"employeeName": "Ada", "greeting": "Welcome", "voiceEnabled": true, "voiceLanguages": []string{"en", "ig", "yo"}},
	})
	if status != http.StatusOK || data["description"] != "Smoky jollof" {
		t.Fatalf("update business status=%d data=%v", status, data)
	}
	if status, data := f.request(t, http.MethodPost, "/api/v1/businesses/"+businessA+"/pause-orders", tokenA, nil); status != http.StatusOK || data["ordersPaused"] != true {
		t.Fatalf("pause status=%d data=%v", status, data)
	}
	if status, data := f.request(t, http.MethodPost, "/api/v1/businesses/"+businessA+"/resume-orders", tokenA, nil); status != http.StatusOK || data["ordersPaused"] != false {
		t.Fatalf("resume status=%d data=%v", status, data)
	}

	status, public := f.request(t, http.MethodGet, "/api/v1/businesses/by-slug/kitchen-a", "", nil)
	if status != http.StatusOK {
		t.Fatalf("public slug status = %d", status)
	}
	if _, leaked := public["ownerId"]; leaked {
		t.Fatal("public business leaked ownerId")
	}
	if _, leaked := public["aiConfig"]; leaked {
		t.Fatal("public business leaked aiConfig")
	}
	if _, leaked := public["email"]; leaked {
		t.Fatal("public business leaked email")
	}
}

func TestCatalogCRUDAvailabilityLowStockAndTenantIsolation(t *testing.T) {
	f := newSprint1Fixture()
	tokenA, businessA := f.signup(t, "a@example.com", "kitchen-a")
	tokenB, _ := f.signup(t, "b@example.com", "kitchen-b")

	status, product := f.request(t, http.MethodPost, "/api/v1/products", tokenA, map[string]any{
		"name": "Jollof Rice", "priceKobo": 250000, "category": "Food",
		"tags": []string{"spicy"}, "stockQuantity": 3, "lowStockThreshold": 5,
		"voxyNote": "internal only",
	})
	if status != http.StatusCreated {
		t.Fatalf("create product status = %d", status)
	}
	productID, _ := product["id"].(string)
	if product["lowStock"] != true {
		t.Fatalf("expected lowStock=true, got %v", product)
	}
	// Other tenant cannot read, update, or delete it.
	if status, _ := f.request(t, http.MethodGet, "/api/v1/products/"+productID, tokenB, nil); status != http.StatusNotFound {
		t.Fatalf("cross-tenant product read status = %d", status)
	}
	if status, _ := f.request(t, http.MethodPatch, "/api/v1/products/"+productID, tokenB, map[string]any{"priceKobo": 1}); status != http.StatusNotFound {
		t.Fatalf("cross-tenant product update status = %d", status)
	}
	if status, _ := f.request(t, http.MethodDelete, "/api/v1/products/"+productID, tokenB, nil); status != http.StatusNotFound {
		t.Fatalf("cross-tenant product delete status = %d", status)
	}
	if status, data := f.request(t, http.MethodPatch, "/api/v1/products/"+productID+"/availability", tokenA, map[string]any{"isAvailable": false}); status != http.StatusOK || data["isAvailable"] != false {
		t.Fatalf("availability status=%d data=%v", status, data)
	}
	// Public list strips internal notes.
	status, list := f.request(t, http.MethodGet, "/api/v1/products?businessId="+businessA, "", nil)
	if status != http.StatusOK {
		t.Fatalf("public list status = %d", status)
	}
	items, _ := list["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("public items = %v", list)
	}
	if _, leaked := items[0].(map[string]any)["voxyNote"]; leaked {
		t.Fatal("public product leaked voxyNote")
	}
	if status, _ := f.request(t, http.MethodDelete, "/api/v1/products/"+productID, tokenA, nil); status != http.StatusOK {
		t.Fatalf("delete status = %d", status)
	}
}

func TestInventoryReserveReleaseCommitNoOversell(t *testing.T) {
	f := newSprint1Fixture()
	token, businessID := f.signup(t, "a@example.com", "kitchen-a")
	_, product := f.request(t, http.MethodPost, "/api/v1/products", token, map[string]any{
		"name": "Small Chops", "priceKobo": 100000, "stockQuantity": 5,
	})
	productID, _ := product["id"].(string)
	ctx := context.Background()

	// Concurrent reservations for the last stock: exactly 5 units may hold.
	var wg sync.WaitGroup
	results := make(chan error, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := f.catalog.Reserve(ctx, businessID, nil,
				[]catalog.ReserveItem{{ProductID: productID, Quantity: 1}}, 0)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	held := 0
	for err := range results {
		if err == nil {
			held++
		}
	}
	if held != 5 {
		t.Fatalf("held reservations = %d, want exactly 5 (no oversell)", held)
	}
	current, err := f.catalog.Get(ctx, businessID, productID)
	if err != nil || current.StockQuantity == nil || *current.StockQuantity != 0 {
		t.Fatalf("stock after reserve = %+v err=%v", current.StockQuantity, err)
	}

	// Release restores stock exactly once; commit keeps the decrement.
	reservations, err := f.catalog.Reserve(ctx, businessID, nil,
		[]catalog.ReserveItem{{ProductID: productID, Quantity: 1}}, 0)
	if err == nil {
		t.Fatal("reserve beyond stock should fail")
	}
	_ = reservations
	// Free one unit by releasing a held reservation from the memory store.
	heldIDs := []string{}
	f.memory.Release(ctx, businessID, heldIDs) // no-op sanity
	// Create fresh product for release/commit semantics.
	_, product2 := f.request(t, http.MethodPost, "/api/v1/products", token, map[string]any{
		"name": "Zobo", "priceKobo": 50000, "stockQuantity": 2,
	})
	product2ID, _ := product2["id"].(string)
	holds, err := f.catalog.Reserve(ctx, businessID, nil,
		[]catalog.ReserveItem{{ProductID: product2ID, Quantity: 2}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.catalog.Release(ctx, businessID, []string{holds[0].ID}); err != nil {
		t.Fatal(err)
	}
	if err := f.catalog.Release(ctx, businessID, []string{holds[0].ID}); err != nil {
		t.Fatal(err)
	}
	current, _ = f.catalog.Get(ctx, businessID, product2ID)
	if *current.StockQuantity != 2 {
		t.Fatalf("stock after double release = %d, want 2", *current.StockQuantity)
	}
	holds, err = f.catalog.Reserve(ctx, businessID, nil,
		[]catalog.ReserveItem{{ProductID: product2ID, Quantity: 2}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.catalog.Commit(ctx, businessID, []string{holds[0].ID}); err != nil {
		t.Fatal(err)
	}
	current, _ = f.catalog.Get(ctx, businessID, product2ID)
	if *current.StockQuantity != 0 {
		t.Fatalf("stock after commit = %d, want 0 (no second decrement)", *current.StockQuantity)
	}
	// Sold-out toggle blocks reservation even with stock.
	if _, err := f.catalog.SetAvailability(ctx, businessID, product2ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := f.catalog.Reserve(ctx, businessID, nil,
		[]catalog.ReserveItem{{ProductID: product2ID, Quantity: 1}}, 0); err == nil {
		t.Fatal("sold-out product reservation should fail")
	}
}

func TestUploadValidationAndNotConfigured(t *testing.T) {
	f := newSprint1Fixture()
	token, _ := f.signup(t, "a@example.com", "kitchen-a")

	upload := func(filename string, data []byte) int {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		part, _ := writer.CreateFormFile("file", filename)
		_, _ = part.Write(data)
		_ = writer.Close()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/upload", &body)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)
		return rec.Code
	}

	// Text disguised as an image is rejected by content sniffing.
	if status := upload("evil.jpg", []byte("not an image")); status != http.StatusBadRequest {
		t.Fatalf("fake image status = %d", status)
	}
	// A real PNG header passes validation but storage is not configured:
	// 503, never a fake success URL.
	png := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, bytes.Repeat([]byte{0}, 64)...)
	if status := upload("jollof.png", png); status != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured storage status = %d, want 503", status)
	}
	if !strings.Contains(fmt.Sprint(png[:4]), "137") {
		t.Fatal("png fixture sanity")
	}
}
