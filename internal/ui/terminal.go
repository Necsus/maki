package ui

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider"
	"github.com/necsus/maki/internal/settings"
	"github.com/necsus/maki/internal/version"
)

type SessionInfo struct {
	Provider string
	Model    string
	Profile  string
	Tools    *agent.ToolSelection
	Record   bool
}

func (s SessionInfo) providerLabel() string {
	switch s.Provider {
	case "openai":
		return "OpenAI"
	case "copilot":
		return "GitHub Copilot"
	case "opencode":
		return "OpenCode (pay as you go)"
	case "opencode-go":
		return "OpenCode Go"
	case "ollama":
		return "Ollama"
	case "ollama-cloud":
		return "Ollama Cloud"
	case "omlx":
		return "oMLX"
	case "llama-cpp":
		return "llama.cpp"
	default:
		return statusText(s.Provider)
	}
}

func (s SessionInfo) modelLabel() string {
	name := s.Provider
	if name == "copilot" || name == "opencode" || name == "opencode-go" || name == "ollama-cloud" || name == "llama-cpp" {
		name = s.providerLabel()
	}
	return statusText(name + " · " + s.Model)
}

func (s SessionInfo) writeDebugInfo(w io.Writer, color bool) error {
	var label, value tint
	if color {
		label = newTint(grayColor, false)
		value = newTint(greenColor, false)
	}
	_, err := fmt.Fprintf(w, "\n%s     %s\n%s    %s\n%s       %s\n\n",
		label.paint("Version"), value.paint(version.Tag),
		label.paint("Provider"), value.paint(s.providerLabel()),
		label.paint("Model"), value.paint(statusText(s.Model)))
	return err
}

func (s SessionInfo) WriteProfile(w io.Writer) error {
	if s.Provider != "openai" {
		return nil
	}
	if _, err := fmt.Fprintf(w, "ChatGPT profile: %s\n", statusText(s.Profile)); err != nil {
		return fmt.Errorf("display ChatGPT profile: %w", err)
	}
	return nil
}

var ErrModelRequired = errors.New("-model is required")

// ErrRecordRequiresFullScreen refuse l’enregistrement hors plein écran interactif.
var ErrRecordRequiresFullScreen = errors.New("-record requires full-screen interactive mode")

func Run(ctx context.Context, session SessionInfo, debug bool, actions ProviderActions) error {
	output := newTerminalText(os.Stdout, "\x1b[32m")
	defer output.close()
	buffered := debug && sameTerminal(os.Stdout, os.Stderr)
	interactive := interactiveDevice(os.Stdin)
	fullscreen := useTUI(interactive, output.interactive, buffered)
	if session.Record && !fullscreen {
		return ErrRecordRequiresFullScreen
	}
	if !interactive || !interactiveDevice(os.Stderr) {
		// Ne jamais produire de code d’appareil si l’entrée ou stderr est redirigé.
		actions.ConnectCopilot = nil
	}
	keyPolicy := actionKeyPolicy(actions, session.Provider)
	key, keyResolved := "", false
	if !fullscreen && keyPolicy.Mode == provider.KeyRequired {
		var err error
		key, err = ResolveKey(session.Provider, keyPolicy)
		if err != nil {
			return err
		}
		keyResolved = true
	}
	if session.Model == "" && (!fullscreen || session.Provider == "llama-cpp") {
		return ErrModelRequired
	}
	if fullscreen && (session.Model == "" || session.Provider == "copilot") {
		if debug && session.Model != "" {
			if err := session.writeDebugInfo(os.Stderr, false); err != nil {
				return fmt.Errorf("display provider and model: %w", err)
			}
		}
		return runTUI(ctx, nil, session, output.color != "", actions)
	}
	if !keyResolved && keyPolicy.Mode != provider.KeyNone {
		var err error
		key, err = ResolveKey(session.Provider, keyPolicy)
		if err != nil {
			return err
		}
	}
	if debug || !fullscreen {
		if err := session.WriteProfile(os.Stderr); err != nil {
			return err
		}
	}
	var catalog Catalog
	var err error
	if session.Provider == "copilot" && actions.ConnectCopilot != nil {
		catalog, err = actions.ConnectCopilot(ctx, os.Stderr)
	} else if session.Provider == "copilot" {
		catalog, err = actions.WithoutLogin(ctx, session.Provider, key)
	} else {
		catalog, err = actions.Connect(ctx, session.Provider, key)
	}
	if err != nil {
		return keyFileError(err, key, session.Provider, keyPolicy)
	}
	a, err := catalog.Open(ctx, session.Model)
	if err != nil {
		return keyFileError(err, key, session.Provider, keyPolicy)
	}
	if debug {
		if err := session.writeDebugInfo(os.Stderr, buffered && output.color != ""); err != nil {
			return fmt.Errorf("display provider and model: %w", err)
		}
	}
	if fullscreen {
		return runTUI(ctx, a, session, output.color != "", actions)
	}
	if !debug && session.Provider == "opencode-go" {
		if _, err := fmt.Fprintln(os.Stderr, session.modelLabel()); err != nil {
			return fmt.Errorf("display provider and model: %w", err)
		}
	}
	if err := output.initContext(ctx, interactive, os.Stderr); err != nil {
		return err
	}
	output.session = session
	return output.runText(ctx, a, os.Stdin, buffered)
}

