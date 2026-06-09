package functions

import (
	"fmt"
	"sort"
	"strings"
)

// Registry stores language adapters by stable language key.
type Registry struct {
	adapters map[string]FunctionLanguageAdapter
}

// NewRegistry creates a registry with the built-in first-phase languages.
func NewRegistry() *Registry {
	r := &Registry{adapters: map[string]FunctionLanguageAdapter{}}
	r.MustRegister(NewPythonAdapter())
	r.MustRegister(NewGolangAdapter())
	r.MustRegister(NewRustAdapter())
	return r
}

// MustRegister registers an adapter and panics on programmer errors.
func (r *Registry) MustRegister(adapter FunctionLanguageAdapter) {
	if err := r.Register(adapter); err != nil {
		panic(err)
	}
}

// Register adds a language adapter.
func (r *Registry) Register(adapter FunctionLanguageAdapter) error {
	if adapter == nil {
		return fmt.Errorf("adapter is nil")
	}
	name := strings.ToLower(strings.TrimSpace(adapter.Name()))
	if name == "" {
		return fmt.Errorf("adapter name is required")
	}
	if _, ok := r.adapters[name]; ok {
		return fmt.Errorf("adapter %q already registered", name)
	}
	r.adapters[name] = adapter
	return nil
}

// Get returns a registered language adapter.
func (r *Registry) Get(language string) (FunctionLanguageAdapter, bool) {
	adapter, ok := r.adapters[strings.ToLower(strings.TrimSpace(language))]
	return adapter, ok
}

// Languages returns registered language names sorted for deterministic API output.
func (r *Registry) Languages() []string {
	out := make([]string, 0, len(r.adapters))
	for name := range r.adapters {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// Generate renders a project using the selected language adapter.
func (r *Registry) Generate(input GenerateInput) (GeneratedProject, error) {
	adapter, ok := r.Get(input.Language)
	if !ok {
		return GeneratedProject{}, fmt.Errorf("unsupported language %q", input.Language)
	}
	return adapter.Generate(input)
}
