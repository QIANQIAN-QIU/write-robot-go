// Package store mirrors the SQLite persistence layer of the Python app:
// ~/.write_robot/write_robot.db with the same tables, column names and JSON shapes.
package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"github.com/QIANQIAN-QIU/writerobot-core/engine"
)

// Store wraps the SQLite connection shared by templates, presets, firmware and fonts.
type Store struct {
	mu sync.Mutex
	db *sql.DB
}

// DBPath returns the portable database path (<exe>/write_robot.db).
func DBPath() string {
	if d := os.Getenv("WR_APP_DIR"); d != "" {
		return filepath.Join(d, "write_robot.db")
	}
	exe, err := os.Executable()
	if err != nil {
		wd, _ := os.Getwd()
		return filepath.Join(wd, "write_robot.db")
	}
	return filepath.Join(filepath.Dir(exe), "write_robot.db")
}

// Open opens (creating if needed) the database and initializes the schema.
func Open(path string) (*Store, error) {
	if path == "" {
		path = DBPath()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	dsn := path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.initialize(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) initialize() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS presets (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE,
			category TEXT NOT NULL DEFAULT '自定义',
			is_builtin INTEGER NOT NULL DEFAULT 0,
			params_json TEXT NOT NULL DEFAULT '{}',
			created_at TEXT NOT NULL DEFAULT (datetime('now', 'localtime')),
			updated_at TEXT NOT NULL DEFAULT (datetime('now', 'localtime'))
		)`,
		`CREATE TABLE IF NOT EXISTS templates (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE,
			paper_width REAL NOT NULL DEFAULT 210.0,
			paper_height REAL NOT NULL DEFAULT 297.0,
			margin_top REAL NOT NULL DEFAULT 20.0,
			margin_bottom REAL NOT NULL DEFAULT 20.0,
			margin_left REAL NOT NULL DEFAULT 25.0,
			margin_right REAL NOT NULL DEFAULT 25.0,
			template_type TEXT NOT NULL DEFAULT 'lined',
			cell_size REAL NOT NULL DEFAULT 0.0,
			is_builtin INTEGER NOT NULL DEFAULT 0,
			table_data TEXT,
			created_at TEXT NOT NULL DEFAULT (datetime('now', 'localtime')),
			updated_at TEXT NOT NULL DEFAULT (datetime('now', 'localtime'))
		)`,
		`CREATE TABLE IF NOT EXISTS template_lines (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			template_id INTEGER NOT NULL,
			sort_order INTEGER NOT NULL DEFAULT 0,
			y REAL NOT NULL DEFAULT 0.0,
			x_start REAL NOT NULL DEFAULT 25.0,
			x_end REAL NOT NULL DEFAULT 185.0,
			line_type TEXT NOT NULL DEFAULT 'solid',
			FOREIGN KEY (template_id) REFERENCES templates(id) ON DELETE CASCADE
		)`,
		`CREATE TABLE IF NOT EXISTS custom_template_lines (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			template_id INTEGER NOT NULL,
			line_id TEXT NOT NULL,
			line_type TEXT NOT NULL,
			writable INTEGER NOT NULL DEFAULT 0,
			start_x REAL NOT NULL DEFAULT 0.0,
			start_y REAL NOT NULL DEFAULT 0.0,
			end_x REAL NOT NULL DEFAULT 0.0,
			end_y REAL NOT NULL DEFAULT 0.0,
			is_user_drawn INTEGER NOT NULL DEFAULT 1,
			style TEXT NOT NULL DEFAULT 'solid',
			FOREIGN KEY (template_id) REFERENCES templates(id) ON DELETE CASCADE
		)`,
		`CREATE TABLE IF NOT EXISTS tasks (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'pending',
			priority INTEGER NOT NULL DEFAULT 0,
			current_line INTEGER NOT NULL DEFAULT 0,
			total_lines INTEGER NOT NULL DEFAULT 0,
			gcode_text TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL DEFAULT (datetime('now', 'localtime')),
			updated_at TEXT NOT NULL DEFAULT (datetime('now', 'localtime'))
		)`,
		`CREATE TABLE IF NOT EXISTS firmware_params (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			device_id TEXT NOT NULL DEFAULT 'default',
			param_key INTEGER NOT NULL,
			param_value TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL DEFAULT (datetime('now', 'localtime')),
			UNIQUE(device_id, param_key)
		)`,
		`CREATE TABLE IF NOT EXISTS fonts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE,
			file_path TEXT NOT NULL DEFAULT '',
			em_size REAL NOT NULL DEFAULT 0.0,
			baseline REAL NOT NULL DEFAULT 0.0,
			char_count INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL DEFAULT (datetime('now', 'localtime'))
		)`,
		`CREATE TABLE IF NOT EXISTS write_pages (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id TEXT NOT NULL DEFAULT 'default',
			page_idx INTEGER NOT NULL DEFAULT 0,
			paper_width REAL NOT NULL DEFAULT 210.0,
			paper_height REAL NOT NULL DEFAULT 297.0,
			virtual_origin_x REAL NOT NULL DEFAULT 25.0,
			virtual_origin_y REAL NOT NULL DEFAULT 20.0,
			page_y_offset REAL NOT NULL DEFAULT 0.0,
			UNIQUE(project_id, page_idx)
		)`,
		`CREATE TABLE IF NOT EXISTS write_lines (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id TEXT NOT NULL DEFAULT 'default',
			page_idx INTEGER NOT NULL DEFAULT 0,
			line_idx INTEGER NOT NULL DEFAULT 0,
			y_top REAL NOT NULL DEFAULT 0.0,
			y_bottom REAL NOT NULL DEFAULT 0.0,
			x_start REAL NOT NULL DEFAULT 25.0,
			x_end REAL NOT NULL DEFAULT 185.0,
			line_type TEXT NOT NULL DEFAULT 'solid'
		)`,
		`CREATE TABLE IF NOT EXISTS write_chars (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id TEXT NOT NULL DEFAULT 'default',
			char_text TEXT NOT NULL DEFAULT '',
			unicode_codepoint INTEGER NOT NULL DEFAULT 0,
			char_index INTEGER NOT NULL DEFAULT 0,
			x REAL NOT NULL DEFAULT 0.0,
			y REAL NOT NULL DEFAULT 0.0,
			x_offset REAL NOT NULL DEFAULT 0.0,
			line_idx INTEGER NOT NULL DEFAULT 0,
			page_idx INTEGER NOT NULL DEFAULT 0,
			effective_font_size REAL NOT NULL DEFAULT 10.0,
			font_name TEXT NOT NULL DEFAULT '',
			font_size_override REAL NOT NULL DEFAULT 0.0,
			char_width REAL NOT NULL DEFAULT 0.0,
			char_spacing REAL NOT NULL DEFAULT 0.0,
			vertical_offset REAL NOT NULL DEFAULT 0.0,
			tilt_angle REAL NOT NULL DEFAULT 0.0,
			segments_json TEXT NOT NULL DEFAULT '[]',
			char_type TEXT NOT NULL DEFAULT 'char'
		)`,
		`CREATE INDEX IF NOT EXISTS idx_presets_category ON presets(category)`,
		`CREATE INDEX IF NOT EXISTS idx_template_lines_template ON template_lines(template_id)`,
		`CREATE INDEX IF NOT EXISTS idx_tasks_status ON tasks(status)`,
		`CREATE INDEX IF NOT EXISTS idx_firmware_params_device ON firmware_params(device_id)`,
		`CREATE INDEX IF NOT EXISTS idx_write_pages_project ON write_pages(project_id, page_idx)`,
		`CREATE INDEX IF NOT EXISTS idx_write_lines_project ON write_lines(project_id, page_idx, line_idx)`,
		`CREATE INDEX IF NOT EXISTS idx_write_chars_project ON write_chars(project_id, page_idx, line_idx, char_index)`,
		`CREATE INDEX IF NOT EXISTS idx_custom_template_lines ON custom_template_lines(template_id)`,
	}
	for _, q := range stmts {
		if _, err := s.db.Exec(q); err != nil {
			return fmt.Errorf("init schema: %w", err)
		}
	}
	// table_data column may be missing in older DBs.
	if _, err := s.db.Exec(`ALTER TABLE templates ADD COLUMN table_data TEXT`); err != nil {
		// Column already exists: ignore.
		_ = err
	}
	return nil
}

/* ───────────────────────── templates ───────────────────────── */

// TemplateRecord is a full template row plus child lines.
type TemplateRecord struct {
	ID          int64
	Name        string
	PaperWidth  float64
	PaperHeight float64
	MarginTop   float64
	MarginBottom float64
	MarginLeft  float64
	MarginRight float64
	TemplateType string
	CellSize    float64
	IsBuiltin   bool
	TableData   *string
	Lines       []engine.TemplateLine
	CustomLines []engine.CustomLine
}

// DeprecatedBuiltins must be purged when they are still flagged as builtins.
var DeprecatedBuiltins = []string{"空白", "答题卡", "方格本", "横线本", "信纸"}

// InitBuiltinTemplates upserts the 4 built-in templates every launch and removes deprecated ones.
func (s *Store) InitBuiltinTemplates() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, name := range DeprecatedBuiltins {
		var id int64
		var isBuiltin int
		err := s.db.QueryRow(`SELECT id, is_builtin FROM templates WHERE name = ?`, name).Scan(&id, &isBuiltin)
		if err == nil && isBuiltin != 0 {
			_, _ = s.db.Exec(`DELETE FROM template_lines WHERE template_id = ?`, id)
			_, _ = s.db.Exec(`DELETE FROM custom_template_lines WHERE template_id = ?`, id)
			_, _ = s.db.Exec(`DELETE FROM templates WHERE id = ?`, id)
		}
	}
	for _, t := range engine.BuiltinTemplates() {
		rec := TemplateRecord{
			Name: t.Name, PaperWidth: t.PaperWidth, PaperHeight: t.PaperHeight,
			MarginTop: t.MarginTop, MarginBottom: t.MarginBottom,
			MarginLeft: t.MarginLeft, MarginRight: t.MarginRight,
			TemplateType: t.TemplateType, CellSize: t.ColSpacing, IsBuiltin: true,
			Lines: t.Lines,
		}
		if err := s.saveTemplateLocked(rec); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) saveTemplateLocked(rec TemplateRecord) error {
	var existingID int64
	err := s.db.QueryRow(`SELECT id FROM templates WHERE name = ?`, rec.Name).Scan(&existingID)
	var tableDataJSON interface{}
	if rec.TableData != nil {
		tableDataJSON = *rec.TableData
	}
	if err == nil {
		_, err = s.db.Exec(`UPDATE templates SET paper_width=?, paper_height=?, margin_top=?, margin_bottom=?,
			margin_left=?, margin_right=?, template_type=?, cell_size=?, is_builtin=?, table_data=?,
			updated_at=datetime('now','localtime') WHERE id=?`,
			rec.PaperWidth, rec.PaperHeight, rec.MarginTop, rec.MarginBottom,
			rec.MarginLeft, rec.MarginRight, rec.TemplateType, rec.CellSize,
			boolInt(rec.IsBuiltin), tableDataJSON, existingID)
		if err != nil {
			return err
		}
		_, _ = s.db.Exec(`DELETE FROM template_lines WHERE template_id = ?`, existingID)
		_, _ = s.db.Exec(`DELETE FROM custom_template_lines WHERE template_id = ?`, existingID)
		rec.ID = existingID
	} else {
		res, err := s.db.Exec(`INSERT INTO templates (name, paper_width, paper_height, margin_top, margin_bottom,
			margin_left, margin_right, template_type, cell_size, is_builtin, table_data)
			VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
			rec.Name, rec.PaperWidth, rec.PaperHeight, rec.MarginTop, rec.MarginBottom,
			rec.MarginLeft, rec.MarginRight, rec.TemplateType, rec.CellSize,
			boolInt(rec.IsBuiltin), tableDataJSON)
		if err != nil {
			return err
		}
		rec.ID, _ = res.LastInsertId()
	}
	for i, l := range rec.Lines {
		_, err = s.db.Exec(`INSERT INTO template_lines (template_id, sort_order, y, x_start, x_end, line_type)
			VALUES (?,?,?,?,?,?)`, rec.ID, i, l.Y, l.XStart, l.XEnd, l.LineType)
		if err != nil {
			return err
		}
	}
	for _, cl := range rec.CustomLines {
		_, err = s.db.Exec(`INSERT INTO custom_template_lines (template_id, line_id, line_type, writable,
			start_x, start_y, end_x, end_y, is_user_drawn, style) VALUES (?,?,?,?,?,?,?,?,?,?)`,
			rec.ID, cl.LineID, cl.LineType, boolInt(cl.Writable),
			cl.StartX, cl.StartY, cl.EndX, cl.EndY, boolInt(cl.IsUserDrawn), cl.Style)
		if err != nil {
			return err
		}
	}
	return nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// SaveTemplate saves a PaperTemplate (builtin or custom) into the DB.
