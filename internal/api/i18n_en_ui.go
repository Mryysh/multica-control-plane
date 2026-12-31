package api

import (
	"fmt"
	"regexp"
)

// backendMessagesEnglish 补充 backendEnglish：鉴权与校验错误、审计动作与详情、
// 角色/状态/触发方式/时长分桶等后端生成的界面文案。这里只放服务端自有文案，
// 不放演示样例数据（样例数据只在 demoEnglish 中，且仅 DEMO_MODE 生效）。
var backendMessagesEnglish = map[string]string{
	// 角色与账号
	"平台管理员": "Platform admin",
	"只读运营":  "Read-only operator",

	// 登录与鉴权
	"看板还没有配置登录方式，暂时无法使用。请联系部署维护人完成登录配置后重启。": "No sign-in method is configured for the console, so it is unavailable for now. Ask the deployment maintainer to finish sign-in setup and restart.",
	"跨站请求被拒绝，请从控制台页面重新操作":                   "Cross-site request rejected; retry from the console page",
	"服务暂时不可用，请稍后重试；如果一直失败，请联系平台管理员。":        "Service is temporarily unavailable. Please try again later; if it keeps failing, contact a platform admin.",
	"登录状态暂时无法校验，请稍后重试；如果一直失败，请联系平台管理员。":     "Unable to verify sign-in status right now. Please try again later; if it keeps failing, contact a platform admin.",
	"需要登录": "Sign-in required",
	"登录已过期或已退出，请重新登录":                          "Your session has expired or you have signed out. Please sign in again.",
	"账号已停用，请重新登录或联系平台管理员":                      "This account is disabled. Please sign in again or contact a platform admin.",
	"访问令牌已停用，请重新登录":                            "The access token is disabled. Please sign in again.",
	"访问令牌已轮换，请重新登录":                            "The access token was rotated. Please sign in again.",
	"OIDC 登录已停用，请重新登录":                         "OIDC sign-in is disabled. Please sign in again.",
	"访问名单暂时读不到，请稍后重试；如果一直失败，请联系平台管理员。":         "Unable to read the access list right now. Please try again later; if it keeps failing, contact a platform admin.",
	"该账号已不在访问权限名单，无法继续使用；如仍需访问，请联系平台管理员重新加入名单": "This account is no longer on the access list and cannot continue. If access is still needed, contact a platform admin to add it back.",
	"账号权限已变更，请重新登录":                            "Account permissions changed. Please sign in again.",
	"登录信息无法识别，请重新登录":                           "Sign-in information is unrecognized. Please sign in again.",
	"这个页面需要平台管理员权限。当前账号是只读运营，可以查看统计数据；如需管理权限，请联系平台管理员。": "This page requires platform admin access. The current account is a read-only operator and can view statistics; contact a platform admin if you need management access.",
	"当前账号是只读运营，不能执行这个操作。数据没有被修改；如需管理权限，请联系平台管理员。":       "The current account is a read-only operator and cannot perform this action. No data was changed; contact a platform admin if you need management access.",
	"登录尝试过于频繁，请稍后再试":                     "Too many sign-in attempts. Please try again later.",
	"登录表单格式不正确，请返回登录页重试":                 "The sign-in form is invalid. Return to the sign-in page and try again.",
	"登录没有完成，请稍后重试；如果一直失败，请把出现时间提供给平台管理员": "Sign-in did not complete. Please try again later; if it keeps failing, give the time it happened to a platform admin.",

	// 审计动作标签
	"登录":     "Sign in",
	"退出登录":   "Sign out",
	"导出数据":   "Export data",
	"加入访问名单": "Add to access list",
	"移出访问名单": "Remove from access list",
	"保存价目":   "Save price entry",
	"删除价目":   "Delete price entry",
	"导入价目":   "Import prices",
	"保存价目别名": "Save price alias",
	"解除价目别名": "Remove price alias",
	"标记不计价":  "Mark as not priced",
	"恢复计价":   "Restore pricing",

	// 审计详情与导出
	"尝试过于频繁，已被暂时拒绝":      "Too many attempts; temporarily rejected",
	"账号或密码不正确":           "Incorrect username or password",
	"登录状态保存失败":           "Failed to save sign-in state",
	"登录成功，签发看板会话":        "Signed in; console session issued",
	"退出登录，会话已撤销":         "Signed out; session revoked",
	"邮箱格式不正确":            "Invalid email format",
	"操作记录保存失败":           "Failed to save the audit record",
	"加入看板登录名单；下一次登录即可生效": "Added to the console access list; takes effect at next sign-in",
	"移出看板登录名单，旧会话同时失效":   "Removed from the console access list; old sessions invalidated",
	"价目名称不合法":            "Invalid price name",
	"价目数值不合法":            "Invalid price value",
	"标了免费却填了非 0 单价":      "Marked free but unit price is non-zero",
	"保存模型价目；新的估算费用立即生效":  "Saved model price; new estimated costs take effect immediately",
	"价目仍被别名引用，拒绝删除":      "Price entry is still referenced by aliases; deletion rejected",
	"删除模型价目；之后优先使用 Multica 官方价，其余型号按价目表估算": "Deleted model price; Multica official prices take priority afterward, other models are estimated from the price list",
	"导入内容格式不正确，请检查 JSON 后重试":               "Import content format is invalid; check the JSON and try again",
	"导入内容里没有价目，请检查文件后重试":                   "No prices found in the import; check the file and try again",
	"别名两端不合法":     "Invalid alias keys",
	"别名指向的价目行不存在": "Alias target price entry does not exist",
	"用量名自己已经是价目行": "Usage name is already a price entry",
	"解除别名；之后优先使用 Multica 官方价，其余型号按价目表估算": "Removed alias; Multica official prices take priority afterward, other models are estimated from the price list",
	"用量名不合法":    "Invalid usage name",
	"用量名已经是价目行": "Usage name is already a price entry",
	"用量名已绑定别名":  "Usage name is already bound to an alias",
	"标记为不计价；不再计入缺价目提醒，估算费用仍按 0 记": "Marked as not priced; excluded from missing-price reminders, estimated cost stays 0",
	"恢复处理；重新计入缺价目提醒":              "Restored; included in missing-price reminders again",
	"授权 state 校验未通过":              "OAuth state validation failed",
	"OIDC 授权码换取令牌失败":              "Failed to exchange the OIDC authorization code for a token",
	"OIDC 获取用户信息失败":               "Failed to fetch OIDC user info",
	"不在访问权限名单内，已拒绝登录":             "Not on the access list; sign-in denied",
	"只读运营尝试调用管理写接口，已拒绝":           "Read-only operator attempted an admin write API call; rejected",
	"操作日志":      "Audit log",
	"未命名导出":     "Untitled export",
	"导出记录格式不正确": "Invalid export record format",

	// 请求校验与资源不存在
	"看板数据服务未配置，暂时不能维护访问名单":                                    "The console data service is not configured; the access list cannot be managed right now",
	"请求内容格式不正确，请刷新页面后重试":                                      "Invalid request body. Refresh the page and try again.",
	"邮箱格式不对，请填写完整邮箱，例如 name@example.com":                      "Invalid email. Enter a full email address, e.g. name@example.com",
	"邮箱格式不对，请刷新页面后重试":                                         "Invalid email. Refresh the page and try again.",
	"看板数据服务未配置，暂时不能维护价目":                                      "The console data service is not configured; prices cannot be managed right now",
	"价目名称不合法：不能为空、不能包含换行等控制字符，长度不超过 128。":                     "Invalid price name: it cannot be empty, cannot contain control characters such as newlines, and must be at most 128 characters.",
	"单价必须是不小于 0 的数字，且不超过 10000（USD / 百万 Token）。请检查是否填了负数或单位。": "Unit price must be a number no less than 0 and no more than 10000 (USD per million tokens). Check for negative values or units.",
	"标了「免费」的行，四段单价必须都是 0。请取消勾选后再填单价。":                         "Rows marked \"Free\" must have 0 for all four unit prices. Uncheck Free before entering a price.",
	"价目名称不合法，请刷新页面后重试":                                        "Invalid price name. Refresh the page and try again.",
	"看板数据服务未配置，暂时不能导入价目":                                      "The console data service is not configured; prices cannot be imported right now",
	"看板数据服务未配置，暂时不能维护别名":                                      "The console data service is not configured; aliases cannot be managed right now",
	"别名不合法：用量名与价目名称都不能为空、不能包含换行等控制字符、长度不超过 128，且不能是同一个名字。":    "Invalid alias: usage name and price name must be non-empty, contain no control characters such as newlines, be at most 128 characters, and differ from each other.",
	"别名不合法，请刷新页面后重试":                                          "Invalid alias. Refresh the page and try again.",
	"看板数据服务未配置，暂时不能维护不计价清单":                                   "The console data service is not configured; the not-priced list cannot be managed right now",
	"用量名不合法：不能为空、不能包含换行等控制字符，长度不超过 128。":                      "Invalid usage name: it cannot be empty, cannot contain control characters such as newlines, and must be at most 128 characters.",
	"用量名不合法，请刷新页面后重试":                                         "Invalid usage name. Refresh the page and try again.",
	"任务不存在":   "Run not found",
	"项目参数无效":  "Invalid project parameter",
	"归属参数无效":  "Invalid owner parameter",
	"工作区参数无效": "Invalid workspace parameter",
	"项目不存在":   "Project not found",
	"成员不存在":   "Member not found",
	"运行时不存在":  "Runtime not found",

	// 状态、触发方式、时长分桶与占位文案
	"待处理":       "To do",
	"已受理":       "Accepted",
	"处理中":       "In progress",
	"已解决":       "Resolved",
	"未解决":       "Unresolved",
	"重复":        "Duplicate",
	"不予处理":      "Won't fix",
	"受理":        "Accept",
	"开始处理":      "Start work",
	"重新打开":      "Reopen",
	"未上报":       "Not reported",
	"首次运行":      "First run",
	"对话触发":      "Chat trigger",
	"定时触发":      "Scheduled trigger",
	"重新运行":      "Re-run",
	"评论触发":      "Comment trigger",
	"<1 分钟":     "<1 min",
	"1–5 分钟":    "1–5 min",
	"5–15 分钟":   "5–15 min",
	"15–60 分钟":  "15–60 min",
	">1 小时":     ">1h",
	"(未知)":      "(Unknown)",
	"(未命名项目)":   "(Untitled project)",
	"(未关联项目)":   "(No project)",
	"(未命名小队)":   "(Untitled squad)",
	"(独立运行)":    "(Standalone run)",
	"已删除的智能体":   "Deleted agent",
	"(已删除智能体)":  "(Deleted agent)",
	"(已删除的运行时)": "(Deleted runtime)",
	"未知成员":      "Unknown member",
}

