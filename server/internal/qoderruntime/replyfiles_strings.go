package qoderruntime

import "strings"

// Reasons remain readable English in the journal and logs. Localize them only
// when rendering the reply, including reasons saved by an earlier bridge.
type replyFileCopy struct {
	title   string
	reasons map[string]string
}

func (c replyFileCopy) reason(reason string) string {
	if text, ok := c.reasons[reason]; ok {
		return text
	}
	return reason + "."
}

// Every Chinese tag reads the Simplified copy; unset, unknown and unsupported
// values fall back to the English default.
func replyFileCopyFor(locale string) replyFileCopy {
	language, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(locale)), "-")
	if language == "zh" {
		return replyFileCopies["zh-Hans"]
	}
	return replyFileCopy{title: "Attachment delivery notice:"}
}

var replyFileCopies = map[string]replyFileCopy{
	"zh-Hans": {
		title: "附件发送提示：",
		reasons: map[string]string{
			"not attached because the bridge restarted during the run":               "运行服务已重启，文件未附上。",
			"not attached because it exceeds the 10 MB limit":                        "文件超过 10 MB，未附上。",
			"not attached because Qoder did not offer the file for download":         "Qoder 未提供可下载文件，未附上。",
			"not attached because access to the file could not be verified":          "无法确认文件访问权限，未附上。",
			"not attached because the download was refused":                          "文件下载被拒绝，未附上。",
			"not attached because Multica refused the upload":                        "Multica 拒绝了文件上传，未附上。",
			"delivery could not be confirmed; check the attachments before retrying": "无法确认文件是否已附上，请先检查附件再决定是否重试。",
			"not attached because Multica could not save the attachment":             "Multica 未能保存附件，文件未附上。",
			"not attached because the file transfer failed after 3 attempts":         "文件传输尝试 3 次仍未成功，未附上。",
		},
	},
}
