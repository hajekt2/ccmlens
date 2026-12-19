package payload

import "errors"

// A visitor projects semantic fields while the shared declaration owns byte
// order, version gates and all count bounds. No byte reads happen here.
type compiledCodeProjection struct {
	blob          CodeBlob
	operand       CodeBlobOperand
	inOperand     bool
	runsValidated bool
}

func (p *compiledCodeProjection) observe(scope string, field *codecField, v codecProjectionValue, listItem bool) {
	b := &p.blob
	if listItem {
		// The declaration bounds the complete table count before this visitor
		// runs, so capacity is never reserved from an unbounded header scalar.
		switch scope {
		case "":
			switch field.name {
			case "Variables":
				if len(b.Variables) == 0 {
					b.Variables = make([]CodeBlobRef, 0, int(b.Counts[2]))
				}
				b.Variables = append(b.Variables, CodeBlobRef{})
			case "Functions":
				if len(b.Functions) == 0 {
					b.Functions = make([]CodeBlobRef, 0, int(b.Counts[3]))
				}
				b.Functions = append(b.Functions, CodeBlobRef{})
			case "Labels":
				if len(b.Labels) == 0 {
					b.Labels = make([]CodeBlobRef, 0, int(b.Word1))
				}
				b.Labels = append(b.Labels, CodeBlobRef{})
			case "Ops":
				if len(b.Ops) == 0 {
					b.Ops = make([]CodeBlobOp, 0, int(int64(b.Counts[4])*2))
				}
				b.Ops = append(b.Ops, CodeBlobOp{})
			case "Slots":
				if len(b.Slots) == 0 {
					b.Slots = make([]CodeBlobSlot, 0, int(int64(b.Word2)*4))
				}
				b.Slots = append(b.Slots, CodeBlobSlot{})
			case "Numbers":
				b.Numbers = append(b.Numbers, "")
			case "Dates":
				b.Dates = append(b.Dates, CodeBlobDate{})
			case "Pairs":
				b.Pairs = append(b.Pairs, [2]int32{})
			case "Operands":
				if v.listItemDone {
					if v.decodeError == nil || errors.Is(v.decodeError, ErrEncoding) || p.operand.Flag == 0 || p.runsValidated ||
						!p.operand.HasKind && p.operand.Length == 0 && errors.Is(v.decodeError, ErrShort) {
						b.Operands = append(b.Operands, p.operand)
					}
					p.inOperand = false
				} else {
					p.operand = CodeBlobOperand{}
					p.inOperand = true
					p.runsValidated = false
				}
			case "Traces":
				b.Traces = append(b.Traces, CodeBlobTrace{})
			}
		case "Runs":
			if field.name == "Pairs" {
				p.operand.Pairs = append(p.operand.Pairs, CodeBlobOperandPair{})
			}
		}
		return
	}
	word := int32(v.word)
	switch scope {
	case "":
		for i, name := range compiledCodeCountNames {
			if field.name == name {
				b.Counts[i] = word
				return
			}
		}
		for i, name := range compiledCodeHalfNames {
			if field.name == name {
				b.Halves[i] = uint16(v.word)
				return
			}
		}
		switch field.name {
		case "Word1":
			b.Word1, b.HasExtra = word, true
		case "Word2":
			b.Word2 = word
		case "Half8":
			b.Half1 = uint16(v.word)
		case "Byte":
			b.Byte = uint8(v.word)
		case "Source":
			b.Source = v.text.string()
		case "Operands":
		}
	case "Variables", "Functions", "Labels":
		refs := b.Variables
		if scope == "Functions" {
			refs = b.Functions
		}
		if scope == "Labels" {
			refs = b.Labels
		}
		r := &refs[len(refs)-1]
		for i := range r.Words {
			if field.name == compiledCodeWordNames[i] {
				r.Words[i] = word
				return
			}
		}
		switch field.name {
		case "Name":
			r.Name = v.text.string()
		case "Word":
			r.Word = word
		case "RefID":
			r.RefID, r.HasRefID = word, true
		}
	case "Ops":
		op := &b.Ops[len(b.Ops)-1]
		switch field.name {
		case "Word":
			op.Word = word
		case "A":
			op.A = uint8(v.word)
		case "B":
			op.B = uint8(v.word)
		case "Half":
			op.Half = uint16(v.word)
		case "Extra":
			op.Extra = word
		}
	case "Slots":
		slot := &b.Slots[len(b.Slots)-1]
		switch field.name {
		case "Word":
			slot.Word = word
		case "Half":
			slot.Half = uint16(v.word)
		case "Hi":
			slot.Hi = uint16(v.word)
		}
	case "Numbers":
		b.Numbers[len(b.Numbers)-1] = v.text.string()
	case "Dates":
		date := &b.Dates[len(b.Dates)-1]
		if field.name == "Ticks" {
			date.Ticks = v.word
		}
		if field.name == "Zone" {
			date.Zone = word
		}
	case "Pairs":
		if p.inOperand {
			pair := &p.operand.Pairs[len(p.operand.Pairs)-1]
			switch field.name {
			case "A":
				pair.A = word
			case "B":
				pair.B = word
			case "C":
				pair.C = word
			case "D":
				pair.D = word
			}
		} else {
			pair := &b.Pairs[len(b.Pairs)-1]
			if field.name == "A" {
				pair[0] = word
			}
			if field.name == "B" {
				pair[1] = word
			}
		}
	case "Operands":
		e := &p.operand
		switch field.name {
		case "Flag":
			e.Flag = word
		case "Length":
			e.Length = word
		case "Kind":
			e.Kind, e.HasKind = word, true
		case "Text":
			e.Text = v.text.string()
		}
	case "Runs":
		if field.name == "Words" {
			p.runsValidated = true
		}
	case "Words":
		p.operand.Words = append(p.operand.Words, word)
	case "Traces":
		trace := &b.Traces[len(b.Traces)-1]
		for i, name := range compiledCodeWordNames {
			if field.name == name {
				trace.Words[i] = word
				return
			}
		}
		if field.name == "Half0" {
			trace.Halves[0] = uint16(v.word)
		}
		if field.name == "Half1" {
			trace.Halves[1] = uint16(v.word)
		}
		if field.name == "Byte" {
			trace.Byte = uint8(v.word)
		}
	}
}
