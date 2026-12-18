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
type credentialNoticeCopy struct {
	missing string
	// list joins the declared credential keys.
	list string
	link string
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
	},
	"zh-Hans": {
		missing: "未启动运行：步骤或智能体的指令需要工作区凭证 %s，但当前工作区尚未存储它的值。请在\"工作区设置 → 凭据\"中添加，然后重新开始该步骤。",
		list:    "、",
		link:    "去设置",
	},
}