func (s *Store) SaveTemplate(t engine.PaperTemplate, isBuiltin bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec := TemplateRecord{
		Name: t.Name, PaperWidth: t.PaperWidth, PaperHeight: t.PaperHeight,
		MarginTop: t.MarginTop, MarginBottom: t.MarginBottom,
		MarginLeft: t.MarginLeft, MarginRight: t.MarginRight,
		TemplateType: t.TemplateType, CellSize: t.ColSpacing, IsBuiltin: isBuiltin,
		Lines: t.Lines, CustomLines: engine.CustomLinesFromRaw(t.CustomLinesData),
	}
	if t.TableData != nil {
		b, err := json.Marshal(t.TableData)
		if err != nil {
			return err
		}
		sd := string(b)
		rec.TableData = &sd
	}
	return s.saveTemplateLocked(rec)
}

// GetTemplate loads a template by name (nil if not found).
func (s *Store) GetTemplate(name string) (*engine.PaperTemplate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.getTemplateLocked(name)
}

func (s *Store) getTemplateLocked(name string) (*engine.PaperTemplate, error) {
	var id int64
	var t engine.PaperTemplate
	var tableData sql.NullString
	var isBuiltin int
	err := s.db.QueryRow(`SELECT id, paper_width, paper_height, margin_top, margin_bottom,
		margin_left, margin_right, template_type, cell_size, is_builtin, table_data
		FROM templates WHERE name = ?`, name).
		Scan(&id, &t.PaperWidth, &t.PaperHeight, &t.MarginTop, &t.MarginBottom,
			&t.MarginLeft, &t.MarginRight, &t.TemplateType, &t.ColSpacing, &isBuiltin, &tableData)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(tableData.String) != "" && tableData.Valid {
		var m map[string]interface{}
		if json.Unmarshal([]byte(tableData.String), &m) == nil {
			t.TableData = m
		}
	}
	rows, err := s.db.Query(`SELECT y, x_start, x_end, line_type FROM template_lines WHERE template_id = ? ORDER BY sort_order`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var l engine.TemplateLine
		if err := rows.Scan(&l.Y, &l.XStart, &l.XEnd, &l.LineType); err == nil {
			t.Lines = append(t.Lines, l)
		}
	}
	_ = rows.Close()
	crows, err := s.db.Query(`SELECT line_id, line_type, writable, start_x, start_y, end_x, end_y, is_user_drawn, style
		FROM custom_template_lines WHERE template_id = ?`, id)
	if err != nil {
		return nil, err
	}
	var customs []engine.CustomLine
	for crows.Next() {
		var cl engine.CustomLine
		var writable, userDrawn int
		if err := crows.Scan(&cl.LineID, &cl.LineType, &writable, &cl.StartX, &cl.StartY, &cl.EndX, &cl.EndY, &userDrawn, &cl.Style); err == nil {
			cl.Writable = writable != 0
			cl.IsUserDrawn = userDrawn != 0
			customs = append(customs, cl)
		}
	}
	_ = crows.Close()
	if len(customs) > 0 {
		t.CustomLinesData = engine.CustomLinesToRaw(customs)
	}
	if t.TemplateType == "" {
		t.TemplateType = "lined"
	}
	t.Name = name
	t.PageCount = 1
	return &t, nil
}

