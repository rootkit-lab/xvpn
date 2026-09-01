package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestIsTransientHTTP(t *testing.T) {
	if !isTransientHTTP(502) || !isTransientHTTP(503) || !isTransientHTTP(504) {
		t.Fatal("expected 502/503/504 transient")
	}
	if isTransientHTTP(400) || isTransientHTTP(409) || isTransientHTTP(500) {
		t.Fatal("4xx and 500 must not retry by default")
	}
}

func TestRequestWithRetrySucceedsAfter502(t *testing.T) {
	old := retrySleep
	retrySleep = func(time.Duration) {}
	t.Cleanup(func() { retrySleep = old })

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		if n < 3 {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = io.WriteString(w, "bad gateway")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true,"n":3}`)
	}))
	t.Cleanup(srv.Close)

	c := &client{base: srv.URL, token: "t", http: srv.Client()}
	var out map[string]any
	if err := c.requestWithRetry(http.MethodPatch, "/projects/x/y/work-projects/1/items/9", map[string]any{
		"column": "Done",
	}, &out); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 3 {
		t.Fatalf("hits=%d want 3", hits.Load())
	}
	if out["ok"] != true {
		t.Fatalf("out=%v", out)
	}
}

func TestRequestWithRetryGivesUp(t *testing.T) {
	old := retrySleep
	retrySleep = func(time.Duration) {}
	t.Cleanup(func() { retrySleep = old })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, "still down")
	}))
	t.Cleanup(srv.Close)

	c := &client{base: srv.URL, token: "t", http: srv.Client()}
	err := c.requestWithRetry(http.MethodPost, "/projects/x/y/work-projects/1/items", map[string]any{
		"issue": 1,
	}, nil)
	if err == nil {
		t.Fatal("expected error")
	}
	var he *httpError
	if !errors.As(err, &he) || he.status != 502 {
		t.Fatalf("want httpError 502, got %v", err)
	}
	if !strings.Contains(err.Error(), "após 3 tentativas") {
		t.Fatalf("message should mention retries: %q", err.Error())
	}
}

func TestRequestWithRetryNoRetryOn409(t *testing.T) {
	old := retrySleep
	retrySleep = func(time.Duration) {}
	t.Cleanup(func() { retrySleep = old })

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusConflict)
		_, _ = io.WriteString(w, `{"error":"issue já está neste project"}`)
	}))
	t.Cleanup(srv.Close)

	c := &client{base: srv.URL, token: "t", http: srv.Client()}
	err := c.requestWithRetry(http.MethodPost, "/projects/x/y/work-projects/1/items", map[string]any{
		"issue": 98,
	}, nil)
	if !errors.Is(err, errBlocked) {
		t.Fatalf("want errBlocked, got %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits=%d want 1 (no retry on 409)", hits.Load())
	}
}

func TestAsUint(t *testing.T) {
	n, ok := asUint(float64(98))
	if !ok || n != 98 {
		t.Fatalf("%v %v", n, ok)
	}
	_, ok = asUint("98")
	if ok {
		t.Fatal("string must fail")
	}
}

func TestFindWorkItemByIssue(t *testing.T) {
	old := retrySleep
	retrySleep = func(time.Duration) {}
	t.Cleanup(func() { retrySleep = old })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"number": 1,
			"items": []map[string]any{
				{"id": 10, "issue": float64(7), "title": "other"},
				{"id": 218, "issue": float64(98), "title": "limit", "column": "Todo"},
			},
		})
	}))
	t.Cleanup(srv.Close)

	c := &client{base: srv.URL, token: "t", http: srv.Client()}
	got, err := c.findWorkItemByIssue("xcorp", "xvpn", "1", 98)
	if err != nil {
		t.Fatal(err)
	}
	m := got.(map[string]any)
	if m["id"].(float64) != 218 {
		t.Fatalf("%v", m)
	}
}
