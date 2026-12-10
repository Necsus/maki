package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"
)

const (
	ollamaURL    = "http://127.0.0.1:11434/api/chat"
	maxResponse  = 1 << 20 // 1 Mio
	maxExchanges = 10
)

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func main() {
	model := flag.String("model", "", "nom du modèle Ollama local (voir ollama list)")
	debug := flag.Bool("debug", false, "afficher les échanges HTTP avec Ollama sur stderr")
	flag.Parse()

	name := strings.TrimSpace(*model)
	if name == "" || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "Usage : go run . -model NOM [-debug]")
		os.Exit(2)
	}

	if err := run(name, *debug); err != nil {
		fmt.Fprintln(os.Stderr, "maki :", err)
		os.Exit(1)
	}
}

func run(model string, debug bool) error {
	client := &http.Client{
		Timeout: 2 * time.Minute,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	defer client.CloseIdleConnections()

	answerOutput := newTerminalText(os.Stdout, "\x1b[32m")
	defer answerOutput.close()
	var trace *terminalText
	if debug {
		trace = newTerminalText(os.Stderr, "\x1b[36m")
		defer trace.close()
	}

	input := bufio.NewScanner(os.Stdin)
	var history []chatMessage
	for {
		fmt.Print("Toi : ")
		if !input.Scan() {
			if err := input.Err(); err != nil {
				return fmt.Errorf("lire le message : %w", err)
			}
			return nil
		}
		text := strings.TrimSpace(input.Text())
		if text == "/quit" {
			return nil
		}
		if text == "" {
			continue
		}

		history = append(history, chatMessage{Role: "user", Content: text})
		answer, err := askOllama(client, model, history, trace)
		if err != nil {
			return err
		}
		answerOutput.printf("Maki : %s\n", answer)
		history = append(history, chatMessage{Role: "assistant", Content: answer})
		if len(history) > 2*maxExchanges {
			history = slices.Delete(history, 0, 2)
		}
	}
}

func askOllama(client *http.Client, model string, history []chatMessage, trace *terminalText) (string, error) {
	request := struct {
		Model    string        `json:"model"`
		Messages []chatMessage `json:"messages"`
		Stream   bool          `json:"stream"`
		Think    bool          `json:"think"`
	}{Model: model, Messages: history, Stream: false, Think: false}
	body, err := json.Marshal(request)
	if err != nil {
		return "", fmt.Errorf("encoder la requête : %w", err)
	}

	if trace != nil {
		trace.printf("\n>>> POST %s\n", ollamaURL)
		printTraceBody(trace, body)
	}
	response, err := client.Post(ollamaURL, "application/json", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("joindre Ollama : %w", err)
	}
	defer response.Body.Close()
	if trace != nil {
		trace.printf("<<< HTTP %d %s\n", response.StatusCode, http.StatusText(response.StatusCode))
	}

	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponse+1))
	if err != nil {
		return "", fmt.Errorf("lire la réponse Ollama : %w", err)
	}
	if len(data) > maxResponse {
		return "", errors.New("réponse Ollama trop volumineuse")
	}
	if trace != nil {
		printTraceBody(trace, data)
	}

	var result struct {
		Message chatMessage `json:"message"`
		Done    bool        `json:"done"`
		Error   string      `json:"error"`
	}
	decodeErr := json.Unmarshal(data, &result)
	if result.Error != "" && decodeErr == nil {
		return "", fmt.Errorf("Ollama : %s", result.Error)
	}
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Ollama : HTTP %d", response.StatusCode)
	}
	if decodeErr != nil {
		return "", fmt.Errorf("décoder la réponse Ollama : %w", decodeErr)
	}
	answer := strings.TrimSpace(result.Message.Content)
	if !result.Done || result.Message.Role != "assistant" || answer == "" {
		return "", errors.New("réponse Ollama vide ou incomplète")
	}
	return answer, nil
}

func printTraceBody(trace *terminalText, body []byte) {
	var formatted bytes.Buffer
	if err := json.Indent(&formatted, bytes.TrimSpace(body), "", "  "); err != nil {
		trace.printf("Corps non JSON : %+q\n", body)
		return
	}
	trace.printf("%s\n", formatted.Bytes())
}

type terminalText struct {
	file    *os.File
	color   string
	restore func() error
}

func newTerminalText(file *os.File, color string) *terminalText {
	out := &terminalText{file: file}
	if _, noColor := os.LookupEnv("NO_COLOR"); noColor || os.Getenv("TERM") == "dumb" {
		return out
	}
	if enabled, restore := enableANSI(file); enabled {
		out.color, out.restore = color, restore
	}
	return out
}

func (out *terminalText) close() {
	if out.restore != nil {
		if err := out.restore(); err != nil {
			fmt.Fprintln(os.Stderr, "maki : restaurer le mode de la console :", err)
		}
	}
}

func (out *terminalText) printf(format string, args ...any) {
	if out.color != "" {
		format = out.color + format + "\x1b[39m"
	}
	fmt.Fprintf(out.file, format, args...)
}
