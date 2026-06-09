package handlers

import (
	"bufio"
	"context"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	"github.com/candide/sap/internal/k8s"
	"github.com/candide/sap/internal/observability"
	"github.com/candide/sap/internal/server/dto"
	"github.com/candide/sap/internal/server/response"
)

// GetApplicationLogsLink handles GET .../logs/link (Grafana Explore + optional Tekton dashboard).
func (a *API) GetApplicationLogsLink(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "name")
	ns := k8s.ProjectNamespace(project)
	build := a.applicationBuildForLogs(r.Context(), ns, name, r.URL.Query().Get("build"))

	cfg := observability.LoadConfig()
	logql := observability.ApplicationLogQL(project, name)
	pipelineRun := ""
	buildName := ""
	if build != nil {
		buildName = build.Name
		pipelineRun = firstNonEmptyStr(build.Status.PipelineRun, build.Name)
		logql = observability.PipelineRunLogQL(project, pipelineRun)
	}
	out := dto.LogsLinkResponse{
		Application: name,
		Project:     project,
		Namespace:   ns,
		LogQL:       logql,
		GrafanaURL:  observability.PickGrafanaURL(cfg, logql),
		Build:       buildName,
	}

	if pipelineRun != "" {
		out.TektonURL = observability.TektonPipelineRunURL(cfg.TektonDashboardURL, project, pipelineRun)
		out.PipelineRun = pipelineRun
	}

	response.JSON(w, http.StatusOK, out)
}

// GetApplicationLogs GET .../logs?tail=100 — latest Tekton build logs by default.
func (a *API) GetApplicationLogs(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "name")
	ns := k8s.ProjectNamespace(project)

	tail := 100
	if v := r.URL.Query().Get("tail"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 1000 {
			tail = n
		}
	}

	cfg := observability.LoadConfig()
	build := a.applicationBuildForLogs(r.Context(), ns, name, r.URL.Query().Get("build"))
	logql := observability.ApplicationLogQL(project, name)
	var lines []observability.LogLine
	pipelineRun := ""
	buildName := ""
	if build != nil {
		buildName = build.Name
		pipelineRun = firstNonEmptyStr(build.Status.PipelineRun, build.Name)
		logql = observability.PipelineRunLogQL(project, pipelineRun)
		buildLines, err := a.buildLogLines(r.Context(), cfg, ns, logql, pipelineRun, tail)
		if err != nil {
			response.Error(w, http.StatusBadGateway, "LOGS_ERROR", err.Error())
			return
		}
		lines = buildLines
	}

	out := dto.LogsResponse{
		LogQL:       logql,
		GrafanaURL:  observability.PickGrafanaURL(cfg, logql),
		Lines:       []dto.LogLine{},
		Application: name,
		Project:     project,
		Build:       buildName,
		PipelineRun: pipelineRun,
	}
	for _, l := range lines {
		out.Lines = append(out.Lines, dto.LogLine{Timestamp: l.Timestamp, Line: l.Line})
	}
	response.JSON(w, http.StatusOK, out)
}

// GetScheduleLogsLink GET .../schedules/{schedule}/logs/link.
func (a *API) GetScheduleLogsLink(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "schedule")
	ns := k8s.ProjectNamespace(project)

	cfg := observability.LoadConfig()
	logql := observability.ScheduleLogQL(project, name)
	out := dto.LogsLinkResponse{
		Schedule:   name,
		Project:    project,
		Namespace:  ns,
		LogQL:      logql,
		GrafanaURL: observability.PickGrafanaURL(cfg, logql),
	}
	response.JSON(w, http.StatusOK, out)
}

// GetScheduleLogs GET .../schedules/{schedule}/logs?tail=100.
func (a *API) GetScheduleLogs(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "schedule")
	ns := k8s.ProjectNamespace(project)

	tail := 100
	if v := r.URL.Query().Get("tail"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 1000 {
			tail = n
		}
	}

	cfg := observability.LoadConfig()
	logql := observability.ScheduleLogQL(project, name)
	lines, err := a.runtimeLogLines(r.Context(), cfg, ns, logql, map[string]string{"sap.io/schedule": name}, tail)
	if err != nil {
		response.Error(w, http.StatusBadGateway, "LOKI_ERROR", err.Error())
		return
	}

	out := dto.LogsResponse{
		LogQL:      logql,
		GrafanaURL: observability.PickGrafanaURL(cfg, logql),
		Lines:      []dto.LogLine{},
		Project:    project,
	}
	for _, l := range lines {
		out.Lines = append(out.Lines, dto.LogLine{Timestamp: l.Timestamp, Line: l.Line})
	}
	response.JSON(w, http.StatusOK, out)
}

