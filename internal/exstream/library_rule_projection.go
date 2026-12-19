package exstream

import (
	"context"
	"fmt"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

func (s Store) libraryRuleDescriptionColumns(ctx context.Context, name, mode string) (map[string]string, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("LIBRARYRULE descriptions require the shared read model")
	}
	row, _, err := s.readModel.LibraryRuleDescription(ctx, name, designmodel.VersionMode(mode))
	if err != nil {
		return nil, err
	}
	if row == nil {
		// The rules a designer never named store no NAME, and the name a design
		// state shows for one is composed from its owner. Read the other way, that
		// name reaches the rule. Only a name nothing stored gets here, so a library
		// rule's own name and a bare oi are answered exactly as they were.
		lookup, lookupErr := s.describeComposedRuleName(ctx, name, mode)
		if lookupErr != nil {
			return nil, lookupErr
		}
		if lookup != "" {
			if row, _, err = s.readModel.LibraryRuleDescription(ctx, lookup, designmodel.VersionMode(mode)); err != nil {
				return nil, err
			}
		}
		if row == nil {
			label := name
			switch {
			case lookup != "":
				// The name composed to a rule; only the selected mode cannot return
				// it, and the number says which rule that was.
				label = "OI " + lookup
			case parseInt(name) != 0:
				label = "OI " + name
			}
			return nil, notFoundf("rule %q not found for mode %q", label, mode)
		}
	}
	columns := map[string]string{}
	for field, value := range row {
		text, err := repositoryRowValue("LIBRARYRULE", field, value)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(text) != "" {
			columns[field] = text
		}
	}
	return columns, nil
}
func (s Store) libraryRuleRows(ctx context.Context, projection rowstore.Projection) ([]map[string]string, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("LIBRARYRULE fields require the shared read model")
	}
	projection.TextFields = projection.Fields
	rows, _, err := s.readModel.LibraryRuleRows(ctx, projection)
	if err != nil {
		return nil, err
	}
	var result []map[string]string
	for _, rule := range rows {
		fields := map[string]string{}
		for _, field := range projection.Fields {
			fields[field] = rule.Text(field)
		}
		result = append(result, fields)
	}
	return result, nil
}
func descriptionLibraryRuleScalars(columns map[string]string) designmodel.LibraryRuleScalars {
	fields := rowstore.Row{}
	for field, value := range columns {
		fields[field] = rowstore.TextValue(value)
	}
	return designmodel.InterpretLibraryRule(fields)
}
func (s Store) libraryRuleResourceRelationRows(ctx context.Context, table, target string, owners []objectVersion) ([]messageResourceRef, error) {
	projection := rowstore.Projection{Fields: []string{"SEQ_NUM", target}, NonNull: []string{target}, Order: []rowstore.OrderTerm{{Column: "OWNER_OI"}, {Column: "OWNER_VERSION"}, {Column: "SEQ_NUM"}, {Column: target}}}
	for _, owner := range owners {
		if predicate := messageOwnerPredicate(owner.OI, owner.Version); len(predicate) > 0 {
			projection.Any = append(projection.Any, predicate)
		}
	}
	if len(projection.Any) == 0 {
		return nil, nil
	}
	projection.TextFields = projection.Fields
	rows, _, err := s.readModel.LibraryRuleRelationRows(ctx, table, projection)
	if err != nil {
		return nil, err
	}
	var result []messageResourceRef
	for _, row := range rows {
		if oi := parseInt(row.Text(target)); oi != 0 {
			result = append(result, messageResourceRef{seq: parseInt(row.Text("SEQ_NUM")), refOI: oi})
		}
	}
	return result, nil
}

var libraryRuleLookupFields = []string{"OI", "VERSION", "NAME", "VERSION_STATUS", "RULE_TEXT", "RULETEXT", "CONDVAROI", "CONDBIT", "CONDVALUE", "ADVANCED", "DEFAULTINCLUDE", "INLIBRARY", "MAXCOPIES", "TRACELEVEL", "WATCHLEVEL"}
