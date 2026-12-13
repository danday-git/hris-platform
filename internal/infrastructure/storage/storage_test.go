package storage

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/danday-git/hris-platform/internal/config"
)

func TestS3RoundTrip(t *testing.T) {
	var object string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/private/tenant/key" || r.Header.Get("Authorization") == "" {
			http.Error(w, "invalid request", 403)
			return
		}
		switch r.Method {
		case "PUT":
			b, err := io.ReadAll(r.Body)
			if err != nil || r.Header.Get("Content-Type") != "application/pdf" {
				t.Error("invalid upload")
			}
			object = string(b)
		case "GET":
			if object == "" {
				w.WriteHeader(404)
				return
			}
			_, _ = io.WriteString(w, object)
		case "DELETE":
			object = ""
			w.WriteHeader(204)
		}
	}))
	defer srv.Close()
	store, err := NewS3Storage(config.StorageConfig{Bucket: "private", Region: "ap-southeast-3", Endpoint: srv.URL, AccessKey: "test", SecretKey: "test"})
	if err != nil {
		t.Fatal(err)
	}
	opts := store.client.Options()
	opts.HTTPClient = srv.Client()
	store.client = s3.New(opts)
	ctx := context.Background()
	const key = "tenant/key"
	if _, err = store.Put(ctx, key, strings.NewReader("sample"), "application/pdf"); err != nil {
		t.Fatal(err)
	}
	body, err := store.Get(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(body)
	body.Close()
	if err != nil || string(data) != "sample" {
		t.Fatalf("download mismatch: %v", err)
	}
	if err = store.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Get(ctx, key); err == nil {
		t.Fatal("object still present")
	}
}

func TestPrivateS3(t *testing.T) {
	cfg := config.StorageConfig{Driver: "s3", Bucket: "private", Region: "ap-southeast-3", Endpoint: "https://objects.example.org"}
	if _, err := New(cfg); err == nil {
		t.Fatal("missing credentials")
	}
	cfg.AccessKey = "test"
	cfg.SecretKey = "test"
	store, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err = store.URL(ctx, "../private", time.Minute); err == nil {
		t.Fatal("invalid key")
	}
	raw, err := store.URL(ctx, "tenant/company/employee/document", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Query().Get("X-Amz-Expires") != "60" || u.Query().Get("X-Amz-Signature") == "" || u.Path != "/private/tenant/company/employee/document" {
		t.Fatal("invalid presigned URL")
	}
}
