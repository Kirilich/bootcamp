package client

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLogin_TokenFromHeader(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/redfish/v1/SessionService/Sessions" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("X-Auth-Token", "token-from-header")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"id": "sess-1"})
	}))
	defer srv.Close()

	c := New(srv.URL, false, "Authorization")
	if err := c.Login("admin", "admin"); err != nil {
		t.Fatalf("Login failed: %v", err)
	}
	if c.token != "token-from-header" {
		t.Errorf("token = %q, want %q", c.token, "token-from-header")
	}
}

func TestLogin_TokenFromBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]string{"token": "token-from-body"})
	}))
	defer srv.Close()

	c := New(srv.URL, false, "Authorization")
	if err := c.Login("admin", "admin"); err != nil {
		t.Fatalf("Login failed: %v", err)
	}
	if c.token != "token-from-body" {
		t.Errorf("token = %q, want %q", c.token, "token-from-body")
	}
}

func TestLogin_FailsOnNon2xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error":"bad credentials"}`))
	}))
	defer srv.Close()

	c := New(srv.URL, false, "Authorization")
	if err := c.Login("admin", "wrong"); err == nil {
		t.Fatal("expected Login to fail on HTTP 401")
	}
}

func TestGet_SendsBearerAuthorizationHeader(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	c := New(srv.URL, false, "Authorization")
	c.SetToken("my-token")
	status, _, err := c.Get("/redfish/v1/Storage")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if status != 200 {
		t.Errorf("status = %d, want 200", status)
	}
	if gotAuth != "Bearer my-token" {
		t.Errorf("Authorization header = %q, want %q", gotAuth, "Bearer my-token")
	}
}

func TestGet_SendsXAuthTokenHeaderWhenConfigured(t *testing.T) {
	var gotToken, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get("X-Auth-Token")
		gotAuth = r.Header.Get("Authorization")
		w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	c := New(srv.URL, false, "X-Auth-Token")
	c.SetToken("my-token")
	if _, _, err := c.Get("/redfish/v1/Storage"); err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if gotToken != "my-token" {
		t.Errorf("X-Auth-Token header = %q, want %q", gotToken, "my-token")
	}
	if gotAuth != "" {
		t.Errorf("Authorization header should be empty when auth-header is X-Auth-Token, got %q", gotAuth)
	}
}

func TestGet_NoAuthHeaderWhenNoToken(t *testing.T) {
	var sawAuth, sawXAuth bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAuth = r.Header.Get("Authorization") != ""
		sawXAuth = r.Header.Get("X-Auth-Token") != ""
		w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	c := New(srv.URL, false, "Authorization")
	if _, _, err := c.Get("/redfish/v1"); err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if sawAuth || sawXAuth {
		t.Error("expected no auth headers to be sent before SetToken/Login")
	}
}

func TestGet_ReturnsStatusAndBodyOnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error":"not found"}`))
	}))
	defer srv.Close()

	c := New(srv.URL, false, "Authorization")
	status, body, err := c.Get("/redfish/v1/Missing")
	if err != nil {
		t.Fatalf("Get returned transport error: %v", err)
	}
	if status != 404 {
		t.Errorf("status = %d, want 404", status)
	}
	if len(body) == 0 {
		t.Error("expected a non-empty body on error responses too")
	}
}
