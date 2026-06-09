package gitops

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/transport"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/go-git/go-git/v5/plumbing/transport/ssh"
)

// Config for deploy repository GitOps (model A).
type Config struct {
	Enabled      bool
	RepoURL      string
	Branch       string
	WorkDir      string
	LocalPath    string // if set, use existing clone (dev); skips clone/push when PushDisabled
	Username     string
	Password     string
	SSHKeyPath   string
	AuthorName   string
	AuthorEmail  string
	PushDisabled bool
}

// Client writes rendered manifests to the deploy repo and commits (optionally pushes).
type Client struct {
	cfg  Config
	repo *git.Repository
}

// NewClient builds a GitOps client from environment variables.
func NewClient() (*Client, error) {
	cfg := ConfigFromEnv()
	if !cfg.Enabled {
		return &Client{cfg: cfg}, nil
	}
	c := &Client{cfg: cfg}
	if err := c.openOrClone(); err != nil {
		return nil, err
	}
	return c, nil
}

// ConfigFromEnv reads SAP GitOps settings.
func ConfigFromEnv() Config {
	enabled := os.Getenv("SAP_GITOPS_ENABLED") == "true" || os.Getenv("SAP_GITOPS_ENABLED") == "1"
	local := os.Getenv("SAP_DEPLOY_LOCAL_PATH")
	if local == "" {
		local = os.Getenv("SAP_DEPLOY_REPO_PATH")
	}
	return Config{
		Enabled:      enabled,
		RepoURL:      envOr("SAP_DEPLOY_REPO_URL", "http://gitlab.candide.local/sap/deploy.git"),
		Branch:       envOr("SAP_DEPLOY_REPO_BRANCH", "main"),
		WorkDir:      envOr("SAP_DEPLOY_WORK_DIR", "/tmp/sap-deploy"),
		LocalPath:    local,
		Username:     envOr("SAP_GITOPS_USERNAME", "oauth2"),
		Password:     os.Getenv("SAP_GITOPS_PASSWORD"),
		SSHKeyPath:   os.Getenv("SAP_GITOPS_SSH_KEY"),
		AuthorName:   envOr("SAP_GITOPS_AUTHOR_NAME", "sap-controller-manager"),
		AuthorEmail:  envOr("SAP_GITOPS_AUTHOR_EMAIL", "sap@candide.local"),
		PushDisabled: os.Getenv("SAP_GITOPS_PUSH_DISABLED") == "true",
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// Enabled reports whether GitOps writes are active.
func (c *Client) Enabled() bool {
	return c != nil && c.cfg.Enabled && c.repo != nil
}

func (c *Client) openOrClone() error {
	root := c.cfg.WorkDir
	if c.cfg.LocalPath != "" {
		root = c.cfg.LocalPath
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}

	if _, err := git.PlainOpen(root); err == nil {
		repo, err := git.PlainOpen(root)
		if err != nil {
			return err
		}
		c.repo = repo
		if c.cfg.LocalPath == "" {
			return c.pull()
		}
		return nil
	}

	if c.cfg.LocalPath != "" {
		return fmt.Errorf("local deploy path %s is not a git repository", root)
	}

	auth, err := c.auth()
	if err != nil {
		return err
	}
	repo, err := git.PlainClone(root, false, &git.CloneOptions{
		URL:           c.cfg.RepoURL,
		ReferenceName: plumbing.NewBranchReferenceName(c.cfg.Branch),
		SingleBranch:  true,
		Auth:          auth,
	})
	if err != nil {
		return fmt.Errorf("clone %s: %w", c.cfg.RepoURL, err)
	}
	c.repo = repo
	return nil
}

func (c *Client) pull() error {
	w, err := c.repo.Worktree()
	if err != nil {
		return err
	}
	auth, err := c.auth()
	if err != nil {
		return err
	}
	err = w.Pull(&git.PullOptions{
		RemoteName:    "origin",
		Auth:          auth,
		ReferenceName: plumbing.NewBranchReferenceName(c.cfg.Branch),
		SingleBranch:  true,
	})
	if err == nil || err == git.NoErrAlreadyUpToDate {
		return nil
	}
	// Controller pod clone can diverge from origin; reset to remote before write/push.
	if err == git.ErrNonFastForwardUpdate || isNonFastForward(err) {
		return c.resetWorktreeToOrigin()
	}
	return err
}

func isNonFastForward(err error) bool {
	return err != nil && strings.Contains(err.Error(), "non-fast-forward")
}

// resetWorktreeToOrigin hard-resets the worktree to origin/<branch> after fetch.
func (c *Client) resetWorktreeToOrigin() error {
	auth, err := c.auth()
	if err != nil {
		return err
	}
	if err := c.repo.Fetch(&git.FetchOptions{RemoteName: "origin", Auth: auth}); err != nil && err != git.NoErrAlreadyUpToDate {
		return err
	}
	refName := plumbing.NewRemoteReferenceName("origin", c.cfg.Branch)
	ref, err := c.repo.Reference(refName, true)
	if err != nil {
		return fmt.Errorf("origin/%s: %w", c.cfg.Branch, err)
	}
	w, err := c.repo.Worktree()
	if err != nil {
		return err
	}
	return w.Reset(&git.ResetOptions{Mode: git.HardReset, Commit: ref.Hash()})
}

func (c *Client) auth() (transport.AuthMethod, error) {
	if c.cfg.SSHKeyPath != "" {
		return ssh.NewPublicKeysFromFile("git", c.cfg.SSHKeyPath, "")
	}
	if c.cfg.Password != "" {
		return &githttp.BasicAuth{Username: c.cfg.Username, Password: c.cfg.Password}, nil
	}
	return nil, nil
}

func (c *Client) rootDir() string {
	if c.cfg.LocalPath != "" {
		return c.cfg.LocalPath
	}
	return c.cfg.WorkDir
}

// WriteApplicationManifest writes knative.yaml and ensures kustomization.yaml exists.
func (c *Client) WriteApplicationManifest(ctx context.Context, project, app, namespace string, content []byte) (changed bool, err error) {
	if !c.Enabled() {
		return false, fmt.Errorf("gitops client not enabled")
	}
	_ = ctx
	if c.cfg.LocalPath == "" {
		if err := c.pull(); err != nil {
			return false, err
		}
	}
	manifestPath, kustomizePath, dirPath := ApplicationPaths(project, app)
	fullDir := filepath.Join(c.rootDir(), dirPath)
	if err := os.MkdirAll(fullDir, 0o755); err != nil {
		return false, err
	}

	manifestFile := filepath.Join(c.rootDir(), manifestPath)
	normalized := NormalizeYAML(content)
	old, readErr := os.ReadFile(manifestFile)
	if readErr == nil && NormalizeYAML(old) == normalized {
		// Still ensure kustomization exists.
		_ = c.ensureKustomization(kustomizePath, namespace)
		return false, nil
	}
	if err := os.WriteFile(manifestFile, []byte(normalized), 0o644); err != nil {
		return false, err
	}
	if err := c.ensureKustomization(kustomizePath, namespace); err != nil {
		return false, err
	}
	return true, nil
}

func (c *Client) ensureKustomization(kustomizePath, namespace string) error {
	return c.ensureKustomizationResource(kustomizePath, namespace, "knative.yaml")
}

func (c *Client) ensureKustomizationResource(kustomizePath, namespace, resource string) error {
	full := filepath.Join(c.rootDir(), kustomizePath)
	if b, err := os.ReadFile(full); err == nil {
		content := string(b)
		if strings.Contains(content, "- "+resource) {
			return nil
		}
		if !strings.Contains(content, "resources:") {
			content = strings.TrimRight(content, "\n") + "\nresources:\n"
		}
		content = strings.TrimRight(content, "\n") + "\n  - " + resource + "\n"
		return os.WriteFile(full, []byte(content), 0o644)
	}
	if resource == "knative.yaml" {
		return os.WriteFile(full, DefaultKustomizationYAML(namespace), 0o644)
	}
	return os.WriteFile(full, DefaultKustomizationWithResourcesYAML(namespace, []string{resource}), 0o644)
}

// WriteScheduleManifest writes a rendered cronjob manifest and updates kustomization.
func (c *Client) WriteScheduleManifest(ctx context.Context, project, applicationRef, schedule, namespace string, content []byte) (changed bool, manifestPath string, err error) {
	if !c.Enabled() {
		return false, "", fmt.Errorf("gitops client not enabled")
	}
	_ = ctx
	if c.cfg.LocalPath == "" {
		if err := c.pull(); err != nil {
			return false, "", err
		}
	}
	manifestPath, kustomizePath, dirPath, resourcePath := SchedulePaths(project, applicationRef, schedule)
	fullDir := filepath.Dir(filepath.Join(c.rootDir(), manifestPath))
	if err := os.MkdirAll(fullDir, 0o755); err != nil {
		return false, "", err
	}
	if applicationRef == "" {
		if err := os.MkdirAll(filepath.Join(c.rootDir(), dirPath), 0o755); err != nil {
			return false, "", err
		}
	}
	manifestFile := filepath.Join(c.rootDir(), manifestPath)
	normalized := NormalizeYAML(content)
	old, readErr := os.ReadFile(manifestFile)
	if readErr == nil && NormalizeYAML(old) == normalized {
		if err := c.ensureKustomizationResource(kustomizePath, namespace, resourcePath); err != nil {
			return false, "", err
		}
		return true, manifestPath, nil
	}
	if err := os.WriteFile(manifestFile, []byte(normalized), 0o644); err != nil {
		return false, "", err
	}
	if err := c.ensureKustomizationResource(kustomizePath, namespace, resourcePath); err != nil {
		return false, "", err
	}
	return true, manifestPath, nil
}

// CommitAndPush commits changes under relPaths and pushes to origin (unless PushDisabled).
func (c *Client) CommitAndPush(ctx context.Context, message string, relPaths ...string) (string, error) {
	if !c.Enabled() {
		return "", fmt.Errorf("gitops client not enabled")
	}
	_ = ctx
	w, err := c.repo.Worktree()
	if err != nil {
		return "", err
	}
	status, err := w.Status()
	if err != nil {
		return "", err
	}
	if status.IsClean() {
		return "", nil
	}

	for _, p := range relPaths {
		if _, err := w.Add(p); err != nil {
			return "", fmt.Errorf("git add %s: %w", p, err)
		}
	}
	// Also add kustomization if new.
	for _, p := range relPaths {
		if _, err := w.Add(filepath.Join(filepath.Dir(p), "kustomization.yaml")); err != nil {
			return "", err
		}
	}

	hash, err := w.Commit(message, &git.CommitOptions{
		Author: &object.Signature{
			Name:  c.cfg.AuthorName,
			Email: c.cfg.AuthorEmail,
			When:  time.Now(),
		},
	})
	if err != nil {
		return "", err
	}
	commitHash := hash.String()
	if c.cfg.PushDisabled {
		return commitHash, nil
	}
	auth, err := c.auth()
	if err != nil {
		return commitHash, err
	}
	if err := c.repo.Push(&git.PushOptions{RemoteName: "origin", Auth: auth}); err != nil {
		return commitHash, fmt.Errorf("git push: %w", err)
	}
	return commitHash, nil
}

// RemoveApplication deletes app manifest dir from deploy repo and commits (CR deleted).
func (c *Client) RemoveApplication(ctx context.Context, project, app string, generation int64) (string, error) {
	if !c.Enabled() {
		return "", nil
	}
	_ = ctx
	manifestPath, _, dirPath := ApplicationPaths(project, app)
	fullDir := filepath.Join(c.rootDir(), dirPath)
	if err := os.RemoveAll(fullDir); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	w, err := c.repo.Worktree()
	if err != nil {
		return "", err
	}
	if _, err := w.Remove(dirPath); err != nil {
		// Dir may already be gone from disk; still commit if index has other changes.
		st, stErr := w.Status()
		if stErr != nil || st.IsClean() {
			return "", nil
		}
	}
	msg := fmt.Sprintf("sap: remove application/%s/%s generation=%d", project, app, generation)
	return c.CommitAndPush(ctx, msg, manifestPath, dirPath)
}

// SyncApplication writes manifest and commits when content changes.
func (c *Client) SyncApplication(ctx context.Context, project, app, namespace, uid string, generation int64, manifest []byte) (commit string, err error) {
	if !c.Enabled() {
		return "", nil
	}
	changed, err := c.WriteApplicationManifest(ctx, project, app, namespace, manifest)
	if err != nil {
		return "", err
	}
	if !changed {
		return "", nil
	}
	manifestPath, _, _ := ApplicationPaths(project, app)
	msg := CommitMessage(project, app, generation)
	return c.CommitAndPush(ctx, msg, manifestPath)
}

// SyncSchedule writes a rendered CronJob manifest and commits when content changes.
func (c *Client) SyncSchedule(ctx context.Context, project, applicationRef, schedule, namespace string, generation int64, manifest []byte) (commit string, err error) {
	if !c.Enabled() {
		return "", nil
	}
	changed, manifestPath, err := c.WriteScheduleManifest(ctx, project, applicationRef, schedule, namespace, manifest)
	if err != nil {
		return "", err
	}
	if !changed {
		return "", nil
	}
	msg := ScheduleCommitMessage(project, schedule, generation)
	_, kustomizePath, _, _ := SchedulePaths(project, applicationRef, schedule)
	return c.CommitAndPush(ctx, msg, manifestPath, kustomizePath)
}

// RemoveSchedule deletes a rendered schedule manifest from deploy repo.
func (c *Client) RemoveSchedule(ctx context.Context, project, applicationRef, schedule string, generation int64) (string, error) {
	if !c.Enabled() {
		return "", nil
	}
	_ = ctx
	manifestPath, _, dirPath, _ := SchedulePaths(project, applicationRef, schedule)
	if applicationRef == "" {
		if err := os.RemoveAll(filepath.Join(c.rootDir(), dirPath)); err != nil && !os.IsNotExist(err) {
			return "", err
		}
	} else {
		if err := os.Remove(filepath.Join(c.rootDir(), manifestPath)); err != nil && !os.IsNotExist(err) {
			return "", err
		}
	}
	w, err := c.repo.Worktree()
	if err != nil {
		return "", err
	}
	if _, err := w.Remove(manifestPath); err != nil {
		st, stErr := w.Status()
		if stErr != nil || st.IsClean() {
			return "", nil
		}
	}
	msg := fmt.Sprintf("sap: remove schedule/%s/%s generation=%d", project, schedule, generation)
	return c.CommitAndPush(ctx, msg, manifestPath)
}
