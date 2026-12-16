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
// notice copy maps use. Unset, unknown and unsupported values resolve to "en",
// the product default, the same way chatNoticeLocale resolves an IM reader.
func noticeLocaleKey(locale string) string {
	locale = strings.ToLower(strings.TrimSpace(locale))
	switch locale {
	case "":
		return "en"
	case "zh-hant", "zh-tw", "zh-hk", "zh-mo":
		return "zh-Hant"
	}
	if strings.HasPrefix(locale, "zh-hant-") {
		return "zh-Hant"
	}
	language, _, _ := strings.Cut(locale, "-")
	if language == "zh" {
		return "zh-Hans"
	}
	return language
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
	"zh-Hant": {
		noRepo:      "未啟動執行：步驟或 AI 代理的指令引用了專案的 Git 倉庫（`{{repo_url}}` / `{{work_branch}}` / `{{base_branch}}`），但該任務所屬專案尚未掛載 Git 倉庫。請在專案的\"資源\"中新增一個，然後重新開始該步驟。",
		gap:         "未啟動執行：步驟或 AI 代理的指令引用了 %s，但該任務所屬專案掛載的 Git 倉庫尚未設定%s。請在專案的\"資源\"中為該倉庫補上%s，然後重新開始該步驟。",
		listMissing: "、",
		listFix:     "、",
		repoURL:     "倉庫 URL",
		workBranch:  "工作分支",
		baseBranch:  "目標分支",
		link:        "開啟專案資源",
	},
	"ja": {
		noRepo:      "実行を開始していません：ステップまたはエージェントの指示がプロジェクトの Git リポジトリ（`{{repo_url}}` / `{{work_branch}}` / `{{base_branch}}`）を参照していますが、このタスクのプロジェクトには Git リポジトリが設定されていません。プロジェクトの「リソース」で追加してから、ステップをやり直してください。",
		gap:         "実行を開始していません：ステップまたはエージェントの指示が %s を参照していますが、このタスクのプロジェクトに設定された Git リポジトリには次の項目が設定されていません：%s。プロジェクトの「リソース」でそのリポジトリに %s を設定してから、ステップをやり直してください。",
		listMissing: "、",
		listFix:     "、",
		repoURL:     "リポジトリ URL",
		workBranch:  "作業ブランチ",
		baseBranch:  "対象ブランチ",
		link:        "プロジェクトのリソースを開く",
	},
	"ko": {
		noRepo:      "실행을 시작하지 않았습니다: 단계 또는 에이전트 지침이 프로젝트의 Git 저장소(`{{repo_url}}` / `{{work_branch}}` / `{{base_branch}}`)를 참조하지만, 이 태스크의 프로젝트에는 Git 저장소가 연결되어 있지 않습니다. 프로젝트의 \"리소스\"에서 하나를 추가한 뒤 단계를 다시 시작하세요.",
		gap:         "실행을 시작하지 않았습니다: 단계 또는 에이전트 지침이 %s를 참조하지만, 이 태스크의 프로젝트에 연결된 Git 저장소에는 다음 항목이 설정되어 있지 않습니다: %s. 프로젝트의 \"리소스\"에서 해당 저장소에 %s를 설정한 뒤 단계를 다시 시작하세요.",
		listMissing: ", ",
		listFix:     ", ",
		repoURL:     "저장소 URL",
		workBranch:  "작업 브랜치",
		baseBranch:  "대상 브랜치",
		link:        "프로젝트 리소스 열기",
	},
	"fr": {
		noRepo:      "Aucune exécution démarrée : les instructions de l'étape ou de l'agent font référence au dépôt Git du projet (`{{repo_url}}` / `{{work_branch}}` / `{{base_branch}}`), mais le projet de cette tâche n'a aucun dépôt Git attaché. Ajoutez-en un dans les « Ressources » du projet, puis relancez l'étape.",
		gap:         "Aucune exécution démarrée : les instructions de l'étape ou de l'agent font référence à %s, mais le dépôt Git attaché au projet de cette tâche n'a pas les champs suivants renseignés : %s. Renseignez ces champs (%s) sur ce dépôt dans les « Ressources » du projet, puis relancez l'étape.",
		listMissing: ", ",
		listFix:     ", ",
		repoURL:     "URL du dépôt",
		workBranch:  "branche de travail",
		baseBranch:  "branche de base",
		link:        "Ouvrir les ressources du projet",
	},
	"es": {
		noRepo:      "No se inició ninguna ejecución: las instrucciones del paso o del agente hacen referencia al repositorio Git del proyecto (`{{repo_url}}` / `{{work_branch}}` / `{{base_branch}}`), pero el proyecto de esta tarea no tiene ningún repositorio Git adjunto. Añade uno en los «Recursos» del proyecto y vuelve a iniciar el paso.",
		gap:         "No se inició ninguna ejecución: las instrucciones del paso o del agente hacen referencia a %s, pero el repositorio Git adjunto al proyecto de esta tarea no tiene configurados los campos %s. Configura esos campos (%s) en ese repositorio, en los «Recursos» del proyecto, y vuelve a iniciar el paso.",
		listMissing: ", ",
		listFix:     ", ",
		repoURL:     "URL del repositorio",
		workBranch:  "rama de trabajo",
		baseBranch:  "rama base",
		link:        "Abrir los recursos del proyecto",
	},
	"ru": {
		noRepo:      "Запуск не начат: инструкции шага или агента ссылаются на Git-репозиторий проекта (`{{repo_url}}` / `{{work_branch}}` / `{{base_branch}}`), но к проекту этой задачи не прикреплён ни один Git-репозиторий. Добавьте его в разделе «Ресурсы» проекта и запустите шаг заново.",
		gap:         "Запуск не начат: инструкции шага или агента ссылаются на %s, но в Git-репозитории, прикреплённом к проекту этой задачи, не заданы поля: %s. Задайте эти поля (%s) в разделе «Ресурсы» проекта и запустите шаг заново.",
		listMissing: ", ",
		listFix:     ", ",
		repoURL:     "URL репозитория",
		workBranch:  "рабочая ветка",
		baseBranch:  "целевая ветка",
		link:        "Открыть ресурсы проекта",
	},
	"pt": {
		noRepo:      "Nenhuma execução iniciada: as instruções da etapa ou do agente referenciam o repositório Git do projeto (`{{repo_url}}` / `{{work_branch}}` / `{{base_branch}}`), mas o projeto desta tarefa não tem nenhum repositório Git anexado. Adicione um em \"Recursos\" do projeto e inicie a etapa novamente.",
		gap:         "Nenhuma execução iniciada: as instruções da etapa ou do agente referenciam %s, mas o repositório Git anexado ao projeto desta tarefa não tem os campos %s definidos. Defina esses campos (%s) nesse repositório, em \"Recursos\" do projeto, e inicie a etapa novamente.",
		listMissing: ", ",
		listFix:     ", ",
		repoURL:     "URL do repositório",
		workBranch:  "branch de trabalho",
		baseBranch:  "branch de destino",
		link:        "Abrir os recursos do projeto",
	},
}
