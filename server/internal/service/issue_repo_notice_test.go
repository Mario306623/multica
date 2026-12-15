package service

import (
	"strings"
	"testing"

	"github.com/multica-ai/multica/server/internal/issueworkflow"
)

// supportedNoticeLocales mirrors handler.auth's supportedLanguages: the
// refusal is the only place a missing run is explained, so it must answer in
// every language a profile may carry.
var supportedNoticeLocales = []string{"en", "zh-Hans", "zh-Hant", "ko", "ja", "fr", "es", "ru", "pt-BR"}

func TestProjectRepoMissingNoticeNamesTheMissingFields(t *testing.T) {
	gap := &RepoPlaceholderGap{
		HasRepo: true,
		Missing: []string{issueworkflow.PlaceholderWorkBranch, issueworkflow.PlaceholderBaseBranch},
	}
	for _, locale := range supportedNoticeLocales {
		notice := ProjectRepoMissingNotice(gap, locale, "")
		copy := repoNoticeCopyFor(locale)
		for _, want := range []string{
			issueworkflow.PlaceholderWorkBranch,
			issueworkflow.PlaceholderBaseBranch,
			copy.workBranch,
			copy.baseBranch,
		} {
			if !strings.Contains(notice, want) {
				t.Fatalf("%s notice lacks %q:\n%s", locale, want, notice)
			}
		}
	}
}

func TestProjectRepoMissingNoticeWithoutRepositoryNamesEveryToken(t *testing.T) {
	gap := &RepoPlaceholderGap{Missing: []string{issueworkflow.PlaceholderRepoURL}}
	for _, locale := range supportedNoticeLocales {
		notice := ProjectRepoMissingNotice(gap, locale, "")
		for _, token := range []string{
			issueworkflow.PlaceholderRepoURL,
			issueworkflow.PlaceholderWorkBranch,
			issueworkflow.PlaceholderBaseBranch,
		} {
			if !strings.Contains(notice, token) {
				t.Fatalf("%s no-repo notice lacks %q:\n%s", locale, token, notice)
			}
		}
	}
}

// A gap template is rendered with exactly three arguments; a stray verb would
// print `%!s(MISSING)` into the notice a reader sees.
func TestRepoNoticeGapTemplatesTakeThreeVerbs(t *testing.T) {
	for locale, copy := range repoNoticeCopies {
		if n := strings.Count(copy.gap, "%s"); n != 3 {
			t.Fatalf("%s gap template has %d %%s verbs, want 3", locale, n)
		}
		for name, text := range map[string]string{
			"noRepo": copy.noRepo, "gap": copy.gap,
			"listMissing": copy.listMissing, "listFix": copy.listFix,
			"repoURL": copy.repoURL, "workBranch": copy.workBranch, "baseBranch": copy.baseBranch,
			"link": copy.link,
		} {
			if strings.Contains(text, "%") && name != "gap" {
				t.Fatalf("%s %s carries a format verb: %q", locale, name, text)
			}
		}
	}
}

// The refusal names a panel the reader has to find; the shortcut is what makes
// it actionable. Both gap shapes get it — attaching a repository and filling in
// a branch are edited in the same place — and an issue with no project gets
// neither, because there is no panel to open.
func TestProjectRepoMissingNoticeLinksToTheProjectResources(t *testing.T) {
	const projectID = "0f1c8a2e-4b7d-4c3a-9f5e-6d2b8a1c0e94"
	gaps := map[string]*RepoPlaceholderGap{
		"branch": {
			HasRepo: true,
			Missing: []string{issueworkflow.PlaceholderWorkBranch, issueworkflow.PlaceholderBaseBranch},
		},
		"no repo": {Missing: []string{issueworkflow.PlaceholderRepoURL}},
	}
	for _, locale := range supportedNoticeLocales {
		copy := repoNoticeCopyFor(locale)
		for name, gap := range gaps {
			notice := ProjectRepoMissingNotice(gap, locale, projectID)
			link := "[" + copy.link + "](/projects/" + projectID + ")"
			if !strings.Contains(notice, link) {
				t.Fatalf("%s %s notice lacks the shortcut %q:\n%s", locale, name, link, notice)
			}
			if plain := ProjectRepoMissingNotice(gap, locale, ""); strings.Contains(plain, "/projects/") {
				t.Fatalf("%s %s notice links a project it was not given:\n%s", locale, name, plain)
			}
		}
	}
}

func TestRepoNoticeCopyForResolvesLocales(t *testing.T) {
	cases := []struct{ locale, want string }{
		{"", "en"},
		{"   ", "en"},
		{"en", "en"},
		{"en-US", "en"},
		{"zh-Hans", "zh-Hans"},
		{"zh", "zh-Hans"},
		{"zh-CN", "zh-Hans"},
		{"zh-Hant", "zh-Hant"},
		{"zh-TW", "zh-Hant"},
		{"zh-Hant-TW", "zh-Hant"},
		{"pt-BR", "pt"},
		{"pt", "pt"},
		{"ko", "ko"},
		{"de", "en"},
		{"xx-YY", "en"},
	}
	for _, c := range cases {
		if got := repoNoticeCopyFor(c.locale); got != repoNoticeCopies[c.want] {
			t.Fatalf("repoNoticeCopyFor(%q) = %+v, want the %s copy", c.locale, got, c.want)
		}
	}
}
