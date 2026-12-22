package repoid

import "testing"

// The identity is the primary key of a per-repository credential and what the
// daemon's repository allowlist matches on, so these cases pin the spellings
// that have to collapse into one row and the ones that must stay apart. The
// frontend mirror in packages/views/settings/components/repositories-section.tsx
// has its own table for the same rules; the two must not drift.
func TestIdentityCollapsesSpellingsOfOneRepository(t *testing.T) {
	cases := []struct {
		name string
		urls []string
		want string
	}{
		{
			name: "http and https of one repository",
			urls: []string{
				"https://git.example.com/acme/api.git",
				"http://git.example.com/acme/api.git",
			},
			want: "git.example.com/acme/api",
		},
		{
			name: "ssh url and scp shorthand",
			urls: []string{
				"ssh://git@git.example.com/acme/api.git",
				"git@git.example.com:acme/api.git",
			},
			want: "git.example.com/acme/api",
		},
		{
			name: "trailing slash, uppercase scheme and host, mixed-case path kept",
			urls: []string{
				"HTTPS://Git.Example.com/Acme/API/",
				"https://git.example.com/Acme/API",
			},
			want: "git.example.com/Acme/API",
		},
		{
			name: "the scheme's default port",
			urls: []string{
				"https://git.example.com:443/acme/api",
				"ssh://git@git.example.com:22/acme/api",
			},
			want: "git.example.com/acme/api",
		},
		{
			name: "surrounding whitespace",
			urls: []string{
				"  https://git.example.com/acme/api.git  ",
				"https://git.example.com/acme/api",
			},
			want: "git.example.com/acme/api",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, rawURL := range tc.urls {
				if got := Identity(rawURL); got != tc.want {
					t.Errorf("Identity(%q) = %q, want %q", rawURL, got, tc.want)
				}
			}
		})
	}
}

func TestIdentityKeepsDifferentRepositoriesApart(t *testing.T) {
	cases := []struct {
		name string
		a    string
		b    string
	}{
		{
			name: "a port that is not the scheme default can name another server",
			a:    "https://git.example.com:8443/acme/api.git",
			b:    "https://git.example.com:9443/acme/api.git",
		},
		{
			name: "one host's default port is another scheme's explicit port",
			a:    "http://git.example.com:443/acme/api",
			b:    "https://git.example.com/acme/api",
		},
		{
			name: "path casing is preserved, so two paths stay two repositories",
			a:    "https://git.example.com/Acme/API",
			b:    "https://git.example.com/acme/api",
		},
		{
			name: "a deeper path is a different repository",
			a:    "https://git.example.com/acme/api",
			b:    "https://git.example.com/acme/api/v2",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if Identity(tc.a) == Identity(tc.b) {
				t.Errorf("Identity(%q) and Identity(%q) must differ, both are %q", tc.a, tc.b, Identity(tc.a))
			}
		})
	}
}

func TestHTTPOrigin(t *testing.T) {
	cases := []struct {
		name string
		url  string
		want string
	}{
		{"https", "https://git.example.com/acme/api.git", "https://git.example.com"},
		{"http", "http://git.example.com/acme/api", "http://git.example.com"},
		{"uppercase scheme and host", "HTTPS://Git.Example.com/acme/api", "https://git.example.com"},
		{"an explicit port names another server", "https://git.example.com:8443/acme/api", "https://git.example.com:8443"},
		{"surrounding whitespace", "  https://git.example.com/acme/api  ", "https://git.example.com"},
		{"ssh carries no http authentication", "ssh://git@git.example.com/acme/api.git", ""},
		{"scp shorthand carries none either", "git@git.example.com:acme/api.git", ""},
		{"a local path carries none either", "/srv/git/acme/api.git", ""},
		{"a host with no path", "https://git.example.com", "https://git.example.com"},
		{"not a url", "https://%zz/acme/api", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := HTTPOrigin(tc.url)
			if tc.want == "" {
				if ok {
					t.Errorf("HTTPOrigin(%q) = %q, want no origin", tc.url, got)
				}
				return
			}
			if !ok || got != tc.want {
				t.Errorf("HTTPOrigin(%q) = %q, %t; want %q, true", tc.url, got, ok, tc.want)
			}
		})
	}
}

func TestIdentityRefusesWhatNamesNoRepository(t *testing.T) {
	cases := []struct {
		name string
		url  string
	}{
		{"empty", ""},
		{"whitespace only", "   "},
		{"a host with no path", "https://git.example.com"},
		{"a host with a bare slash", "https://git.example.com/"},
		{"a path that is only the suffix", "https://git.example.com/.git"},
		{"no host at all", "acme/api.git"},
		{"not a url", "https://%zz/acme/api"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Identity(tc.url); got != "" {
				t.Errorf("Identity(%q) = %q, want an empty identity", tc.url, got)
			}
		})
	}
}
