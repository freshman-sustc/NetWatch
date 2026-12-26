package monitor

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExport(t *testing.T) {
	s := openTest(t)
	row := example(0, Failed)
	record(t, s, row)
	record(t, s, example(1, 22))
	w := Window{epoch, epoch + 30000}
	path := filepath.Join(t.TempDir(), "测试")
	for _, typ := range []string{"html", "csv"} {
		dst := path + "." + typ
		if err := s.Export(dst, typ, w); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(dst)
		if err != nil {
			t.Fatal(err)
		}
		raw := string(data)
		if typ == "html" {
			if strings.Contains(raw, row.Primary) || strings.Contains(raw, row.Host) ||
				!strings.Contains(raw, "50.0%") || strings.Contains(raw, "ZgotmplZ") || !strings.Contains(raw, "<circle") {
				t.Fatal("report incorrect or contains addresses")
			}
		} else {
			rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(raw, "\uFEFF"))).ReadAll()
			if err != nil || len(rows) != 3 || rows[1][3] != "失败" || rows[2][3] != "22" || rows[2][9] != row.Primary {
				t.Fatalf("csv: %v %v", rows, err)
			}
		}
	}
	if err := s.Export(path+".exe", "csv", w); err == nil {
		t.Fatal("wrong extension accepted")
	}
}
