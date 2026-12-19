// Package reviewhtml is the shared shell of the self-contained review pages
// both CLIs write: the design-state diff and the design-state description.
//
// The two pages answer different questions over the same contract, but they are
// one artifact to the person who receives them - a single file, a compact
// header bar whose count chips are the filters, a navigator tree on the left
// with its own scroll and search, the content on the right, a print
// stylesheet, light and dark from the viewer's own preference, and nothing
// fetched from anywhere. Keeping that shell in one place is what keeps the two
// pages one product: a colour, a breakpoint, or a folding behaviour changed
// here changes both, and neither page can drift into its own dialect of the
// same widget.
//
// The right side has two modes, chosen by the page. A stream is every card in
// tree order, scrolled continuously the way a pull request is read, with the
// navigator following the scroll; the diff uses it, because a review is a
// short list read end to end. A pane view shows one selected object at a time;
// the description uses it, because an inventory of two thousand objects is
// navigated rather than read. The script tells them apart by the class the
// page puts on the main element and serves both.
//
// What lives here is the page and not the content. The builder, the escape
// discipline, the base style, the header bar, the tools, and the script that
// selects, scrolls, filters, folds, and remembers what was viewed. What a card
// or pane says, and which rows the tree carries, stays with the page that
// knows it: statediff writes findings, statehtml writes objects, and each
// appends its own style rules after the base.
//
// Two properties are the contract with the pages. Every string that reaches a
// page goes through Esc exactly once, so design data cannot become markup. And
// the script never renders a value: it touches visibility, selection, folding,
// scrolling, and the viewed marks of what Go already wrote, so a page without
// script still reads whole, as stacked cards or panes over a native <details>
// tree.
package reviewhtml

import (
	"html"
	"strconv"
	"strings"
)

// Page accumulates a review page. The ids its panes and cards carry are the
// caller's, assigned in the caller's own deterministic walk, so a link into a
// stored page keeps pointing at the same pane for the same input.
type Page struct {
	strings.Builder
}

// Raw appends markup the caller already made safe.
func (p *Page) Raw(text string) { p.WriteString(text) }

// Esc is the one escape every piece of design data passes through.
func (p *Page) Esc(text string) string { return html.EscapeString(text) }

