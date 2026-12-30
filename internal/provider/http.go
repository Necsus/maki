package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider/cachemeta"
)

type localAPI struct {
	client  *http.Client
	trace   func(string, ...any)
	baseURL string
	key     string
}

func (api localAPI) withoutRedirect() localAPI {
	client := *api.client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	api.client = &client
	return api
}

func (api localAPI) request(ctx context.Context, method, path string, payload any) (*http.Response, error) {
	var body []byte
	if payload != nil {
		var err error
		body, err = json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("encode request: %w", err)
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, api.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("prepare request: %w", err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if path == "/v1/responses" {
		req.Header.Set("Accept", "text/event-stream")
	}
	if api.key != "" {
		req.Header.Set("Authorization", "Bearer "+api.key)
	}
	if api.trace != nil {
		api.trace("\n>>> %s %s\n", method, req.URL)
		if payload != nil {
			var formatted bytes.Buffer
			if err := json.Indent(&formatted, body, "", "  "); err == nil {
				api.trace("%s\n", formatted.Bytes())
			}
		}
	}
	generation := method == http.MethodPost && path == "/v1/responses"
	if generation {
		cachemeta.Responses(ctx, body)
		agent.InferenceDispatched(ctx)
	}
	response, err := api.client.Do(req)
	if err != nil {
		return nil, err
	}
	if generation && response.Request != nil {
		destination := response.Request.URL
		if destination.Scheme != req.URL.Scheme || destination.Host != req.URL.Host {
			agent.InferenceRelayed(ctx)
		}
	}
	if api.trace != nil {
		api.trace("<<< HTTP %d %s\n", response.StatusCode, http.StatusText(response.StatusCode))
	}
	return response, nil
}

func readBody(response *http.Response) ([]byte, error) {
	const maxResponse = 1 << 20 // 1 Mio
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponse+1))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if len(data) > maxResponse {
		return nil, errors.New("response too large")
	}
	return data, nil
}
