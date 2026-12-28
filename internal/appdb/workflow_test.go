package appdb

import "testing"

func TestActionsForPendingDoesNotMixAcceptAndWontfixAsSameControl(t *testing.T) {
	acts := ActionsFor("pending")
	if len(acts) != 3 {
		t.Fatalf("pending actions = %d, want 3", len(acts))
	}
	if acts[0].Key != "accept" || !acts[0].Accept || acts[0].Kind != "primary" {
		t.Fatalf("first action should be accept: %+v", acts[0])
	}
	for _, a := range acts {
		if a.Key == "accept" && a.Status == "wontfix" {
			t.Fatal("受理 and 不予处理 must not share one control")
		}
	}
}

func TestActionsForAcceptedHasNoAcceptOrWontfix(t *testing.T) {
	for _, a := range ActionsFor("accepted") {
		if a.Accept || a.Status == "wontfix" {
			t.Fatalf("accepted must not offer accept/wontfix: %+v", a)
		}
	}
}

func TestActionsForTerminalOnlyReopens(t *testing.T) {
	for _, st := range []string{"resolved", "unresolved", "duplicate", "wontfix"} {
		acts := ActionsFor(st)
		if len(acts) != 1 || acts[0].Key != "reopen" || acts[0].Status != DefaultStatus {
			t.Fatalf("%s: %+v", st, acts)
		}
	}
}
