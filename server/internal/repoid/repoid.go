// Package repoid computes the protocol-agnostic identity of a repository clone
// URL.
//
// The identity is what a per-repository git credential is keyed by, and what the
// daemon's repository allowlist matches on, so the server and the daemon have to
// agree on it exactly: a mismatch would leave a stored token matching no
// checkout, or let a repository the workspace never registered through.
//
// It mirrors repositoryIdentity in
// packages/views/settings/components/repositories-section.tsx, which must not
// drift from it either.
package repoid

import (
	"net/url"
	"regexp"
	"strings"
)

// defaultGitPorts are the ports implied when a URL form omits one. A port that
// differs from the scheme default can name a different server, so it stays part
// of the identity.
var defaultGitPorts = map[string]string{
	"http": "80", "https": "443", "ssh": "22", "git": "9418",
}

var scpLikeURL = regexp.MustCompile(`^(?:[^@\s/]+@)?([^:\s/]+):(.+)$`)

// HTTPOrigin returns scheme://host for an http(s) clone URL, and false for
// anything git reaches over SSH or a local path — neither carries HTTP
// authentication. An explicit port stays in the origin, so two servers on one
// host stay apart.
//
// Both the retired workspace-wide derivation and the per-repository credential
// migration decide which repositories a token may authenticate with this, so
// the two cannot drift into writing a token for a host it never reached.
func HTTPOrigin(rawURL string) (string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Host == "" {
		return "", false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	return scheme + "://" + strings.ToLower(parsed.Host), true
}

// Identity returns the host+path identity of a clone URL, so http, ssh and
// scp-shorthand forms of the same repository compare equal. Hosts are
// case-insensitive; repository paths are not guaranteed to be, so path casing is
// preserved.
//
// An unparseable URL, or one that names no path, has no identity: the empty
// string. A caller that stores something keyed by an identity must refuse an
// empty one rather than store it.
func Identity(rawURL string) string {
	value := strings.TrimSpace(rawURL)
	if value == "" {
		return ""
	}

	host := ""
	path := ""
	if !strings.Contains(value, "://") {
		if m := scpLikeURL.FindStringSubmatch(value); m != nil {
			host = m[1]
			path = m[2]
		}
	}
	if host == "" {
		parsed, err := url.Parse(value)
		if err != nil || parsed.Hostname() == "" {
			return ""
		}
		host = parsed.Hostname()
		if port := parsed.Port(); port != "" && port != defaultGitPorts[parsed.Scheme] {
			host = host + ":" + port
		}
		path = parsed.Path
	}

	normalizedPath := strings.Trim(path, "/")
	if len(normalizedPath) >= 4 && strings.EqualFold(normalizedPath[len(normalizedPath)-4:], ".git") {
		normalizedPath = normalizedPath[:len(normalizedPath)-4]
	}
	if normalizedPath == "" {
		return ""
	}
	return strings.ToLower(host) + "/" + normalizedPath
}
