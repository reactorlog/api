package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/reactorlog/api/migrations"
)

func TestExitCode(t *testing.T) {
	t.Run("missing env file", func(t *testing.T) {
		t.Chdir(t.TempDir())

		var code int
		stderr := capture(t, &os.Stderr, func() {
			code = exitCode(context.Background(), nil)
		})
		if code != 1 {
			t.Fatalf("code = %d", code)
		}
		if strings.Contains(stderr, "load .env") {
			t.Fatalf("stderr = %q", stderr)
		}
		if !strings.Contains(stderr, "command required: server, migrate, ingest-nrc, ingest-eia-plants, or storage-check") {
			t.Fatalf("stderr = %q", stderr)
		}
	})

	t.Run("unreadable env file", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, ".env")
		if err := os.WriteFile(path, []byte("DATABASE_URL=postgres://example\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		t.Chdir(dir)

		var code int
		stderr := capture(t, &os.Stderr, func() {
			code = exitCode(context.Background(), nil)
		})
		if code != 1 {
			t.Fatalf("code = %d", code)
		}
		if !strings.Contains(stderr, "load .env") {
			t.Fatalf("stderr = %q", stderr)
		}
		if strings.Contains(stderr, "command required") {
			t.Fatalf("stderr = %q", stderr)
		}
	})

	t.Run("invalid env file", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("DATABASE_URL=\"unterminated\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Chdir(dir)

		var code int
		stderr := capture(t, &os.Stderr, func() {
			code = exitCode(context.Background(), nil)
		})
		if code != 1 {
			t.Fatalf("code = %d", code)
		}
		if !strings.Contains(stderr, "load .env") {
			t.Fatalf("stderr = %q", stderr)
		}
		if strings.Contains(stderr, "command required") {
			t.Fatalf("stderr = %q", stderr)
		}
	})

	t.Run("command error", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, ".env"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Chdir(dir)

		var code int
		stderr := capture(t, &os.Stderr, func() {
			code = exitCode(context.Background(), []string{"nope"})
		})
		if code != 1 {
			t.Fatalf("code = %d", code)
		}
		if !strings.Contains(stderr, `unknown command "nope"`) {
			t.Fatalf("stderr = %q", stderr)
		}
	})
}

func TestRun(t *testing.T) {
	t.Setenv("DATABASE_URL", "")

	err := run(context.Background(), nil)
	if err == nil || err.Error() != "command required: server, migrate, ingest-nrc, ingest-eia-plants, or storage-check" {
		t.Fatalf("error = %v", err)
	}

	err = run(context.Background(), []string{"nope"})
	if err == nil || err.Error() != `unknown command "nope"` {
		t.Fatalf("error = %v", err)
	}

	err = run(context.Background(), []string{"server"})
	if err == nil || err.Error() != "DATABASE_URL is required" {
		t.Fatalf("error = %v", err)
	}

	err = run(context.Background(), []string{"migrate"})
	if err == nil || err.Error() != "DATABASE_URL is required" {
		t.Fatalf("error = %v", err)
	}
	err = run(context.Background(), []string{"ingest-nrc"})
	if err == nil || err.Error() != "DATABASE_URL is required" {
		t.Fatalf("error = %v", err)
	}
	err = run(context.Background(), []string{"ingest-nrc", "unexpected"})
	if err == nil || err.Error() != "usage: reactorlog ingest-nrc" {
		t.Fatalf("error = %v", err)
	}
	err = run(context.Background(), []string{"ingest-eia-plants", "unexpected"})
	if err == nil || err.Error() != "usage: reactorlog ingest-eia-plants" {
		t.Fatalf("error = %v", err)
	}
	err = run(context.Background(), []string{"ingest-eia-plants"})
	if err == nil || err.Error() != "DATABASE_URL is required" {
		t.Fatalf("error = %v", err)
	}

	err = run(context.Background(), []string{"storage-check", "unexpected"})
	if err == nil || err.Error() != "usage: reactorlog storage-check" {
		t.Fatalf("error = %v", err)
	}
}

func TestRunEIAPlantIngestionRequiresDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	err := runEIAPlantIngestion(context.Background())
	if err == nil || err.Error() != "DATABASE_URL is required" {
		t.Fatalf("error = %v", err)
	}
}

func TestRunEIAPlantIngestionFetchFails(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://127.0.0.1:1/reactorlog?sslmode=disable")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := runEIAPlantIngestion(ctx)
	if err == nil || !strings.Contains(err.Error(), "ingest EIA plant data:") {
		t.Fatalf("error = %v", err)
	}
}

func TestRunNRCIngestionFetchFails(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://127.0.0.1:1/reactorlog?sslmode=disable")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := runNRCIngestion(ctx)
	if err == nil || !strings.Contains(err.Error(), "ingest NRC reference data:") {
		t.Fatalf("error = %v", err)
	}
}

