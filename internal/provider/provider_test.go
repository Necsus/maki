package provider

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestLocalModelCatalogs(t *testing.T) {
	for _, tc := range []struct{ name, path, list, empty, invalid string }{
		{"ollama", "/api/tags", `{"models":[{"name":"a:1"},{"name":"b"}]}`, `{"models":[]}`, `{"models":[{}]}`},
		{"omlx", "/v1/models", `{"data":[{"id":"a:1"},{"id":"b"}]}`, `{"data":[]}`, `{"data":null}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, body := range []string{tc.list, tc.empty, tc.invalid} {
				api := localAPI{baseURL: "http://test", client: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
					if r.Method != http.MethodGet || r.URL.Path != tc.path || r.Body != nil && r.Body != http.NoBody {
						t.Fatalf("unexpected catalogue request: %s %s", r.Method, r.URL)
					}
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
				})}}
				var p Catalog = ollama{api}
				if tc.name == "omlx" {
					p = omlx{api}
				}
				got, err := p.ListModels(t.Context())
				switch body {
				case tc.invalid:
					if err == nil {
						t.Fatal("accepted invalid catalogue")
					}
				case tc.empty:
					if err != nil || len(got) != 0 {
						t.Fatalf("empty catalogue: %v, %v", got, err)
					}
				default:
					if err != nil || !slices.Equal(got, []string{"a:1", "b"}) {
						t.Fatalf("catalogue: %v, %v", got, err)
					}
				}
			}
		})
	}
}

func TestInvalidContextWindow(t *testing.T) {
	for _, value := range []string{"null", "0", "-1", `"invalide"`, "1.5"} {
		t.Run(value, func(t *testing.T) {
			api := localAPI{baseURL: "http://test", client: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
				body := `{"models":[{"name":"test","context_length":` + value + `}]}`
				if r.URL.Path == "/v1/models" {
					body = `{"data":[{"id":"test","max_model_len":` + value + `}]}`
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}}
			if _, err := (omlx{api}).CheckModel(t.Context(), "test"); err != nil {
				t.Fatal(err)
			}
			if (omlx{api}).ContextWindow(t.Context(), "test") != nil || (ollama{api}).ContextWindow(t.Context(), "test") != nil {
				t.Fatalf("fenêtre invalide acceptée : %s", value)
			}
		})
	}
}

func TestUnknownProvider(t *testing.T) {
	if _, err := New("autre", "", "", nil, nil); err == nil || !strings.Contains(err.Error(), "autre") {
		t.Fatalf("fournisseur inconnu non signalé : %v", err)
	}
}

func TestOllamaCheckModel(t *testing.T) {
	t.Setenv("OMLX_API_KEY", "test-only")
	for _, tc := range []struct {
		status int
		want   string
	}{
		{http.StatusOK, ""},
		{http.StatusNotFound, "ollama list"},
		{http.StatusInternalServerError, "HTTP 500"},
		{0, "is Ollama running"},
	} {
		client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
			defer req.Body.Close()
			if req.Header.Get("Authorization") != "" {
				t.Fatal("Ollama ne doit pas recevoir la clé oMLX")
			}
			if req.Method != http.MethodPost || req.URL.String() != "http://127.0.0.1:11434/api/show" {
				t.Fatalf("requête inattendue : %s %s", req.Method, req.URL)
			}
			var body map[string]string
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body["model"] != "test:1" {
				t.Fatalf("requête invalide : %v (%v)", body, err)
			}
			if tc.status == 0 {
				return nil, errors.New("connexion refusée")
			}
			return &http.Response{StatusCode: tc.status, Body: http.NoBody}, nil
		})}
		provider, err := New("ollama", "", "", client, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = provider.CheckModel(t.Context(), "test:1")
		if tc.want == "" {
			if err != nil {
				t.Fatal(err)
			}
		} else if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "test:1") {
			t.Errorf("statut %d : obtenu %v, attendu %q et le nom du modèle", tc.status, err, tc.want)
		}
	}
}
