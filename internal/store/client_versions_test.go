package store

import "testing"

func TestClientVersionCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
		ok   bool
	}{
		{"0.12.0-custom.0.1.4", "0.12.0-custom.0.1.2", 1, true},
		{"0.12.0-custom.0.1.10", "0.12.0-custom.0.1.2", 1, true},
		{"0.12.0-custom.0.1.0", "0.9.0-custom.0.1.2", 1, true},
		{"0.9.0-custom.0.1.2", "0.12.0-custom.0.1.0", -1, true},
		{"release-0.9.0-custom.0.1.0", "0.9.0-custom.0.4.1", -1, true},
		{"v0.6.0-custom.0.2.4", "0.7.2", -1, true},
		{"0.7.2", "0.7.2", 0, true},
		{"dev", "0.12.0-custom.0.1.0", 0, false},
		{"(未知)", "0.12.0-custom.0.1.0", 0, false},
	}
	for _, tc := range cases {
		got, ok := compareClientVersions(tc.a, tc.b)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Fatalf("compare(%q,%q) = %d,%v want %d,%v", tc.a, tc.b, got, ok, tc.want, tc.ok)
		}
	}
}

func TestAnnotateClientVersions(t *testing.T) {
	rows := []ClientVersionRow{
		{ClientType: "web", Version: "0.12.0-custom.0.1.0", Users: 79},
		{ClientType: "web", Version: "0.12.0-custom.0.1.4", Users: 67},
		{ClientType: "web", Version: "dev", Users: 10},
		{ClientType: "web", Version: "(未知)", Users: 2},
		{ClientType: "desktop", Version: "0.12.0-custom.0.1.2", Users: 3},
		{ClientType: "desktop", Version: "0.12.0-custom.0.1.3", Users: 2},
	}
	latest := annotateClientVersions(rows)
	if latest["web"] != "0.12.0-custom.0.1.4" || latest["desktop"] != "0.12.0-custom.0.1.3" {
		t.Fatalf("latest = %+v", latest)
	}
	want := []string{
		clientVersionStatusOutdated,
		clientVersionStatusLatest,
		clientVersionStatusUnknown,
		clientVersionStatusUnknown,
		clientVersionStatusOutdated,
		clientVersionStatusLatest,
	}
	for i, status := range want {
		if rows[i].Status != status {
			t.Fatalf("row %d (%s) status = %q, want %q", i, rows[i].Version, rows[i].Status, status)
		}
	}
}

func TestClientVersionOutdated(t *testing.T) {
	if !clientVersionOutdated("0.12.0-custom.0.1.0", "0.12.0-custom.0.1.4") {
		t.Fatal("older web version should be outdated")
	}
	if clientVersionOutdated("0.12.0-custom.0.1.4", "0.12.0-custom.0.1.4") {
		t.Fatal("latest version is not outdated")
	}
	if clientVersionOutdated("dev", "0.12.0-custom.0.1.4") || clientVersionOutdated("(未知)", "0.12.0-custom.0.1.4") {
		t.Fatal("unparseable versions must not be marked outdated")
	}
	if clientVersionOutdated("", "0.12.0-custom.0.1.4") || clientVersionOutdated("0.13.0", "") {
		t.Fatal("empty version/latest must not be marked outdated")
	}
}
