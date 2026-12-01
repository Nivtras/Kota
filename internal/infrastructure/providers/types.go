package providers

import (
	"context"
	"time"

	"kota/internal/domain"
)

func tokenWindow(label string, in, out int64) domain.TokenWindow {
	return domain.TokenWindow{Label: label, Input: human(in), Output: human(out), Total: human(in + out)}
}

// Provider fetches usage for one service.
type Provider interface {
	ID() string
	Name() string
	Fetch(ctx context.Context) domain.Usage
}

func newUsage(p Provider) domain.Usage {
	return domain.Usage{ID: p.ID(), Name: p.Name(), Groups: []domain.Group{}, UpdatedAt: time.Now().Format(time.RFC3339)}
}

// installer is implemented by providers that should be hidden when the tool
// is not set up on this machine.
type installer interface{ Installed() bool }

// Supported is every provider Kota knows, in display order.
func Supported() []Provider {
	return []Provider{&Claude{}, &Codex{}, &Antigravity{}, &Gemini{}, &OpenRouter{}, &AnthropicAPI{}, &OpenAIAPI{}, &Copilot{}, &Cursor{}, &Windsurf{}, &JetBrains{}}
}

// Present reports whether p is set up on this machine.
func Present(p Provider) bool {
	i, ok := p.(installer)
	return !ok || i.Installed()
}

// All returns the providers present on this machine, in display order.
func All() []Provider {
	var out []Provider
	for _, p := range Supported() {
		if Present(p) {
			out = append(out, p)
		}
	}
	return out
}
