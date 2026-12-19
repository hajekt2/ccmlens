package payload

// ReadComponentRuleNamePrefix decodes the declared fields through Name and returns
// the byte offset immediately after that field. The class-specific tail is
// left unread.
func ReadComponentRuleNamePrefix(c *Cursor) (ComponentRule, int, bool) {
	p := componentRuleProjection{}
	value := decodeCodecMode(c, &componentRuleNamePrefixCodec, 0, false, p.observe, "")
	p.rule.Version = value.version
	return p.rule, p.nameEnd, p.nameEnd > 0 && c.Ok()
}

type componentRuleProjection struct {
	rule             ComponentRule
	code             compiledCodeProjection
	compiledComplete bool
	nameEnd          int
}

func (p *componentRuleProjection) observe(scope string, f *codecField, v codecProjectionValue, listItem bool) {
	if scope != "" {
		if scope == "CodeBlob" {
			scope = ""
		}
		p.code.observe(scope, f, v, listItem)
		return
	}
	w := int32(v.word)
	r := &p.rule
	switch f.name {
	case "Word1", "Field1", "SourcePresent", "CompiledPresent":
		r.Words = append(r.Words, w)
		if f.name == "CompiledPresent" && w != 0 {
			r.HasCodeBlob = true
			r.CodeBlob = &p.code.blob
		}
	case "OI":
		r.OI = w
	case "OwnerTableNumber":
		r.OwnerTableNumber = w
		r.HasOwnerTN = true
	case "DefaultInclude":
		r.DefaultInclude = w
		r.HasDefaultInclude = true
	case "SimpleCondition":
		r.SimpleCondition = w
		r.HasSimpleCondition = true
	case "ConditionVarOI":
		r.ConditionVarOI = w
		r.HasConditionVarOI = true
	case "CompareValue":
		r.CompareValue = v.text.string()
		r.HasCompareValue = true
	case "WatchLevel":
		r.WatchLevel = w
		r.HasWatchLevel = true
	case "TraceLevel":
		r.TraceLevel = w
		r.HasTraceLevel = true
	case "Name":
		r.Name = v.text.string()
		r.HasName = true
		p.nameEnd = v.end
	case "InLibrary":
		r.InLibrary = w
		r.HasInLibrary = true
	case "SubstitutionTime":
		r.SubstitutionTime = w
		r.HasSubstitutionTime = true
	case "Script":
		r.Script = v.text.string()
		r.HasScript = true
	case "CodeBlob":
		p.compiledComplete = true
		p.code.blob.Version = int32(v.version)
		p.code.blob.HasExtra = int32(v.version) >= codeBlobExtraFrom
		r.CodeBlob = &p.code.blob
	}
}
