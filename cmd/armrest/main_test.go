package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestToHTTPS(t *testing.T) {
	h := toHTTPS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }), "armrest.example.ts.net")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/healthz", nil))
	if rec.Code != 200 {
		t.Errorf("/healthz = %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/?page=pad", nil))
	if loc := rec.Header().Get("Location"); rec.Code != 301 || loc != "https://armrest.example.ts.net/?page=pad" {
		t.Errorf("redirect = %d %q", rec.Code, loc)
	}
}
