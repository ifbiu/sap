package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"
)

// Run executes the sap CLI (returns exit code).
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) < 2 {
		printUsage(stderr)
		return 2
	}
	switch args[1] {
	case "app":
		return runApp(args[2:], stdout, stderr)
	case "project", "projects":
		return runProject(args[2:], stdout, stderr)
	case "version", "-v", "--version":
		fmt.Fprintln(stdout, "sap CLI (SAP Platform)")
		return 0
	case "help", "-h", "--help":
		printUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "unknown command: %s\n", args[1])
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, `SAP CLI — calls sap-api-server REST API.

Usage:
  sap app deploy -p <project> -n <app> [--revision <branch>]
  sap app get     -p <project> -n <app>
  sap app list    -p <project>
  sap app builds  -p <project> -n <app>
  sap app logs    -p <project> -n <app> [--tail N]
  sap app logs-link -p <project> -n <app>
  sap project list

Environment:
  SAP_API_URL  API base (default http://127.0.0.1:8080)
  SAP_TOKEN    Bearer token (default dev-token)

Examples:
  sap app deploy -p myteam -n hello-http
  SAP_API_URL=http://console.candide.local sap app get -p myteam -n hello-http -o json`)
}

func runApp(args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 {
		fmt.Fprintln(stderr, "usage: sap app <deploy|get|list|builds> ...")
		return 2
	}
	switch args[0] {
	case "deploy":
		return cmdAppDeploy(args[1:], stdout, stderr)
	case "get":
		return cmdAppGet(args[1:], stdout, stderr)
	case "list", "ls":
		return cmdAppList(args[1:], stdout, stderr)
	case "builds":
		return cmdAppBuilds(args[1:], stdout, stderr)
	case "logs-link":
		return cmdAppLogsLink(args[1:], stdout, stderr)
	case "logs":
		return cmdAppLogs(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown app subcommand: %s\n", args[0])
		return 2
	}
}

func runProject(args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 || args[0] == "list" || args[0] == "ls" {
		return cmdProjectList(args[1:], stdout, stderr)
	}
	fmt.Fprintf(stderr, "unknown project subcommand: %s\n", args[0])
	return 2
}

type commonFlags struct {
	project  string
	name     string
	revision string
	output   string
	fs       *flag.FlagSet
}

func newCommonFlags(fs *flag.FlagSet) *commonFlags {
	c := &commonFlags{fs: fs, output: "text"}
	fs.StringVar(&c.project, "p", "", "project name")
	fs.StringVar(&c.project, "project", "", "project name")
	fs.StringVar(&c.name, "n", "", "application name")
	fs.StringVar(&c.name, "name", "", "application name")
	fs.StringVar(&c.revision, "revision", "", "git revision for deploy")
	fs.StringVar(&c.revision, "r", "", "git revision for deploy")
	fs.StringVar(&c.output, "o", "text", "output format: text|json")
	return c
}

func (c *commonFlags) parse(args []string) error {
	return c.fs.Parse(args)
}

func requireProjectApp(c *commonFlags, stderr io.Writer) bool {
	if c.project == "" || c.name == "" {
		fmt.Fprintln(stderr, "required: -p <project> -n <app>")
		return false
	}
	return true
}

func writeOutput(stdout io.Writer, format string, v any, textFn func() string) error {
	switch strings.ToLower(format) {
	case "json":
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(v)
	default:
		_, err := fmt.Fprintln(stdout, textFn())
		return err
	}
}

func cmdAppDeploy(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("app deploy", flag.ContinueOnError)
	fs.SetOutput(stderr)
	c := newCommonFlags(fs)
	if c.parse(args) != nil {
		return 2
	}
	if !requireProjectApp(c, stderr) {
		return 2
	}
	client := NewClient(LoadConfig())
	if err := client.Health(); err != nil {
		fmt.Fprintf(stderr, "api unreachable: %v\n", err)
		return 1
	}
	build, err := client.CreateBuild(c.project, c.name, c.revision)
	if err != nil {
		fmt.Fprintf(stderr, "deploy failed: %v\n", err)
		return 1
	}
	_ = writeOutput(stdout, c.output, build, func() string {
		return fmt.Sprintf("build %s created (application=%s phase=%s)", build.Name, build.Application, build.Phase)
	})
	return 0
}

func cmdAppGet(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("app get", flag.ContinueOnError)
	fs.SetOutput(stderr)
	c := newCommonFlags(fs)
	if c.parse(args) != nil {
		return 2
	}
	if !requireProjectApp(c, stderr) {
		return 2
	}
	client := NewClient(LoadConfig())
	app, err := client.GetApplication(c.project, c.name)
	if err != nil {
		fmt.Fprintf(stderr, "get failed: %v\n", err)
		return 1
	}
	_ = writeOutput(stdout, c.output, app, func() string {
		return fmt.Sprintf("%s/%s phase=%s build=%s ready=%v synced=%v url=%s",
			app.Project, app.Name, app.Phase, app.Build, app.Ready, app.Synced, app.URL)
	})
	return 0
}

func cmdAppList(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("app list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	c := newCommonFlags(fs)
	if c.parse(args) != nil {
		return 2
	}
	if c.project == "" {
		fmt.Fprintln(stderr, "required: -p <project>")
		return 2
	}
	client := NewClient(LoadConfig())
	apps, err := client.ListApplications(c.project)
	if err != nil {
		fmt.Fprintf(stderr, "list failed: %v\n", err)
		return 1
	}
	_ = writeOutput(stdout, c.output, apps, func() string {
		var b strings.Builder
		for _, a := range apps {
			fmt.Fprintf(&b, "%s\tphase=%s\turl=%s\n", a.Name, a.Phase, a.URL)
		}
		return strings.TrimRight(b.String(), "\n")
	})
	return 0
}

func cmdAppBuilds(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("app builds", flag.ContinueOnError)
	fs.SetOutput(stderr)
	c := newCommonFlags(fs)
	if c.parse(args) != nil {
		return 2
	}
	if !requireProjectApp(c, stderr) {
		return 2
	}
	client := NewClient(LoadConfig())
	builds, err := client.ListBuilds(c.project, c.name)
	if err != nil {
		fmt.Fprintf(stderr, "list builds failed: %v\n", err)
		return 1
	}
	_ = writeOutput(stdout, c.output, builds, func() string {
		var b strings.Builder
		for _, x := range builds {
			fmt.Fprintf(&b, "%s\tphase=%s\trevision=%s\n", x.Name, x.Phase, x.GitRevision)
		}
		return strings.TrimRight(b.String(), "\n")
	})
	return 0
}

func cmdAppLogsLink(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("app logs-link", flag.ContinueOnError)
	fs.SetOutput(stderr)
	c := newCommonFlags(fs)
	if c.parse(args) != nil {
		return 2
	}
	if !requireProjectApp(c, stderr) {
		return 2
	}
	client := NewClient(LoadConfig())
	link, err := client.GetLogsLink(c.project, c.name)
	if err != nil {
		fmt.Fprintf(stderr, "logs-link failed: %v\n", err)
		return 1
	}
	_ = writeOutput(stdout, c.output, link, func() string {
		return fmt.Sprintf("grafana: %s\ntekton: %s\nlogql: %s", link.GrafanaURL, link.TektonURL, link.LogQL)
	})
	return 0
}

func cmdAppLogs(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("app logs", flag.ContinueOnError)
	fs.SetOutput(stderr)
	c := newCommonFlags(fs)
	tail := 100
	fs.IntVar(&tail, "tail", 100, "max log lines")
	if c.parse(args) != nil {
		return 2
	}
	if !requireProjectApp(c, stderr) {
		return 2
	}
	client := NewClient(LoadConfig())
	link, err := client.GetLogsLink(c.project, c.name)
	if err != nil {
		fmt.Fprintf(stderr, "logs-link failed: %v\n", err)
		return 1
	}
	logs, err := client.GetLogs(c.project, c.name, tail)
	if err != nil {
		_ = writeOutput(stdout, c.output, link, func() string {
			return fmt.Sprintf("grafana: %s\ntekton: %s", link.GrafanaURL, link.TektonURL)
		})
		fmt.Fprintf(stderr, "logs fetch: %v (grafana link above)\n", err)
		return 0
	}
	_ = writeOutput(stdout, c.output, logs, func() string {
		var b strings.Builder
		fmt.Fprintf(&b, "grafana: %s\n", logs.GrafanaURL)
		for _, l := range logs.Lines {
			fmt.Fprintf(&b, "%s %s\n", l.Timestamp, l.Line)
		}
		return strings.TrimRight(b.String(), "\n")
	})
	return 0
}

func cmdProjectList(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("project list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	out := "text"
	fs.StringVar(&out, "o", "text", "output format: text|json")
	if fs.Parse(args) != nil {
		return 2
	}
	client := NewClient(LoadConfig())
	projects, err := client.ListProjects()
	if err != nil {
		fmt.Fprintf(stderr, "list failed: %v\n", err)
		return 1
	}
	_ = writeOutput(stdout, out, projects, func() string {
		var b strings.Builder
		for _, p := range projects {
			fmt.Fprintf(&b, "%s\t%s\tphase=%s\n", p.Name, p.DisplayName, p.Phase)
		}
		return strings.TrimRight(b.String(), "\n")
	})
	return 0
}
