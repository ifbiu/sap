package functions

import (
	"fmt"
	"strings"
)

type golangAdapter struct {
	specs map[string]templateSpec
}

// NewGolangAdapter returns the built-in Golang function adapter.
func NewGolangAdapter() FunctionLanguageAdapter {
	return &golangAdapter{specs: map[string]templateSpec{
		RuntimeHTTP: {
			template: FunctionTemplate{
				Name:        "minimal-http",
				Language:    LanguageGolang,
				Runtime:     RuntimeHTTP,
				DisplayName: "Golang HTTP 函数",
				Description: "Minimal Golang HTTP function.",
				Entrypoint:  "main",
				Build:       BuildPlan{Strategy: "dockerfile", Dockerfile: "Dockerfile"},
			},
			files: []templateFile{
				{source: "templates/golang/http/main.go.tmpl", target: "main.go"},
				{source: "templates/golang/http/go.mod.tmpl", target: "go.mod"},
				{source: "templates/golang/http/Dockerfile.tmpl", target: "Dockerfile"},
				{source: "templates/golang/http/runtime.yaml.tmpl", target: "runtime.yaml"},
				{source: "templates/golang/http/main_test.go.tmpl", target: "main_test.go"},
				{source: "templates/golang/http/README.md.tmpl", target: "README.md"},
				{source: "templates/common/gitignore.tmpl", target: ".gitignore"},
			},
		},
		RuntimeWorker: {
			template: FunctionTemplate{
				Name:        "minimal-worker",
				Language:    LanguageGolang,
				Runtime:     RuntimeWorker,
				DisplayName: "Golang Worker 函数",
				Description: "Minimal Golang worker function.",
				Entrypoint:  "main",
				Build:       BuildPlan{Strategy: "dockerfile", Dockerfile: "Dockerfile"},
			},
			files: []templateFile{
				{source: "templates/golang/worker/main.go.tmpl", target: "main.go"},
				{source: "templates/golang/worker/go.mod.tmpl", target: "go.mod"},
				{source: "templates/golang/worker/Dockerfile.tmpl", target: "Dockerfile"},
				{source: "templates/golang/worker/runtime.yaml.tmpl", target: "runtime.yaml"},
				{source: "templates/golang/worker/main_test.go.tmpl", target: "main_test.go"},
				{source: "templates/golang/worker/README.md.tmpl", target: "README.md"},
				{source: "templates/common/gitignore.tmpl", target: ".gitignore"},
			},
		},
	}}
}

func (g *golangAdapter) Name() string { return LanguageGolang }

func (g *golangAdapter) DisplayName() string { return "Golang" }

func (g *golangAdapter) DefaultRuntime() string { return RuntimeHTTP }

func (g *golangAdapter) Templates() []FunctionTemplate {
	return []FunctionTemplate{g.specs[RuntimeHTTP].template, g.specs[RuntimeWorker].template}
}

func (g *golangAdapter) Generate(input GenerateInput) (GeneratedProject, error) {
	runtimeName := strings.ToLower(strings.TrimSpace(input.Runtime))
	if runtimeName == "" {
		runtimeName = g.DefaultRuntime()
	}
	spec, ok := g.specs[runtimeName]
	if !ok {
		return GeneratedProject{}, fmt.Errorf("golang runtime %q is not supported", input.Runtime)
	}
	if strings.TrimSpace(input.Template) != "" && strings.TrimSpace(input.Template) != spec.template.Name {
		return GeneratedProject{}, fmt.Errorf("golang template %q is not supported for runtime %q", input.Template, runtimeName)
	}
	return renderTemplateProject(input, spec)
}

func (g *golangAdapter) Validate(project FunctionProject) []ValidationError {
	return validateProject(project, "main.go", "go.mod", "Dockerfile", "runtime.yaml", "README.md")
}

func (g *golangAdapter) BuildPlan(project FunctionProject) BuildPlan {
	if project.Build.Strategy != "" {
		return project.Build
	}
	return BuildPlan{Strategy: "dockerfile", Dockerfile: "Dockerfile"}
}

func (g *golangAdapter) Entrypoint(project FunctionProject) string {
	if project.Entrypoint != "" {
		return project.Entrypoint
	}
	return "main"
}
