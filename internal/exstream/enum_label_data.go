package exstream

import (
	"strconv"
	"strings"
)

type kindLabels struct {
	properties         map[string]string
	enums              map[string]map[string]string
	enumFuncs          map[string]func(string) string
	propertyFunc       func(string) string
	enumFunc           func(string, string) string
	normalizeEnumCodes bool
}

func (labels kindLabels) propertyName(column string) string {
	if labels.propertyFunc != nil {
		if name := labels.propertyFunc(column); name != "" {
			return name
		}
	}
	if name := labels.properties[column]; name != "" {
		return name
	}
	return strings.ToLower(column)
}

func (labels kindLabels) enumLabel(column, code string) string {
	code = strings.TrimSpace(code)
	if code == "" {
		return ""
	}
	if label := labels.enums[column][code]; label != "" {
		return label
	}
	if labels.normalizeEnumCodes {
		normalized := normalizedBoolCode(code)
		if normalized != code {
			if label := labels.enums[column][normalized]; label != "" {
				return label
			}
		}
	}
	if labelFunc := labels.enumFuncs[column]; labelFunc != nil {
		return labelFunc(code)
	}
	if labels.enumFunc != nil {
		return labels.enumFunc(column, code)
	}
	return ""
}

func supportObjectEnumLabel(kind, column, code string) string {
	labels, ok := supportObjectLabels[kind]
	if !ok {
		return ""
	}
	return labels.enumLabel(column, code)
}

func supportObjectPropertyName(kind, column string) string {
	labels, ok := supportObjectLabels[kind]
	if !ok {
		return strings.ToLower(column)
	}
	return labels.propertyName(column)
}

func pageBoolEnumLabel(code string) string {
	return pageEnumLabel("BOOL", code)
}

func normalizedPageBoolEnumLabel(code string) string {
	return pageEnumLabel("BOOL", normalizedBoolCode(code))
}

func pageAccessLanguageEnumLabel(code string) string {
	return pageEnumLabel("ACCESS_LANG_OPTION", code)
}

func componentTypeEnumLabel(code string) string {
	return componentTypeLabel(code)
}

func variableEnumValueLabel(code string) string {
	return variableEnumLabel("TRACELEVEL", code)
}

func fontFaceDynamicPropertyName(column string) string {
	if strings.HasPrefix(column, "SIZE") && len(column) > len("SIZE") {
		return "size_" + strings.TrimPrefix(column, "SIZE")
	}
	return ""
}

func ordinalEnum(labels []string) func(string) string {
	return func(code string) string {
		return labelFromCodeOrText(code, labels)
	}
}

func numericEnum(maximum int) func(string) string {
	return func(code string) string {
		trimmed := strings.TrimSpace(code)
		value, err := strconv.Atoi(trimmed)
		if err != nil || value < 0 || value > maximum {
			return ""
		}
		if value == 0 {
			return "auto"
		}
		return strconv.Itoa(value)
	}
}