// GetOperationLogsLink GET .../operations/{operation}/logs/link.
func (a *API) GetOperationLogsLink(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "operation")
	ns := k8s.ProjectNamespace(project)

	op, err := a.getOperationForLogs(r.Context(), ns, project, name)
	if err != nil {
		handleK8sError(w, err)
		return
	}
	workflowName := operationWorkflowName(op)
	cfg := observability.LoadConfig()
	logQuery := operationLogQueryFrom(op, ns)
	logql := observability.BuildOperationLogQL(logQuery)
	out := dto.LogsLinkResponse{
		Operation:       op.Name,
		Project:         project,
		Namespace:       ns,
		LogQL:           logql,
		GrafanaURL:      observability.PickGrafanaURL(cfg, logql),
		WorkflowName:    workflowName,
		ArgoWorkflowURL: observability.ArgoWorkflowURL(cfg.ArgoWorkflowsURL, ns, workflowName),
	}
	if op.Spec.Owner.Kind == sapv1alpha1.KindApplication {
		out.Application = op.Spec.Owner.Name
	}
	if op.Spec.Owner.Kind == sapv1alpha1.KindFunction {
		out.Function = op.Spec.Owner.Name
	}
	response.JSON(w, http.StatusOK, out)
}

// GetOperationLogs GET .../operations/{operation}/logs?tail=100.
func (a *API) GetOperationLogs(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "operation")
	ns := k8s.ProjectNamespace(project)

	tail := 100
	if v := r.URL.Query().Get("tail"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 1000 {
			tail = n
		}
	}

	op, err := a.getOperationForLogs(r.Context(), ns, project, name)
	if err != nil {
		handleK8sError(w, err)
		return
	}
	workflowName := operationWorkflowName(op)
	cfg := observability.LoadConfig()
	emphasizeErrors := r.URL.Query().Get("prioritizeErrors") == "1" || operationPhaseFailed(op)
	lines, logql, err := a.fetchOperationLogLines(r.Context(), cfg, op, ns, tail, emphasizeErrors)
	if err != nil {
		response.Error(w, http.StatusBadGateway, "LOGS_ERROR", err.Error())
		return
	}

	out := dto.LogsResponse{
		LogQL:           logql,
		GrafanaURL:      observability.PickGrafanaURL(cfg, logql),
		Lines:           []dto.LogLine{},
		Project:         project,
		Operation:       op.Name,
		WorkflowName:    workflowName,
		ArgoWorkflowURL: observability.ArgoWorkflowURL(cfg.ArgoWorkflowsURL, ns, workflowName),
	}
	if op.Spec.Owner.Kind == sapv1alpha1.KindApplication {
		out.Application = op.Spec.Owner.Name
	}
	for _, l := range lines {
		out.Lines = append(out.Lines, dto.LogLine{Timestamp: l.Timestamp, Line: l.Line})
	}
	response.JSON(w, http.StatusOK, out)
}

func (a *API) getOperationForLogs(ctx context.Context, ns, project, name string) (*sapv1alpha1.AsyncOperation, error) {
	var op sapv1alpha1.AsyncOperation
	if err := a.Client.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &op); err != nil {
		return nil, err
	}
	if op.Labels["sap.io/project"] != "" && op.Labels["sap.io/project"] != project {
		return nil, apierrors.NewNotFound(
			schema.GroupResource{Group: sapv1alpha1.GroupVersion.Group, Resource: "asyncoperations"},
			name,
		)
	}
	return &op, nil
}

func operationWorkflowName(op *sapv1alpha1.AsyncOperation) string {
	if op == nil {
		return ""
	}
	if name := strings.TrimSpace(op.Status.WorkflowName); name != "" {
		return name
	}
	return op.Name
}

