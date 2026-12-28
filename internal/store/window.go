package store

import (
	"time"

	"github.com/mryysh/multica-control-plane/internal/usage"
)

// Window 是统计窗口 [Since, Until)；Until 为零值表示到此刻。
type Window struct {
	Since time.Time
	Until time.Time
}

// Bounds 返回查询参数用的起点与终点；终点为空时传 nil，SQL 里当「到此刻」。
func (w Window) Bounds() (time.Time, *time.Time) {
	if w.Until.IsZero() {
		return w.Since, nil
	}
	until := w.Until
	return w.Since, &until
}

// WindowSince 是统计窗口起点，对齐 Multica parseExactSinceParamInTZ：
// days=N 覆盖 Asia/Shanghai 的 N 个自然日（今天未结束的一天 + 之前 N-1 个整天）。
// 不用 now()-N*24h：那会把前一个自然日的后半段算进 KPI，趋势图却只画 N 个自然日。
func WindowSince(now time.Time, days int) time.Time {
	days = usage.ClampDays(days)
	return dayStart(now, days-1)
}

// CurrentWindow 是 days 个自然日的当前窗口。
func CurrentWindow(days int) Window {
	return Window{Since: WindowSince(time.Now(), days)}
}

// PreviousWindow 是紧邻当前窗口之前的等长窗口，用于 KPI 环比。
func PreviousWindow(days int) Window {
	days = usage.ClampDays(days)
	now := time.Now()
	return Window{Since: dayStart(now, days*2-1), Until: dayStart(now, days-1)}
}

// dayStart 是上海时区当天 0 点再往前 back 个自然日。不 ClampDays：环比要跨两倍窗口。
func dayStart(now time.Time, back int) time.Time {
	loc := shanghaiLoc()
	local := now.In(loc)
	start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	return start.AddDate(0, 0, -back)
}

func cutoff(days int) time.Time {
	return WindowSince(time.Now(), days)
}
