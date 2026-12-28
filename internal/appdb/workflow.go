package appdb

// Action 是反馈工单在当前状态下允许的下一步，由服务端给出，避免页面上出现互斥操作。
type Action struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Status string `json:"status,omitempty"`
	Accept bool   `json:"accept,omitempty"`
	Kind   string `json:"kind,omitempty"`
}

// ActionsFor 按工单生命周期返回可执行动作。
// pending → 受理 / 不予处理 / 重复；受理后才能解决；终态只能重新打开。
func ActionsFor(status string) []Action {
	switch status {
	case "", DefaultStatus:
		return []Action{
			{Key: "accept", Label: "受理", Status: "accepted", Accept: true, Kind: "primary"},
			{Key: "wontfix", Label: "不予处理", Status: "wontfix", Kind: "ghost"},
			{Key: "duplicate", Label: "重复", Status: "duplicate", Kind: "ghost"},
		}
	case "accepted":
		return []Action{
			{Key: "start", Label: "开始处理", Status: "in_progress", Kind: "primary"},
			{Key: "resolve", Label: "已解决", Status: "resolved", Kind: "ghost"},
			{Key: "unresolved", Label: "未解决", Status: "unresolved", Kind: "ghost"},
		}
	case "in_progress":
		return []Action{
			{Key: "resolve", Label: "已解决", Status: "resolved", Kind: "primary"},
			{Key: "unresolved", Label: "未解决", Status: "unresolved", Kind: "ghost"},
			{Key: "wontfix", Label: "不予处理", Status: "wontfix", Kind: "ghost"},
		}
	default:
		return []Action{
			{Key: "reopen", Label: "重新打开", Status: DefaultStatus, Kind: "ghost"},
		}
	}
}