// TemplateRooms is a lightweight row for lists/combos.
type TemplateRow struct {
	Name      string `json:"name"`
	Type      string `json:"template_type"`
	IsBuiltin bool   `json:"is_builtin"`
	CellSize  float64 `json:"cell_size"`
}

// TemplateNames returns template names ordered builtins first, then by name.
func (s *Store) TemplateNames() ([]TemplateRow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT name, template_type, is_builtin, cell_size FROM templates ORDER BY is_builtin DESC, name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TemplateRow
	for rows.Next() {
		var r TemplateRow
		var b int
		if err := rows.Scan(&r.Name, &r.Type, &b, &r.CellSize); err == nil {
			r.IsBuiltin = b != 0
			out = append(out, r)
		}
	}
	return out, rows.Err()
}

// AllTemplates loads every template record (used by the template manager UI).
func (s *Store) AllTemplates() ([]engine.PaperTemplate, error) {
	names, err := s.TemplateNames()
	if err != nil {
		return nil, err
	}
	var out []engine.PaperTemplate
	for _, n := range names {
		if t, err := s.GetTemplate(n.Name); err == nil && t != nil {
			out = append(out, *t)
		}
	}
	return out, nil
}

// DeleteCustomTemplate removes a non-builtin template.
func (s *Store) DeleteCustomTemplate(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var id int64
	var isBuiltin int
	err := s.db.QueryRow(`SELECT id, is_builtin FROM templates WHERE name = ?`, name).Scan(&id, &isBuiltin)
	if err != nil || isBuiltin != 0 {
		return nil
	}
	_, _ = s.db.Exec(`DELETE FROM template_lines WHERE template_id = ?`, id)
	_, _ = s.db.Exec(`DELETE FROM custom_template_lines WHERE template_id = ?`, id)
	_, err = s.db.Exec(`DELETE FROM templates WHERE id = ?`, id)
	return err
}