// Open writes everything up to and including the opening of the body: the
// doctype, the head with the page's own style, and the one-line script that
// sets the js class before the body is parsed, so a scripted page never shows
// every pane for a frame before hiding them. extraStyle is the page's own rules
// and is appended after the base, so a page can add to the shell but a page
// cannot change it for the other page.
func (p *Page) Open(title, extraStyle string) {
	p.Raw("<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n")
	p.Raw("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	p.Raw("<title>" + p.Esc(title) + "</title>\n")
	p.Raw("<style>\n" + baseStyle + extraStyle + "</style>\n")
	p.Raw("<script>document.documentElement.className='js';</script>\n")
	p.Raw("</head>\n<body>\n")
}

// Close writes the page's script and closes the document.
func (p *Page) Close() {
	p.Raw("<script>\n" + pageScript + "</script>\n</body>\n</html>\n")
}

// Chip is one filter chip in the header bar: Value is what tree rows carry in
// data-class, Label what the reader sees, Count how many rows carry it. Glyph,
// when set, is the one-letter mark drawn before the label, under Class, so a
// page that marks its rows with glyphs marks its chips the same way.
type Chip struct {
	Value string
	Label string
	Count int
	Class string
	Glyph string
}

// Meter is the small coverage gauge in the header bar: a bar filled to
// Percent, the percentage beside it, and Title as the hover that says what the
// percentage is a share of.
type Meter struct {
	Percent int
	Label   string
	Title   string
}

// Header is the bar a page leads with. It is one line - what the page is, what
// it describes, which source, and the verdict - followed by the chips that are
// both the counts and the filters, and a Details disclosure for the long
// sentences, so the content starts within the first screen.
type Header struct {
	// Title is what the page is: "Design state diff".
	Title string
	// SubjectType and Subject name what it describes.
	SubjectType string
	Subject     string
	// Badge is the source word, shown as a badge, with BadgeTitle as its hover.
	Badge      string
	BadgeTitle string
	// Pill is the verdict, under PillClass.
	Pill      string
	PillClass string
	// Chips are the counts that filter. Past maxBarChips they fold into one
	// menu named ChipsLabel.
	Chips      []Chip
	ChipsLabel string
	// Meter is the coverage gauge; nil draws none.
	Meter *Meter
	// Progress reserves the slot the script writes "x of N viewed" into.
	Progress bool
	// Details is markup the caller made safe: the long-form header lines.
	Details string
}

// maxBarChips is how many chips the bar shows inline before they fold into a
// menu.
const maxBarChips = 7

// WriteHeader writes the header bar.
func (p *Page) WriteHeader(header Header) {
	p.Raw("<header class=\"bar\">\n<div class=\"bar-line\">\n")
	p.Raw("<h1>" + p.Esc(header.Title) + "</h1>\n")
	p.Raw("<span class=\"subject\" title=\"" + p.Esc(strings.TrimSpace(header.SubjectType+" "+header.Subject)) + "\">")
	// The subject's type is in the hover and under Details; on the bar the
	// name is what tells two open pages apart, and the width is the chips'.
	p.Raw("<strong>" + p.Esc(header.Subject) + "</strong></span>\n")
	if header.Badge != "" {
		p.Raw("<span class=\"source-badge\" title=\"" + p.Esc(header.BadgeTitle) + "\">" + p.Esc(header.Badge) + "</span>\n")
	}
	if header.Pill != "" {
		p.Raw("<span class=\"pill " + p.Esc(header.PillClass) + "\">" + p.Esc(header.Pill) + "</span>\n")
	}
	if len(header.Chips) > 0 {
		// A handful of chips reads on the bar itself; an inventory of twenty
		// object types would take three lines of it, so past a handful the
		// chips fold into one filter menu that states how many are on.
		folded := len(header.Chips) > maxBarChips
		if folded {
			p.Raw("<details class=\"bar-filter\"><summary>" + p.Esc(header.ChipsLabel) +
				" <span class=\"n\" id=\"filter-count\">" + strconv.Itoa(len(header.Chips)) + "</span></summary>\n" +
				"<div class=\"bar-panel left\">\n<div class=\"chip-actions\"><button type=\"button\" data-chips=\"all\">Show all</button>" +
				"<button type=\"button\" data-chips=\"none\">Hide all</button></div>\n")
		}
		p.Raw("<div class=\"chips\" role=\"group\" aria-label=\"Filters\">\n")
		for _, chip := range header.Chips {
			p.Raw("<label class=\"chip\" title=\"" + p.Esc("show or hide "+chip.Label) + "\"><input type=\"checkbox\" checked data-class=\"" +
				p.Esc(chip.Value) + "\">")
			if chip.Glyph != "" {
				p.Raw("<span class=\"g " + p.Esc(chip.Class) + "\" aria-hidden=\"true\">" + p.Esc(chip.Glyph) + "</span>")
			}
			p.Raw(" " + p.Esc(chip.Label) + " <span class=\"n\">" + strconv.Itoa(chip.Count) + "</span></label>\n")
		}
		p.Raw("</div>\n")
		if folded {
			p.Raw("</div>\n</details>\n")
		}
	}
	p.Raw("<span class=\"bar-end\">\n")
	if header.Progress {
		p.Raw("<span class=\"progress\" id=\"progress\"></span>\n")
	}
	if meter := header.Meter; meter != nil {
		percent := min(max(meter.Percent, 0), 100)
		p.Raw("<span class=\"meter\" title=\"" + p.Esc(meter.Label+": "+meter.Title) + "\" aria-label=\"" +
			p.Esc(meter.Label+" "+strconv.Itoa(meter.Percent)+"%") + "\"><span class=\"meter-bar\"><span style=\"width:" + strconv.Itoa(percent) + "%\"></span></span>" +
			strconv.Itoa(meter.Percent) + "%</span>\n")
	}
	if header.Details != "" {
		p.Raw("<details class=\"bar-details\"><summary>Details</summary>\n<div class=\"bar-panel\">\n" + header.Details + "</div>\n</details>\n")
	}
	p.Raw("</span>\n</div>\n</header>\n")
}

// WriteTools writes the top of the navigator: the search box under the page's
// own placeholder, the expand and collapse controls, and the slot the script
// writes "x of N shown" into.
func (p *Page) WriteTools(placeholder string) {
	p.Raw("<div class=\"tools\">\n")
	p.Raw("<input type=\"search\" id=\"search\" placeholder=\"" + p.Esc(placeholder) +
		" (/)\" aria-label=\"" + p.Esc(placeholder) + "\" autocomplete=\"off\">\n")
	p.Raw("<div class=\"tree-actions\">")
	p.Raw("<button type=\"button\" id=\"expand-all\" title=\"Expand every branch\">Expand all</button>")
	p.Raw("<button type=\"button\" id=\"collapse-all\" title=\"Collapse every branch\">Collapse all</button>")
	p.Raw("<span class=\"shown\" id=\"shown\" aria-live=\"polite\"></span>")
	p.Raw("</div>\n</div>\n")
}

// WriteRow writes one table row of escaped cells.
func (p *Page) WriteRow(cells []string) {
	p.Raw("<tr>")
	for _, cell := range cells {
		p.Raw("<td>" + p.Esc(cell) + "</td>")
	}
	p.Raw("</tr>\n")
}

// Crumb writes a breadcrumb of escaped parts joined by the page's separator,
// each part carrying its own hover, so a long path truncates visually and is
// still readable in full.
func (p *Page) Crumb(parts []CrumbPart) string {
	var out strings.Builder
	for index, part := range parts {
		if index > 0 {
			out.WriteString("<span class=\"sep\" aria-hidden=\"true\">\u203a</span>")
		}
		class := "part"
		if part.Muted {
			class += " muted"
		}
		tag := "span"
		if part.Href != "" {
			tag = "a"
			out.WriteString("<a class=\"" + class + "\" href=\"#" + p.Esc(part.Href) + "\"")
		} else {
			out.WriteString("<span class=\"" + class + "\"")
		}
		if part.Title != "" {
			out.WriteString(" title=\"" + p.Esc(part.Title) + "\"")
		}
		out.WriteString(">" + p.Esc(part.Text) + "</" + tag + ">")
	}
	return out.String()
}

// CrumbPart is one step of a breadcrumb: Text is shown, Title is the hover,
// Href is the id of the pane or card the step opens, if any, and Muted marks a
// grouping step that names no design object, like Resources.
type CrumbPart struct {
	Text  string
	Title string
	Href  string
	Muted bool
}

// CrumbText spells the same parts as plain text, for a title attribute.
func CrumbText(parts []CrumbPart) string {
	texts := make([]string, 0, len(parts))
	for _, part := range parts {
		texts = append(texts, part.Text)
	}
	return strings.Join(texts, " \u203a ")
}

// Pluralize renders a counted noun, because "1 more placements" reads as a
// rendering defect and casts doubt on the numbers around it.
func Pluralize(count int, singular, plural string) string {
	if count == 1 {
		return "1 " + singular
	}
	return strconv.Itoa(count) + " " + plural
}

// The shell's own style and script are constants rather than files so the
// binaries carry them and a page needs nothing beside itself.
//
// The base style holds the theme - the light and dark palettes as custom
// properties - and every widget both pages share: the header bar, the layout,
// the navigator with its tools, the cards and panes, the change blocks with
// their patch colours, and the tables. A rule only one page uses belongs in
// that page's extraStyle, not here, where the other page would carry it as dead
// weight it must still not collide with.
const baseStyle = `:root{--bg:#fff;--fg:#1f2328;--muted:#59636e;--line:#d1d9e0;--line-soft:#e8ecf0;--panel:#f6f8fa;--hover:#eef1f4;--accent:#0969da;--sel:#ddf4ff;--sel-line:#54aeff;--on:#fff;
--add:#1a7f37;--add-bg:#dafbe1;--add-x:#aceebb;--del:#cf222e;--del-bg:#ffebe9;--del-x:#ffcecb;--mod:#9a6700;--mod-bg:#fff8c5;--hunk:#0550ae;--hunk-bg:#ddf4ff;
--moved:#8250df;--moved-bg:#fbefff;--unchanged:#59636e;--unchanged-bg:#eaeef2;--nc:#6e7781;--nc-bg:#f6f8fa;--shadow:0 8px 24px rgba(140,149,159,.25)}
@media (prefers-color-scheme:dark){:root{--bg:#0d1117;--fg:#e6edf3;--muted:#9198a1;--line:#3d444d;--line-soft:#262c34;--panel:#151b23;--hover:#1c232c;--accent:#4493f8;--sel:#132b48;--sel-line:#1f6feb;--on:#0d1117;
--add:#3fb950;--add-bg:#12261e;--add-x:#1d572d;--del:#f85149;--del-bg:#301a1c;--del-x:#6b1e23;--mod:#d29922;--mod-bg:#2e2611;--hunk:#79c0ff;--hunk-bg:#121d2f;
--moved:#bc8cff;--moved-bg:#231a33;--unchanged:#9198a1;--unchanged-bg:#212830;--nc:#9198a1;--nc-bg:#161b22;--shadow:0 8px 24px rgba(1,4,9,.75)}}
*{box-sizing:border-box}
html,body{margin:0;height:100%}
body{font:14px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI","Noto Sans",Helvetica,Arial,sans-serif;color:var(--fg);background:var(--bg);display:flex;flex-direction:column}
code,pre,.mono{font-family:ui-monospace,SFMono-Regular,"SF Mono",Menlo,Consolas,"Liberation Mono",monospace;font-size:12.5px}
a{color:var(--accent)}
h1{font-size:15px;margin:0;font-weight:600;white-space:nowrap}
h2{font-size:15px;margin:18px 0 8px}
h3{font-size:13.5px;margin:16px 0 6px}
h2:first-child,h3:first-child{margin-top:0}
.muted{color:var(--muted)}
.type{color:var(--muted);font-weight:400}
header.bar{flex:none;border-bottom:1px solid var(--line);background:var(--panel);position:relative;z-index:20}
.bar-line{display:flex;align-items:center;gap:6px 10px;padding:8px 16px;flex-wrap:wrap;min-height:46px}
.bar-line .subject{min-width:0;max-width:34em;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.source-badge{display:inline-block;padding:0 8px;border:1px solid var(--line);border-radius:999px;font-size:12px;color:var(--muted);background:var(--bg);white-space:nowrap}
.pill{display:inline-block;padding:1px 10px;border-radius:999px;font-weight:600;font-size:12.5px;white-space:nowrap;background:var(--unchanged-bg);color:var(--unchanged)}
.chips{display:flex;flex-wrap:wrap;gap:4px 5px}
.bar-filter>summary,.bar-details>summary{cursor:pointer;font-size:12.5px;list-style:none;padding:1px 8px;border:1px solid var(--line);border-radius:6px;background:var(--bg);white-space:nowrap}
.bar-filter>summary{color:var(--fg)}
.bar-filter>summary::-webkit-details-marker,.bar-details>summary::-webkit-details-marker{display:none}
.bar-filter>summary::after,.bar-details>summary::after{content:" \25BE";color:var(--muted)}
.bar-filter[open]>summary,.bar-details[open]>summary{background:var(--sel)}
.bar-filter .bar-panel .chips{gap:6px}
.chip-actions{display:flex;gap:6px;margin:0 0 8px}
.chip-actions button{font:inherit;font-size:12px;padding:1px 8px;border:1px solid var(--line);border-radius:6px;background:var(--panel);color:var(--fg);cursor:pointer}
.chip{display:inline-flex;align-items:center;gap:4px;font-size:12px;padding:1px 8px 1px 3px;border:1px solid var(--line);border-radius:999px;background:var(--bg);color:var(--fg);cursor:pointer;white-space:nowrap;user-select:none}
.chip:not(:has(.g)){padding-left:9px}
.chip input{position:absolute;opacity:0;width:1px;height:1px;margin:0}
.chip:has(input:focus-visible){outline:2px solid var(--accent);outline-offset:1px}
.chip:has(input:not(:checked)){opacity:.5;text-decoration:line-through;background:transparent}
.chip .n{color:var(--muted);font-variant-numeric:tabular-nums}
html:not(.js) .chip{cursor:default}
.bar-end{display:flex;align-items:center;gap:10px;margin-left:auto}
.progress{font-size:12px;color:var(--muted);white-space:nowrap}
.meter{display:inline-flex;align-items:center;gap:6px;font-size:12px;color:var(--muted);white-space:nowrap;font-variant-numeric:tabular-nums}
.meter-bar{display:inline-block;width:64px;height:6px;border-radius:3px;background:var(--line);overflow:hidden}
.meter-bar span{display:block;height:100%;background:var(--add)}
.bar-details>summary{color:var(--accent)}
.bar-panel{position:absolute;right:16px;left:16px;top:calc(100% + 4px);max-width:980px;margin-left:auto;z-index:30;max-height:70vh;overflow:auto;padding:12px 16px;background:var(--bg);border:1px solid var(--line);border-radius:8px;box-shadow:var(--shadow)}
.bar-panel.left{margin-left:0;max-width:760px}
.bar-panel dl{display:grid;grid-template-columns:max-content 1fr;gap:4px 14px;margin:0}
.bar-panel dt{color:var(--muted)}
.bar-panel dd{margin:0;overflow-wrap:anywhere}
.bar-panel .headline{margin:10px 0 0;color:var(--muted)}
.layout{display:flex;flex:1;min-height:0}
nav.tree{width:340px;min-width:220px;max-width:50%;flex:none;border-right:1px solid var(--line);display:flex;flex-direction:column;resize:horizontal;overflow:hidden;background:var(--bg)}
.tools{padding:8px;border-bottom:1px solid var(--line)}
.tools input[type=search]{width:100%;padding:4px 8px;border:1px solid var(--line);border-radius:6px;background:var(--panel);color:var(--fg);font:inherit;font-size:13px}
.tools input[type=search]:focus{outline:2px solid var(--accent);outline-offset:-1px;background:var(--bg)}
.tree-actions{display:flex;gap:4px;align-items:center;margin-top:6px}
.tree-actions button{font:inherit;font-size:11.5px;padding:1px 8px;border:1px solid var(--line);border-radius:6px;background:var(--bg);color:var(--fg);cursor:pointer}
.tree-actions button:hover{background:var(--hover)}
.tree-actions .shown{margin-left:auto;color:var(--muted);font-size:11.5px}
html:not(.js) .tools{display:none}
.nodes{overflow:auto;flex:1;margin:0;padding:4px 0 24px;list-style:none;font-size:13px}
.nodes ul{list-style:none;margin:0;padding-left:12px}
.nodes li{margin:0}
.nodes summary{cursor:pointer;padding:1px 8px 1px 4px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;border-radius:4px;list-style:none;display:flex;align-items:center;gap:4px}
.nodes summary::-webkit-details-marker{display:none}
.nodes summary::before{content:"";flex:none;width:0;height:0;border-left:4px solid var(--muted);border-top:4px solid transparent;border-bottom:4px solid transparent;margin:0 4px 0 2px;transition:transform .1s}
.nodes details[open]>summary::before{transform:rotate(90deg)}
.nodes summary:hover,.leaf>a:hover{background:var(--hover)}
.nodes summary>a,.nodes summary>.label{color:inherit;text-decoration:none;min-width:0;overflow:hidden;text-overflow:ellipsis}
.nodes summary>a:hover{text-decoration:underline}
.nodes .n,.nodes .counts{color:var(--muted);font-size:11.5px;font-variant-numeric:tabular-nums}
.nodes summary .counts{margin-left:auto;padding-left:6px;display:inline-flex;gap:6px;flex:none}
.nodes .divider{color:var(--muted);font-size:11px;text-transform:uppercase;letter-spacing:.05em;padding:10px 10px 2px}
.nodes .none,.nodes .tree-note{padding:4px 10px;color:var(--muted);font-size:12px;font-style:italic}
.nodes .group-label{font-weight:600}
.leaf>a{display:flex;align-items:center;gap:5px;padding:1px 8px 1px 16px;color:inherit;text-decoration:none;white-space:nowrap;border-radius:4px}
.leaf>a .name,.nodes summary .name{overflow:hidden;text-overflow:ellipsis;min-width:0}
.leaf>a .type,.nodes summary .type{flex:none;font-size:12px}
.leaf .more{color:var(--muted);font-size:11px;flex:none}
.nodes a[aria-current],.nodes summary:has(>a[aria-current]){background:var(--sel);box-shadow:inset 2px 0 0 var(--sel-line)}
.nodes summary>a[aria-current]{background:none;box-shadow:none}
.nodes li.viewed>a{opacity:.55}
.nodes li.viewed>a::after{content:"\2713";margin-left:auto;color:var(--add);font-size:11px}
.g{display:inline-flex;flex:none;align-items:center;justify-content:center;width:15px;height:15px;border-radius:4px;font:700 10px/1 ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;color:var(--on);background:var(--unchanged)}
.gc{display:inline-flex;align-items:center;gap:2px}
.gc .g{width:13px;height:13px;font-size:9px;border-radius:3px}
main.detail{flex:1;overflow:auto;min-width:0;scroll-padding-top:8px;position:relative}
.detail-inner{max-width:1240px;padding:16px 24px 64px}
.js .panes .pane:not(.active){display:none}
.pane h2 code{font-size:15px}
.crumbs{font-size:12.5px;color:var(--muted);margin:0 0 6px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.crumbs .sep{margin:0 6px;opacity:.7}
.crumbs .muted{font-style:italic}
.placement,.facts,.meta{color:var(--muted);margin:4px 0}
.reason{margin:8px 0}
.note{color:var(--muted);font-style:italic}
.change{margin:12px 0;border:1px solid var(--line);border-radius:6px;overflow:hidden}
.change-head{padding:5px 10px;background:var(--panel);border-bottom:1px solid var(--line);font-size:13px}
.change-head .change-summary{margin-left:8px;color:var(--muted)}
.change pre.lines{margin:0;padding:6px 0;overflow-x:auto;line-height:1.45;counter-reset:ln}
.change pre.lines .ln{display:block;min-height:1.45em;padding:0 12px}
.change pre.lines.numbered .ln{padding-left:0}
.change pre.lines.numbered .ln::before{counter-increment:ln;content:counter(ln);display:inline-block;width:3.2em;padding-right:10px;margin-right:10px;text-align:right;color:var(--muted);opacity:.7;border-right:1px solid var(--line-soft);user-select:none}
.lines .add{background:var(--add-bg)}
.lines .del{background:var(--del-bg)}
.lines .mod{background:var(--mod-bg)}
.lines .hunk{background:var(--hunk-bg);color:var(--hunk)}
.lines .elided{color:var(--muted);font-style:italic}
table{border-collapse:collapse;margin:6px 0 10px;font-size:13px}
th,td{border:1px solid var(--line);padding:3px 8px;text-align:left;vertical-align:top;overflow-wrap:anywhere}
th{background:var(--panel);font-weight:600}
details.placements{margin:6px 0;color:var(--muted)}
details>summary{cursor:pointer}
@media print{body{display:block;height:auto}header.bar{position:static}.bar-panel{position:static;box-shadow:none;max-height:none;border:0;padding:6px 0}
.bar-details>summary,.bar-filter,.chip input,.tools{display:none}.layout{display:block}nav.tree{display:none}main.detail{overflow:visible}
.js .panes .pane{display:block!important}.pane{page-break-inside:avoid;border-top:1px solid var(--line);margin-top:16px;padding-top:8px}}
@media (max-width:800px){.layout{flex-direction:column}nav.tree{width:auto;max-width:none;max-height:300px;border-right:0;border-bottom:1px solid var(--line);resize:none}.bar-end{margin-left:0}}
`

// The script serves both pages and both right-hand modes.
//
// A row is any anchor carrying data-pane: the diff's rows are leaves only, the
// description's are leaves and the branch summaries of placed objects, and the
// script does not care which it is holding. Filtering is bottom-up: a leaf
// shows when its own text and chips say so, a branch shows when its own row
// matches or anything beneath it is still visible, so an ancestor never
// disappears from under a match. Rows the page marks .anon carry no pane and no
// searchable text, so they fold away whenever any filter is active rather than
// pretending to have been searched.
//
// In a stream the filter hides the cards with their rows, the navigator
// follows the scroll - the row of the card being read is marked and kept in
// view - and each card can be marked viewed, which folds it and is remembered
// in local storage under the digest the page carries, so another review never
// inherits the marks. In a pane view one pane shows at a time and a row
// selects it.
const pageScript = `(function(){
var detail=document.getElementById('detail');if(!detail)return;
var stream=detail.classList.contains('stream');
var links=[].slice.call(document.querySelectorAll('.nodes a[data-pane]'));
var rows=links.filter(function(a){return a.getAttribute('data-pane')!=='overview';});
var panes={};[].forEach.call(detail.querySelectorAll('.pane'),function(p){panes[p.id]=p;});
var cards=[].slice.call(detail.querySelectorAll('.pane'));
var search=document.getElementById('search');
var chips=[].slice.call(document.querySelectorAll('.chip input[data-class]'));
var shown=document.getElementById('shown');
var progress=document.getElementById('progress');
var anon=[].slice.call(document.querySelectorAll('.nodes .anon'));
var rowFor={};links.forEach(function(a){var id=a.getAttribute('data-pane');if(!rowFor[id])rowFor[id]=a;});
var current=null,locked=0,pinned=null;
rows.forEach(function(a){
  var pane=panes[a.getAttribute('data-pane')];
  if(pane&&pane.searchText===undefined){pane.searchText=pane.textContent.toLowerCase();}
  a.searchText=a.textContent.toLowerCase()+' '+(pane?pane.searchText:'');
});
function rowOf(a){return a.closest('li');}
function reveal(a){
  for(var d=a.parentElement;d&&!d.classList.contains('nodes');d=d.parentElement){if(d.tagName==='DETAILS'&&!d.open&&d.querySelector('summary')!==a.parentElement){d.open=true;}}
  var list=a.closest('.nodes'),r=a.getBoundingClientRect(),b=list.getBoundingClientRect();
  if(r.top<b.top+4||r.bottom>b.bottom-4){list.scrollTop+=r.top-b.top-b.height/3;}
}
var marked=null;
function mark(id,keep,row){
  // One row is the selected one, even where several rows open the same pane:
  // the row clicked, else the row already marked for it, else its first row.
  var a=row||(marked&&marked.getAttribute('data-pane')===id?marked:rowFor[id]);
  if(marked&&marked!==a){marked.removeAttribute('aria-current');}
  marked=a||null;
  if(a){a.setAttribute('aria-current','true');if(keep){reveal(a);}}
}
function select(id,push,row){
  var pane=panes[id]||panes.overview||cards[0];if(!pane)return;
  if(stream){
    locked=Date.now();current=pane;pinned=pane;mark(pane.id,true,row);
    if(pane.classList.contains('collapsed')&&push!=='spy'){pane.classList.remove('collapsed');}
    pane.scrollIntoView({block:'start',behavior:push?'smooth':'auto'});
  }else{
    if(current){current.classList.remove('active');}
    pane.classList.add('active');current=pane;mark(pane.id,!push,row);detail.scrollTop=0;
  }
  if(push&&history.replaceState){history.replaceState(null,'','#'+pane.id);}
}
function spy(){
  if(!stream||Date.now()-locked<700)return;
  var view=detail.getBoundingClientRect(),top=view.top+48,pick=null;
  if(pinned){
    // A card the reader jumped to stays the current one while any of it is
    // on screen, even when the end of the page stops it short of the top.
    var r=pinned.getBoundingClientRect();
    if(!pinned.hidden&&r.bottom>top&&r.top<view.bottom){return;}
    pinned=null;
  }
  for(var i=0;i<cards.length;i++){var c=cards[i];if(c.hidden||c.offsetParent===null)continue;pick=c;if(c.getBoundingClientRect().bottom>top)break;}
  if(pick&&pick!==current){current=pick;mark(pick.id,true);}
}
function filter(){
  var q=search.value.trim().toLowerCase();
  var on={};chips.forEach(function(c){on[c.getAttribute('data-class')]=c.checked;});
  var active=!!q||chips.some(function(c){return !c.checked;});
  var visible=0;
  rows.forEach(function(a){
    var li=rowOf(a);
    var cls=li.getAttribute('data-class');
    var ok=(on[cls]!==false)&&(!q||a.searchText.indexOf(q)>=0);
    if(li.classList.contains('leaf')){li.hidden=!ok;}
    else{li.setAttribute('data-own',ok?'1':'0');}
    if(stream){var card=panes[a.getAttribute('data-pane')];if(card){card.hidden=!ok;}}
    if(ok)visible++;
  });
  anon.forEach(function(li){li.hidden=active;});
  [].slice.call(document.querySelectorAll('.nodes .branch')).reverse().forEach(function(li){
    var own=li.getAttribute('data-own')==='1';
    var any=li.querySelector('.leaf:not([hidden]), .branch:not([hidden])');
    li.hidden=!(own||any);
    if(any&&q){li.firstElementChild.open=true;}
  });
  if(stream){[].forEach.call(detail.querySelectorAll('.group'),function(g){g.hidden=!g.querySelector('.pane:not([hidden])');});}
  if(shown){shown.textContent=active?visible+' of '+rows.length+' shown':(stream?rows.length+' findings':'');}
  var count=document.getElementById('filter-count');
  if(count){var n=chips.filter(function(c){return c.checked;}).length;count.textContent=n===chips.length?String(n):n+' of '+chips.length;}
  spy();
}
var key='design-review:'+(detail.getAttribute('data-review')||'');
var viewed={};
try{viewed=JSON.parse(localStorage.getItem(key)||'{}')||{};}catch(e){viewed={};}
function save(){try{localStorage.setItem(key,JSON.stringify(viewed));}catch(e){}}
function countViewed(){
  if(!progress)return;
  var boxes=detail.querySelectorAll('input.viewed-box'),n=0;
  [].forEach.call(boxes,function(b){if(b.checked)n++;});
  progress.textContent=n+' of '+boxes.length+' viewed';
}
function setViewed(card,on,scroll){
  var box=card.querySelector('input.viewed-box');if(!box)return;
  box.checked=on;card.classList.toggle('is-viewed',on);card.classList.toggle('collapsed',on);
  var a=rowFor[card.id];if(a){rowOf(a).classList.toggle('viewed',on);}
  if(on){viewed[card.id]=1;}else{delete viewed[card.id];}
  if(scroll&&on&&card.getBoundingClientRect().top<detail.getBoundingClientRect().top){locked=Date.now();card.scrollIntoView({block:'start'});}
}
if(stream){
  cards.forEach(function(card){
    var box=card.querySelector('input.viewed-box');
    if(box){if(viewed[card.id]){setViewed(card,true,false);}
      box.addEventListener('change',function(){setViewed(card,box.checked,true);save();countViewed();});}
    var caret=card.querySelector('button.caret');
    if(caret){caret.addEventListener('click',function(){var c=card.classList.toggle('collapsed');caret.setAttribute('aria-expanded',c?'false':'true');});}
    var more=card.querySelector('button.more-lines');
    if(more){more.addEventListener('click',function(){card.classList.remove('folded');more.parentElement.removeChild(more);});}
  });
  countViewed();
  if(window.IntersectionObserver){
    var io=new IntersectionObserver(spy,{root:detail,rootMargin:'0px 0px -80% 0px',threshold:[0,1]});
    cards.forEach(function(c){io.observe(c);});
  }
  detail.addEventListener('scroll',function(){if(!window.IntersectionObserver)spy();},{passive:true});
}
document.querySelector('.nodes').addEventListener('click',function(e){
  var a=e.target.closest('a[data-pane]');
  if(!a)return;e.preventDefault();select(a.getAttribute('data-pane'),true,a);
});
detail.addEventListener('click',function(e){
  var a=e.target.closest('a.filter[data-search]');
  if(a){e.preventDefault();search.value=a.getAttribute('data-search');filter();search.focus();return;}
  var link=e.target.closest('a[href^="#"]');
  if(link&&stream){var id=link.getAttribute('href').slice(1);if(panes[id]){e.preventDefault();select(id,true);}}
});
search.addEventListener('input',filter);
[].forEach.call(document.querySelectorAll('button[data-chips]'),function(b){
  b.addEventListener('click',function(){var on=b.getAttribute('data-chips')==='all';chips.forEach(function(c){c.checked=on;});filter();});
});
document.addEventListener('click',function(e){
  [].forEach.call(document.querySelectorAll('header.bar details[open]'),function(d){if(!d.contains(e.target))d.open=false;});
});
chips.forEach(function(c){c.addEventListener('change',filter);});
function fold(open){[].forEach.call(document.querySelectorAll('.nodes details'),function(d){d.open=open;});}
document.getElementById('expand-all').addEventListener('click',function(){fold(true);});
document.getElementById('collapse-all').addEventListener('click',function(){fold(false);});
function visibleCards(){return cards.filter(function(c){return !c.hidden&&c.offsetParent!==null;});}
document.addEventListener('keydown',function(e){
  var t=e.target,typing=t&&(t.tagName==='INPUT'||t.tagName==='TEXTAREA'||t.isContentEditable);
  if(e.key==='Escape'&&t===search){search.value='';filter();search.blur();return;}
  if(typing||e.ctrlKey||e.metaKey||e.altKey)return;
  if(e.key==='/'){e.preventDefault();search.focus();search.select();return;}
  var list=stream?visibleCards():rows.filter(function(a){return a.offsetParent!==null;}).map(function(a){return panes[a.getAttribute('data-pane')];});
  if(e.key==='j'||e.key==='k'){
    if(!list.length)return;e.preventDefault();
    var at=list.indexOf(current),next=e.key==='j'?at+1:at-1;
    if(at<0){next=0;}
    next=Math.max(0,Math.min(list.length-1,next));
    select(list[next].id,true);
  }else if(e.key==='v'&&stream&&current){
    var box=current.querySelector('input.viewed-box');
    if(box){setViewed(current,!box.checked,true);save();countViewed();}
  }
});
window.addEventListener('hashchange',function(){select(location.hash.slice(1),false);});
window.addEventListener('beforeprint',function(){
  [].forEach.call(detail.querySelectorAll('details'),function(d){d.open=true;});
  cards.forEach(function(c){c.classList.remove('collapsed');c.classList.remove('folded');});
});
filter();
if(stream){if(location.hash.length>1){select(location.hash.slice(1),false);}else{mark('overview',false);current=cards[0];}}
else{select(location.hash.slice(1),false);}
})();
`
