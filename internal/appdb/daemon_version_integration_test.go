package appdb

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
)

// 真库验证：旧口径按运行时登记 id 存的快照，归并到舰队实例键后同一天只留一条，
// 重复调用是幂等的。测试用自己的唯一版本号与键，不依赖库里的其他数据。
func TestPostgresDaemonVersionRekey(t *testing.T) {
	dsn := os.Getenv("TEST_APP_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_APP_DATABASE_URL 未设置")
	}
	ctx := context.Background()
	db, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	oldA, oldB, oldC := "old-a-"+suffix, "old-b-"+suffix, "old-c-"+suffix
	keyA, keyB := "daemon:d1-"+suffix+"|cursor|", "daemon:d2-"+suffix+"|claude|"
	version := "9.9.9-rekey-" + suffix
	day := time.Now().UTC()

	if _, err := db.RecordDaemonVersions(ctx, day, []DaemonVersionRow{
		{InstanceKey: oldA, Version: version},
		{InstanceKey: oldB, Version: version},
		{InstanceKey: oldC, Version: version},
	}); err != nil {
		t.Fatal(err)
	}
	aliases := map[string]string{oldA: keyA, oldB: keyA, oldC: keyB}
	n, err := db.RekeyDaemonVersionSnapshots(ctx, aliases)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("rekeyed rows = %d, want 2", n)
	}
	if n, err := db.RekeyDaemonVersionSnapshots(ctx, aliases); err != nil || n != 0 {
		t.Fatalf("second rekey = %d err=%v, want 0", n, err)
	}
	if _, err := db.RecordDaemonVersions(ctx, day, []DaemonVersionRow{{InstanceKey: keyA, Version: version}}); err != nil {
		t.Fatal(err)
	}

	tl, err := db.DaemonVersions(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	var got int64
	for _, d := range tl.Days {
		for _, p := range d.Versions {
			if p.Version == version {
				got += p.Count
			}
		}
	}
	if got != 2 {
		t.Fatalf("timeline count for %s = %d, want 2", version, got)
	}
}
