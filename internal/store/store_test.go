package store

import (
	"path/filepath"
	"testing"

	"github.com/QIANQIAN-QIU/writerobot-core/engine"
)

func TestStoreTemplatesAndPresets(t *testing.T) {
	db := filepath.Join(t.TempDir(), "write_robot.db")
	st, err := Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.InitBuiltinTemplates(); err != nil {
		t.Fatal(err)
	}
	if err := st.InitPresets(); err != nil {
		t.Fatal(err)
	}
	rows, err := st.TemplateNames()
	if err != nil || len(rows) != 4 {
		t.Fatalf("builtin templates = %d, err=%v", len(rows), err)
	}
	if !rows[0].IsBuiltin || rows[0].Name == "" {
		t.Fatalf("builtins must sort first: %+v", rows)
	}
	// Builtin template roundtrip.
	tmpl, err := st.GetTemplate("方格本 5mm")
	if err != nil || tmpl == nil {
		t.Fatalf("get builtin: %v", err)
	}
	if tmpl.ColSpacing != 5 || len(tmpl.Lines) == 0 || tmpl.TemplateType != "lined" {
		t.Fatalf("builtin content wrong: %+v", tmpl)
	}
	// Custom table template roundtrip with merged cells.
	td := engine.DefaultTableTemplateData()
	td.MergeCells(0, 0, 1, 2)
	custom := engine.PaperTemplate{
		Name: "测试表格", PaperWidth: 210, PaperHeight: 297,
		MarginTop: 20, MarginBottom: 20, MarginLeft: 25, MarginRight: 25,
		TemplateType: "custom", TableData: td.ToMap(), CustomLinesData: engine.TableToCustomLines(td),
	}
	if err := st.SaveTemplate(custom, false); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetTemplate("测试表格")
	if err != nil || got == nil {
		t.Fatalf("get custom: %v", err)
	}
	if got.TableData == nil || got.TemplateType != "custom" || len(got.CustomLinesData) == 0 {
		t.Fatalf("custom template lost table data: %+v", got)
	}
	td2, ok := engine.TableDataFromMap(got.TableData)
	if !ok || len(td2.MergedCells) != 1 || td2.MergedCells[0].ColSpan != 2 {
		t.Fatalf("table data mismatch: %+v", td2)
	}
	// Delete custom; builtin must survive.
	if err := st.DeleteCustomTemplate("测试表格"); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteCustomTemplate("横线本 10mm"); err != nil {
		t.Fatal(err)
	}
	names, _ := st.TemplateNames()
	if len(names) != 4 {
		t.Fatalf("delete broke builtins: %d", len(names))
	}
	// Presets.
	presets, err := st.PresetList()
	if err != nil || len(presets) != 5 {
		t.Fatalf("builtin presets = %d, err=%v", len(presets), err)
	}
	p, err := st.GetPreset("快速书写")
	if err != nil || p == nil || p.Speed != 2500 {
		t.Fatalf("preset speed wrong: %+v err=%v", p, err)
	}
	np := engine.DefaultWriteParams()
	np.Speed = 4321
	if err := st.SetPreset("我的预设", np, "自定义", false); err != nil {
		t.Fatal(err)
	}
	p2, _ := st.GetPreset("我的预设")
	if p2 == nil || p2.Speed != 4321 {
		t.Fatalf("custom preset roundtrip failed")
	}
	if err := st.DeletePreset("我的预设"); err != nil {
		t.Fatal(err)
	}
	presets, _ = st.PresetList()
	if len(presets) != 5 {
		t.Fatalf("preset delete failed: %d", len(presets))
	}
	// Firmware params.
	if err := st.FirmwareParamSet(100, "80", "default"); err != nil {
		t.Fatal(err)
	}
	fw, _ := st.FirmwareParamGetAll("default")
	if fw[100] != "80" {
		t.Fatalf("firmware param mismatch: %v", fw)
	}
	// Fonts register.
	if err := st.FontRegister("测试字体", "C:/x.gfont", 300, 60, 123); err != nil {
		t.Fatal(err)
	}
}