var supportObjectLabels = map[string]kindLabels{
	"cascading_stylesheet": {
		properties: map[string]string{
			"TEST_FILE_NAME": "test_file_name",
			"PROD_FILE_NAME": "production_file_name",
			"STORAGE_TYPE":   "storage_type",
			"INSERTION_TYPE": "css_insertion_type",
		},
		enums: map[string]map[string]string{
			"STORAGE_TYPE": {
				"0": "file",
				"1": "user-content",
			},
			"INSERTION_TYPE": {
				"0": "none",
				"1": "inline",
				"2": "internal",
			},
		},
	},
	"design_layer": {
		properties: map[string]string{
			"EUSE":             "use",
			"ELIVEVISIBILITY":  "live_visibility",
			"ELIVEPRINTVISIB":  "live_print_visibility",
			"QUICKFIX_STATUS":  "quickfix_status",
			"QUICKFIX_VERSION": "quickfix_version",
		},
		enums: map[string]map[string]string{
			"EUSE": {
				"1": "optional",
				"2": "required",
			},
			"ELIVEVISIBILITY": {
				"0": "false",
				"1": "true",
			},
			"ELIVEPRINTVISIB": {
				"0": "false",
				"1": "true",
			},
		},
	},
	"named_color": {
		properties: map[string]string{
			"ECOLORTYPE":     "color_type",
			"COLOR_TYPE":     "color_type",
			"COLORVALUE":     "color_value",
			"COLOR_NAME":     "color_name",
			"SPOT_TINT_PERC": "spot_tint_percent",
			"IS_SPOT_BASE":   "spot_base",
		},
		enumFunc: colorResourceEnumLabel,
	},
	"color_family": {
		properties: map[string]string{
			"COLOR_TYPE":  "color_type",
			"ECOLORMODEL": "color_model",
			"COLORVALUE":  "color_value",
		},
		enumFunc: colorResourceEnumLabel,
	},
	"font_face": {
		properties: map[string]string{
			"FONTAVAILABLE":      "font_available",
			"SIZERESTRICTED":     "size_restricted",
			"ALLOWBOLD":          "allow_bold",
			"ALLOWITALIC":        "allow_italic",
			"ALLOWUNDERLINE":     "allow_underline",
			"ALLOWSTRIKETHRU":    "allow_strikethrough",
			"RESOURCEPREFIX":     "resource_prefix",
			"SPECIALTYPE":        "special_type",
			"LDCUSTOM":           "live_data_custom",
			"USE_HTML_FALLBACK":  "use_html_fallback",
			"HTML_FALLBACK_FONT": "html_fallback_font",
			"HTML_GENERIC_FONT":  "html_generic_font",
		},
		propertyFunc: fontFaceDynamicPropertyName,
		enumFuncs: map[string]func(string) string{
			"FONTAVAILABLE":     boolCodeLabel,
			"SIZERESTRICTED":    boolCodeLabel,
			"ALLOWBOLD":         boolCodeLabel,
			"ALLOWITALIC":       boolCodeLabel,
			"ALLOWUNDERLINE":    boolCodeLabel,
			"ALLOWSTRIKETHRU":   boolCodeLabel,
			"LDCUSTOM":          boolCodeLabel,
			"USE_HTML_FALLBACK": boolCodeLabel,
		},
	},
	"search_key": {
		properties: map[string]string{
			"KEYCLASS":       "class",
			"KEYNAME":        "key_name",
			"STATICVALUE":    "static_value",
			"KEYTYPE":        "key_type",
			"KEYPLACEMENT":   "placement",
			"KEYPDL":         "pdl",
			"KEYMETHOD":      "method",
			"KEYTIMING":      "timing",
			"WHICHPAGES":     "which_pages",
			"KEYLENGTH":      "length",
			"NOTCREATEEMPTY": "not_create_empty",
			"INCLUDEBANNERS": "include_banners",
			"WHERE_INCLUDE":  "where_include",
		},
		enums: map[string]map[string]string{
			"KEYCLASS": {
				"0": "archive",
			},
			"KEYTYPE": {
				"0": "variable",
				"1": "static",
			},
			"KEYPLACEMENT": {
				"0": "document",
				"1": "page",
			},
			"KEYPDL": {
				"0": "all",
				"1": "pdf",
			},
			"KEYMETHOD": {
				"2": "locator",
			},
			"KEYTIMING": {
				"1": "after-compose",
			},
			"WHERE_INCLUDE": {
				"1": "include",
				"2": "archive",
			},
		},
		enumFuncs: map[string]func(string) string{
			"NOTCREATEEMPTY": boolCodeLabel,
			"INCLUDEBANNERS": boolCodeLabel,
		},
	},
	"campaign": {
		properties: map[string]string{
			"TYPE":             "campaign_type",
			"RUNPLAN":          "run_plan",
			"ALWAYSFIRST":      "always_first",
			"ALLMSGTOGETHER":   "all_messages_together",
			"EXCLUSIVITY":      "exclusivity",
			"MAXSENDS":         "max_times_to_send",
			"WASSENT":          "was_sent_times",
			"MAXTOTALTIMES":    "max_total_times",
			"MAXJOBTIMES":      "max_job_times",
			"TRACKINGLEVEL":    "tracking_level",
			"TARGET_METHOD":    "target_method",
			"TRACKBEGIN":       "track_begin",
			"TRACKEND":         "track_end",
			"USERSORT1":        "user_sort1",
			"USERSORT2":        "user_sort2",
			"USERSORT3":        "user_sort3",
			"PRIORITYTYPE":     "priority_type",
			"PRIORITY_FORMULA": "priority_formula",
			"UNTILRESPONSE":    "until_response",
			"ACTIVITYAFTER":    "activity_delay_type",
			"TARGETACTIVITY":   "target_activity",
			"INFILE":           "in_file",
			"RULETIMING":       "rule_timing",
			"WHICHDOCS":        "which_docs",
			"RULESECTION":      "rule_timing_section",
			"CANBEUSEDINLIVE":  "can_be_used_in_live",
		},
		enumFuncs: map[string]func(string) string{
			"TYPE":            ordinalEnum([]string{"always", "only-if-free", "filler", "must-go", "content-only", "exclude-all-if-no-teaser", "exclude-all-if-add-postage"}),
			"RUNPLAN":         ordinalEnum([]string{"always", "include-dates", "exclude-dates"}),
			"ALWAYSFIRST":     boolCodeLabel,
			"ALLMSGTOGETHER":  boolCodeLabel,
			"UNTILRESPONSE":   boolCodeLabel,
			"INFILE":          boolCodeLabel,
			"CANBEUSEDINLIVE": boolCodeLabel,
			"EXCLUSIVITY":     ordinalEnum([]string{"non-exclusive", "page", "sheet", "keep-together"}),
			"TRACKINGLEVEL":   ordinalEnum([]string{"none", "summary", "customer"}),
			"TARGET_METHOD":   ordinalEnum([]string{"all", "rule", "list", "activity", "complex"}),
			"PRIORITYTYPE":    ordinalEnum([]string{"constant", "rules"}),
			"ACTIVITYAFTER":   ordinalEnum([]string{"none", "times", "days"}),
			"TARGETACTIVITY":  ordinalEnum([]string{"none", "if-sent", "if-respond", "if-not-respond"}),
			"RULETIMING":      ordinalEnum([]string{"end", "beginning", "named-first", "named-all"}),
			"WHICHDOCS":       ordinalEnum([]string{"once", "copy", "current"}),
		},
	},
	"barcode": {
		properties: map[string]string{
			"TYPE":              "barcode_type",
			"ORIENTATION":       "orientation",
			"LOCATION_X":        "left",
			"LOCATION_Y":        "bottom",
			"BARCODE_USE":       "use",
			"MAPSTRING":         "map_string",
			"MAPBASE":           "map_base",
			"THICKBAR":          "thickness",
			"SPACEBAR":          "space",
			"HRITYPE":           "hri_type",
			"DESIGNSTR":         "design_sample",
			"HRI_X":             "hri_left",
			"HRI_Y":             "hri_bottom",
			"HRI_ORIENT":        "hri_orientation",
			"HRI_RELATIVE":      "hri_relative",
			"HRI_BCOCA":         "bcoca_hri",
			"HRI_BCOCA_NOASTER": "bcoca_no_asterisk",
			"CORNER":            "placement",
			"DMDATATYPE":        "dm_data_type",
			"DMERRORLEVEL":      "dm_error_level",
			"DMBLOCKSIZE":       "dm_pixel_size",
			"DMSIZEX":           "dm_width",
			"DMSIZEY":           "dm_height",
			"TYPETOMAKE":        "output_type",
			"ERRORLEVEL417":     "pdf417_error_level",
			"COMPACTION417":     "pdf417_compaction",
			"NUMCOLS417":        "pdf417_columns",
			"NUMROWS417":        "pdf417_rows",
			"BCOCA_CHECK_DIGIT": "bcoca_check_digit",
			"MODULEWIDTH":       "qr_module_width",
			"QRSYMBVERSION":     "qr_symbol_version",
			"QRERRORLEVEL":      "qr_error_level",
			"QRMASKPATTERN":     "qr_mask_pattern",
			"BDRAW_LINES":       "draw_lines",
			"BAR_SIZE_0":        "bar_size1",
			"BAR_SIZE_1":        "bar_size2",
			"BAR_SIZE_2":        "bar_size3",
			"BAR_SIZE_3":        "bar_size4",
			"SPACE_SIZE_0":      "space_size1",
			"SPACE_SIZE_1":      "space_size2",
			"SPACE_SIZE_2":      "space_size3",
			"SPACE_SIZE_3":      "space_size4",
			"WIDTH":             "bcoca_width",
		},
		enumFuncs: map[string]func(string) string{
			"TYPE":              ordinalEnum([]string{"omr", "3of9", "2of5", "postnet", "general", "gbr-omr", "data-matrix", "code128", "ean128", "japanese-postal", "modified-plessey", "upc", "pdf417", "qr-code", "four-state", "ean8"}),
			"ORIENTATION":       ordinalEnum([]string{"portrait", "landscape", "portrait-reversed", "landscape-reversed"}),
			"BARCODE_USE":       ordinalEnum([]string{"message", "page", "template", "all", "inserter"}),
			"TYPETOMAKE":        ordinalEnum([]string{"pdl-draw", "bcoca"}),
			"CORNER":            ordinalEnum([]string{"ulp", "ull"}),
			"DMDATATYPE":        ordinalEnum([]string{"full", "numeric", "upper-alpha", "upper-alpha-punc", "upper-alpha-num"}),
			"DMERRORLEVEL":      ordinalEnum([]string{"none", "10", "40", "50", "60", "70", "80", "90", "100", "110", "120", "130", "140", "200"}),
			"HRITYPE":           ordinalEnum([]string{"none", "above", "below", "position"}),
			"HRI_ORIENT":        ordinalEnum([]string{"portrait", "landscape", "portrait-reversed", "landscape-reversed"}),
			"ERRORLEVEL417":     ordinalEnum([]string{"10", "11", "12", "13", "14", "15", "16", "17", "18"}),
			"COMPACTION417":     ordinalEnum([]string{"text", "byte", "numeric", "mixed"}),
			"NUMCOLS417":        numericEnum(30),
			"QRSYMBVERSION":     numericEnum(40),
			"QRERRORLEVEL":      ordinalEnum([]string{"low", "medium", "quartil", "high"}),
			"QRMASKPATTERN":     barcodeMaskEnumLabel,
			"HRI_RELATIVE":      boolCodeLabel,
			"HRI_BCOCA":         boolCodeLabel,
			"HRI_BCOCA_NOASTER": boolCodeLabel,
			"BCOCA_CHECK_DIGIT": boolCodeLabel,
			"BDRAW_LINES":       boolCodeLabel,
		},
	},
	"output_device": {
		properties: map[string]string{
			"PDLTYPE":            "pdl_type",
			"COLORTYPE":          "color_type",
			"FILESUPPORT":        "file_support",
			"IMAGERES":           "image_resolution",
			"TEXTMODE":           "text_mode",
			"GROUPMODE":          "group_mode",
			"FONTMAPMODE":        "font_map_mode",
			"LANGLEVEL":          "language_level",
			"PDFCOMPRESS":        "pdf_compress",
			"PDFBINARY":          "pdf_binary",
			"PDFOUTLINE":         "pdf_outline",
			"INCSTDFONTS":        "include_standard_fonts",
			"COLORSPACE":         "color_space",
			"USEORIGINALIMG":     "use_original_images",
			"DRAWASIMAGE":        "draw_as_image",
			"SPOTCOLORS":         "spot_colors",
			"SPOTCONTROL":        "spot_control",
			"FORCECHARPOS":       "force_character_position",
			"IMAGEPROCESSING":    "image_processing",
			"OUTFORMATMODE":      "output_format_mode",
			"VARDISPLAYMODE":     "variable_display_mode",
			"TEXTPOSCALC":        "text_position_calculation",
			"TEXTPOSADJUST":      "text_position_adjustment",
			"LDFONTS":            "live_data_fonts",
			"LDINCIMAGES":        "live_data_include_images",
			"LDINCDATA":          "live_data_include_data",
			"LDALLOWEDUSE":       "live_data_allowed_use",
			"LDENCCONTENT":       "live_data_encrypt_content",
			"LDENCDATA":          "live_data_encrypt_data",
			"INCLUDERESUSED":     "include_resources_used",
			"SHOWBLACKLINES":     "show_black_lines",
			"HTMLREVISIONS":      "html_revisions",
			"HTMLGRAPHICS":       "html_graphics",
			"COMPONENT_FORMAT":   "component_format",
			"RUN_XSLT_ENGINE":    "run_xslt_engine",
			"OUTPUT_IMAGES":      "output_images",
			"USE_OBJ_STREAM":     "use_object_stream",
			"USE_CDATA":          "use_cdata",
			"XML_CELL_SEP_TYPE":  "xml_cell_separator_type",
			"XML_CELL_SEP_STR":   "xml_cell_separator_string",
			"XML_IMG_PATH_TYPE":  "xml_image_path_type",
			"XML_IMG_PATH_STR":   "xml_image_path_string",
			"VERSION_COMPATIBLE": "version_compatible",
			"ENABLE_ADV_METDATA": "enable_advanced_metadata",
			"CONTAINER_ONLY":     "container_only",
			"EMAIL_PLAIN_TEXT":   "email_plain_text",
			"HTML_VERSION":       "html_version",
			"CSS_FILE_PREFIX":    "css_file_prefix",
			"HTML_EMAIL_ALIGN":   "html_email_align",
			"EXTERNALJAVASCRIPT": "external_javascript",
			"HTML_PASSTHRU":      "html_passthrough",
			"PDF_SHOW_CUST_NUM":  "pdf_show_customer_number",
			"HTML_BGCOLORFILL":   "html_background_color_fill",
			"HTML_BGCOLOR":       "html_background_color",
			"HTML_BGCOLORTYPE":   "html_background_color_type",
			"GEN_ASIS_MEDIANAME": "generate_as_is_media_name",
		},
		enumFuncs: map[string]func(string) string{
			"DUPLEX":             pageBoolEnumLabel,
			"PDFCOMPRESS":        pageBoolEnumLabel,
			"PDFBINARY":          pageBoolEnumLabel,
			"PDFOUTLINE":         pageBoolEnumLabel,
			"INCSTDFONTS":        pageBoolEnumLabel,
			"RASTERIZE":          pageBoolEnumLabel,
			"USEORIGINALIMG":     pageBoolEnumLabel,
			"DRAWASIMAGE":        pageBoolEnumLabel,
			"SPOTCOLORS":         pageBoolEnumLabel,
			"FORCECHARPOS":       pageBoolEnumLabel,
			"OPTIMIZE":           pageBoolEnumLabel,
			"LDFONTS":            pageBoolEnumLabel,
			"LDINCIMAGES":        pageBoolEnumLabel,
			"LDINCDATA":          pageBoolEnumLabel,
			"LDENCCONTENT":       pageBoolEnumLabel,
			"LDENCDATA":          pageBoolEnumLabel,
			"INCLUDERESUSED":     pageBoolEnumLabel,
			"SHOWBLACKLINES":     pageBoolEnumLabel,
			"HTMLGRAPHICS":       pageBoolEnumLabel,
			"RUN_XSLT_ENGINE":    pageBoolEnumLabel,
			"OUTPUT_IMAGES":      pageBoolEnumLabel,
			"USE_OBJ_STREAM":     pageBoolEnumLabel,
			"USE_CDATA":          pageBoolEnumLabel,
			"ENABLE_ADV_METDATA": pageBoolEnumLabel,
			"CONTAINER_ONLY":     pageBoolEnumLabel,
			"EMAIL_PLAIN_TEXT":   pageBoolEnumLabel,
			"EXTERNALJAVASCRIPT": pageBoolEnumLabel,
			"HTML_PASSTHRU":      pageBoolEnumLabel,
			"PDF_SHOW_CUST_NUM":  pageBoolEnumLabel,
			"HTML_BGCOLORFILL":   pageBoolEnumLabel,
			"ACROFORM":           pageBoolEnumLabel,
		},
	},
	"paper_type": {
		properties: map[string]string{
			"SIZE_X":           "size_x",
			"SIZE_Y":           "size_y",
			"WEIGHT_AMT":       "weight_amount",
			"WEIGHT_UOM":       "weight_unit",
			"WEIGHT_SEL_TYPE":  "weight_selection_type",
			"COLORTYPE":        "color_type",
			"HTMLBACKGROUND":   "html_background",
			"HTMLBACKPOSITION": "html_background_position",
			"NUPCOUNT":         "n_up_count",
			"MEDIASOURCE":      "media_source",
			"FORMDEFNUP":       "form_def_nup",
			"VDXMEDIA":         "vdx_media",
			"DUPLEXSUFFIX":     "duplex_suffix",
			"PDFVTMEDIA":       "pdf_vt_media",
		},
		enumFuncs: map[string]func(string) string{
			"WEIGHT_SEL_TYPE": ordinalEnum([]string{"static", "variable-oz", "variable-grams"}),
			"FORMDEFNUP":      pageBoolEnumLabel,
			"DUPLEXSUFFIX":    pageBoolEnumLabel,
		},
	},
	"inserter": {
		properties: map[string]string{
			"BINACTION":       "bin_action",
			"ENVWEIGHT_AMT":   "weight_amount",
			"ENVWEIGHT_UOM":   "weight_unit",
			"BCSIDE1":         "barcode_side_1",
			"BCSIDE2":         "barcode_side_2",
			"BCSIDE3":         "barcode_side_3",
			"WEIGHT_SEL_TYPE": "weight_selection_type",
		},
		enumFuncs: map[string]func(string) string{
			"BINACTION":       ordinalEnum([]string{"ignore", "language-only", "electronic"}),
			"BCSIDE1":         ordinalEnum([]string{"front", "back", "both", "mup-even", "mup-odd", "mup12", "mup14", "mup23", "mup34", "mup1", "mup2", "mup3", "mup4"}),
			"BCSIDE2":         ordinalEnum([]string{"front", "back", "both", "mup-even", "mup-odd", "mup12", "mup14", "mup23", "mup34", "mup1", "mup2", "mup3", "mup4"}),
			"BCSIDE3":         ordinalEnum([]string{"front", "back", "both", "mup-even", "mup-odd", "mup12", "mup14", "mup23", "mup34", "mup1", "mup2", "mup3", "mup4"}),
			"WEIGHT_SEL_TYPE": ordinalEnum([]string{"static", "variable-oz", "variable-grams"}),
		},
	},
	"style_sheet": {
		properties: map[string]string{
			"STYLECONTROL": "style_control",
		},
		enumFuncs: map[string]func(string) string{
			"ENFORCED": normalizedPageBoolEnumLabel,
		},
	},
	"page_template": {
		properties: map[string]string{
			"PAGEORIENTATION":   "page_orientation",
			"PAGEPLACEMENT":     "page_placement",
			"ENABLECHECKSUM":    "enable_checksum",
			"TOPFLOWMARGIN":     "top_flow_margin",
			"CANSUBDIVIDE":      "can_subdivide",
			"MARGIN_TOP":        "margin_top",
			"MARGIN_RIGHT":      "margin_right",
			"MARGIN_BOTTOM":     "margin_bottom",
			"MARGIN_LEFT":       "margin_left",
			"FLOWMARGIN":        "flow_margin",
			"SIZE_X":            "size_x",
			"SIZE_Y":            "size_y",
			"MUSTMATCHFRAME":    "must_match_frame",
			"USESYSTEMDESIGN":   "use_system_design",
			"DESIGNRES":         "design_resolution",
			"DEFAULTFONT":       "default_font",
			"DEFAULTFONTSIZE":   "default_font_size",
			"DEFAULTFONTBOLD":   "default_font_bold",
			"DEFAULTFONTITALIC": "default_font_italic",
			"DEFAULTTAB":        "default_tab",
			"RESTRICTVARS":      "restrict_variables",
			"RESTRICTGROUPS":    "restrict_groups",
			"RESTRICTFONTS":     "restrict_fonts",
			"OBJADD":            "object_add",
			"OBJMOVE":           "object_move",
			"OBJRESIZE":         "object_resize",
			"OBJROTATE":         "object_rotate",
			"OBJDYNAMIC":        "object_dynamic",
			"OBJRULE":           "object_rule",
			"OBJDELETE":         "object_delete",
		},
		enums: map[string]map[string]string{
			"PAGEORIENTATION": {
				"0": "portrait",
				"1": "landscape",
			},
			"PAGEPLACEMENT": {
				"0": "any",
				"1": "front-matching-paper-type-allowed-on-back",
				"2": "front-nothing-on-back",
			},
		},
		enumFuncs: map[string]func(string) string{
			"DUPLEX":            pageBoolEnumLabel,
			"ENABLECHECKSUM":    pageBoolEnumLabel,
			"RESTRICTFONTS":     pageBoolEnumLabel,
			"RESTRICTVARS":      pageBoolEnumLabel,
			"RESTRICTGROUPS":    pageBoolEnumLabel,
			"OBJADD":            pageBoolEnumLabel,
			"OBJMOVE":           pageBoolEnumLabel,
			"OBJRESIZE":         pageBoolEnumLabel,
			"OBJROTATE":         pageBoolEnumLabel,
			"OBJDYNAMIC":        pageBoolEnumLabel,
			"OBJRULE":           pageBoolEnumLabel,
			"OBJDELETE":         pageBoolEnumLabel,
			"USESYSTEMDESIGN":   pageBoolEnumLabel,
			"DEFAULTFONTBOLD":   pageBoolEnumLabel,
			"DEFAULTFONTITALIC": pageBoolEnumLabel,
		},
	},
	"language": {
		properties: map[string]string{
			"MONTHSHORT01":       "month_short_01",
			"MONTHSHORT02":       "month_short_02",
			"MONTHSHORT03":       "month_short_03",
			"MONTHSHORT04":       "month_short_04",
			"MONTHSHORT05":       "month_short_05",
			"MONTHSHORT06":       "month_short_06",
			"MONTHSHORT07":       "month_short_07",
			"MONTHSHORT08":       "month_short_08",
			"MONTHSHORT09":       "month_short_09",
			"MONTHSHORT10":       "month_short_10",
			"MONTHSHORT11":       "month_short_11",
			"MONTHSHORT12":       "month_short_12",
			"MONTHLONG01":        "month_long_01",
			"MONTHLONG02":        "month_long_02",
			"MONTHLONG03":        "month_long_03",
			"MONTHLONG04":        "month_long_04",
			"MONTHLONG05":        "month_long_05",
			"MONTHLONG06":        "month_long_06",
			"MONTHLONG07":        "month_long_07",
			"MONTHLONG08":        "month_long_08",
			"MONTHLONG09":        "month_long_09",
			"MONTHLONG10":        "month_long_10",
			"MONTHLONG11":        "month_long_11",
			"MONTHLONG12":        "month_long_12",
			"WEEKDAYSHORT1":      "weekday_short_1",
			"WEEKDAYSHORT2":      "weekday_short_2",
			"WEEKDAYSHORT3":      "weekday_short_3",
			"WEEKDAYSHORT4":      "weekday_short_4",
			"WEEKDAYSHORT5":      "weekday_short_5",
			"WEEKDAYSHORT6":      "weekday_short_6",
			"WEEKDAYSHORT7":      "weekday_short_7",
			"WEEKDAYLONG1":       "weekday_long_1",
			"WEEKDAYLONG2":       "weekday_long_2",
			"WEEKDAYLONG3":       "weekday_long_3",
			"WEEKDAYLONG4":       "weekday_long_4",
			"WEEKDAYLONG5":       "weekday_long_5",
			"WEEKDAYLONG6":       "weekday_long_6",
			"WEEKDAYLONG7":       "weekday_long_7",
			"HYPHENLANG":         "hyphen_language",
			"LOCALEXFILE":        "local_exception_file",
			"PRODEXFILE":         "production_exception_file",
			"LOCALCASEFILE":      "local_case_file",
			"PRODCASEFILE":       "production_case_file",
			"USCRIPT":            "unicode_script",
			"UDIGITS":            "unicode_digits",
			"LANGUAGEBAR":        "language_bar",
			"ACCESSIBILITY_LANG": "accessibility_language",
			"LANG_DBCS_MODE":     "dbcs_mode",
			"ACCESS_LANG_STRING": "accessibility_language_string",
			"LANG_SYSTEM_TAG":    "language_system_tag",
			"ACCESS_LANG_OPTION": "accessibility_language_option",
		},
		enumFuncs: map[string]func(string) string{
			"ACCESS_LANG_OPTION": pageAccessLanguageEnumLabel,
			"LANG_DBCS_MODE":     pageBoolEnumLabel,
			"LANGUAGEBAR":        pageBoolEnumLabel,
		},
	},
	"message_template": {
		properties: map[string]string{
			"CANSUBDIVIDE":      "can_subdivide",
			"MARGIN_TOP":        "margin_top",
			"MARGIN_RIGHT":      "margin_right",
			"MARGIN_BOTTOM":     "margin_bottom",
			"MARGIN_LEFT":       "margin_left",
			"FLOWMARGIN":        "flow_margin",
			"SIZE_X":            "size_x",
			"SIZE_Y":            "size_y",
			"MUSTMATCHFRAME":    "must_match_frame",
			"USESYSTEMDESIGN":   "use_system_design",
			"DESIGNRES":         "design_resolution",
			"DEFAULTFONT":       "default_font",
			"DEFAULTFONTSIZE":   "default_font_size",
			"DEFAULTFONTBOLD":   "default_font_bold",
			"DEFAULTFONTITALIC": "default_font_italic",
			"DEFAULTTAB":        "default_tab",
			"RESTRICTVARS":      "restrict_variables",
			"RESTRICTGROUPS":    "restrict_groups",
			"RESTRICTFONTS":     "restrict_fonts",
			"OBJADD":            "object_add",
			"OBJMOVE":           "object_move",
			"OBJRESIZE":         "object_resize",
			"OBJROTATE":         "object_rotate",
			"OBJDYNAMIC":        "object_dynamic",
			"OBJRULE":           "object_rule",
			"OBJDELETE":         "object_delete",
		},
		enumFuncs: map[string]func(string) string{
			"DUPLEX":            normalizedPageBoolEnumLabel,
			"CANSUBDIVIDE":      normalizedPageBoolEnumLabel,
			"MUSTMATCHFRAME":    normalizedPageBoolEnumLabel,
			"USESYSTEMDESIGN":   normalizedPageBoolEnumLabel,
			"DEFAULTFONTBOLD":   normalizedPageBoolEnumLabel,
			"DEFAULTFONTITALIC": normalizedPageBoolEnumLabel,
			"RESTRICTVARS":      normalizedPageBoolEnumLabel,
			"RESTRICTGROUPS":    normalizedPageBoolEnumLabel,
			"RESTRICTFONTS":     normalizedPageBoolEnumLabel,
			"OBJADD":            normalizedPageBoolEnumLabel,
			"OBJMOVE":           normalizedPageBoolEnumLabel,
			"OBJRESIZE":         normalizedPageBoolEnumLabel,
			"OBJROTATE":         normalizedPageBoolEnumLabel,
			"OBJDYNAMIC":        normalizedPageBoolEnumLabel,
			"OBJRULE":           normalizedPageBoolEnumLabel,
			"OBJDELETE":         normalizedPageBoolEnumLabel,
		},
	},
	"style": {
		enums: map[string]map[string]string{
			"SCOPE": {
				"0": "paragraph",
				"1": "text",
			},
		},
	},
}