/* ───────────────────────── presets ───────────────────────── */

// Preset mirrors presets table row.
type Preset struct {
	Name      string `json:"name"`
	Category  string `json:"category"`
	IsBuiltin bool   `json:"is_builtin"`
	ParamsJSON string `json:"params_json"`
}

// BuiltinPresets mirrors PresetManager.BUILTIN_PRESETS.
func BuiltinPresets() map[string]engine.WriteParams {
	p := func(fn func(*engine.WriteParams)) engine.WriteParams {
		w := engine.DefaultWriteParams()
		fn(&w)
		return w
	}
	return map[string]engine.WriteParams{
		"默认":   p(func(w *engine.WriteParams) {}),
		"快速书写": p(func(w *engine.WriteParams) { w.Speed = 2500 }),
		"精细书写": p(func(w *engine.WriteParams) { w.Speed = 800; w.FontSize = 8.0 }),
		"手写风格": p(func(w *engine.WriteParams) { w.Speed = 1200; w.TiltAngleMin = 2.0; w.TiltAngleMax = 4.0 }),
		"工整楷书": p(func(w *engine.WriteParams) { w.Speed = 1000; w.FontSize = 10.0 }),
	}
}

// InitPresets inserts builtin presets that do not exist yet.
func (s *Store) InitPresets() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for name, params := range BuiltinPresets() {
		var cnt int
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM presets WHERE name = ?`, name).Scan(&cnt)
		if cnt > 0 {
			continue
		}
		raw, err := json.Marshal(params)
		if err != nil {
			return err
		}
		_, err = s.db.Exec(`INSERT INTO presets (name, category, is_builtin, params_json) VALUES (?, ?, 1, ?)`,
			name, "内置", string(raw))
		if err != nil {
			return err
		}
	}
	return nil
}

// SetPreset saves or updates a preset.
func (s *Store) SetPreset(name string, params engine.WriteParams, category string, isBuiltin bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if category == "" {
		category = "自定义"
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO presets (name, category, is_builtin, params_json, updated_at)
		VALUES (?, ?, ?, ?, datetime('now','localtime'))
		ON CONFLICT(name) DO UPDATE SET params_json=excluded.params_json, category=excluded.category,
		updated_at=datetime('now','localtime')`, name, category, boolInt(isBuiltin), string(raw))
	return err
}

