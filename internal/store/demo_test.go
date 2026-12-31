package store

import "testing"

func TestDemoUsageHasAllGroupings(t *testing.T) {
	d := DemoStore{}
	rep, err := d.Usage(nil, 30, ReportFilter{})
	if err != nil {
		t.Fatalf("demo Usage: %v", err)
	}
	if len(rep.ByWorkspace) == 0 {
		t.Fatal("ByWorkspace empty")
	}
	if len(rep.ByProvider) == 0 {
		t.Fatal("ByProvider empty")
	}
	if len(rep.ByProject) == 0 {
		t.Fatal("ByProject empty")
	}
	if len(rep.ByTask) == 0 {
		t.Fatal("ByTask empty")
	}
	for _, p := range rep.ByProvider {
		if p.Name == "" {
			t.Fatalf("ByProvider row missing name: %+v", p)
		}
	}
	for _, p := range rep.ByProject {
		if p.Name == "" {
			t.Fatalf("ByProject row missing name: %+v", p)
		}
	}
	for _, row := range rep.ByTask {
		if row.TaskID == "" || row.AgentName == "" {
			t.Fatalf("ByTask row incomplete: %+v", row)
		}
		if row.Project == "" {
			t.Fatalf("ByTask row missing project label: %+v", row)
		}
		if row.CostUSD <= 0 {
			t.Fatalf("ByTask row cost should be > 0: %+v", row)
		}
	}
}

func TestDemoAgentsHaveLabels(t *testing.T) {
	d := DemoStore{}
	agents, err := d.Agents(nil, 30)
	if err != nil {
		t.Fatalf("demo Agents: %v", err)
	}
	if len(agents) == 0 {
		t.Fatal("agents empty")
	}
	any := false
	for _, a := range agents {
		if len(a.Labels) > 0 {
			any = true
			break
		}
	}
	if !any {
		t.Fatal("expected at least one demo agent to have labels")
	}
}

func TestDemoWorkspaceScope(t *testing.T) {
	d := DemoStore{}
	rep, err := d.Usage(nil, 30, ReportFilter{WorkspaceID: "ws-1"})
	if err != nil {
		t.Fatalf("demo workspace usage: %v", err)
	}
	if len(rep.ByWorkspace) != 1 || rep.ByWorkspace[0].ID != "ws-1" {
		t.Fatalf("workspace by_workspace = %+v", rep.ByWorkspace)
	}
	if rep.Totals.TotalTokens != rep.ByWorkspace[0].TotalTokens || rep.Totals.CostUSD != rep.ByWorkspace[0].CostUSD {
		t.Fatalf("workspace totals = %+v, want %+v", rep.Totals, rep.ByWorkspace[0])
	}
	for _, row := range rep.ByAgent {
		if row.Workspace != "示例工作区 A" {
			t.Fatalf("workspace by_agent leaked row: %+v", row)
		}
	}
	for _, row := range rep.ByTask {
		if row.Workspace != "示例工作区 A" {
			t.Fatalf("workspace by_task leaked row: %+v", row)
		}
	}
	if len(rep.ByTask) == 0 || len(rep.ByAgent) == 0 {
		t.Fatalf("workspace scope should keep rows: tasks=%d agents=%d", len(rep.ByTask), len(rep.ByAgent))
	}
	empty, err := d.Usage(nil, 30, ReportFilter{WorkspaceID: "ws-missing"})
	if err != nil {
		t.Fatalf("demo missing workspace: %v", err)
	}
	if empty.Totals.TotalTokens != 0 || len(empty.ByWorkspace) != 0 {
		t.Fatalf("missing workspace should be empty: %+v", empty)
	}

	errs, err := d.Errors(nil, 30, ReportFilter{WorkspaceID: "ws-2"})
	if err != nil {
		t.Fatalf("demo workspace errors: %v", err)
	}
	if len(errs.ByAgent) == 0 {
		t.Fatalf("workspace errors by_agent empty")
	}
	for _, row := range errs.ByAgent {
		if row.Workspace != "示例工作区 B" {
			t.Fatalf("workspace errors leaked row: %+v", row)
		}
	}
}

func TestDemoRuntimeFleetConsistent(t *testing.T) {
	rep, err := (DemoStore{}).Usage(nil, 30, ReportFilter{})
	if err != nil {
		t.Fatalf("demo Usage: %v", err)
	}
	var sum int64
	for _, p := range rep.Runtime.ByProvider {
		sum += p.Count
	}
	if sum != rep.Runtime.Total {
		t.Fatalf("runtime by_provider sum = %d, total = %d", sum, rep.Runtime.Total)
	}
}
