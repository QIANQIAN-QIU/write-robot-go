export namespace engine {
	
	export class AxisConfig {
	    up: string;
	    right: string;
	    invert_z: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AxisConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.up = source["up"];
	        this.right = source["right"];
	        this.invert_z = source["invert_z"];
	    }
	}
	export class CharAdjustment {
	    char: string;
	    font_name: string;
	    font_path: string;
	    font_size: number;
	    scale_x: number;
	    scale_y: number;
	    rotation: number;
	    offset_x: number;
	    offset_y: number;
	
	    static createFrom(source: any = {}) {
	        return new CharAdjustment(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.char = source["char"];
	        this.font_name = source["font_name"];
	        this.font_path = source["font_path"];
	        this.font_size = source["font_size"];
	        this.scale_x = source["scale_x"];
	        this.scale_y = source["scale_y"];
	        this.rotation = source["rotation"];
	        this.offset_x = source["offset_x"];
	        this.offset_y = source["offset_y"];
	    }
	}
	export class CustomLine {
	    line_id: string;
	    line_type: string;
	    writable: boolean;
	    start_x: number;
	    start_y: number;
	    end_x: number;
	    end_y: number;
	    is_user_drawn: boolean;
	    style: string;
	
	    static createFrom(source: any = {}) {
	        return new CustomLine(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.line_id = source["line_id"];
	        this.line_type = source["line_type"];
	        this.writable = source["writable"];
	        this.start_x = source["start_x"];
	        this.start_y = source["start_y"];
	        this.end_x = source["end_x"];
	        this.end_y = source["end_y"];
	        this.is_user_drawn = source["is_user_drawn"];
	        this.style = source["style"];
	    }
	}
	export class DeformParams {
	    basic_deform_enabled: boolean;
	    char_fat_thin: number;
	    char_tall_short: number;
	    char_rotation: number;
	    stroke_deform: number;
	    random_remove_tail: boolean;
	    shape_deform_enabled: boolean;
	    shape_deform_level: number;
	
	    static createFrom(source: any = {}) {
	        return new DeformParams(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.basic_deform_enabled = source["basic_deform_enabled"];
	        this.char_fat_thin = source["char_fat_thin"];
	        this.char_tall_short = source["char_tall_short"];
	        this.char_rotation = source["char_rotation"];
	        this.stroke_deform = source["stroke_deform"];
	        this.random_remove_tail = source["random_remove_tail"];
	        this.shape_deform_enabled = source["shape_deform_enabled"];
	        this.shape_deform_level = source["shape_deform_level"];
	    }
	}
	export class FirmwareParamDef {
	    key: number;
	    name: string;
	    default: number;
	    value_type: string;
	    min_val: number;
	    max_val: number;
	    step: number;
	    suffix: string;
	    description: string;
	    group: string;
	
	    static createFrom(source: any = {}) {
	        return new FirmwareParamDef(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.name = source["name"];
	        this.default = source["default"];
	        this.value_type = source["value_type"];
	        this.min_val = source["min_val"];
	        this.max_val = source["max_val"];
	        this.step = source["step"];
	        this.suffix = source["suffix"];
	        this.description = source["description"];
	        this.group = source["group"];
	    }
	}
	export class FontInfo {
	    path: string;
	    name: string;
	    version: number;
	    em_size: number;
	    num_chars: number;
	    valid: boolean;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new FontInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.version = source["version"];
	        this.em_size = source["em_size"];
	        this.num_chars = source["num_chars"];
	        this.valid = source["valid"];
	        this.error = source["error"];
	    }
	}
	export class FontMixConfig {
	    font_name: string;
	    font_path: string;
	    ratio: number;
	    individual_size: number;
	
	    static createFrom(source: any = {}) {
	        return new FontMixConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.font_name = source["font_name"];
	        this.font_path = source["font_path"];
	        this.ratio = source["ratio"];
	        this.individual_size = source["individual_size"];
	    }
	}
	export class GRBLStatus {
	    connected: boolean;
	    port: string;
	    baud: number;
	    status: string;
	    sending: boolean;
	    paused: boolean;
	    sent: number;
	    total: number;
	    x: number;
	    y: number;
	    z: number;
	
	    static createFrom(source: any = {}) {
	        return new GRBLStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connected = source["connected"];
	        this.port = source["port"];
	        this.baud = source["baud"];
	        this.status = source["status"];
	        this.sending = source["sending"];
	        this.paused = source["paused"];
	        this.sent = source["sent"];
	        this.total = source["total"];
	        this.x = source["x"];
	        this.y = source["y"];
	        this.z = source["z"];
	    }
	}
	export class LayoutParams {
	    cn_char_spacing_min: number;
	    cn_char_spacing_max: number;
	    en_char_spacing_min: number;
	    en_char_spacing_max: number;
	    cn_space_width_min: number;
	    cn_space_width_max: number;
	    en_space_width_min: number;
	    en_space_width_max: number;
	    first_line_indent: number;
	    first_line_indent_enabled: boolean;
	    vertical_offset_min: number;
	    vertical_offset_max: number;
	    smart_offset_enabled: boolean;
	    path_mode: string;
	    first_char_no_align: boolean;
	    first_char_offset_min: number;
	    first_char_offset_max: number;
	    tab_width_min: number;
	    tab_width_max: number;
	
	    static createFrom(source: any = {}) {
	        return new LayoutParams(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.cn_char_spacing_min = source["cn_char_spacing_min"];
	        this.cn_char_spacing_max = source["cn_char_spacing_max"];
	        this.en_char_spacing_min = source["en_char_spacing_min"];
	        this.en_char_spacing_max = source["en_char_spacing_max"];
	        this.cn_space_width_min = source["cn_space_width_min"];
	        this.cn_space_width_max = source["cn_space_width_max"];
	        this.en_space_width_min = source["en_space_width_min"];
	        this.en_space_width_max = source["en_space_width_max"];
	        this.first_line_indent = source["first_line_indent"];
	        this.first_line_indent_enabled = source["first_line_indent_enabled"];
	        this.vertical_offset_min = source["vertical_offset_min"];
	        this.vertical_offset_max = source["vertical_offset_max"];
	        this.smart_offset_enabled = source["smart_offset_enabled"];
	        this.path_mode = source["path_mode"];
	        this.first_char_no_align = source["first_char_no_align"];
	        this.first_char_offset_min = source["first_char_offset_min"];
	        this.first_char_offset_max = source["first_char_offset_max"];
	        this.tab_width_min = source["tab_width_min"];
	        this.tab_width_max = source["tab_width_max"];
	    }
	}
	export class MissingChar {
	    char: string;
	    code_point: number;
	    is_punct: boolean;
	    available_fonts: string[];
	    similar_puncts: string[];
	
	    static createFrom(source: any = {}) {
	        return new MissingChar(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.char = source["char"];
	        this.code_point = source["code_point"];
	        this.is_punct = source["is_punct"];
	        this.available_fonts = source["available_fonts"];
	        this.similar_puncts = source["similar_puncts"];
	    }
	}
	export class TemplateLine {
	    y: number;
	    x_start: number;
	    x_end: number;
	    line_type: string;
	
	    static createFrom(source: any = {}) {
	        return new TemplateLine(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.y = source["y"];
	        this.x_start = source["x_start"];
	        this.x_end = source["x_end"];
	        this.line_type = source["line_type"];
	    }
	}
	export class PaperTemplate {
	    name: string;
	    paper_width: number;
	    paper_height: number;
	    margin_top: number;
	    margin_bottom: number;
	    margin_left: number;
	    margin_right: number;
	    template_type: string;
	    col_spacing: number;
	    lines: TemplateLine[];
	    custom_lines_data: any[];
	    table_data: Record<string, any>;
	    page_count?: number;
	
	    static createFrom(source: any = {}) {
	        return new PaperTemplate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.paper_width = source["paper_width"];
	        this.paper_height = source["paper_height"];
	        this.margin_top = source["margin_top"];
	        this.margin_bottom = source["margin_bottom"];
	        this.margin_left = source["margin_left"];
	        this.margin_right = source["margin_right"];
	        this.template_type = source["template_type"];
	        this.col_spacing = source["col_spacing"];
	        this.lines = this.convertValues(source["lines"], TemplateLine);
	        this.custom_lines_data = source["custom_lines_data"];
	        this.table_data = source["table_data"];
	        this.page_count = source["page_count"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PunctRule {
	    scale: number;
	    alignment: number;
	
	    static createFrom(source: any = {}) {
	        return new PunctRule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.scale = source["scale"];
	        this.alignment = source["alignment"];
	    }
	}
	export class PunctSettings {
	    rules: Record<string, PunctRule>;
	
	    static createFrom(source: any = {}) {
	        return new PunctSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rules = this.convertValues(source["rules"], PunctRule, true);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Segment {
	    x1: number;
	    y1: number;
	    x2: number;
	    y2: number;
	    draw: number;
	
	    static createFrom(source: any = {}) {
	        return new Segment(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.x1 = source["x1"];
	        this.y1 = source["y1"];
	        this.x2 = source["x2"];
	        this.y2 = source["y2"];
	        this.draw = source["draw"];
	    }
	}
	export class WriteParams {
	    speed: number;
	    pen_down_z: number;
	    pen_up_z: number;
	    z_speed: number;
	    z_speed_enabled: boolean;
	    tilt_angle_min: number;
	    tilt_angle_max: number;
	    font_size: number;
	    unified_font_size: boolean;
	    line_spacing: number;
	    char_spacing: number;
	    rotate_180: boolean;
	    rotate_odd_pages: boolean;
	    rotate_even_pages: boolean;
	    rotate_mode: number;
	    layout: LayoutParams;
	    deform: DeformParams;
	    punct_settings: PunctSettings;
	
	    static createFrom(source: any = {}) {
	        return new WriteParams(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.speed = source["speed"];
	        this.pen_down_z = source["pen_down_z"];
	        this.pen_up_z = source["pen_up_z"];
	        this.z_speed = source["z_speed"];
	        this.z_speed_enabled = source["z_speed_enabled"];
	        this.tilt_angle_min = source["tilt_angle_min"];
	        this.tilt_angle_max = source["tilt_angle_max"];
	        this.font_size = source["font_size"];
	        this.unified_font_size = source["unified_font_size"];
	        this.line_spacing = source["line_spacing"];
	        this.char_spacing = source["char_spacing"];
	        this.rotate_180 = source["rotate_180"];
	        this.rotate_odd_pages = source["rotate_odd_pages"];
	        this.rotate_even_pages = source["rotate_even_pages"];
	        this.rotate_mode = source["rotate_mode"];
	        this.layout = this.convertValues(source["layout"], LayoutParams);
	        this.deform = this.convertValues(source["deform"], DeformParams);
	        this.punct_settings = this.convertValues(source["punct_settings"], PunctSettings);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Settings {
	    write_params: WriteParams;
	    template_name: string;
	    preset_name: string;
	    axis_config: AxisConfig;
	    font_paths: string[];
	    font_mix: FontMixConfig[];
	    rendering_log: boolean;
	    auto_save_log: boolean;
	    vertical_alignment: number;
	    auto_delete_blank_pages: boolean;
	    auto_set_origin: boolean;
	    same_origin_for_rotation: boolean;
	    finish_action: string;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.write_params = this.convertValues(source["write_params"], WriteParams);
	        this.template_name = source["template_name"];
	        this.preset_name = source["preset_name"];
	        this.axis_config = this.convertValues(source["axis_config"], AxisConfig);
	        this.font_paths = source["font_paths"];
	        this.font_mix = this.convertValues(source["font_mix"], FontMixConfig);
	        this.rendering_log = source["rendering_log"];
	        this.auto_save_log = source["auto_save_log"];
	        this.vertical_alignment = source["vertical_alignment"];
	        this.auto_delete_blank_pages = source["auto_delete_blank_pages"];
	        this.auto_set_origin = source["auto_set_origin"];
	        this.same_origin_for_rotation = source["same_origin_for_rotation"];
	        this.finish_action = source["finish_action"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TableCell {
	    row: number;
	    col: number;
	    row_span: number;
	    col_span: number;
	
	    static createFrom(source: any = {}) {
	        return new TableCell(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.row = source["row"];
	        this.col = source["col"];
	        this.row_span = source["row_span"];
	        this.col_span = source["col_span"];
	    }
	}
	export class TableTemplateData {
	    rows: number[];
	    cols: number[];
	    margin_top: number;
	    margin_left: number;
	    merged_cells: TableCell[];
	    cell_alignments: Record<string, number>;
	
	    static createFrom(source: any = {}) {
	        return new TableTemplateData(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rows = source["rows"];
	        this.cols = source["cols"];
	        this.margin_top = source["margin_top"];
	        this.margin_left = source["margin_left"];
	        this.merged_cells = this.convertValues(source["merged_cells"], TableCell);
	        this.cell_alignments = source["cell_alignments"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	

}

export namespace main {
	
	export class PreviewRowStart {
	    line: number;
	    page_idx: number;
	    local_line: number;
	    offset: number;
	    x: number;
	    y: number;
	
	    static createFrom(source: any = {}) {
	        return new PreviewRowStart(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.line = source["line"];
	        this.page_idx = source["page_idx"];
	        this.local_line = source["local_line"];
	        this.offset = source["offset"];
	        this.x = source["x"];
	        this.y = source["y"];
	    }
	}
	export class PreviewChar {
	    char: string;
	    index: number;
	    x: number;
	    y: number;
	    width: number;
	    line: number;
	    type: string;
	
	    static createFrom(source: any = {}) {
	        return new PreviewChar(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.char = source["char"];
	        this.index = source["index"];
	        this.x = source["x"];
	        this.y = source["y"];
	        this.width = source["width"];
	        this.line = source["line"];
	        this.type = source["type"];
	    }
	}
	export class PreviewResult {
	    mode: string;
	    paper_width: number;
	    paper_height: number;
	    template_lines: engine.TemplateLine[];
	    custom_lines: engine.CustomLine[];
	    table_data?: engine.TableTemplateData;
	    segments: engine.Segment[];
	    bounds: number[];
	    char_count: number;
	    visible_chars: number;
	    line_count: number;
	    rows_per_page: number;
	    page_count: number;
	    text: string;
	    row_defs: number[][];
	    chars: PreviewChar[];
	    row_starts: PreviewRowStart[];
	
	    static createFrom(source: any = {}) {
	        return new PreviewResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.paper_width = source["paper_width"];
	        this.paper_height = source["paper_height"];
	        this.template_lines = this.convertValues(source["template_lines"], engine.TemplateLine);
	        this.custom_lines = this.convertValues(source["custom_lines"], engine.CustomLine);
	        this.table_data = this.convertValues(source["table_data"], engine.TableTemplateData);
	        this.segments = this.convertValues(source["segments"], engine.Segment);
	        this.bounds = source["bounds"];
	        this.char_count = source["char_count"];
	        this.visible_chars = source["visible_chars"];
	        this.line_count = source["line_count"];
	        this.rows_per_page = source["rows_per_page"];
	        this.page_count = source["page_count"];
	        this.text = source["text"];
	        this.row_defs = source["row_defs"];
	        this.chars = this.convertValues(source["chars"], PreviewChar);
	        this.row_starts = this.convertValues(source["row_starts"], PreviewRowStart);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PresetRow {
	    name: string;
	    category: string;
	    is_builtin: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PresetRow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.category = source["category"];
	        this.is_builtin = source["is_builtin"];
	    }
	}
	export class Bootstrap {
	    settings: engine.Settings;
	    fonts: engine.FontInfo[];
	    font_map: Record<string, string>;
	    font_mix: engine.FontMixConfig[];
	    templates: engine.PaperTemplate[];
	    template_rows: store.TemplateRow[];
	    presets: PresetRow[];
	    ports: string[];
	    text: string;
	    preview: PreviewResult;
	    device: engine.GRBLStatus;
	    data_dirs: Record<string, string>;
	    char_adjustments: Record<string, engine.CharAdjustment>;
	    char_sizes: Record<number, number>;
	    char_valigns: Record<number, number>;
	    distribute_ranges: number[][];
	    firmware_defs: engine.FirmwareParamDef[];
	    firmware_groups: string[];
	    firmware_values: Record<number, string>;
	    missing_chars: engine.MissingChar[];
	    writing_origin_set: boolean;
	    auto_set_origin: boolean;
	    same_origin_for_rotation: boolean;
	    page_count: number;
	    template_tables: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new Bootstrap(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.settings = this.convertValues(source["settings"], engine.Settings);
	        this.fonts = this.convertValues(source["fonts"], engine.FontInfo);
	        this.font_map = source["font_map"];
	        this.font_mix = this.convertValues(source["font_mix"], engine.FontMixConfig);
	        this.templates = this.convertValues(source["templates"], engine.PaperTemplate);
	        this.template_rows = this.convertValues(source["template_rows"], store.TemplateRow);
	        this.presets = this.convertValues(source["presets"], PresetRow);
	        this.ports = source["ports"];
	        this.text = source["text"];
	        this.preview = this.convertValues(source["preview"], PreviewResult);
	        this.device = this.convertValues(source["device"], engine.GRBLStatus);
	        this.data_dirs = source["data_dirs"];
	        this.char_adjustments = this.convertValues(source["char_adjustments"], engine.CharAdjustment, true);
	        this.char_sizes = source["char_sizes"];
	        this.char_valigns = source["char_valigns"];
	        this.distribute_ranges = source["distribute_ranges"];
	        this.firmware_defs = this.convertValues(source["firmware_defs"], engine.FirmwareParamDef);
	        this.firmware_groups = source["firmware_groups"];
	        this.firmware_values = source["firmware_values"];
	        this.missing_chars = this.convertValues(source["missing_chars"], engine.MissingChar);
	        this.writing_origin_set = source["writing_origin_set"];
	        this.auto_set_origin = source["auto_set_origin"];
	        this.same_origin_for_rotation = source["same_origin_for_rotation"];
	        this.page_count = source["page_count"];
	        this.template_tables = source["template_tables"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class CharSizeEntry {
	    offset: number;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new CharSizeEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.offset = source["offset"];
	        this.size = source["size"];
	    }
	}
	export class CharVAlignEntry {
	    offset: number;
	    v_align: number;
	
	    static createFrom(source: any = {}) {
	        return new CharVAlignEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.offset = source["offset"];
	        this.v_align = source["v_align"];
	    }
	}
	export class GCodeResult {
	    gcode: string;
	    line_count: number;
	    ink_length: number;
	    lifts: number;
	    outside_count: number;
	    max_deviation: number;
	    ink_segments: engine.Segment[];
	    bounds: number[];
	
	    static createFrom(source: any = {}) {
	        return new GCodeResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.gcode = source["gcode"];
	        this.line_count = source["line_count"];
	        this.ink_length = source["ink_length"];
	        this.lifts = source["lifts"];
	        this.outside_count = source["outside_count"];
	        this.max_deviation = source["max_deviation"];
	        this.ink_segments = this.convertValues(source["ink_segments"], engine.Segment);
	        this.bounds = source["bounds"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class MissingApplyResult {
	    preview: PreviewResult;
	    text: string;
	
	    static createFrom(source: any = {}) {
	        return new MissingApplyResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.preview = this.convertValues(source["preview"], PreviewResult);
	        this.text = source["text"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class OpenDocResult {
	    path: string;
	    kind: string;
	    text: string;
	    preview: PreviewResult;
	
	    static createFrom(source: any = {}) {
	        return new OpenDocResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.kind = source["kind"];
	        this.text = source["text"];
	        this.preview = this.convertValues(source["preview"], PreviewResult);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	
	
	export class WifiDevice {
	    ip: string;
	    port: number;
	    status: string;
	
	    static createFrom(source: any = {}) {
	        return new WifiDevice(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ip = source["ip"];
	        this.port = source["port"];
	        this.status = source["status"];
	    }
	}

}

export namespace store {
	
	export class TemplateRow {
	    name: string;
	    template_type: string;
	    is_builtin: boolean;
	    cell_size: number;
	
	    static createFrom(source: any = {}) {
	        return new TemplateRow(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.template_type = source["template_type"];
	        this.is_builtin = source["is_builtin"];
	        this.cell_size = source["cell_size"];
	    }
	}

}