// GetPreset loads a preset's parameters.
func (s *Store) GetPreset(name string) (*engine.WriteParams, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var raw string
	err := s.db.QueryRow(`SELECT params_json FROM presets WHERE name = ?`, name).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p := engine.DefaultWriteParams()
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return nil, err
	}
	if p.PunctSettings.Rules == nil {
		p.PunctSettings.Rules = engine.DefaultPunctRules()
	}
	return &p, nil
}

// PresetList returns presets ordered builtins first.
func (s *Store) PresetList() ([]Preset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT name, category, is_builtin, params_json FROM presets ORDER BY is_builtin DESC, name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Preset
	for rows.Next() {
		var p Preset
		var b int
		if err := rows.Scan(&p.Name, &p.Category, &b, &p.ParamsJSON); err == nil {
			p.IsBuiltin = b != 0
			out = append(out, p)
		}
	}
	return out, rows.Err()
}

// DeletePreset removes a non-builtin preset.
func (s *Store) DeletePreset(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM presets WHERE name = ? AND is_builtin = 0`, name)
	return err
}

/* ───────────────────────── firmware params ───────────────────────── */

// FirmwareParamGetAll returns stored device params.
func (s *Store) FirmwareParamGetAll(deviceID string) (map[int]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if deviceID == "" {
		deviceID = "default"
	}
	rows, err := s.db.Query(`SELECT param_key, param_value FROM firmware_params WHERE device_id = ?`, deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]string{}
	for rows.Next() {
		var k int
		var v string
		if err := rows.Scan(&k, &v); err == nil {
			out[k] = v
		}
	}
	return out, rows.Err()
}

// FirmwareParamSet stores one firmware param.
func (s *Store) FirmwareParamSet(key int, value string, deviceID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if deviceID == "" {
		deviceID = "default"
	}
	_, err := s.db.Exec(`INSERT INTO firmware_params (device_id, param_key, param_value, updated_at)
		VALUES (?, ?, ?, datetime('now','localtime'))
		ON CONFLICT(device_id, param_key) DO UPDATE SET param_value=excluded.param_value,
		updated_at=datetime('now','localtime')`, deviceID, key, value)
	return err
}

/* ───────────────────────── fonts index ───────────────────────── */

// FontRegister upserts the fonts index row.
func (s *Store) FontRegister(name, path string, emSize, baseline float64, charCount int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`INSERT INTO fonts (name, file_path, em_size, baseline, char_count)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(name) DO UPDATE SET file_path=excluded.file_path, em_size=excluded.em_size,
		baseline=excluded.baseline, char_count=excluded.char_count`, name, path, emSize, baseline, charCount)
	return err
}

// Touch keeps the timestamp helper referenced for future write-log features.
func Touch() string {
	return time.Now().Format(time.RFC3339)
}
