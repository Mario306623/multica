package service

// credentialNoticeCopy is one locale's text for the refusal left on an issue
// when a prospective run's instructions declare a workspace credential the
// workspace stores no value for.
//
// missing is a format string with one verb: the declared credential keys.
//
// link labels the shortcut to the workspace's credentials, where the keys above
// are stored. It is rendered as a Markdown link appended to the notice, never
// formatted.
//
// retired is the same shape for a declared key the workspace store no longer
// answers for at all, and retiredLink labels the shortcut to where that
// credential lives now.
type credentialNoticeCopy struct {
	missing string
	// list joins the declared credential keys.
	list string
	link string

	retired     string
	retiredLink string
}

func credentialNoticeCopyFor(locale string) credentialNoticeCopy {
	if copy, ok := credentialNoticeCopies[noticeLocaleKey(locale)]; ok {
		return copy
	}
	return credentialNoticeCopies["en"]
}

// credentialNoticeCopies covers every locale `supportedLanguages` accepts in
// handler/auth.go. Keep the two in step when a locale is added.
var credentialNoticeCopies = map[string]credentialNoticeCopy{
	"en": {
		missing: "No run started: the step's or the agent's instructions require the workspace credential %s, and this workspace stores no value for it. Add it under the workspace's credentials, then start the step again.",
		list:    " and ",
		link:    "Open the workspace credentials",

		retired:     "No run started: the step's or the agent's instructions require the workspace credential %s, which the workspace no longer stores. Git now authenticates each repository with the token saved for that repository, so a run that only clones, fetches or pushes needs no declaration — remove it. A run that calls the GitLab API itself needs no declaration either: it calls the GitLab proxy at $MULTICA_SERVER_URL/api/agent/gitlab with $MULTICA_TOKEN, and the server authenticates the call with that repository's token.",
		retiredLink: "Open the repository credentials",
	},
	"zh-Hans": {
		missing: "未启动运行：步骤或智能体的指令需要工作区凭证 %s，但当前工作区尚未存储它的值。请在\"工作区设置 → 凭据\"中添加，然后重新开始该步骤。",
		list:    "、",
		link:    "去设置",

		retired:     "未启动运行：步骤或智能体的指令需要工作区凭证 %s，而工作区已不再存储它。git 现在使用为每个仓库单独保存的 token 完成认证，只做 clone、fetch 或 push 的运行无需再声明，请删除该声明。需要直接调用 GitLab API 的运行同样无需声明：用 $MULTICA_TOKEN 调用 $MULTICA_SERVER_URL/api/agent/gitlab 即可，由服务端使用该仓库的 token 完成认证。",
		retiredLink: "去设置",
	},
}
