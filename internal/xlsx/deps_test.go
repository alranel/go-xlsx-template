package xlsx

import (
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestListDepsFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tpl.xlsx")
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	_ = f.SetCellValue(sheet, "A1", "{{ title }}")
	_ = f.SetCellValue(sheet, "A2", "{%tr for item in items %}")
	_ = f.SetCellValue(sheet, "A3", "{{ item.name }}")
	_ = f.SetCellValue(sheet, "B3", "{{ item.qty }}")
	_ = f.SetCellValue(sheet, "A4", "{%tr endfor %}")
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	res, err := ListDepsFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Complete {
		t.Fatalf("expected complete deps, got %+v", res)
	}
	if len(res.Scalars) != 1 || res.Scalars[0] != "title" {
		t.Fatalf("scalars: %+v", res.Scalars)
	}
	td, ok := res.Tables["items"]
	if !ok {
		t.Fatalf("missing items table: %+v", res.Tables)
	}
	if td.LoopVar != "item" {
		t.Fatalf("loop_var: %q", td.LoopVar)
	}
	want := map[string]bool{"name": true, "qty": true}
	if len(td.Fields) != 2 {
		t.Fatalf("fields: %+v", td.Fields)
	}
	for _, f := range td.Fields {
		if !want[f] {
			t.Fatalf("unexpected field %q", f)
		}
	}
}

func TestListDepsIncompleteOnDynamic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tpl.xlsx")
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	_ = f.SetCellValue(sheet, "A1", "{%tr for item in items %}")
	_ = f.SetCellValue(sheet, "A2", "{{ item[key] }}")
	_ = f.SetCellValue(sheet, "A3", "{%tr endfor %}")
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	res, err := ListDepsFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if res.Complete {
		t.Fatalf("expected incomplete for dynamic access: %+v", res)
	}
}
