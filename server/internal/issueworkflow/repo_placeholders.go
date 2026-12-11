package issueworkflow

import (
	"encoding/json"
	"strings"
)

// Project-repository placeholders in workflow-authored text (MUL task: one git
// repo per project). A step's or an agent's instructions may name the
// repository to work in through these tokens instead of a hard-coded URL and
// branch pair; the server resolves them from the issue's project at the two
// points agent text is rendered — the workflow brief (BriefInput.Repo) and the
// claimed task's agent instructions. A run whose text still carries a
// placeholder the project cannot resolve is never dispatched (the dispatch
// predicate declines it with a visible notice), so an agent never starts work
// against an unresolved {{repo_url}}.
const (
	PlaceholderRepoURL    = "{{repo_url}}"
	PlaceholderWorkBranch = "{{work_branch}}"
	PlaceholderBaseBranch = "{{base_branch}}"
)

// repoPlaceholderTokens is the exhaustive token set; keep it in sync with the
// constants above (the order only affects notice wording).
var repoPlaceholderTokens = []string{PlaceholderRepoURL, PlaceholderWorkBranch, PlaceholderBaseBranch}

// ProjectRepo is the project's single attached git repository: the clone URL
// plus the two branches the pipeline works between — the branch agents commit
// on and the branch merge requests target.
type ProjectRepo struct {
	URL        string
	WorkBranch string
	BaseBranch string
}

// RepoFromResourceRef parses a project_resource row into a ProjectRepo. Only
// github_repo resources carry a repository; the boolean reports whether the row
// parsed into a usable URL.
func RepoFromResourceRef(resourceType string, ref json.RawMessage) (*ProjectRepo, bool) {
	if resourceType != "github_repo" || len(ref) == 0 {
		return nil, false
	}
	var payload struct {
		URL        string `json:"url"`
		WorkBranch string `json:"work_branch"`
		BaseBranch string `json:"base_branch"`
	}
	if err := json.Unmarshal(ref, &payload); err != nil || strings.TrimSpace(payload.URL) == "" {
		return nil, false
	}
	return &ProjectRepo{
		URL:        strings.TrimSpace(payload.URL),
		WorkBranch: strings.TrimSpace(payload.WorkBranch),
		BaseBranch: strings.TrimSpace(payload.BaseBranch),
	}, true
}

// HasRepoPlaceholders reports whether any of the texts names the project repo.
func HasRepoPlaceholders(texts ...string) bool {
	for _, text := range texts {
		for _, token := range repoPlaceholderTokens {
			if strings.Contains(text, token) {
				return true
			}
		}
	}
	return false
}

// UnresolvedRepoPlaceholders lists the tokens the repo cannot answer — the
// token appears in some text and the project's repository row carries no value
// for it (a nil repo resolves nothing). Empty means every placeholder in the
// texts is resolvable.
func UnresolvedRepoPlaceholders(texts []string, repo *ProjectRepo) []string {
	var out []string
	for _, token := range repoPlaceholderTokens {
		present := false
		for _, text := range texts {
			if strings.Contains(text, token) {
				present = true
				break
			}
		}
		if !present {
			continue
		}
		if repo == nil || repo.valueFor(token) == "" {
			out = append(out, token)
		}
	}
	return out
}

func (r *ProjectRepo) valueFor(token string) string {
	if r == nil {
		return ""
	}
	switch token {
	case PlaceholderRepoURL:
		return r.URL
	case PlaceholderWorkBranch:
		return r.WorkBranch
	case PlaceholderBaseBranch:
		return r.BaseBranch
	}
	return ""
}

// ResolveRepoPlaceholders substitutes the project repo into authored text.
// Placeholders the repo cannot answer are left verbatim — the dispatch gate is
// what keeps such a run from ever starting, so the renderer never invents a
// value.
func ResolveRepoPlaceholders(text string, repo *ProjectRepo) string {
	if text == "" || !strings.Contains(text, "{{") {
		return text
	}
	for _, token := range repoPlaceholderTokens {
		if value := repo.valueFor(token); value != "" && strings.Contains(text, token) {
			text = strings.ReplaceAll(text, token, value)
		}
	}
	return text
}
