package provider

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestOMLXCheckModel(t *testing.T) {
	t.Setenv("OMLX_API_KEY", "test-only")
	for _, tc := range []struct {
		status int
		body   string
		want   string
	}{
		{200, `{"data":[{"id":"autre"},{"id":"local"}]}`, ""},
		{200, `{"data":[{"id":"local-2"}]}`, "introuvable"},
		{200, `{}`, "invalide"},
		{200, strings.Repeat("x", 1<<20+1), "trop volumineuse"},
		{401, ``, "OMLX_API_KEY"},
		{500, ``, "HTTP 500"},
	} {
		client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
			if req.Method != http.MethodGet || req.URL.String() != "http://127.0.0.1:8000/v1/models" || req.Header.Get("Authorization") != "Bearer test-only" {
				t.Fatal("requête de catalogue oMLX incorrecte")
			}
			return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})}
		provider, err := New("omlx", "", client, nil)
		if err != nil {
			t.Fatal(err)
		}
		err = provider.CheckModel(t.Context(), "local")
		if tc.want == "" {
			if err != nil {
				t.Fatal(err)
			}
		} else if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("attendu %q, obtenu %v", tc.want, err)
		}
	}
}
