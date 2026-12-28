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
