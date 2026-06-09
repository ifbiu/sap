// Package functions contains language adapters and project templates for SAP functions.
package functions

import "fmt"

const (
	LanguagePython = "python"
	LanguageGolang = "golang"
	LanguageRust   = "rust"

	RuntimeHTTP   = "http"
	RuntimeWorker = "worker"
)

// FunctionLanguageAdapter describes a pluggable language implementation.
type FunctionLanguageAdapter interface {
	Name() string
	DisplayName() string
	DefaultRuntime() string
	Templates() []FunctionTemplate
	Generate(GenerateInput) (GeneratedProject, error)
	Validate(FunctionProject) []ValidationError
	BuildPlan(FunctionProject) BuildPlan
	Entrypoint(FunctionProject) string
}

// FunctionTemplate is a user-selectable template for a language/runtime pair.
type FunctionTemplate struct {
	Name        string
	Language    string
	Runtime     string
	DisplayName string
	Description string
	Entrypoint  string
	Build       BuildPlan
}

// GenerateInput is the stable input for deterministic template generation.
type GenerateInput struct {
	Name        string
	Project     string
	Language    string
	Runtime     string
	Description string
	Template    string
}

// FunctionProject is a rendered project plus metadata.
type FunctionProject struct {
	Name        string
	Project     string
	Language    string
	Runtime     string
	Description string
	Entrypoint  string
	Build       BuildPlan
	Files       []GeneratedFile
}

// GeneratedProject is returned by adapters after template rendering.
type GeneratedProject = FunctionProject

// GeneratedFile is one file in a generated function project.
type GeneratedFile struct {
	Path    string
	Content string
}

// BuildPlan describes how a generated project should be built.
type BuildPlan struct {
	Strategy   string
	Dockerfile string
}

// ValidationError is a template/project validation issue.
type ValidationError struct {
	Field   string
	Message string
}

func (e ValidationError) Error() string {
	if e.Field == "" {
		return e.Message
	}
	return fmt.Sprintf("%s: %s", e.Field, e.Message)
}