type backendMessageRule struct {
	re    *regexp.Regexp
	build func([]string) string
}

var backendMessageRules = []backendMessageRule{
	{
		regexp.MustCompile(`^有 ([0-9]+) 条别名指向「([^」]+)」，删掉这一行会让它们失去价目、费用掉回 0。请先在「别名映射」里解除或改绑。$`),
		func(m []string) string {
			return fmt.Sprintf("%s aliases point to \"%s\"; deleting this row would leave them without a price and drop costs to 0. Remove or rebind them in \"Alias mapping\" first.", m[1], m[2])
		},
	},
	{
		regexp.MustCompile(`^导入 ([0-9]+) 条价目失败，已回滚$`),
		func(m []string) string { return fmt.Sprintf("Failed to import %s price entries; rolled back", m[1]) },
	},
	{
		regexp.MustCompile(`^([0-9]+) 条价目$`),
		func(m []string) string { return fmt.Sprintf("%s price entries", m[1]) },
	},
	{
		regexp.MustCompile(`^批量导入 ([0-9]+) 条，跳过 ([0-9]+) 条$`),
		func(m []string) string { return fmt.Sprintf("Imported %s in bulk; skipped %s", m[1], m[2]) },
	},
	{
		regexp.MustCompile(`^价目「([^」]+)」还不存在，请先在价目表里新增这一行，再把它绑给用量名。$`),
		func(m []string) string {
			return fmt.Sprintf("Price entry \"%s\" does not exist yet. Add this row to the price list first, then bind it to the usage name.", m[1])
		},
	},
	{
		regexp.MustCompile(`^「([^」]+)」自己已经是价目行，不需要别名；直接改那一行的单价即可。$`),
		func(m []string) string {
			return fmt.Sprintf("\"%s\" is already a price entry and does not need an alias; edit that row's unit price directly.", m[1])
		},
	},
	{
		regexp.MustCompile(`^把用量名绑到价目「([^」]+)」；新的估算费用立即生效$`),
		func(m []string) string {
			return fmt.Sprintf("Bound usage name to price entry \"%s\"; new estimated costs take effect immediately", m[1])
		},
	},
	{
		regexp.MustCompile(`^「([^」]+)」已经是价目行，无需标记为不计价；若要停止计价，请先删除该价目行。$`),
		func(m []string) string {
			return fmt.Sprintf("\"%s\" is already a price entry and does not need to be marked as not priced; to stop pricing it, delete the price entry first.", m[1])
		},
	},
	{
		regexp.MustCompile(`^「([^」]+)」已绑定别名价目「([^」]+)」，无需标记为不计价；若要停止计价，请先解除别名。$`),
		func(m []string) string {
			return fmt.Sprintf("\"%s\" is already bound to alias price entry \"%s\" and does not need to be marked as not priced; to stop pricing it, remove the alias first.", m[1], m[2])
		},
	},
	{
		regexp.MustCompile(`^移出看板登录名单，旧会话同时失效（撤销 ([0-9]+) 个会话）$`),
		func(m []string) string {
			return fmt.Sprintf("Removed from the console access list; old sessions invalidated (%s sessions revoked)", m[1])
		},
	},
	{
		regexp.MustCompile(`^([0-9]+) 行$`),
		func(m []string) string { return fmt.Sprintf("%s rows", m[1]) },
	},
	{
		regexp.MustCompile(`^(.*) · ([0-9]+) 行$`),
		func(m []string) string { return m[1] + " · " + m[2] + " rows" },
	},
	{
		regexp.MustCompile(`^OIDC 登录，签发看板会话；角色：(平台管理员|只读运营)$`),
		func(m []string) string {
			role := map[string]string{"平台管理员": "Platform admin", "只读运营": "Read-only operator"}[m[1]]
			return "OIDC sign-in; console session issued; role: " + role
		},
	},
}
