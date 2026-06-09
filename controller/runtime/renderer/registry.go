package renderer

import (
	"fmt"

	"github.com/candide/sap/controller/runtime"
)

var registry = map[runtime.RuntimeType]Renderer{
	runtime.RuntimeHTTP:  &KnativeRenderer{},
	runtime.RuntimeCron:  &CronJobRenderer{},
	runtime.RuntimeAsync: &WorkflowRenderer{},
}

// Get returns the Renderer for a runtime type.
func Get(t runtime.RuntimeType) (Renderer, error) {
	r, ok := registry[t]
	if !ok {
		return nil, fmt.Errorf("no renderer for runtime type %q", t)
	}
	return r, nil
}

// Register adds or replaces a renderer (for tests / extensions).
func Register(t runtime.RuntimeType, r Renderer) {
	registry[t] = r
}
