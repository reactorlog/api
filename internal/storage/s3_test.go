package storage_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/reactorlog/api/internal/storage"
)

func TestConfigFromEnvRequiresAWSVars(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "")
	t.Setenv("AWS_ENDPOINT_URL_S3", "")
	t.Setenv("AWS_REGION", "")
	t.Setenv("STORAGE_BUCKET", "")

	_, err := storage.ConfigFromEnv()
	if err == nil {
		t.Fatal("expected error")
	}
	msg := err.Error()
	for _, key := range []string{"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_ENDPOINT_URL_S3", "AWS_REGION"} {
		if !strings.Contains(msg, key) {
			t.Fatalf("error %q missing %s", msg, key)
		}
	}
}

func TestConfigFromEnvDefaultsBucket(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "id")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "secret")
	t.Setenv("AWS_ENDPOINT_URL_S3", "https://example.neon.tech")
	t.Setenv("AWS_REGION", "us-east-1")
	t.Setenv("STORAGE_BUCKET", "")

	cfg, err := storage.ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Bucket != "excel" {
		t.Fatalf("bucket = %q", cfg.Bucket)
	}
}

func TestPutAndGetObject(t *testing.T) {
	var stored []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPut:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read put body: %v", err)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			stored = body
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			_, _ = w.Write(stored)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()

	client := storage.NewClient(storage.Config{
		AccessKeyID:     "id",
		SecretAccessKey: "secret",
		Endpoint:        server.URL,
		Region:          "us-east-1",
		Bucket:          "excel",
	})
	if client.Bucket() != "excel" {
		t.Fatalf("bucket = %q", client.Bucket())
	}
	payload := []byte("reactorlog storage-check ok\n")
	if err := client.PutObject(context.Background(), "checks/now.txt", bytes.NewReader(payload), "text/plain"); err != nil {
		t.Fatal(err)
	}
	got, err := client.GetObject(context.Background(), "checks/now.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("got %q", got)
	}
}

func TestPutAndGetObjectRejectEmptyKey(t *testing.T) {
	client := storage.NewClient(storage.Config{
		AccessKeyID:     "id",
		SecretAccessKey: "secret",
		Endpoint:        "https://example.neon.tech",
		Region:          "us-east-1",
		Bucket:          "excel",
	})
	if err := client.PutObject(context.Background(), "", bytes.NewReader(nil), ""); err == nil {
		t.Fatal("expected put error")
	}
	if _, err := client.GetObject(context.Background(), ""); err == nil {
		t.Fatal("expected get error")
	}
}
