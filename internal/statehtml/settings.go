package statehtml

import (
	"reflect"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designstate"
)

// Variable settings, rendered from the contract type itself.
//
// The settings are eight groups of scalar members, every one optional, and the
// page renders exactly the members the document states, under the JSON names
// the contract publishes - a reader who saw the JSON and a reader who saw this
// page saw the same words. Walking the struct by reflection is what keeps that
// true by construction: a member added to the contract appears here without
// this file knowing, and there is no second list of setting names to fall out
// of step with the first. The walk is deterministic because it is declaration
// order, which is the grouping order the contract chose.

// writeVariableSettings renders the stated settings as one table with a header
// row per group.
func (p *page) writeVariableSettings(settings *designstate.VariableSettings) {
	value := reflect.ValueOf(*settings)
	valueType := value.Type()
	var body strings.Builder
	for index := 0; index < valueType.NumField(); index++ {
		group := value.Field(index)
		if group.Kind() != reflect.Pointer || group.IsNil() {
			continue
		}
		rows := p.settingRows(group.Elem())
		if len(rows) == 0 {
			continue
		}
		body.WriteString("<tr class=\"group\"><th colspan=\"2\">" + p.Esc(jsonName(valueType.Field(index))) + "</th></tr>\n")
		for _, row := range rows {
			body.WriteString(row)
		}
	}
	if body.Len() == 0 {
		return
	}
	p.Raw("<h3>Variable settings</h3>\n<table class=\"kv\">\n<tbody>\n")
	p.Raw(body.String())
	p.Raw("</tbody>\n</table>\n")
}

// settingRows renders one group's stated members. The three member kinds are
// the three the contract types use; a kind this switch does not know is a
// contract change that must come here to be rendered, and the row it writes
// says so rather than guessing.
func (p *page) settingRows(group reflect.Value) []string {
	var rows []string
	groupType := group.Type()
	for _, member := range reflect.VisibleFields(groupType) {
		if member.Anonymous || !member.IsExported() {
			continue
		}
		field := group.FieldByIndex(member.Index)
		if field.Kind() == reflect.Pointer && field.IsNil() {
			continue
		}
		name := jsonName(member)
		var rendered string
		switch member := field.Interface().(type) {
		case *string:
			rendered = p.Esc(*member)
		case *int64:
			rendered = strconv.FormatInt(*member, 10)
		case *designstate.Ref:
			rendered = p.refText(*member)
		default:
			rendered = p.Esc("(unrendered contract member)")
		}
		rows = append(rows, "<tr><td>"+p.Esc(name)+"</td><td>"+rendered+"</td></tr>\n")
	}
	return rows
}

// jsonName is the published name of a contract member: the JSON tag without
// its options.
func jsonName(field reflect.StructField) string {
	tag := field.Tag.Get("json")
	if tag == "" {
		return field.Name
	}
	if comma := strings.IndexByte(tag, ','); comma >= 0 {
		tag = tag[:comma]
	}
	return tag
}