func (output *terminalText) initContext(ctx context.Context, interactive bool, notices io.Writer) error {
	output.conversation = initialContext(interactive)
	if !interactive {
		return nil
	}
	output.conversation.Files = agent.LoadInstructionFiles(ctx, makiDir())
	if notice := instructionNotice(output.conversation.Files); notice != "" {
		if _, err := fmt.Fprintln(notices, "AGENTS.md · "+notice); err != nil {
			return fmt.Errorf("display instruction sources: %w", err)
		}
	}
	return nil
}

func useTUI(input, output, sharedDebug bool) bool {
	return input && output && !sharedDebug
}

func (output *terminalText) runText(ctx context.Context, a *agent.Agent, r io.Reader, buffered bool) error {
	input := bufio.NewScanner(r)
	for {
		if _, err := fmt.Fprint(output.file, "Me: "); err != nil {
			return fmt.Errorf("display prompt: %w", err)
		}
		if !input.Scan() {
			if err := input.Err(); err != nil {
				return fmt.Errorf("read message: %w", err)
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
		local := contextCommand(output.conversation, text, nil)
		if output.conversation != nil && local == "" {
			local = output.session.toolsCommand(a, text, false)
		}
		if output.conversation != nil && permissionsCommand(text) != nil {
			local = "Tool approvals are available in full-screen mode."
		}
		if output.conversation != nil && yoloCommand(text) != nil {
			local = "The /yolo toggle is available in full-screen mode."
		}
		if output.conversation != nil && text == "/update" {
			local = "Run maki update in the terminal."
		}
		if output.conversation != nil && (text == "/provider" || text == "/model") {
			local = "Selection is available in full-screen mode."
		}
		if local != "" {
			if output.color != "" {
				local = newTint(commandColor, false).paint(local)
			}
			if _, err := fmt.Fprintln(output.file, local); err != nil {
				return err
			}
			continue
		}
		if output.conversation != nil && text == "/autocompact" {
			if err := output.toggleAutoCompact(input, a); err != nil {
				return err
			}
			continue
		}
		compact := output.conversation != nil && text == "/compact"
		if compact {
			confirmed, err := output.confirmCompact(input, consentManualCompact)
			if err != nil {
				return err
			}
			if !confirmed {
				continue
			}
		} else if output.conversation != nil {
			text = input.Text()
		}
		turn, stop := signal.NotifyContext(ctx, os.Interrupt)
		var err error
		if compact {
			err = output.compact(turn, a)
		} else {
			err = output.answer(turn, a, text, buffered)
		}
		stop()
		if err != nil {
			if output.conversation == nil || ctx.Err() != nil {
				return err
			}
			if writeErr := output.printf("Error: %s\n", terminalSafe(err.Error())); writeErr != nil {
				return writeErr
			}
		}
	}
}

func keyFileError(err error, key, name string, policy provider.KeyPolicy) error {
	err = RedactError(err, key)
	if err == nil || policy.Mode == provider.KeyNone || !errors.Is(err, provider.ErrKeyRejected) {
		return err
	}
	path := settings.File()
	if path == "" {
		return err
	}
	return fmt.Errorf("%w; update the API key in %s", err, path)
}

func sameTerminal(stdout, stderr *os.File) bool {
	if !interactiveDevice(stdout) || !interactiveDevice(stderr) {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	a, errA := stdout.Stat()
	b, errB := stderr.Stat()
	return errA == nil && errB == nil && os.SameFile(a, b)
}

func NewTrace() (printf func(string, ...any), closeTrace func()) {
	out := newTerminalText(os.Stderr, "\x1b[36m")
	return func(format string, args ...any) {
		if err := out.printf(format, args...); err != nil {
			fmt.Fprintln(os.Stderr, "maki: write trace:", err)
		}
	}, out.close
}

type terminalText struct {
	file         io.Writer
	color        string
	interactive  bool
	restore      func() error
	conversation *agent.Conversation
	session      SessionInfo
	autoCompact  *agent.Agent
}

func newTerminalText(file *os.File, color string) *terminalText {
	out := &terminalText{file: file}
	if os.Getenv("TERM") == "dumb" {
		return out
	}
	out.interactive, out.restore = enableANSI(file)
	if colorsEnabled(out.interactive) {
		out.color = color
	}
	return out
}

func colorsEnabled(interactive bool) bool {
	if !interactive {
		return false
	}
	// Un fichier de réglages illisible ou invalide laisse les couleurs actives ;
	// l’erreur est signalée lorsqu’une clé est lue.
	disabled, _ := settings.NoColor(settings.File())
	return !disabled
}

func (out *terminalText) close() {
	if out.restore != nil {
		if err := out.restore(); err != nil {
			fmt.Fprintln(os.Stderr, "maki: restore console mode:", err)
		}
	}
}

func (out *terminalText) printf(format string, args ...any) error {
	if out.color != "" {
		format = out.color + format + "\x1b[39m"
	}
	_, err := fmt.Fprintf(out.file, format, args...)
	return err
}
