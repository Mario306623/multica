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
	"zh-Hant": {
		missing: "未啟動執行：步驟或 AI 代理的指令需要工作區憑證 %s，但目前工作區尚未儲存它的值。請在\"工作區設定 → 憑證\"中新增，然後重新開始該步驟。",
		list:    "、",
		link:    "前往設定",
	},
	"ja": {
		missing: "実行を開始していません：ステップまたはエージェントの指示がワークスペースの資格情報 %s を必要としていますが、このワークスペースにはその値が保存されていません。ワークスペース設定の「資格情報」に追加してから、ステップをやり直してください。",
		list:    "、",
		link:    "設定を開く",
	},
	"ko": {
		missing: "실행을 시작하지 않았습니다: 단계 또는 에이전트 지침이 워크스페이스 자격 증명 %s을(를) 필요로 하지만, 이 워크스페이스에는 그 값이 저장되어 있지 않습니다. 워크스페이스 설정의 \"자격 증명\"에 추가한 뒤 단계를 다시 시작하세요.",
		list:    ", ",
		link:    "설정 열기",
	},
	"fr": {
		missing: "Aucune exécution démarrée : les instructions de l'étape ou de l'agent nécessitent l'identifiant d'espace de travail %s, et cet espace de travail n'enregistre aucune valeur pour celui-ci. Ajoutez-le dans « Identifiants » des paramètres de l'espace de travail, puis relancez l'étape.",
		list:    " et ",
		link:    "Ouvrir les identifiants de l'espace de travail",
	},
	"es": {
		missing: "No se inició ninguna ejecución: las instrucciones del paso o del agente requieren la credencial del espacio de trabajo %s, y este espacio de trabajo no guarda ningún valor para ella. Añádela en «Credenciales» de los ajustes del espacio de trabajo y vuelve a iniciar el paso.",
		list:    " y ",
		link:    "Abrir las credenciales del espacio de trabajo",
	},
	"ru": {
		missing: "Запуск не начат: инструкции шага или агента требуют учётные данные рабочего пространства %s, но в этом рабочем пространстве их значение не сохранено. Добавьте их в разделе «Учётные данные» настроек рабочего пространства и запустите шаг заново.",
		list:    " и ",
		link:    "Открыть учётные данные рабочего пространства",
	},
	"pt": {
		missing: "Nenhuma execução iniciada: as instruções da etapa ou do agente exigem a credencial do espaço de trabalho %s, e este espaço de trabalho não armazena nenhum valor para ela. Adicione-a em \"Credenciais\" nas configurações do espaço de trabalho e inicie a etapa novamente.",
		list:    " e ",
		link:    "Abrir as credenciais do espaço de trabalho",
	},
}
