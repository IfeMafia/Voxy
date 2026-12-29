package uploads

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var (
	ErrValidation    = errors.New("validation error")
	ErrNotConfigured = errors.New("storage not configured")
)

type Storage interface {
	Put(ctx context.Context, filename, contentType string, data []byte) (string, error)
}

type NotConfigured struct{}

func (NotConfigured) Put(context.Context, string, string, []byte) (string, error) {
	return "", ErrNotConfigured
}

var allowedTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

// ValidateImage checks size and sniffs the real content type; the client
// supplied filename/content-type alone is never trusted.
func ValidateImage(filename string, data []byte, maxBytes int64) (string, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("%w: image file is empty", ErrValidation)
	}
	if maxBytes > 0 && int64(len(data)) > maxBytes {
		return "", fmt.Errorf("%w: image exceeds %d bytes", ErrValidation, maxBytes)
	}
	contentType := http.DetectContentType(data)
	ext, ok := allowedTypes[contentType]
	if !ok {
		return "", fmt.Errorf("%w: only JPEG, PNG, or WebP images are allowed", ErrValidation)
	}
	_ = filepath.Ext(filename)
	_ = ext
	return contentType, nil
}

// Cloudinary stores images through Cloudinary's signed upload API.
type Cloudinary struct {
	CloudName string
	APIKey    string
	APISecret string
	Client    *http.Client
}

// ParseCloudinaryURL parses cloudinary://<api_key>:<api_secret>@<cloud_name>.
func ParseCloudinaryURL(raw string) (Cloudinary, error) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "cloudinary" || parsed.User == nil || parsed.Host == "" {
		return Cloudinary{}, fmt.Errorf("invalid CLOUDINARY_URL")
	}
	secret, _ := parsed.User.Password()
	if parsed.User.Username() == "" || secret == "" {
		return Cloudinary{}, fmt.Errorf("invalid CLOUDINARY_URL")
	}
	return Cloudinary{CloudName: parsed.Host, APIKey: parsed.User.Username(), APISecret: secret}, nil
}

func (c Cloudinary) signature(timestamp string) string {
	sum := sha1.Sum([]byte("folder=voxy&timestamp=" + timestamp + c.APISecret))
	return hex.EncodeToString(sum[:])
}

func (c Cloudinary) Put(ctx context.Context, filename, contentType string, data []byte) (string, error) {
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(data); err != nil {
		return "", err
	}
	for key, value := range map[string]string{
		"api_key": c.APIKey, "timestamp": timestamp,
		"folder": "voxy", "signature": c.signature(timestamp),
	} {
		if err := writer.WriteField(key, value); err != nil {
			return "", err
		}
	}
	if err := writer.Close(); err != nil {
		return "", err
	}
	endpoint := "https://api.cloudinary.com/v1_1/" + c.CloudName + "/image/upload"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	client := c.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("cloudinary upload failed with status %d", resp.StatusCode)
	}
	var result struct {
		SecureURL string `json:"secure_url"`
	}
	if err := json.Unmarshal(payload, &result); err != nil || !strings.HasPrefix(result.SecureURL, "https://") {
		return "", fmt.Errorf("cloudinary upload returned no secure_url")
	}
	return result.SecureURL, nil
}