var fontLabels = kindLabels{
	properties: map[string]string{
		"TYPE":              "font_type",
		"DOUBLEBYTE":        "double_byte",
		"FACENAME":          "face_name",
		"POINTSIZE2X":       "point_size_2x",
		"CODEPAGE":          "code_page",
		"BOLD":              "bold",
		"ITALIC":            "italic",
		"UNDERLINE":         "underline",
		"STRIKETHRU":        "strikethrough",
		"CHARSET":           "charset",
		"PITCH":             "pitch",
		"FAMILY":            "family",
		"DESIGNRES":         "design_resolution",
		"ASCENT":            "ascent",
		"DESCENT":           "descent",
		"LEADING":           "leading",
		"BREAKCHAR":         "break_char",
		"NUMWIDTHS":         "num_widths",
		"NUMKERNINGPAIRS":   "num_kerning_pairs",
		"NUM_KERNING_PAIRS": "num_kerning_pairs",
		"NUMKERNING1CHARS":  "num_kerning1_chars",
		"UNDERSIZE":         "underline_size",
		"UNDERPOS":          "underline_position",
		"STRIKESIZE":        "strike_size",
		"STRIKEPOS":         "strike_position",
		"VERSIONNUM":        "version_number",
		"UNDERLINETYPE":     "underline_type",
	},
	enumFuncs: map[string]func(string) string{
		"DOUBLEBYTE": boolCodeLabel,
		"BOLD":       boolCodeLabel,
		"ITALIC":     boolCodeLabel,
		"UNDERLINE":  boolCodeLabel,
		"STRIKETHRU": boolCodeLabel,
	},
}

