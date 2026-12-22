package service

import (
	"strings"
	"testing"
)

func TestWorkspaceCredentialMissingNoticeNamesTheKeys(t *testing.T) {
	gap := &CredentialGap{Missing: []string{"GITLAB_TOKEN", "GITLAB_API_URL"}}
	for _, locale := range supportedNoticeLocales {
		notice := WorkspaceCredentialMissingNotice(gap, locale)
		for _, want := range []string{"`GITLAB_TOKEN`", "`GITLAB_API_URL`"} {
			if !strings.Contains(notice, want) {
				t.Fatalf("%s notice lacks %q:\n%s", locale, want, notice)
			}
		}
	}
}

// The refusal names a page the reader has to find; the shortcut is what makes it
// actionable. It is site-relative and slug-less, exactly like the project-repo
// notice's, so the clients' link handler supplies the current workspace.
func TestWorkspaceCredentialMissingNoticeLinksToTheCredentials(t *testing.T) {
	gap := &CredentialGap{Missing: []string{"JENKINS_TOKEN"}}
	for _, locale := range supportedNoticeLocales {
		copy := credentialNoticeCopyFor(locale)
		link := "[" + copy.link + "](/settings?tab=credentials)"
		notice := WorkspaceCredentialMissingNotice(gap, locale)
		if !strings.Contains(notice, link) {
			t.Fatalf("%s notice lacks the shortcut %q:\n%s", locale, link, notice)
		}
	}
}

// A key the workspace store no longer answers for is explained where it moved:
// pointing at the credentials page would send the reader somewhere that cannot
// fix the refusal.
func TestWorkspaceCredentialMissingNoticePointsRetiredKeyAtRepositories(t *testing.T) {
	gap := &CredentialGap{Missing: []string{"GITLAB_TOKEN"}}
	for _, locale := range supportedNoticeLocales {
		copy := credentialNoticeCopyFor(locale)
		link := "[" + copy.retiredLink + "](/settings?tab=repositories)"
		notice := WorkspaceCredentialMissingNotice(gap, locale)
		if !strings.Contains(notice, link) {
			t.Fatalf("%s notice lacks the repository shortcut %q:\n%s", locale, link, notice)
		}
		if strings.Contains(notice, "](/settings?tab=credentials)") {
			t.Fatalf("%s notice still points at the workspace credentials:\n%s", locale, notice)
		}
	}
}

// A gap naming both kinds keeps each key with the shortcut that fixes it.
func TestWorkspaceCredentialMissingNoticeSplitsRetiredFromStoredKeys(t *testing.T) {
	gap := &CredentialGap{Missing: []string{"GITLAB_TOKEN", "JENKINS_TOKEN"}}
	for _, locale := range supportedNoticeLocales {
		notice := WorkspaceCredentialMissingNotice(gap, locale)
		for _, want := range []string{
			"](/settings?tab=credentials)",
			"](/settings?tab=repositories)",
			"`GITLAB_TOKEN`",
			"`JENKINS_TOKEN`",
		} {
			if !strings.Contains(notice, want) {
				t.Fatalf("%s notice lacks %q:\n%s", locale, want, notice)
			}
		}
	}
}

// A missing template is rendered with exactly one argument; a stray verb would
// print `%!s(MISSING)` into the notice a reader sees.
func TestCredentialNoticeTemplatesTakeOneVerb(t *testing.T) {
	for locale, copy := range credentialNoticeCopies {
		if n := strings.Count(copy.missing, "%s"); n != 1 {
			t.Fatalf("%s missing template has %d %%s verbs, want 1", locale, n)
		}
		if n := strings.Count(copy.retired, "%s"); n != 1 {
			t.Fatalf("%s retired template has %d %%s verbs, want 1", locale, n)
		}
		for name, text := range map[string]string{
			"list": copy.list, "link": copy.link, "retiredLink": copy.retiredLink,
		} {
			if strings.Contains(text, "%") {
				t.Fatalf("%s %s carries a format verb: %q", locale, name, text)
			}
		}
	}
}

func TestCredentialNoticeCopyForResolvesLocales(t *testing.T) {
	cases := []struct{ locale, want string }{
		{"", "en"},
		{"en-US", "en"},
		{"zh", "zh-Hans"},
		{"zh-Hant-TW", "zh-Hans"},
		{"pt-BR", "en"},
		{"de", "en"},
	}
	for _, c := range cases {
		if got := credentialNoticeCopyFor(c.locale); got != credentialNoticeCopies[c.want] {
			t.Fatalf("credentialNoticeCopyFor(%q) = %+v, want the %s copy", c.locale, got, c.want)
		}
	}
}
