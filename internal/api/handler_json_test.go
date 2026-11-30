package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteJSONMarshalErrorIsNotSuccess(t *testing.T) {
	okRec := httptest.NewRecorder()
	writeJSON(okRec, http.StatusOK, map[string]string{"status": "ok"})
	if okRec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %q", okRec.Code, okRec.Body.String())
	}

	rec := httptest.NewRecorder()
	writeJSON(rec, http.StatusOK, make(chan int))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, body = %q", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), http.StatusText(http.StatusInternalServerError)) {
		t.Fatalf("body = %q", rec.Body.String())
	}
}
