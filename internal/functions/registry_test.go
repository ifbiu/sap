package functions

import (
	"strings"
	"testing"
)

func TestRegistryBuiltins(t *testing.T) {
	r := NewRegistry()
	langs := r.Languages()
	if len(langs) != 3 || langs[0] != LanguageGolang || langs[1] != LanguagePython || langs[2] != LanguageRust {
		t.Fatalf("languages: %+v", langs)
	}
	for _, language := range []string{LanguagePython, LanguageGolang, LanguageRust} {
		adapter, ok := r.Get(language)
		if !ok {
			t.Fatalf("missing adapter %s", language)
		}
		if len(adapter.Templates()) != 2 {
			t.Fatalf("%s templates: %+v", language, adapter.Templates())
		}
	}
}

func TestGenerateAllBuiltinTemplates(t *testing.T) {
	r := NewRegistry()
	cases := []struct {
		language      string
		runtime       string
		requiredFiles []string
		entrypoint    string
	}{
		{LanguagePython, RuntimeHTTP, []string{"handler.py", "requirements.txt", "runtime.yaml", "tests/test_handler.py", "README.md", ".gitignore"}, "handler.handler"},
		{LanguagePython, RuntimeWorker, []string{"handler.py", "requirements.txt", "runtime.yaml", "tests/test_handler.py", "README.md", ".gitignore"}, "handler.main"},
		{LanguageGolang, RuntimeHTTP, []string{"main.go", "go.mod", "Dockerfile", "runtime.yaml", "main_test.go", "README.md", ".gitignore"}, "main"},
		{LanguageGolang, RuntimeWorker, []string{"main.go", "go.mod", "Dockerfile", "runtime.yaml", "main_test.go", "README.md", ".gitignore"}, "main"},
		{LanguageRust, RuntimeHTTP, []string{"Cargo.toml", "src/main.rs", "Dockerfile", "runtime.yaml", "README.md", ".gitignore"}, "main"},
		{LanguageRust, RuntimeWorker, []string{"Cargo.toml", "src/main.rs", "Dockerfile", "runtime.yaml", "README.md", ".gitignore"}, "main"},
	}
	for _, tc := range cases {
		t.Run(tc.language+"-"+tc.runtime, func(t *testing.T) {
			project, err := r.Generate(GenerateInput{
				Name:        "hello-fn",
				Project:     "myteam",
				Language:    tc.language,
				Runtime:     tc.runtime,
				Description: "returns hello",
			})
			if err != nil {
				t.Fatal(err)
			}
			if project.Language != tc.language || project.Runtime != tc.runtime || project.Entrypoint != tc.entrypoint {
				t.Fatalf("project metadata: %+v", project)
			}
			paths := map[string]string{}
			for _, file := range project.Files {
				paths[file.Path] = file.Content
				if strings.Contains(file.Content, "{{") {
					t.Fatalf("%s has unrendered template: %s", file.Path, file.Content)
				}
			}
			for _, path := range tc.requiredFiles {
				if strings.TrimSpace(paths[path]) == "" {
					t.Fatalf("missing or empty %s in %+v", path, paths)
				}
			}
			adapter, _ := r.Get(tc.language)
			if errs := adapter.Validate(project); len(errs) != 0 {
				t.Fatalf("validation errors: %+v", errs)
			}
		})
	}
}

func TestGenerateRejectsUnsupportedLanguageAndRuntime(t *testing.T) {
	r := NewRegistry()
	if _, err := r.Generate(GenerateInput{Name: "bad", Language: "node", Runtime: RuntimeHTTP}); err == nil {
		t.Fatal("expected unsupported language error")
	}
	if _, err := r.Generate(GenerateInput{Name: "bad", Language: LanguagePython, Runtime: "stream"}); err == nil {
		t.Fatal("expected unsupported runtime error")
	}
}
