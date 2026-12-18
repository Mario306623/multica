package service

import (
	"strings"

	"github.com/multica-ai/multica/server/internal/issueworkflow"
)

// repoNoticeCopy is one locale's text for the refusal left on an issue when a
// prospective run's instructions name a repository or branch the project
// cannot resolve. The field names mirror the labels the project's Resources
// panel renders (work_branch_label / base_branch_label), so the reader can
// find the exact input the notice asks them to fill in.
//
// gap is a format string with three verbs, in order: the placeholder tokens
// the instructions name, the resource fields the repository is missing, and
// those same fields again in the fix sentence.
//
// link labels the shortcut to the project's Resources panel, where the fields
// above are filled in. It is rendered as a Markdown link appended to the
// notice, never formatted.
type repoNoticeCopy struct {
	noRepo string
	gap    string
	// listMissing / listFix join the resource field names.
	listMissing string
	listFix     string
	repoURL     string
	workBranch  string
	baseBranch  string
	link        string
}

func (c repoNoticeCopy) field(token string) string {
	switch token {
	case issueworkflow.PlaceholderRepoURL:
		return c.repoURL
	case issueworkflow.PlaceholderWorkBranch:
		return c.workBranch
	case issueworkflow.PlaceholderBaseBranch:
		return c.baseBranch
	}
	return token
}

// noticeLocaleKey resolves a stored or browser-shaped locale to the key the
// notice copy maps use. Every Chinese tag reads the Simplified copy; unset,
// unknown and unsupported values resolve to "en", the product default.
func noticeLocaleKey(locale string) string {
	language, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(locale)), "-")
	if language == "zh" {
		return "zh-Hans"
	}
	return "en"
}

// repoNoticeCopyFor resolves a locale to the copy that serves it, falling back
// to English for a language no copy covers.
func repoNoticeCopyFor(locale string) repoNoticeCopy {
	if copy, ok := repoNoticeCopies[noticeLocaleKey(locale)]; ok {
		return copy
	}
	return repoNoticeCopies["en"]
}

// repoNoticeCopies covers every locale `supportedLanguages` accepts in
// handler/auth.go. Keep the two in step when a locale is added.
var repoNoticeCopies = map[string]repoNoticeCopy{
	"en": {
		noRepo:      "No run started: the step's or the agent's instructions reference the project's Git repository (`{{repo_url}}` / `{{work_branch}}` / `{{base_branch}}`), but this issue's project has no Git repository attached. Attach one under the project's Resources, then start the step again.",
		gap:         "No run started: the step's or the agent's instructions reference %s, but the Git repository attached to this issue's project has no %s set. Set %s on that repository under the project's Resources, then start the step again.",
		listMissing: " or ",
		listFix:     " and ",
		repoURL:     "repository URL",
		workBranch:  "work branch",
		baseBranch:  "base branch",
		link:        "Open the project's Resources",
	},
	"zh-Hans": {
		noRepo:      "未启动运行：步骤或智能体的指令引用了项目的 Git 仓库（`{{repo_url}}` / `{{work_branch}}` / `{{base_branch}}`），但该任务所属项目尚未挂载 Git 仓库。请在项目的\"资源\"中添加一个，然后重新开始该步骤。",
		gap:         "未启动运行：步骤或智能体的指令引用了 %s，但该任务所属项目挂载的 Git 仓库尚未设置%s。请在项目的\"资源\"中为该仓库补上%s，然后重新开始该步骤。",
		listMissing: "、",
		listFix:     "、",
		repoURL:     "仓库 URL",
		workBranch:  "工作分支",
		baseBranch:  "目标分支",
		link:        "去设置",
	},
}
