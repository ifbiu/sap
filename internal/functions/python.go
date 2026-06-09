package functions

import (
	"fmt"
	"strings"
)

type pythonAdapter struct {
	specs map[string]templateSpec
}

// NewPythonAdapter returns the built-in Python function adapter.
func NewPythonAdapter() FunctionLanguageAdapter {
	return &pythonAdapter{specs: map[string]templateSpec{
		RuntimeHTTP: {
			template: FunctionTemplate{
				Name:        "minimal-http",
				Language:    LanguagePython,
				Runtime:     RuntimeHTTP,
				DisplayName: "Python HTTP 函数",
				Description: "Minimal Python HTTP function.",
				Entrypoint:  "handler.handler",
				Build:       BuildPlan{Strategy: "dockerfile", Dockerfile: "Dockerfile"},
			},
			files: []templateFile{
				{source: "templates/python/http/handler.py.tmpl", target: "handler.py"},
				{source: "templates/python/http/server.py.tmpl", target: "server.py"},
				{source: "templates/python/http/Dockerfile.tmpl", target: "Dockerfile"},
				{source: "templates/python/http/requirements.txt.tmpl", target: "requirements.txt"},
				{source: "templates/python/http/runtime.yaml.tmpl", target: "runtime.yaml"},
				{source: "templates/python/http/tests/test_handler.py.tmpl", target: "tests/test_handler.py"},
				{source: "templates/python/http/README.md.tmpl", target: "README.md"},
				{source: "templates/common/gitignore.tmpl", target: ".gitignore"},
			},
		},
		RuntimeWorker: {
			template: FunctionTemplate{
				Name:        "minimal-worker",
				Language:    LanguagePython,
				Runtime:     RuntimeWorker,
				DisplayName: "Python Worker 函数",
				Description: "Minimal Python worker function.",
				Entrypoint:  "handler.main",
				Build:       BuildPlan{Strategy: "dockerfile", Dockerfile: "Dockerfile"},
			},
			files: []templateFile{
				{source: "templates/python/worker/handler.py.tmpl", target: "handler.py"},
				{source: "templates/python/worker/runner.py.tmpl", target: "runner.py"},
				{source: "templates/python/worker/Dockerfile.tmpl", target: "Dockerfile"},
				{source: "templates/python/worker/requirements.txt.tmpl", target: "requirements.txt"},
				{source: "templates/python/worker/runtime.yaml.tmpl", target: "runtime.yaml"},
				{source: "templates/python/worker/tests/test_handler.py.tmpl", target: "tests/test_handler.py"},
				{source: "templates/python/worker/README.md.tmpl", target: "README.md"},
				{source: "templates/common/gitignore.tmpl", target: ".gitignore"},
			},
		},
	}}
}

func (p *pythonAdapter) Name() string { return LanguagePython }

func (p *pythonAdapter) DisplayName() string { return "Python" }

func (p *pythonAdapter) DefaultRuntime() string { return RuntimeHTTP }

func (p *pythonAdapter) Templates() []FunctionTemplate {
	return []FunctionTemplate{p.specs[RuntimeHTTP].template, p.specs[RuntimeWorker].template}
}

func (p *pythonAdapter) Generate(input GenerateInput) (GeneratedProject, error) {
	runtimeName := strings.ToLower(strings.TrimSpace(input.Runtime))
	if runtimeName == "" {
		runtimeName = p.DefaultRuntime()
	}
	spec, ok := p.specs[runtimeName]
	if !ok {
		return GeneratedProject{}, fmt.Errorf("python runtime %q is not supported", input.Runtime)
	}
	if strings.TrimSpace(input.Template) != "" && strings.TrimSpace(input.Template) != spec.template.Name {
		return GeneratedProject{}, fmt.Errorf("python template %q is not supported for runtime %q", input.Template, runtimeName)
	}
	return renderTemplateProject(input, spec)
}

func (p *pythonAdapter) Validate(project FunctionProject) []ValidationError {
	required := []string{"handler.py", "requirements.txt", "runtime.yaml", "README.md"}
	if project.Runtime == RuntimeHTTP {
		required = append(required, "server.py", "Dockerfile")
	}
	if project.Runtime == RuntimeWorker {
		required = append(required, "runner.py", "Dockerfile")
	}
	return validateProject(project, required...)
}

func (p *pythonAdapter) BuildPlan(project FunctionProject) BuildPlan {
	if project.Build.Strategy != "" {
		return project.Build
	}
	if project.Runtime == RuntimeHTTP || project.Runtime == RuntimeWorker {
		return BuildPlan{Strategy: "dockerfile", Dockerfile: "Dockerfile"}
	}
	return BuildPlan{Strategy: "buildpacks"}
}

func (p *pythonAdapter) Entrypoint(project FunctionProject) string {
	if project.Entrypoint != "" {
		return project.Entrypoint
	}
	if project.Runtime == RuntimeWorker {
		return "handler.main"
	}
	return "handler.handler"
}
