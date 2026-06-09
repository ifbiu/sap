package functions

import (
	"fmt"
	"strings"
)

type rustAdapter struct {
	specs map[string]templateSpec
}

// NewRustAdapter returns the built-in Rust function adapter.
func NewRustAdapter() FunctionLanguageAdapter {
	return &rustAdapter{specs: map[string]templateSpec{
		RuntimeHTTP: {
			template: FunctionTemplate{
				Name:        "minimal-http",
				Language:    LanguageRust,
				Runtime:     RuntimeHTTP,
				DisplayName: "Rust HTTP 函数",
				Description: "Minimal Rust HTTP function.",
				Entrypoint:  "main",
				Build:       BuildPlan{Strategy: "dockerfile", Dockerfile: "Dockerfile"},
			},
			files: []templateFile{
				{source: "templates/rust/http/Cargo.toml.tmpl", target: "Cargo.toml"},
				{source: "templates/rust/http/src/main.rs.tmpl", target: "src/main.rs"},
				{source: "templates/rust/http/Dockerfile.tmpl", target: "Dockerfile"},
				{source: "templates/rust/http/runtime.yaml.tmpl", target: "runtime.yaml"},
				{source: "templates/rust/http/README.md.tmpl", target: "README.md"},
				{source: "templates/common/gitignore.tmpl", target: ".gitignore"},
			},
		},
		RuntimeWorker: {
			template: FunctionTemplate{
				Name:        "minimal-worker",
				Language:    LanguageRust,
				Runtime:     RuntimeWorker,
				DisplayName: "Rust Worker 函数",
				Description: "Minimal Rust worker function.",
				Entrypoint:  "main",
				Build:       BuildPlan{Strategy: "dockerfile", Dockerfile: "Dockerfile"},
			},
			files: []templateFile{
				{source: "templates/rust/worker/Cargo.toml.tmpl", target: "Cargo.toml"},
				{source: "templates/rust/worker/src/main.rs.tmpl", target: "src/main.rs"},
				{source: "templates/rust/worker/Dockerfile.tmpl", target: "Dockerfile"},
				{source: "templates/rust/worker/runtime.yaml.tmpl", target: "runtime.yaml"},
				{source: "templates/rust/worker/README.md.tmpl", target: "README.md"},
				{source: "templates/common/gitignore.tmpl", target: ".gitignore"},
			},
		},
	}}
}

func (r *rustAdapter) Name() string { return LanguageRust }

func (r *rustAdapter) DisplayName() string { return "Rust" }

func (r *rustAdapter) DefaultRuntime() string { return RuntimeHTTP }

func (r *rustAdapter) Templates() []FunctionTemplate {
	return []FunctionTemplate{r.specs[RuntimeHTTP].template, r.specs[RuntimeWorker].template}
}

func (r *rustAdapter) Generate(input GenerateInput) (GeneratedProject, error) {
	runtimeName := strings.ToLower(strings.TrimSpace(input.Runtime))
	if runtimeName == "" {
		runtimeName = r.DefaultRuntime()
	}
	spec, ok := r.specs[runtimeName]
	if !ok {
		return GeneratedProject{}, fmt.Errorf("rust runtime %q is not supported", input.Runtime)
	}
	if strings.TrimSpace(input.Template) != "" && strings.TrimSpace(input.Template) != spec.template.Name {
		return GeneratedProject{}, fmt.Errorf("rust template %q is not supported for runtime %q", input.Template, runtimeName)
	}
	return renderTemplateProject(input, spec)
}

func (r *rustAdapter) Validate(project FunctionProject) []ValidationError {
	return validateProject(project, "Cargo.toml", "src/main.rs", "Dockerfile", "runtime.yaml", "README.md")
}

func (r *rustAdapter) BuildPlan(project FunctionProject) BuildPlan {
	if project.Build.Strategy != "" {
		return project.Build
	}
	return BuildPlan{Strategy: "dockerfile", Dockerfile: "Dockerfile"}
}

func (r *rustAdapter) Entrypoint(project FunctionProject) string {
	if project.Entrypoint != "" {
		return project.Entrypoint
	}
	return "main"
}