func operationLogQueryFrom(op *sapv1alpha1.AsyncOperation, ns string) observability.OperationLogQuery {
	q := observability.OperationLogQuery{
		Project:       strings.TrimSpace(op.Spec.Project),
		Namespace:     ns,
		Operation:     op.Name,
		OperationType: strings.TrimSpace(op.Spec.OperationType),
	}
	if op.Labels != nil {
		if q.Project == "" {
			q.Project = strings.TrimSpace(op.Labels["sap.io/project"])
		}
		if app := strings.TrimSpace(op.Labels["sap.io/application"]); app != "" {
			q.Application = app
		}
	}
	if q.Application == "" && strings.EqualFold(strings.TrimSpace(op.Spec.Owner.Kind), sapv1alpha1.KindApplication) {
		q.Application = strings.TrimSpace(op.Spec.Owner.Name)
	}
	return q
}

func operationLogTimeWindow(op *sapv1alpha1.AsyncOperation) (time.Time, time.Time) {
	end := time.Now()
	start := end.Add(-2 * time.Hour)
	if op.Status.StartedAt != nil && !op.Status.StartedAt.IsZero() {
		start = op.Status.StartedAt.Add(-10 * time.Minute)
	}
	if op.Status.FinishedAt != nil && !op.Status.FinishedAt.IsZero() {
		end = op.Status.FinishedAt.Add(15 * time.Minute)
		if end.After(time.Now()) {
			end = time.Now()
		}
	}
	return start, end
}

func operationPhaseFailed(op *sapv1alpha1.AsyncOperation) bool {
	if op == nil {
		return false
	}
	switch strings.TrimSpace(op.Status.Phase) {
	case sapv1alpha1.AsyncOperationPhaseFailed,
		sapv1alpha1.AsyncOperationPhaseError,
		sapv1alpha1.AsyncOperationPhaseTimeout:
		return true
	default:
		return false
	}
}

func (a *API) fetchOperationLogLines(
	ctx context.Context,
	cfg observability.Config,
	op *sapv1alpha1.AsyncOperation,
	ns string,
	tail int,
	emphasizeErrors bool,
) ([]observability.LogLine, string, error) {
	logQuery := operationLogQueryFrom(op, ns)
	workflowName := operationWorkflowName(op)
	start, end := operationLogTimeWindow(op)
	matchedLogQL := observability.BuildOperationLogQL(logQuery)

	loki := observability.NewLokiClient(cfg.LokiQueryURL)
	var lines []observability.LogLine
	for _, logql := range observability.OperationLogQLFallbacks(logQuery) {
		got, err := loki.QueryRangeWindow(logql, tail, start, end)
		if err == nil && len(got) > 0 {
			lines = got
			matchedLogQL = logql
			break
		}
	}
	if len(lines) == 0 {
		for _, sel := range observability.OperationPodLabelSelectors(logQuery, workflowName) {
			if len(sel) == 0 {
				continue
			}
			got, err := a.podLogLines(ctx, ns, sel, tail, false)
			if err == nil && len(got) > 0 {
				lines = got
				break
			}
		}
	}
	lines = normalizeLogLines(lines, tail)
	if emphasizeErrors {
		lines = observability.EmphasizeFailureLogs(lines, tail)
	}
	return lines, matchedLogQL, nil
}

// GetFunctionLogsLink GET .../functions/{function}/logs/link.
func (a *API) GetFunctionLogsLink(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "function")
	ns := k8s.ProjectNamespace(project)

	var fn sapv1alpha1.Function
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: name}, &fn); err != nil {
		handleK8sError(w, err)
		return
	}
	cfg := observability.LoadConfig()
	logql := functionLogQL(project, &fn)
	out := dto.LogsLinkResponse{
		Function:   name,
		Project:    project,
		Namespace:  ns,
		LogQL:      logql,
		GrafanaURL: observability.PickGrafanaURL(cfg, logql),
	}
	if fn.Spec.Runtime == sapv1alpha1.FunctionRuntimeHTTP {
		out.Application = name
	}
	if latest := a.latestFunctionBuild(r.Context(), ns, name); latest != nil && latest.Status.PipelineRun != "" {
		out.TektonURL = observability.TektonPipelineRunURL(cfg.TektonDashboardURL, project, latest.Status.PipelineRun)
		out.PipelineRun = latest.Status.PipelineRun
	}
	response.JSON(w, http.StatusOK, out)
}

