package statehtml

// This page's own style, appended after reviewhtml's base: the depth pill, the
// muted drawing rows, the pane breadcrumb, the key-value and settings tables,
// the wording flow, the reading view, and the availability footnotes. Nothing
// here restyles a shell widget - the two review pages must keep looking like
// one product - and every colour is a base custom property, so the page
// follows the same light and dark palettes the diff page does.
const stateStyle = `.pill.depth-detailed{background:var(--add-bg);color:var(--add)}
.pill.depth-standard{background:var(--hunk-bg);color:var(--hunk)}
.nodes .anon>details>summary{color:var(--muted);font-style:italic;font-size:12px}
.nodes .anon li{color:var(--muted);padding:1px 10px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;font-size:12px}
.nodes .anon .kind,.nodes .kind{opacity:.75;font-size:11.5px}
.leaf>.label{display:block;padding:1px 8px 1px 16px;color:var(--muted);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.nodes summary>.label .type+.name{margin-left:0}
.pane.object>h2{margin-top:2px}
.pane>.crumbs{margin-bottom:2px}
.crumbs a.part{color:var(--muted);text-decoration:none}
.crumbs a.part:hover{color:var(--accent);text-decoration:underline}
table.kv td:first-child{color:var(--muted);min-width:12em}
table.kv tr.group th{background:var(--panel);text-align:left}
.contains{margin:4px 0 10px;padding-left:24px}
.contains li{margin:2px 0}
details.mappings{margin:6px 0}
.wording .textbox{padding:8px 12px}
.wording .textbox+.textbox{border-top:1px dashed var(--line)}
.boxlabel{color:var(--muted);font-size:12px;margin:0 0 4px}
.flow{white-space:pre-wrap;margin:4px 0;max-width:75ch;line-height:1.6}
.run.b{font-weight:600}
.run.i{font-style:italic}
.run.u{text-decoration:underline}
.run.s{text-decoration:line-through}
.run.var{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;font-size:12px;background:var(--hunk-bg);color:var(--hunk);border-radius:4px;padding:0 4px;text-decoration:none}
a.run.var:hover{text-decoration:underline}
.contents{border:1px solid var(--line);border-radius:6px;padding:6px 0;margin:6px 0 14px;background:var(--bg)}
.contents .ct{padding:3px 16px}
.contents .ct+.ct{border-top:1px solid var(--line-soft)}
.contents .d1{padding-left:34px}.contents .d2{padding-left:52px}.contents .d3{padding-left:70px}
.contents .d4{padding-left:88px}.contents .d5{padding-left:106px}.contents .d6{padding-left:124px}
.contents .ct-head{font-size:12.5px;font-weight:600;color:var(--fg);text-decoration:none}
.contents .ct-head:hover{color:var(--accent);text-decoration:underline}
.contents .flow{margin:2px 0 6px;font-size:14px}
.placement .props,ul.availability .why{color:var(--muted)}
ul.availability{margin:6px 0;padding-left:20px}
ul.availability li{margin:4px 0}
ul.availability .state{font-size:12px;color:var(--mod);background:var(--mod-bg);border-radius:8px;padding:0 6px}
ul.availability .state.available{color:var(--add);background:var(--add-bg)}
details.availability-objects,details.not-carried{margin:10px 0;color:var(--muted)}
`
