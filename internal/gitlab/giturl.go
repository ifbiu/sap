package gitlab

import (
	"net"
	"net/url"
	"strings"
)

// NormalizeGitURL aligns clone URLs with SAP_GITLAB_URL scheme/host.
// GitLab may return https:// in http_url_to_repo when TLS is off; Tekton must clone via HTTP.
func NormalizeGitURL(gitURL string, cfg Config) string {
	u := strings.TrimSpace(gitURL)
	if u == "" {
		return u
	}
	base := strings.TrimRight(cfg.BaseURL, "/")
	if base == "" {
		base = "http://gitlab.candide.local"
	}
	baseParsed, err := url.Parse(base)
	if err != nil || baseParsed.Host == "" {
		return u
	}
	wantScheme := baseParsed.Scheme
	if wantScheme == "" {
		wantScheme = "http"
	}

	parsed, err := url.Parse(u)
	if err != nil || parsed.Host == "" {
		if wantScheme == "http" && strings.HasPrefix(u, "https://"+baseParsed.Host) {
			return "http://" + strings.TrimPrefix(u, "https://")
		}
		return u
	}
	if !hostsEqual(parsed.Host, baseParsed.Host) {
		return u
	}
	if parsed.Scheme == wantScheme {
		return u
	}
	parsed.Scheme = wantScheme
	return parsed.String()
}

func hostsEqual(a, b string) bool {
	return strings.EqualFold(stripPort(a), stripPort(b))
}

func stripPort(host string) string {
	h, _, err := net.SplitHostPort(host)
	if err == nil {
		return h
	}
	return host
}