// GetFunctionLogs GET .../functions/{function}/logs?tail=100.
func (a *API) GetFunctionLogs(w http.ResponseWriter, r *http.Request) {
	if !a.requireClient(w) {
		return
	}
	project := chi.URLParam(r, "project")
	name := chi.URLParam(r, "function")
	ns := k8s.ProjectNamespace(project)

	var fn sapv1alpha1.Function
	if err := a.Client.Get(r.Context(), client.ObjectKey{Namespace: ns, Name: name}, &fn); err != nil {
		handleK8sError(w, err)
		return
	}
	tail := 100
	if v := r.URL.Query().Get("tail"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 1000 {
			tail = n
		}
	}
	cfg := observability.LoadConfig()
	logql := functionLogQL(project, &fn)
	selector := map[string]string{"sap.io/function": name}
	if fn.Spec.Runtime == sapv1alpha1.FunctionRuntimeHTTP {
		selector = map[string]string{"sap.io/application": name}
	}
	lines, err := a.runtimeLogLines(r.Context(), cfg, ns, logql, selector, tail)
	if err != nil {
		response.Error(w, http.StatusBadGateway, "LOKI_ERROR", err.Error())
		return
	}
	out := dto.LogsResponse{
		LogQL:      logql,
		GrafanaURL: observability.PickGrafanaURL(cfg, logql),
		Lines:      []dto.LogLine{},
		Project:    project,
		Function:   name,
	}
	if fn.Spec.Runtime == sapv1alpha1.FunctionRuntimeHTTP {
		out.Application = name
	}
	for _, l := range lines {
		out.Lines = append(out.Lines, dto.LogLine{Timestamp: l.Timestamp, Line: l.Line})
	}
	response.JSON(w, http.StatusOK, out)
}

func functionLogQL(project string, fn *sapv1alpha1.Function) string {
	if fn.Spec.Runtime == sapv1alpha1.FunctionRuntimeHTTP {
		return observability.ApplicationLogQL(project, fn.Name)
	}
	return observability.FunctionLogQL(project, fn.Name)
}

func (a *API) runtimeLogLines(ctx context.Context, cfg observability.Config, namespace, logql string, selector map[string]string, tail int) ([]observability.LogLine, error) {
	loki := observability.NewLokiClient(cfg.LokiQueryURL)
	lines, err := loki.QueryRange(logql, tail)
	if err != nil || len(lines) > 0 {
		return normalizeLogLines(lines, tail), err
	}
	if fallback, fallbackErr := a.podLogLines(ctx, namespace, selector, tail, true); fallbackErr == nil && len(fallback) > 0 {
		return normalizeLogLines(fallback, tail), nil
	}
	return lines, nil
}

func (a *API) buildLogLines(ctx context.Context, cfg observability.Config, namespace, logql, pipelineRun string, tail int) ([]observability.LogLine, error) {
	if pipelineRun == "" {
		return nil, nil
	}
	selector := map[string]string{"tekton.dev/pipelineRun": pipelineRun}
	if lines, err := a.podLogLines(ctx, namespace, selector, tail, false); err == nil && len(lines) > 0 {
		return normalizeLogLines(lines, tail), nil
	}
	loki := observability.NewLokiClient(cfg.LokiQueryURL)
	lines, err := loki.QueryRange(logql, tail)
	return normalizeLogLines(lines, tail), err
}

func normalizeLogLines(lines []observability.LogLine, tail int) []observability.LogLine {
	if len(lines) == 0 {
		return lines
	}
	sort.SliceStable(lines, func(i, j int) bool {
		ti, okI := parseLogTimestamp(lines[i].Timestamp)
		tj, okJ := parseLogTimestamp(lines[j].Timestamp)
		if okI && okJ {
			return ti.Before(tj)
		}
		return lines[i].Timestamp < lines[j].Timestamp
	})
	if tail > 0 && len(lines) > tail {
		lines = lines[len(lines)-tail:]
	}
	for i := range lines {
		if t, ok := parseLogTimestamp(lines[i].Timestamp); ok {
			lines[i].Timestamp = formatLogTimestamp(t)
		}
		lines[i].Line = strings.TrimRight(lines[i].Line, "\r\n")
	}
	return lines
}

