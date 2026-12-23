package store

import "strconv"

// StandaloneSquad 是「仅独立智能体」的归属筛选值（未归属 Squad 的运行）；其余归属值为具体小队 UUID。
// 空字符串表示不过滤。
const StandaloneSquad = "__standalone__"

// ReportFilter 是统计页顶部的模块 / 归属筛选条件。
type ReportFilter struct {
	ProjectID string `json:"project_id,omitempty"`
	SquadID   string `json:"squad_id,omitempty"`
}

// Active 表示是否应用了任一筛选。
func (f ReportFilter) Active() bool {
	return f.ProjectID != "" || f.SquadID != ""
}

// FilterProject 是模块筛选下拉的一个选项。
type FilterProject struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	WorkspaceID string `json:"workspace_id,omitempty"`
	Workspace   string `json:"workspace,omitempty"`
}

// FilterSquad 是归属筛选下拉的一个选项。
type FilterSquad struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	WorkspaceID string `json:"workspace_id,omitempty"`
	Workspace   string `json:"workspace,omitempty"`
	Archived    bool   `json:"archived,omitempty"`
}

// FilterOptions 是模块 / 归属筛选的候选项；独立运行是固定项，不在这里返回。
type FilterOptions struct {
	Projects []FilterProject `json:"projects"`
	Squads   []FilterSquad   `json:"squads"`
}

// filterArgs 顺序追加位置参数并返回占位符，避免手写 $N 出错。
type filterArgs struct {
	args []any
}

func newFilterArgs(initial ...any) *filterArgs {
	return &filterArgs{args: append([]any{}, initial...)}
}

func (b *filterArgs) add(v any) string {
	b.args = append(b.args, v)
	return "$" + strconv.Itoa(len(b.args))
}

// projectCond 生成模块筛选条件；issueAlias 是 issue 表别名，project_id 统一按文本比较，
// 兼容 test/老库的 text 列与真实库的 uuid 列。
func (b *filterArgs) projectCond(issueAlias string, f ReportFilter) string {
	if f.ProjectID == "" {
		return ""
	}
	return " AND " + issueAlias + ".project_id::text = " + b.add(f.ProjectID) + "::text"
}

// squadCond 生成归属筛选条件。用 to_jsonb 读取 usage_squad_id，缺列的旧库自动退化为 squad_id。
func (b *filterArgs) squadCond(atqAlias string, f ReportFilter) string {
	if f.SquadID == "" {
		return ""
	}
	expr := squadTextExpr(atqAlias)
	if f.SquadID == StandaloneSquad {
		return " AND " + expr + " IS NULL"
	}
	return " AND " + expr + " = " + b.add(f.SquadID) + "::text"
}

// squadTextExpr 返回有效的 Squad 归属（文本）：优先 usage_squad_id，缺失时用 squad_id。
// 用 to_jsonb 而不是直接引用列，兼容尚未迁移 735 的库。
func squadTextExpr(alias string) string {
	return "COALESCE(to_jsonb(" + alias + ")->>'usage_squad_id', " + alias + ".squad_id::text)"
}
