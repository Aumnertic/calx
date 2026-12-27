package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/Aumnertic/calx/field/desk/internal/calfeed"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArchiveBoundariesAndPrivatePublication(t *testing.T) {
	requests := 0
	const sentinel = "test-synthetic-local-token"
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Method != "GET" || r.URL.Path != "/v1/sync" || r.URL.RawQuery != fmt.Sprintf("updated_since_ms=%d", requests-1) {
			t.Errorf("wrong request %s %s", r.Method, r.URL)
		}
		if r.Header.Get("Authorization") != "Bearer "+sentinel {
			t.Error("missing bearer auth")
		}
		fmt.Fprintf(w, `{"cursor_ms":%d,"has_more":%t,"events":[],"tracked_updates":[],"tracked_items":[],"todos":[],"goals":[],"extra":"%s"}`, requests, requests == 1, sentinel)
	}))
	defer s.Close()
	a, err := pull(context.Background(), options{endpoint: s.URL, source: "demo"}, sentinel)
	if err != nil || requests != 2 || len(a.Pages) != 2 {
		t.Fatal(a, err)
	}
	path := filepath.Join(t.TempDir(), "safe.json")
	if err = publish(path, a); err != nil {
		t.Fatal(err)
	}
	if err = publish(path, a); err == nil {
		t.Fatal("replaced existing file")
	}
	f, err := os.Stat(path)
	if err != nil || f.Mode().Perm()&0077 != 0 {
		t.Fatal(f, err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), sentinel) {
		t.Fatal("headers or unexpected body properties persisted")
	}
	if _, bare, err := calfeed.Parse(raw); err != nil || bare {
		t.Fatal(err)
	}
}
func TestTransportRejectsUnsafeAddresses(t *testing.T) {
	for _, address := range []string{"http://outside.invalid", "file:///path", "https://test@example.invalid", "https://example.invalid?token=bad", "https://example.invalid/#abc", ""} {
		if _, _, err := (options{source: "main", endpoint: address}).client(); err == nil {
			t.Fatal("accepted", address)
		}
	}
	for _, address := range []string{"http://127.0.0.1:1234", "http://[::1]:1234", "http://localhost", "https://example.invalid"} {
		if _, _, err := (options{source: "main", endpoint: address}).client(); err != nil {
			t.Fatal(address, err)
		}
	}
}
func TestRefusePartialRedirectAndStalledCursors(t *testing.T) {
	for _, input := range []string{"redirect", `{}`, `{"cursor_ms":0,"has_more":true,"events":[],"tracked_updates":[],"tracked_items":[],"todos":[],"goals":[]}`, `{"cursor_ms":9,"events":[{"id":"e","updated_at_ms":15,"title":"A"}],"tracked_updates":[],"tracked_items":[],"todos":[],"goals":[]}`} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v1/sync" {
				t.Error("followed redirect")
			}
			if input == "redirect" {
				http.Redirect(w, r, "/do-not-follow", 302)
				return
			}
			io.WriteString(w, input)
		}))
		_, err := pull(context.Background(), options{source: "main", endpoint: s.URL}, "")
		s.Close()
		if err == nil {
			t.Fatal("accepted malformed / incomplete response", input)
		}
	}
}
func TestUnsignedArchiveCannotHideMissingPages(t *testing.T) {
	var p calfeed.Page
	if err := json.Unmarshal([]byte(`{"cursor_ms":5,"has_more":true,"events":[],"tracked_updates":[],"tracked_items":[],"todos":[],"goals":[]}`), &p); err != nil {
		t.Fatal(err)
	}
	a := calfeed.Archive{Format: calfeed.Format, Source: "main", Pages: []calfeed.Page{p}}
	if err := a.Validate(); err == nil {
		t.Fatal("incomplete archive accepted")
	}
}