func TestRunServer(t *testing.T) {
	t.Run("missing database url", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "")
		err := runServer(context.Background())
		if err == nil || err.Error() != "DATABASE_URL is required" {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("connect error", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "postgres://127.0.0.1:1/reactorlog?sslmode=disable")
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()

		err := runServer(ctx)
		if err == nil {
			t.Fatal("expected connect error")
		}
	})
}

func TestPublicHandler(t *testing.T) {
	apiMux := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	t.Run("api only", func(t *testing.T) {
		t.Setenv("STATIC_DIR", "")
		handler, err := publicHandler(apiMux)
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
		if rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d", rec.Code)
		}
	})

	t.Run("static spa", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("spa"), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Setenv("STATIC_DIR", dir)
		handler, err := publicHandler(apiMux)
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "spa" {
			t.Fatalf("status = %d body=%q", rec.Code, rec.Body.String())
		}
	})
}

func TestRunStorageCheck(t *testing.T) {
	t.Run("missing env", func(t *testing.T) {
		t.Setenv("AWS_ACCESS_KEY_ID", "")
		t.Setenv("AWS_SECRET_ACCESS_KEY", "")
		t.Setenv("AWS_ENDPOINT_URL_S3", "")
		t.Setenv("AWS_REGION", "")
		err := run(context.Background(), []string{"storage-check"})
		if err == nil || !strings.Contains(err.Error(), "object storage env required") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("round trip", func(t *testing.T) {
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

		t.Setenv("AWS_ACCESS_KEY_ID", "id")
		t.Setenv("AWS_SECRET_ACCESS_KEY", "secret")
		t.Setenv("AWS_ENDPOINT_URL_S3", server.URL)
		t.Setenv("AWS_REGION", "us-east-1")
		t.Setenv("STORAGE_BUCKET", "excel")

		out := capture(t, &os.Stdout, func() {
			if err := run(context.Background(), []string{"storage-check"}); err != nil {
				t.Errorf("storage-check: %v", err)
			}
		})
		if !strings.Contains(out, "storage-check ok") {
			t.Fatalf("output = %q", out)
		}
	})
}

func TestHTTPAddr(t *testing.T) {
	t.Setenv("HTTP_ADDR", "")
	if got := httpAddr(); got != ":8080" {
		t.Fatalf("default addr = %q", got)
	}
	t.Setenv("HTTP_ADDR", ":9090")
	if got := httpAddr(); got != ":9090" {
		t.Fatalf("addr = %q", got)
	}
}

func TestNormalizeServeErr(t *testing.T) {
	if err := normalizeServeErr(nil); err != nil {
		t.Fatalf("nil = %v", err)
	}
	if err := normalizeServeErr(http.ErrServerClosed); err != nil {
		t.Fatalf("closed = %v", err)
	}
	want := errors.New("boom")
	if err := normalizeServeErr(want); !errors.Is(err, want) {
		t.Fatalf("err = %v", err)
	}
}

func TestWaitAndShutdownHTTP(t *testing.T) {
	server := &http.Server{Addr: "127.0.0.1:0"}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		t.Fatal(err)
	}
	server.Addr = listener.Addr().String()

	errCh := make(chan error, 1)
	go func() { errCh <- server.Serve(listener) }()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := waitHTTP(ctx, server, errCh); err != nil {
		t.Fatalf("shutdown path: %v", err)
	}

	errCh = make(chan error, 1)
	errCh <- errors.New("listen failed")
	if err := waitHTTP(context.Background(), &http.Server{}, errCh); err == nil {
		t.Fatal("expected listen error")
	}
}

func TestRunMigrations(t *testing.T) {
	t.Run("missing database url", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "")
		err := runMigrations(context.Background())
		if err == nil || err.Error() != "DATABASE_URL is required" {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("run error", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "postgres://127.0.0.1:1/reactorlog?sslmode=disable")
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()

		err := runMigrations(ctx)
		if err == nil || !strings.Contains(err.Error(), "run migrations:") {
			t.Fatalf("error = %v", err)
		}
	})
}

func TestPrintMigrationResults(t *testing.T) {
	results := []migrations.Result{
		{Version: 1, Name: "create_sites", Applied: false},
		{Version: 2, Name: "create_reactors", Applied: true, Duration: 200 * time.Microsecond},
	}

	out := capture(t, &os.Stdout, func() {
		printMigrationResults(results, time.Millisecond)
	})
	for _, want := range []string{"create_sites", "already applied", "create_reactors", "complete"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output = %q, missing %q", out, want)
		}
	}
}

func capture(t *testing.T, target **os.File, fn func()) string {
	t.Helper()

	original := *target
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	*target = writer
	defer func() {
		*target = original
		reader.Close()
		writer.Close()
	}()

	fn()

	*target = original
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
