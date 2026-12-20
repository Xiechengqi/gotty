package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

type bindingTransport func(*http.Request) (*http.Response, error)

func (f bindingTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestHubNameEditingAndFailedRebindKeepActiveIdentity(t *testing.T) {
	transport := http.DefaultTransport
	defer func() { http.DefaultTransport = transport }()
	mode := "duplicate"
	http.DefaultTransport = bindingTransport(func(r *http.Request) (*http.Response, error) {
		response := httptest.NewRecorder()
		if r.URL.Path == "/connector/v1/name" {
			if r.Header.Get("X-Instance-ID") != "instance-1" || r.Header.Get("Authorization") != "Bearer credential" {
				t.Fatal("rename did not use device identity")
			}
			if mode == "duplicate" {
				response.WriteHeader(409)
				fmt.Fprint(response, `{"error":"instance_name_exists"}`)
			} else {
				fmt.Fprint(response, `{"name":"renamed"}`)
			}
		} else {
			response.WriteHeader(409)
			fmt.Fprint(response, `{"error":"instance_name_exists"}`)
		}
		return response.Result(), nil
	})
	h := &hubManager{server: &Server{options: &Options{HubAllowHTTP: true}}, path: filepath.Join(t.TempDir(), "hub.json"), wake: make(chan struct{}, 1), online: true, binding: hubBinding{URL: "http://hub.test", Username: "owner", Name: "original", Instance: "instance-1", Credential: "credential"}}
	submit := func(url, name string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://localhost/-/hub", strings.NewReader(fmt.Sprintf(`{"URL":%q,"Username":"owner","Name":%q}`, url, name)))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.handler(w, r)
		return w
	}
	if w := submit("http://hub.test", "renamed"); w.Code != 409 || !strings.Contains(w.Body.String(), "instance_name_exists") {
		t.Fatal(w.Code, w.Body.String())
	}
	if h.binding.Name != "original" || !h.online {
		t.Fatal("failed rename changed active binding")
	}
	mode = "success"
	if w := submit("http://hub.test", "renamed"); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if h.binding.Name != "renamed" || h.binding.Instance != "instance-1" {
		t.Fatal("rename replaced identity")
	}
	before := h.binding
	if w := submit("http://another-hub.test", "new-target"); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	if h.binding != before || !h.online {
		t.Fatal("failed edit destroyed active binding")
	}
	h.server.options.HubStateFile = h.path
	reloaded, err := newHubManager(context.Background(), h.server)
	if err != nil || reloaded.binding != before || reloaded.pending.RequestID == "" {
		t.Fatal("staged retry not preserved", err)
	}
	r := httptest.NewRequest("GET", "http://localhost/-/hub", nil)
	w := httptest.NewRecorder()
	h.handler(w, r)
	var state map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &state)
	if state["name"] != "renamed" || strings.Contains(w.Body.String(), "credential") || strings.Contains(w.Body.String(), reloaded.pending.Claim) {
		t.Fatal("internal state exposed")
	}
}

func TestHubStartupAndFormDefaults(t *testing.T) {
	var requests []map[string]string
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data map[string]string
		if r.URL.Path != "/api/v1/instances/register" || json.NewDecoder(r.Body).Decode(&data) != nil {
			t.Error("unexpected Hub request")
		}
		requests = append(requests, data)
		if len(requests) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"error":"rate_limit"}`)
			return
		}
		fmt.Fprintf(w, `{"instance_id":"first","credential":"%s","protocol":1}`, strings.Repeat("a", 64))
	}))
	defer hub.Close()
	h := &hubManager{
		server: &Server{options: &Options{HubAllowHTTP: true, Port: "0"}},
		ctx:    context.Background(), startup: &hubRequest{URL: hub.URL}, port: "2222",
		path: filepath.Join(t.TempDir(), "hub.json"), wake: make(chan struct{}, 1),
	}
	state := h.bindingStateLocked()
	if state["username"] != "admin" || state["name"] != "2222" || state["instance_id"] != "" {
		t.Fatal(state)
	}
	if ready, retry := h.tryStartup(); ready || !retry {
		t.Fatal("temporary failure should retry")
	}
	if ready, retry := h.tryStartup(); !ready || retry || h.binding.Instance != "first" || h.stateNotice != "" {
		t.Fatal("startup retry failed")
	}
	if len(requests) != 2 || requests[0]["username"] != "admin" || requests[0]["name"] != "2222" || requests[0]["request_id"] != requests[1]["request_id"] {
		t.Fatal("startup defaults or claim changed")
	}
	h.startup = &hubRequest{URL: hub.URL + "/", Username: " ADMIN ", Name: " 2222 "}
	if ready, _ := h.tryStartup(); !ready || len(requests) != 2 || h.binding.Instance != "first" {
		t.Fatal("startup on the same target must reuse its binding")
	}
}

func TestHubStartupConflictKeepsPreviousBinding(t *testing.T) {
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		fmt.Fprint(w, `{"error":"instance_name_exists"}`)
	}))
	defer hub.Close()
	before := hubBinding{URL: "https://previous.example", Username: "owner", Name: "original", Instance: "old"}
	h := &hubManager{server: &Server{options: &Options{HubAllowHTTP: true}},
		ctx: context.Background(), startup: &hubRequest{URL: hub.URL}, binding: before,
		path: filepath.Join(t.TempDir(), "hub.json"), wake: make(chan struct{}, 1)}
	if ready, retry := h.tryStartup(); ready || retry || h.binding != before || h.stateNotice == "" {
		t.Fatal("conflict must preserve previous state without connecting the wrong Hub")
	}
}
