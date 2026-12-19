package payload

// The reader uses the shared plan that keeps no field tree. Only the public
// model is kept; bitmap buffers are borrowed spans, never copied.
type imageRecordProjection struct {
	data           []byte
	img            ImageRecord
	bitmapComplete bool
}

func (p *imageRecordProjection) observe(scope string, f *codecField, v codecProjectionValue, listItem bool) {
	if listItem {
		return
	}
	if scope == "" || scope == "Settings" || scope == "Path" {
		if scope == "" && f.name == "EmbeddedBitmap" {
			p.bitmapComplete = true
		}
		if f.kind == codecGroup || f.kind == codecChild || f.kind == codecList {
			return
		}
		if f.name == "Embedded" {
			p.img.Embedded = int32(v.word)
			if v.word == 0 {
				p.img.EmbeddedBitmap = &EmbeddedBitmap{}
			}
			return
		}
		applyImageRecordField(&p.img, f, v, v.start)
		if f.kind == codecU32 && f.name != "ClickOn" && f.name != "DeferredPlaceholderCode" {
			p.img.Words = append(p.img.Words, int32(v.word))
		}
		return
	}
	d := p.img.EmbeddedBitmap
	if d == nil {
		return
	}
	word := int32(v.word)
	switch scope {
	case "Head":
		d.Head[int(f.name[0]-'0')] = word
	case "Mid":
		d.Mid[int(f.name[0]-'0')] = word
	case "Palette0", "Palette1", "Palette2", "Fore", "Back", "Tint":
		var color *Color
		switch scope {
		case "Palette0":
			color = &d.Palette[0]
		case "Palette1":
			color = &d.Palette[1]
		case "Palette2":
			color = &d.Palette[2]
		case "Fore":
			color = &d.Fore
		case "Back":
			color = &d.Back
		case "Tint":
			color = &d.Tint
		}
		if f.name == "selector" {
			color.Selector = uint32(word)
		}
		if f.name == "value" {
			color.Value = uint32(word)
		}
	case "EmbeddedBitmap":
		switch f.name {
		case "LeadVersion":
			d.LeadVersion = word
		case "Bits":
			d.Bits, d.BitsAt = p.data[v.start:v.end], v.start
		case "Original":
			d.Original = p.data[v.start:v.end]
		case "Field1":
			d.Field1 = word
		case "Field2":
			d.Field2 = word
		case "Field3":
			d.Field3 = word
		case "Field4":
			d.Field4 = word
		case "Field5":
			d.Field5 = word
		case "Field6":
			d.Field6 = word
		case "Name":
			d.Name = v.text.string()
		case "Path":
			d.Path = v.text.string()
		case "Original2":
			d.Original2 = v.text.string()
		}
	}
}