func parseLogTimestamp(value string) (time.Time, bool) {
	if value == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return t, true
	}
	if ns, err := strconv.ParseInt(value, 10, 64); err == nil {
		return time.Unix(0, ns), true
	}
	return time.Time{}, false
}

func formatLogTimestamp(t time.Time) string {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.FixedZone("CST", 8*60*60)
	}
	return t.In(loc).Format("2006-01-02T15:04:05-07:00")
}

func (a *API) podLogLines(ctx context.Context, namespace string, selector map[string]string, tail int, skipTektonPods bool) ([]observability.LogLine, error) {
	if len(selector) == 0 {
		return nil, nil
	}
	var pods corev1.PodList
	if err := a.Client.List(ctx, &pods, client.InNamespace(namespace), client.MatchingLabels(selector)); err != nil {
		return nil, err
	}
	if len(pods.Items) == 0 {
		return nil, nil
	}
	sort.Slice(pods.Items, func(i, j int) bool {
		return pods.Items[i].CreationTimestamp.After(pods.Items[j].CreationTimestamp.Time)
	})

	cfg, err := rest.InClusterConfig()
	if err != nil {
		return nil, err
	}
	kc, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	remaining := int64(tail)
	if remaining <= 0 {
		remaining = 100
	}
	out := make([]observability.LogLine, 0)
	for i := range pods.Items {
		if remaining <= 0 {
			break
		}
		pod := pods.Items[i]
		if _, isTektonPod := pod.Labels["tekton.dev/pipelineRun"]; skipTektonPods && isTektonPod {
			continue
		}
		raw, err := kc.CoreV1().Pods(namespace).GetLogs(pod.Name, &corev1.PodLogOptions{
			TailLines:  &remaining,
			Timestamps: true,
		}).DoRaw(ctx)
		if err != nil || len(raw) == 0 {
			continue
		}
		lines := parseKubernetesLogLines(string(raw))
		if int64(len(lines)) > remaining {
			lines = lines[len(lines)-int(remaining):]
		}
		out = append(out, lines...)
		remaining -= int64(len(lines))
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Timestamp < out[j].Timestamp
	})
	return out, nil
}

func parseKubernetesLogLines(raw string) []observability.LogLine {
	scanner := bufio.NewScanner(strings.NewReader(raw))
	out := make([]observability.LogLine, 0)
	for scanner.Scan() {
		line := scanner.Text()
		ts, msg := splitKubernetesLogLine(line)
		out = append(out, observability.LogLine{Timestamp: ts, Line: msg})
	}
	return out
}

func splitKubernetesLogLine(line string) (string, string) {
	idx := strings.IndexByte(line, ' ')
	if idx <= 0 {
		return "", line
	}
	ts := line[:idx]
	if _, err := time.Parse(time.RFC3339Nano, ts); err != nil {
		return "", line
	}
	return ts, line[idx+1:]
}

func (a *API) applicationBuildForLogs(ctx context.Context, ns, appName, buildName string) *sapv1alpha1.Build {
	if strings.TrimSpace(buildName) != "" {
		var b sapv1alpha1.Build
		if err := a.Client.Get(ctx, client.ObjectKey{Namespace: ns, Name: strings.TrimSpace(buildName)}, &b); err != nil {
			return nil
		}
		if b.Spec.Application == appName {
			return &b
		}
		return nil
	}
	var list sapv1alpha1.BuildList
	if err := a.Client.List(ctx, &list, client.InNamespace(ns)); err != nil {
		return nil
	}
	var latest *sapv1alpha1.Build
	for i := range list.Items {
		b := &list.Items[i]
		if b.Spec.Application != appName {
			continue
		}
		if latest == nil || buildNewer(b, latest) {
			latest = b
		}
	}
	return latest
}

func buildNewer(a, b *sapv1alpha1.Build) bool {
	if a.CreationTimestamp.After(b.CreationTimestamp.Time) {
		return true
	}
	if b.CreationTimestamp.After(a.CreationTimestamp.Time) {
		return false
	}
	return a.Name > b.Name
}
