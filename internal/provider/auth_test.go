package provider

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestProviderKeyPolicies(t *testing.T) {
	for _, name := range []string{"opencode", "opencode-go", "ollama-cloud"} {
		policy := KeyPolicyFor(name)
		if policy.Mode != KeyRequired || !policy.Validate("oc_sk_valide-1") || policy.Validate("") || policy.Validate("avec espace") {
			t.Fatalf("%s : politique inattendue %+v", name, policy)
		}
	}
	if policy := KeyPolicyFor("omlx"); policy.Mode != KeyOptional || !policy.Validate("test-only") || policy.Validate("avec espace") {
		t.Fatalf("oMLX : politique inattendue %+v", policy)
	}
	for _, name := range []string{"ollama", "openai", "copilot"} {
		if policy := KeyPolicyFor(name); policy.Mode != KeyNone || !policy.Validate("") {
			t.Fatalf("%s : politique inattendue %+v", name, policy)
		}
	}
}

func TestEnvironmentKeysAreIgnored(t *testing.T) {
	const envKey = "oc_sk_fictive-variable-environnement"
	t.Setenv("OPENCODE_API_KEY", envKey)
	t.Setenv("OMLX_API_KEY", envKey)
	t.Setenv("OLLAMA_API_KEY", envKey)
	client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		if strings.Contains(req.URL.String(), envKey) || req.Header.Get("Authorization") != "" {
			t.Fatal("clé d’environnement transmise")
		}
		if req.URL.Host == "opencode.ai" {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":[]}`))}, nil
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":[{"id":"local"}]}`))}, nil
	})}
	for _, name := range []string{"opencode", "opencode-go", "ollama-cloud"} {
		p, err := New(name, "", "", client, nil)
		if p != nil || err == nil || !strings.Contains(err.Error(), "missing") ||
			strings.Contains(err.Error(), "OPENCODE_API_KEY") || strings.Contains(err.Error(), "OLLAMA_API_KEY") ||
			strings.Contains(err.Error(), envKey) {
			t.Fatalf("%s : fournisseur ou erreur inattendue : %T, %v", name, p, err)
		}
	}
	p, err := New("omlx", "", "", client, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ids, err := p.ListModels(t.Context()); err != nil || len(ids) != 1 {
		t.Fatalf("catalogue oMLX sans clé : %v, %v", ids, err)
	}
}

func TestRejectedKeysWrapSentinelWithoutLeaking(t *testing.T) {
	const key = "oc_sk_fictive-rejetee"
	for _, tc := range []struct {
		name, url string
		status    int
	}{
		{"opencode", "https://opencode.ai/inference/v1/models", http.StatusUnauthorized},
		{"opencode", "https://opencode.ai/inference/v1/models", http.StatusForbidden},
		{"opencode-go", "https://opencode.ai/inference/go/v1/models", http.StatusUnauthorized},
		{"opencode-go", "https://opencode.ai/inference/go/v1/models", http.StatusForbidden},
		{"omlx", "http://127.0.0.1:8000/v1/models", http.StatusUnauthorized},
		{"omlx", "http://127.0.0.1:8000/v1/models", http.StatusForbidden},
	} {
		t.Run(fmt.Sprintf("%s/%d", tc.name, tc.status), func(t *testing.T) {
			p, err := New(tc.name, "", key, &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
				if req.URL.String() != tc.url || req.Header.Get("Authorization") != "Bearer "+key {
					t.Fatalf("requête inattendue : %s %s", req.Method, req.URL)
				}
				body := `{"error":{"message":"clé brute ` + key + `"}}`
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}, nil)
			if err != nil {
				t.Fatal(err)
			}
			_, err = p.ListModels(t.Context())
			if !errors.Is(err, ErrKeyRejected) || strings.Contains(err.Error(), key) ||
				strings.Contains(err.Error(), "OPENCODE_API_KEY") || strings.Contains(err.Error(), "OMLX_API_KEY") {
				t.Fatalf("erreur inattendue : %v", err)
			}
		})
	}
}
