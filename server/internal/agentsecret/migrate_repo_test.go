package agentsecret

import (
	"slices"
	"testing"
)

// The retired workspace token authenticated the repositories of one http origin
// and nothing else, so these cases pin which identities a migration may write
// and which repositories it must leave without a credential. Writing one for a
// host the token never reached would send a GitLab token to that host on the
// next clone.
func TestMigratableIdentities(t *testing.T) {
	cases := []struct {
		name           string
		urls           []string
		wantIdentities []string
		wantLeftBehind int
	}{
		{
			name: "one origin moves every repository",
			urls: []string{
				"https://git.example.com/acme/api.git",
				"https://git.example.com/acme/web",
			},
			wantIdentities: []string{"git.example.com/acme/api", "git.example.com/acme/web"},
		},
		{
			name: "repositories on several hosts move nothing",
			urls: []string{
				"https://git.example.com/acme/api.git",
				"https://github.com/Mario306623/multica",
			},
			wantIdentities: []string{},
			wantLeftBehind: 2,
		},
		{
			name: "one host on two ports is two origins",
			urls: []string{
				"https://git.example.com:8443/acme/api",
				"https://git.example.com:9443/acme/api",
			},
			wantIdentities: []string{},
			wantLeftBehind: 2,
		},
		{
			name: "an ssh spelling of a migrated repository is one entry",
			urls: []string{
				"git@git.example.com:acme/api.git",
				"https://git.example.com/acme/api.git",
			},
			wantIdentities: []string{"git.example.com/acme/api"},
		},
		{
			name: "a repository git reaches over ssh alone keeps no credential",
			urls: []string{
				"https://git.example.com/acme/api",
				"git@git.example.com:acme/web.git",
			},
			wantIdentities: []string{"git.example.com/acme/api"},
			wantLeftBehind: 1,
		},
		{
			name:           "a workspace without an http repository moves nothing",
			urls:           []string{"git@git.example.com:acme/api.git"},
			wantIdentities: []string{},
			wantLeftBehind: 1,
		},
		{
			name:           "a workspace without repositories moves nothing",
			urls:           nil,
			wantIdentities: []string{},
		},
		{
			name: "a url that names no repository is not counted",
			urls: []string{
				"https://git.example.com",
				"https://git.example.com/acme/api",
			},
			wantIdentities: []string{"git.example.com/acme/api"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			identities, leftBehind := migratableIdentities(tc.urls)
			if !slices.Equal(identities, tc.wantIdentities) {
				t.Errorf("identities = %q, want %q", identities, tc.wantIdentities)
			}
			if leftBehind != tc.wantLeftBehind {
				t.Errorf("leftBehind = %d, want %d", leftBehind, tc.wantLeftBehind)
			}
		})
	}
}
