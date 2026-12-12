package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

type localAPI struct {
	client  *http.Client
	trace   func(string, ...any)
	baseURL string
	key     string
}

func (api localAPI) request(ctx context.Context, method, path string, payload any) (*http.Response, error) {
	var body []byte
	if payload != nil {
		var err error
		body, err = json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("encoder la requête : %w", err)
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, api.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("préparer la requête : %w", err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if api.key != "" {
		req.Header.Set("Authorization", "Bearer "+api.key)
	}
	if api.trace != nil {
		api.trace("\n>>> %s %s\n", method, req.URL)
		if payload != nil {
			api.printTraceBody(body)
		}
	}
	response, err := api.client.Do(req)
	if err != nil {
		return nil, err
	}
	if api.trace != nil {
		api.trace("<<< HTTP %d %s\n", response.StatusCode, http.StatusText(response.StatusCode))
	}
	return response, nil
}

func (api localAPI) readBody(response *http.Response) ([]byte, error) {
	const maxResponse = 1 << 20 // 1 Mio
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponse+1))
	if err != nil {
		return nil, fmt.Errorf("lire la réponse : %w", err)
	}
	if len(data) > maxResponse {
		return nil, errors.New("réponse trop volumineuse")
	}
	if api.trace != nil {
		api.printTraceBody(data)
	}
	return data, nil
}

func (api localAPI) printTraceBody(body []byte) {
	var formatted bytes.Buffer
	if err := json.Indent(&formatted, bytes.TrimSpace(body), "", "  "); err != nil {
		api.trace("Corps non JSON : %+q\n", body)
		return
	}
	api.trace("%s\n", formatted.Bytes())
}
