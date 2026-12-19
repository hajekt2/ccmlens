package payload

// ReadComponentRule reads one inline usage rule and leaves the cursor after its
// terminator.
func ReadComponentRule(c *Cursor) ComponentRule {
	p := componentRuleProjection{}
	priorClassVisit := c.codecClassVisit
	c.codecClassVisit = func(scope string, class *codecClass, version Version) {
		if priorClassVisit != nil {
			priorClassVisit(scope, class, version)
		}
		if scope == "CodeBlob" && class == &compiledCodeCodec {
			p.code.blob.Version = int32(version)
			p.code.blob.HasExtra = int32(version) >= codeBlobExtraFrom
		}
	}
	value := decodeCodecMode(c, &componentRuleCodec, 0, false, p.observe, "")
	c.codecClassVisit = priorClassVisit
	p.rule.Version = value.version
	if p.rule.HasCodeBlob && !p.compiledComplete && !c.Ok() {
		finishCompiledCodeRead(c, &p.code)
		p.rule.Stopped = p.code.blob.Stopped
		p.rule.CodeBlob = &p.code.blob
	}
	return p.rule
}