func barcodeMaskEnumLabel(code string) string {
	trimmed := strings.TrimSpace(code)
	value, err := strconv.Atoi(trimmed)
	if err != nil || value < 0 || value > 8 {
		return ""
	}
	if value == 0 {
		return "auto"
	}
	return strconv.Itoa(value - 1)
}

var colorResourceEnumLabels = map[string]map[string]string{
	"ECOLORTYPE": {
		"0": "rgb",
		"1": "cmyk",
		"2": "spot",
	},
	"COLOR_TYPE": {
		"0": "rgb",
		"1": "cmyk",
		"2": "spot",
	},
	"ECOLORMODEL": {
		"0": "rgb",
		"1": "cmyk",
	},
}

func colorResourceEnumLabel(column, code string) string {
	if column == "IS_SPOT_BASE" {
		return boolCodeLabel(code)
	}
	return colorResourceEnumLabels[column][strings.TrimSpace(code)]
}

var hierarchyLabels = map[string]kindLabels{
	"document": {
		enums: map[string]map[string]string{
			"DOCTYPE": {
				"0": "normal",
				"1": "pass-through",
				"2": "force-duplex",
			},
			"RESTARTPAGECOUNT": {"0": "false", "1": "true"},
			"BACKPAGETYPE":     {"0": "blank", "1": "page", "2": "campaign"},
			"DATASECTIONUSE":   {"0": "false", "1": "true"},
			"RESTARTDOCCOUNT":  {"0": "false", "1": "true"},
			"DOCNUMTYPE": {
				"0": "number", "1": "alpha-upper", "2": "alpha-lower", "3": "roman-upper", "4": "roman-lower",
				"5": "text-upper", "6": "text-mixed", "7": "text-lower", "8": "none", "9": "doc-prefix",
			},
			"PAGENUMTYPE": {
				"0": "number", "1": "alpha-upper", "2": "alpha-lower", "3": "roman-upper", "4": "roman-lower",
				"5": "text-upper", "6": "text-mixed", "7": "text-lower", "8": "none", "9": "doc-prefix",
			},
			"SEPARATOR":       {"0": "dash", "1": "dot", "2": "space"},
			"DUPLEXMODE":      {"0": "no-no", "1": "yes-no", "2": "no-yes", "3": "yes-yes"},
			"FRAMEFILLTYPE":   {"0": "sequential", "1": "sequential-float", "2": "article", "3": "article-float"},
			"JURISDICTIONUSE": {"0": "all", "1": "specified", "2": "except"},
			"RULERUNTIME":     {"0": "normal", "1": "at-end"},
			"DUPLEXCONTROL":   {"0": "none", "1": "duplex"},
			"MSGINCMODE":      {"0": "rule", "1": "variable-and-rule", "2": "variable-no-rule"},
			"PARAINCMODE": {
				"0": "rule", "1": "variable-section-rule", "2": "variable-section-no-rule",
				"3": "variable-paragraph-rule", "4": "variable-paragraph-no-rule",
			},
			"DOC_COMBINE1": {
				"0": "start-new-document", "1": "start-new-document-first-time", "2": "combine",
				"3": "start-new-document-first-time-sub", "4": "combine-sub",
			},
			"DOC_COMBINE2": {
				"0": "start-new-document", "1": "start-new-document-first-time", "2": "combine",
				"3": "start-new-document-first-time-sub", "4": "combine-sub",
			},
		},
		normalizeEnumCodes: true,
	},
	"section": {
		enums: map[string]map[string]string{
			"FLOWTARGETTYPE":  {"0": "any", "1": "any-unnamed", "2": "any-names", "3": "named"},
			"FRAMEUSAGE":      {"0": "flow-frame-only", "1": "content-frame-only", "2": "any"},
			"DATASECTIONUSE":  {"0": "rule", "1": "named-section"},
			"AGGR_GROUP":      {"0": "no", "1": "yes"},
			"CAN_AGGREGATE":   {"0": "no", "1": "yes"},
			"JURISDICTIONUSE": {"0": "all", "1": "specified", "2": "except"},
		},
		normalizeEnumCodes: true,
	},
	"paragraph": {
		enums: map[string]map[string]string{
			"MSGPAGETYPE": {
				"0": "text", "1": "graphic", "2": "insert", "3": "both", "4": "page",
				"5": "msg-analysis", "6": "multipleup", "7": "form", "8": "paragraph",
			},
			"FLOWTYPE":        {"0": "none", "1": "repeat", "2": "specific", "3": "warning", "4": "error"},
			"TRACKINGLEVEL":   {"0": "none", "1": "summary", "2": "customer"},
			"HYPERLINK_TYPE":  {"0": "static", "1": "dynamic", "2": "none", "3": "internal"},
			"CAN_AGGR":        {"0": "no", "1": "yes"},
			"PAGEORIENTATION": {"0": "portrait", "1": "landscape"},
			"PAGEPLACEMENT": {
				"0": "any", "1": "front-matching-paper-type-allowed-on-back", "2": "front-nothing-on-back",
			},
			"TYPE_NAME":       {"0": "do-not-read-text", "1": "read-alternate-text", "2": "read-object-text"},
			"BINTERVIEW":      {"0": "false", "1": "always"},
			"JURISDICTIONUSE": {"0": "all", "1": "specified", "2": "except"},
		},
		enumFuncs: map[string]func(string) string{
			"PAGEDUPLEX":         pageBoolEnumLabel,
			"KEEP_NEXT":          pageBoolEnumLabel,
			"KEEP_PREV":          pageBoolEnumLabel,
			"SENDDEFAULT":        pageBoolEnumLabel,
			"DEFAULTBACKGROUND":  pageBoolEnumLabel,
			"RENUMBERTEXT":       pageBoolEnumLabel,
			"CANSPLITTEXT":       pageBoolEnumLabel,
			"INTERNET":           pageBoolEnumLabel,
			"ENABLECHECKSUM":     pageBoolEnumLabel,
			"GROUP_REQUIRED":     pageBoolEnumLabel,
			"REV_TRACKING":       pageBoolEnumLabel,
			"BWEBFORM":           pageBoolEnumLabel,
			"LINKNEWWINDOW":      pageBoolEnumLabel,
			"USE_FOR_CBD_ONLY":   pageBoolEnumLabel,
			"ACCESS_LANG_OPTION": pageAccessLanguageEnumLabel,
		},
		normalizeEnumCodes: true,
	},
	"library_component": {
		enumFuncs: map[string]func(string) string{
			"COMPTYPE":        componentTypeEnumLabel,
			"SIZE_LOCKED":     pageBoolEnumLabel,
			"ROTATION_LOCKED": pageBoolEnumLabel,
			"RULE_LOCKED":     pageBoolEnumLabel,
			"POS_LOCKED":      pageBoolEnumLabel,
		},
	},
	"rule": {
		enums: map[string]map[string]string{
			"WATCHLEVEL":  {"0": "none", "1": "fired", "2": "set"},
			"LDEXECUTION": {"-1": "default", "0": "false", "1": "true"},
		},
		enumFuncs: map[string]func(string) string{
			"TRACELEVEL":     variableEnumValueLabel,
			"ADVANCED":       pageBoolEnumLabel,
			"DEFAULTINCLUDE": pageBoolEnumLabel,
			"INLIBRARY":      pageBoolEnumLabel,
			"CONDBIT":        pageBoolEnumLabel,
		},
	},
}
