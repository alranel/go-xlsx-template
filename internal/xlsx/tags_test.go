package xlsx

import (
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestListTagsFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tpl.xlsx")
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	_ = f.SetCellValue(sheet, "A1", "{{ title }}")
	_ = f.SetCellValue(sheet, "A2", "{%tr for item in items %}")
	_ = f.SetCellValue(sheet, "A3", "{{ item.name|upper }}")
	_ = f.SetCellValue(sheet, "B3", "{{ item.qty }}")
	_ = f.SetCellValue(sheet, "A4", "{%tr endfor %}")
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	res, err := ListTagsFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"title":               true,
		"tr for item in items": true,
		"item.name|upper":     true,
		"item.qty":            true,
		"tr endfor":           true,
	}
	if len(res.Tags) != len(want) {
		t.Fatalf("tags=%v", res.Tags)
	}
	for _, tag := range res.Tags {
		if !want[tag] {
			t.Fatalf("unexpected tag %q in %v", tag, res.Tags)
		}
	}
}
