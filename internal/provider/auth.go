package provider

import "errors"

// KeyMode describes how a provider uses an API key.
type KeyMode int

const (
	// KeyNone means the provider does not use an API key.
	KeyNone KeyMode = iota
	// KeyRequired means a key is needed before any catalog request.
	KeyRequired
	// KeyOptional means a key is requested only after the provider refuses access.
	KeyOptional
)

// KeyPolicy is declared by each provider that authenticates with an API key.
type KeyPolicy struct {
	Mode  KeyMode
	Valid func(string) bool
}

// Validate reports whether raw is accepted by the provider's key format.
func (p KeyPolicy) Validate(raw string) bool {
	if p.Mode == KeyNone {
		return true
	}
	return p.Valid == nil || p.Valid(raw)
}

// ErrKeyRejected identifies an API key rejected by the provider (HTTP 401 or 403).
var ErrKeyRejected = errors.New("API key rejected")

type keyRejectedError struct{ message string }

func (e keyRejectedError) Error() string { return e.message }

func (e keyRejectedError) Unwrap() error { return ErrKeyRejected }

func rejectKey(message string) error { return keyRejectedError{message: message} }

// KeyPolicyFor returns the key requirement declared by the named provider.
func KeyPolicyFor(name string) KeyPolicy {
	switch name {
	case "opencode", "opencode-go":
		return openCodeKeyPolicy
	case "omlx":
		return omlxKeyPolicy
	case "llama-cpp":
		return llamaCppKeyPolicy
	case "ollama-cloud":
		return ollamaCloudKeyPolicy
	default:
		return KeyPolicy{Mode: KeyNone}
	}
}
