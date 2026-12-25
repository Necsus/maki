package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCheckSettingsAndSanitizedEnv(t *testing.T) {
	dir := t.TempDir()

	// Missing file is allowed (CLI defaults apply).
	if err := CheckSettings(filepath.Join(dir, "missing.json")); err != nil {
		t.Fatalf("missing settings file should be allowed: %v", err)
	}

	// Clean settings file is allowed.
	clean := filepath.Join(dir, "clean.json")
	if err := os.WriteFile(clean, []byte(`{"trustedWorkspaces":["/tmp"],"toolPermission":"request-review","useG1Credits":false}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CheckSettings(clean); err != nil {
		t.Fatalf("clean settings rejected: %v", err)
	}

	cases := []struct {
		name    string
		content string
		want    string
	}{
		{"empty", "   ", "empty or invalid"},
		{"invalid_json", "{broken", "invalid JSON"},
		{"non_object", `["a"]`, "invalid JSON"},
		{"model_provider", `{"modelProvider":"gemini"}`, "modelProvider"},
		{"credits", `{"useG1Credits":true}`, "useG1Credits"},
		{"gcp_project", `{"gcp":{"project":"my-billed-proj"}}`, "gcp.project"},
		{"always_proceed", `{"toolPermission":"always-proceed"}`, "always-proceed"},
		{"non_workspace", `{"allowNonWorkspaceAccess":true}`, "allowNonWorkspaceAccess"},
		{"allow_rules", `{"permissions":{"allow":["command(git)"]}}`, "permissions.allow"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(dir, tc.name+".json")
			if err := os.WriteFile(p, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			err := CheckSettings(p)
			if !errors.Is(err, ErrBlockedPolicy) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want ErrBlockedPolicy containing %q", err, tc.want)
			}
		})
	}

	env := SanitizedEnv([]string{
		"PATH=/usr/bin",
		"HOME=/tmp/home",
		"GEMINI_API_KEY=secret",
		"gemini_api_key=secret2",
		"AGY_ADC_AUTH=true",
		"GOOGLE_CLOUD_PROJECT=billed",
		"GOOGLE_CLOUD_QUOTA_PROJECT=billed",
		"GOOGLE_CLOUD_LOCATION=us",
		"GOOGLE_GENAI_USE_VERTEXAI=true",
		"GOOGLE_GENAI_USE_ENTERPRISE=true",
		"GOOGLE_API_KEY=secret3",
		"GOOGLE_GEMINI_BASE_URL=https://proxy.example",
	})
	if !slices.Equal(env, []string{"PATH=/usr/bin", "HOME=/tmp/home"}) {
		t.Fatalf("unexpected sanitized env: %v", env)
	}
}

func fakeACPConfig(t *testing.T, scenario string) Config {
	t.Helper()
	settingsPath := filepath.Join(t.TempDir(), "settings.json")
	return Config{
		Command:      os.Args[0],
		Args:         []string{"-test.run=TestACPHelperProcess", "--", scenario},
		CWD:          t.TempDir(),
		SettingsPath: settingsPath,
		Env: append(os.Environ(),
			"GO_WANT_ACP_HELPER=1",
			"GEMINI_API_KEY=should-be-stripped",
			"AGY_ADC_AUTH=true",
		),
		StartupTimeout: 5 * time.Second,
	}
}

func TestStartCLINotFound(t *testing.T) {
	cfg := Config{
		Command:      "definitely-nonexistent-agy-binary-xyz",
		SettingsPath: filepath.Join(t.TempDir(), "missing.json"),
	}
	_, err := Start(t.Context(), cfg)
	if !errors.Is(err, ErrCLINotFound) {
		t.Fatalf("got %v, want ErrCLINotFound", err)
	}
}

func TestStartBlocksMissingOrWrongTierAndModeFailure(t *testing.T) {
	for _, tc := range []struct {
		scenario string
		wantErr  error
		wantText string
	}{
		{"auth-required", ErrAuthRequired, "agy login"},
		{"no-tier", ErrBlockedPolicy, "Google AI Pro"},
		{"wrong-tier", ErrBlockedPolicy, "Google AI Free"},
		{"mode-unavailable", ErrBlockedPolicy, "default review mode"},
		{"set-mode-fail", ErrBlockedPolicy, "default review mode"},
	} {
		t.Run(tc.scenario, func(t *testing.T) {
			_, err := Start(t.Context(), fakeACPConfig(t, tc.scenario))
			if !errors.Is(err, tc.wantErr) || !strings.Contains(err.Error(), tc.wantText) {
				t.Fatalf("got %v, want %v containing %q", err, tc.wantErr, tc.wantText)
			}
		})
	}
}

func TestStartSwitchesAutoToDefaultAndRunsTwoTurns(t *testing.T) {
	client, err := Start(t.Context(), fakeACPConfig(t, "auto-switch-and-chat"))
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer client.Close()

	info := client.Info()
	if info.TierID != RequiredTierID || info.ModeID != RequiredModeID || info.SessionID != "sess-42" {
		t.Fatalf("unexpected info: %+v", info)
	}

	// Turn 1: remembers word + streams chunks + tool call.
	var text1 strings.Builder
	var tools1 []*ToolEvent
	res1, err := client.Prompt(t.Context(), "Retiens le mot coquelicot", func(ev Event) {
		text1.WriteString(ev.Text)
		if ev.Tool != nil {
			tools1 = append(tools1, ev.Tool)
		}
	})
	if err != nil || res1.StopReason != "end_turn" {
		t.Fatalf("turn 1 failed: res=%+v err=%v", res1, err)
	}
	if text1.String() != "Noté : coquelicot." {
		t.Fatalf("turn 1 text: %q", text1.String())
	}
	if len(tools1) != 2 || tools1[0].Status != "in_progress" || tools1[1].Status != "completed" || tools1[1].Title != "Check workspace" {
		t.Fatalf("unexpected tool events: %+v", tools1)
	}

	// Turn 2 in the SAME session recalls the word from turn 1.
	var text2 strings.Builder
	res2, err := client.Prompt(t.Context(), "Quel mot ?", func(ev Event) {
		text2.WriteString(ev.Text)
	})
	if err != nil || res2.StopReason != "end_turn" {
		t.Fatalf("turn 2 failed: res=%+v err=%v", res2, err)
	}
	if !strings.Contains(text2.String(), "coquelicot") {
		t.Fatalf("turn 2 did not reuse session state: %q", text2.String())
	}
}

func TestPermissionDenyAndAllow(t *testing.T) {
	client, err := Start(t.Context(), fakeACPConfig(t, "permission"))
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer client.Close()

	// Deny first request.
	var deniedText strings.Builder
	var sawPerm *PermissionRequest
	res, err := client.Prompt(t.Context(), "run rm", func(ev Event) {
		deniedText.WriteString(ev.Text)
		if ev.Permission != nil {
			sawPerm = ev.Permission
			ev.Permission.Respond(PermissionDecision{OptionID: "reject-1"})
		}
	})
	if err != nil || res.StopReason != "end_turn" {
		t.Fatalf("deny turn failed: res=%+v err=%v", res, err)
	}
	if sawPerm == nil || sawPerm.Command != "rm -rf demo" || len(sawPerm.Options) != 2 {
		t.Fatalf("unexpected permission request: %+v", sawPerm)
	}
	if !strings.Contains(deniedText.String(), "DENIED:reject-1") {
		t.Fatalf("expected denial response, got %q", deniedText.String())
	}

	// Allow second request.
	var allowedText strings.Builder
	res, err = client.Prompt(t.Context(), "run ls", func(ev Event) {
		allowedText.WriteString(ev.Text)
		if ev.Permission != nil {
			ev.Permission.Respond(PermissionDecision{OptionID: "allow-1"})
		}
	})
	if err != nil || res.StopReason != "end_turn" {
		t.Fatalf("allow turn failed: res=%+v err=%v", res, err)
	}
	if !strings.Contains(allowedText.String(), "ALLOWED:allow-1") {
		t.Fatalf("expected allow response, got %q", allowedText.String())
	}
}

func TestCancelDuringStreamingAndPermission(t *testing.T) {
	client, err := Start(t.Context(), fakeACPConfig(t, "cancel"))
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer client.Close()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var partial strings.Builder
	_, err = client.Prompt(ctx, "slow", func(ev Event) {
		partial.WriteString(ev.Text)
		if partial.Len() > 0 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if partial.String() != "partiel" {
		t.Fatalf("unexpected partial text: %q", partial.String())
	}

	// Cancel while blocked on a permission prompt.
	ctx2, cancel2 := context.WithCancel(t.Context())
	defer cancel2()
	_, err = client.Prompt(ctx2, "perm-cancel", func(ev Event) {
		if ev.Permission != nil {
			cancel2()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled on pending permission, got %v", err)
	}
}

func TestProtocolBreakAndQuotaErrors(t *testing.T) {
	t.Run("mid-stream crash", func(t *testing.T) {
		client, err := Start(t.Context(), fakeACPConfig(t, "crash-mid-turn"))
		if err != nil {
			t.Fatalf("Start failed: %v", err)
		}
		defer client.Close()

		var partial strings.Builder
		_, err = client.Prompt(t.Context(), "boom", func(ev Event) {
			partial.WriteString(ev.Text)
		})
		if !errors.Is(err, ErrProtocol) {
			t.Fatalf("expected ErrProtocol, got %v", err)
		}
		if partial.String() != "début" {
			t.Fatalf("unexpected partial text: %q", partial.String())
		}
	})

	t.Run("quota exceeded", func(t *testing.T) {
		client, err := Start(t.Context(), fakeACPConfig(t, "quota-error"))
		if err != nil {
			t.Fatalf("Start failed: %v", err)
		}
		defer client.Close()

		_, err = client.Prompt(t.Context(), "hello", func(Event) {})
		if !errors.Is(err, ErrQuotaExceeded) {
			t.Fatalf("expected ErrQuotaExceeded, got %v", err)
		}
		if strings.Contains(err.Error(), "raw internal stack") {
			t.Fatalf("raw diagnostic leaked: %v", err)
		}
	})
}

func TestSessionModelsAndSetModel(t *testing.T) {
	t.Run("decode filter and switch in same session", func(t *testing.T) {
		client, err := Start(t.Context(), fakeACPConfig(t, "models-flow"))
		if err != nil {
			t.Fatalf("Start failed: %v", err)
		}
		defer client.Close()

		info := client.Info()
		if info.ModelID != "gemini-4-neon-high" || info.ModelName != "Gemini Neon (High)" {
			t.Fatalf("unexpected initial model: %+v", info)
		}
		want := []ModelOption{
			{ID: "gemini-4-neon-high", Name: "Gemini Neon (High)"},
			{ID: "gemini-4-carbon-medium", Name: "Gemini Carbon (Medium)"},
			{ID: "claude-sonnet-5-5-high", Name: "claude-sonnet-5-5-high"},
		}
		if len(info.AvailableModels) != len(want) {
			t.Fatalf("expected %d filtered models, got %+v", len(want), info.AvailableModels)
		}
		for i := range want {
			if info.AvailableModels[i] != want[i] {
				t.Fatalf("model[%d] = %+v, want %+v", i, info.AvailableModels[i], want[i])
			}
		}

		// Empty model ID is rejected locally without hitting the subprocess.
		if err := client.SetModel(t.Context(), "   "); err == nil {
			t.Fatal("expected error for empty model ID")
		}

		// Switch model and verify Info() and subsequent Prompt() use the same session.
		if err := client.SetModel(t.Context(), "gemini-4-carbon-medium"); err != nil {
			t.Fatalf("SetModel failed: %v", err)
		}
		info = client.Info()
		if info.ModelID != "gemini-4-carbon-medium" || info.ModelName != "Gemini Carbon (Medium)" || info.ModeID != RequiredModeID {
			t.Fatalf("unexpected Info after SetModel: %+v", info)
		}
		var reply strings.Builder
		if _, err := client.Prompt(t.Context(), "which model", func(ev Event) {
			reply.WriteString(ev.Text)
		}); err != nil {
			t.Fatalf("Prompt after SetModel failed: %v", err)
		}
		if reply.String() != "ACTIVE:gemini-4-carbon-medium" {
			t.Fatalf("unexpected prompt reply: %q", reply.String())
		}
	})

	t.Run("rpc error keeps previous model", func(t *testing.T) {
		client, err := Start(t.Context(), fakeACPConfig(t, "set-model-error"))
		if err != nil {
			t.Fatalf("Start failed: %v", err)
		}
		defer client.Close()

		err = client.SetModel(t.Context(), "gemini-4-carbon-medium")
		if !errors.Is(err, ErrModelRejected) {
			t.Fatalf("expected ErrModelRejected, got %v", err)
		}
		if strings.Contains(err.Error(), "raw internal") {
			t.Fatalf("raw diagnostic leaked: %v", err)
		}
		if got := client.Info().ModelID; got != "gemini-4-neon-high" {
			t.Fatalf("ModelID changed on error: %q", got)
		}
	})

	t.Run("protocol break during set_model", func(t *testing.T) {
		client, err := Start(t.Context(), fakeACPConfig(t, "set-model-crash"))
		if err != nil {
			t.Fatalf("Start failed: %v", err)
		}
		defer client.Close()

		err = client.SetModel(t.Context(), "gemini-4-carbon-medium")
		if !errors.Is(err, ErrProtocol) {
			t.Fatalf("expected ErrProtocol, got %v", err)
		}
		if got := client.Info().ModelID; got != "gemini-4-neon-high" {
			t.Fatalf("ModelID changed on crash: %q", got)
		}
	})
}

func TestCloseKillsStubbornProcess(t *testing.T) {
	client, err := Start(t.Context(), fakeACPConfig(t, "ignore-eof"))
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	start := time.Now()
	if err := client.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("Close took too long: %v", time.Since(start))
	}
}

// TestACPHelperProcess acts as a fake agy acp subprocess for unit tests.
func TestACPHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_ACP_HELPER") != "1" {
		return
	}
	// Verify sanitized env worked.
	if os.Getenv("GEMINI_API_KEY") != "" || os.Getenv("AGY_ADC_AUTH") != "" {
		os.Exit(99)
	}

	scenario := ""
	for i, arg := range os.Args {
		if arg == "--" && i+1 < len(os.Args) {
			scenario = os.Args[i+1]
			break
		}
	}

	writeMsg := func(v any) {
		data, _ := json.Marshal(v)
		fmt.Fprintln(os.Stdout, string(data))
	}

	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	remembered := ""
	activeModel := "gemini-4-neon-high"
	pendingCancel := make(chan struct{}, 1)
	permResp := make(chan string, 1)

	lines := make(chan string)
	go func() {
		for scanner.Scan() {
			lines <- scanner.Text()
		}
		_ = scanner.Err()
		close(lines)
	}()

	for line := range lines {
		var env rpcEnvelope
		if err := json.Unmarshal([]byte(line), &env); err != nil {
			continue
		}
		if env.Method == "" && len(env.ID) > 0 {
			// Response to our session/request_permission.
			var res struct {
				Outcome struct {
					Outcome  string `json:"outcome"`
					OptionID string `json:"optionId"`
				} `json:"outcome"`
			}
			_ = json.Unmarshal(env.Result, &res)
			if res.Outcome.Outcome == "selected" {
				permResp <- res.Outcome.OptionID
			} else {
				permResp <- "CANCELLED"
			}
			continue
		}

		switch env.Method {
		case "initialize":
			writeMsg(map[string]any{
				"jsonrpc": "2.0",
				"id":      env.ID,
				"result": map[string]any{
					"protocolVersion": 1,
					"agentCapabilities": map[string]any{
						"sessionCapabilities": map[string]any{"close": map[string]any{}},
					},
					"agentInfo": map[string]any{"name": "Fake ACP", "version": "1.6.4"},
				},
			})

		case "session/new":
			if scenario == "auth-required" {
				writeMsg(map[string]any{
					"jsonrpc": "2.0",
					"id":      env.ID,
					"error":   map[string]any{"code": -32000, "message": "Authentication required"},
				})
				continue
			}
			tier := map[string]any{"id": RequiredTierID, "name": "Google AI Pro"}
			switch scenario {
			case "no-tier":
				tier = nil
			case "wrong-tier":
				tier = map[string]any{"id": "g1-free-tier", "name": "Google AI Free"}
			}
			mode := "default"
			avail := []map[string]any{{"id": "default"}, {"id": "auto"}}
			switch scenario {
			case "auto-switch-and-chat", "set-mode-fail":
				mode = "auto"
			case "mode-unavailable":
				mode = "auto"
				avail = []map[string]any{{"id": "auto"}}
			}
			meta := map[string]any{}
			if tier != nil {
				meta["antigravity"] = map[string]any{"tier": tier}
			}
			modelsPayload := map[string]any{"currentModelId": activeModel}
			if scenario == "models-flow" || scenario == "set-model-error" || scenario == "set-model-crash" {
				modelsPayload["availableModels"] = []map[string]any{
					{"modelId": "", "name": "Ignored empty"},
					{"modelId": "gemini-4-neon-high", "name": "Gemini Neon (High)"},
					{"modelId": "gemini-4-neon-high", "name": "Duplicate ignored"},
					{"modelId": "gemini-4-carbon-medium", "name": "Gemini Carbon (Medium)"},
					{"modelId": "claude-sonnet-5-5-high", "name": ""},
				}
			}
			writeMsg(map[string]any{
				"jsonrpc": "2.0",
				"id":      env.ID,
				"result": map[string]any{
					"sessionId": "sess-42",
					"models":    modelsPayload,
					"modes":     map[string]any{"currentModeId": mode, "availableModes": avail},
					"_meta":     meta,
				},
			})

		case "session/set_model":
			var p struct {
				SessionID string `json:"sessionId"`
				ModelID   string `json:"modelId"`
			}
			_ = json.Unmarshal(env.Params, &p)
			switch scenario {
			case "set-model-error":
				writeMsg(map[string]any{
					"jsonrpc": "2.0",
					"id":      env.ID,
					"error":   map[string]any{"code": -32602, "message": "raw internal model rejection"},
				})
			case "set-model-crash":
				os.Exit(1)
			default:
				if p.SessionID != "sess-42" || p.ModelID == "" {
					writeMsg(map[string]any{
						"jsonrpc": "2.0",
						"id":      env.ID,
						"error":   map[string]any{"code": -32602, "message": "bad params"},
					})
					continue
				}
				activeModel = p.ModelID
				// Mimic agy acp emitting a session/update notification during set_model.
				writeMsg(map[string]any{
					"jsonrpc": "2.0",
					"method":  "session/update",
					"params": map[string]any{
						"sessionId": p.SessionID,
						"update":    map[string]any{"sessionUpdate": "config_option_update"},
					},
				})
				writeMsg(map[string]any{"jsonrpc": "2.0", "id": env.ID, "result": map[string]any{}})
			}

		case "session/set_mode":
			if scenario == "set-mode-fail" {
				writeMsg(map[string]any{
					"jsonrpc": "2.0",
					"id":      env.ID,
					"error":   map[string]any{"code": -32602, "message": "mode rejected"},
				})
				continue
			}
			writeMsg(map[string]any{"jsonrpc": "2.0", "id": env.ID, "result": map[string]any{}})

		case "session/cancel":
			select {
			case pendingCancel <- struct{}{}:
			default:
			}

		case "session/close":
			writeMsg(map[string]any{"jsonrpc": "2.0", "id": env.ID, "result": map[string]any{}})
			if scenario == "ignore-eof" {
				time.Sleep(10 * time.Second)
			}

		case "session/prompt":
			var p struct {
				SessionID string `json:"sessionId"`
				Prompt    []struct {
					Text string `json:"text"`
				} `json:"prompt"`
			}
			_ = json.Unmarshal(env.Params, &p)
			promptText := ""
			if len(p.Prompt) > 0 {
				promptText = p.Prompt[0].Text
			}

			switch scenario {
			case "models-flow":
				writeMsg(map[string]any{
					"jsonrpc": "2.0",
					"method":  "session/update",
					"params": map[string]any{
						"sessionId": p.SessionID,
						"update": map[string]any{
							"sessionUpdate": "agent_message_chunk",
							"content":       map[string]any{"type": "text", "text": "ACTIVE:" + activeModel},
						},
					},
				})
				writeMsg(map[string]any{"jsonrpc": "2.0", "id": env.ID, "result": map[string]any{"stopReason": "end_turn"}})

			case "auto-switch-and-chat":
				if strings.Contains(promptText, "coquelicot") {
					remembered = "coquelicot"
					writeMsg(map[string]any{
						"jsonrpc": "2.0",
						"method":  "session/update",
						"params": map[string]any{
							"sessionId": p.SessionID,
							"update": map[string]any{
								"sessionUpdate": "tool_call",
								"toolCallId":    "tc-1",
								"title":         "Check workspace",
								"kind":          "read",
								"status":        "in_progress",
							},
						},
					})
					writeMsg(map[string]any{
						"jsonrpc": "2.0",
						"method":  "session/update",
						"params": map[string]any{
							"sessionId": p.SessionID,
							"update": map[string]any{
								"sessionUpdate": "tool_call_update",
								"toolCallId":    "tc-1",
								"status":        "completed",
							},
						},
					})
					for _, chunk := range []string{"Noté : ", "coquelicot."} {
						writeMsg(map[string]any{
							"jsonrpc": "2.0",
							"method":  "session/update",
							"params": map[string]any{
								"sessionId": p.SessionID,
								"update": map[string]any{
									"sessionUpdate": "agent_message_chunk",
									"content":       map[string]any{"type": "text", "text": chunk},
								},
							},
						})
					}
				} else {
					writeMsg(map[string]any{
						"jsonrpc": "2.0",
						"method":  "session/update",
						"params": map[string]any{
							"sessionId": p.SessionID,
							"update": map[string]any{
								"sessionUpdate": "agent_message_chunk",
								"content":       map[string]any{"type": "text", "text": "Le mot est " + remembered + "."},
							},
						},
					})
				}
				writeMsg(map[string]any{"jsonrpc": "2.0", "id": env.ID, "result": map[string]any{"stopReason": "end_turn"}})

			case "permission":
				id := env.ID
				sid := p.SessionID
				go func() {
					writeMsg(map[string]any{
						"jsonrpc": "2.0",
						"id":      900,
						"method":  "session/request_permission",
						"params": map[string]any{
							"sessionId": sid,
							"toolCall": map[string]any{
								"toolCallId": "tc-perm",
								"title":      "Run shell command",
								"kind":       "execute",
								"rawInput":   map[string]any{"command": "rm -rf demo"},
							},
							"options": []map[string]any{
								{"optionId": "allow-1", "name": "Allow once", "kind": "allow_once"},
								{"optionId": "reject-1", "name": "Deny", "kind": "reject_once"},
							},
						},
					})
					choice := <-permResp
					prefix := "ALLOWED:"
					if strings.HasPrefix(choice, "reject") || choice == "CANCELLED" {
						prefix = "DENIED:"
					}
					writeMsg(map[string]any{
						"jsonrpc": "2.0",
						"method":  "session/update",
						"params": map[string]any{
							"sessionId": sid,
							"update": map[string]any{
								"sessionUpdate": "agent_message_chunk",
								"content":       map[string]any{"type": "text", "text": prefix + choice},
							},
						},
					})
					writeMsg(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"stopReason": "end_turn"}})
				}()

			case "cancel":
				id := env.ID
				sid := p.SessionID
				if promptText == "perm-cancel" {
					go func() {
						writeMsg(map[string]any{
							"jsonrpc": "2.0",
							"id":      901,
							"method":  "session/request_permission",
							"params": map[string]any{
								"sessionId": sid,
								"toolCall":  map[string]any{"toolCallId": "tc-c", "title": "Wait"},
								"options":   []map[string]any{{"optionId": "allow-1", "name": "Allow once", "kind": "allow_once"}},
							},
						})
						<-permResp
						<-pendingCancel
						writeMsg(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"stopReason": "cancelled"}})
					}()
				} else {
					go func() {
						writeMsg(map[string]any{
							"jsonrpc": "2.0",
							"method":  "session/update",
							"params": map[string]any{
								"sessionId": sid,
								"update": map[string]any{
									"sessionUpdate": "agent_message_chunk",
									"content":       map[string]any{"type": "text", "text": "partiel"},
								},
							},
						})
						<-pendingCancel
						writeMsg(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"stopReason": "cancelled"}})
					}()
				}

			case "crash-mid-turn":
				writeMsg(map[string]any{
					"jsonrpc": "2.0",
					"method":  "session/update",
					"params": map[string]any{
						"sessionId": p.SessionID,
						"update": map[string]any{
							"sessionUpdate": "agent_message_chunk",
							"content":       map[string]any{"type": "text", "text": "début"},
						},
					},
				})
				os.Exit(2)

			case "quota-error":
				writeMsg(map[string]any{
					"jsonrpc": "2.0",
					"id":      env.ID,
					"error":   map[string]any{"code": -32010, "message": "429 quota exceeded: raw internal stack trace"},
				})
			}
		}
	}
	if scenario == "ignore-eof" {
		time.Sleep(10 * time.Second)
	}
	os.Exit(0)
}
