package payload

import "errors"

func finishCompiledCodeRead(c *Cursor, p *compiledCodeProjection) {
	preserveCompiledCodeError(c)
	if c.Stop() == compiledCodeOperandTableStop && errors.Is(c.Err(), ErrShort) && p.operand.Flag != 0 && !p.operand.HasKind && p.operand.Length != 0 {
		c.stop = compiledCodeOperandTextStop
	}
	if !c.Ok() {
		p.blob.Stopped = c.Stop()
		if p.blob.Stopped == "" {
			p.blob.Stopped = "a compiled rule's declared fields"
		}
	}
}

func preserveCompiledCodeError(c *Cursor) {
	var rejection *Rejection
	if !errors.As(c.Err(), &rejection) {
		return
	}
	cause := rejection.Cause
	if !errors.Is(cause, ErrMismatch) && !errors.Is(cause, ErrShort) && !errors.Is(cause, ErrEncoding) && !errors.Is(cause, ErrExtendedLength) {
		return
	}
	c.rejectionCategory = rejection.Category
	c.err = cause
}

var compiledCodeCountNames = [...]string{"Count0", "Count1", "Count2", "Count3", "Count4", "Count5", "Count6", "Count7"}
var compiledCodeHalfNames = [...]string{"Half0", "Half1", "Half2", "Half3", "Half4", "Half5", "Half6", "Half7"}
var compiledCodeWordNames = [...]string{"Word0", "Word1", "Word2", "Word3", "Word4"}
