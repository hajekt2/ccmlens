package payload

type paragraphFormatProjection struct {
	value      ParagraphFormat
	legacyMode int32
}

func newParagraphFormatProjection() *paragraphFormatProjection {
	return &paragraphFormatProjection{value: ParagraphFormat{RuleIndex: paragraphFormatNoRule}}
}

func (p *paragraphFormatProjection) observe(scope string, field *codecField, value codecProjectionValue, listItem bool) {
	if listItem {
		if scope == "indexEntries" && field.name == "indexChildren" && len(p.value.IndexEntries) > 0 {
			entry := &p.value.IndexEntries[len(p.value.IndexEntries)-1]
			entry.Children = append(entry.Children, ParaIndexChild{})
			return
		}
		if scope != "" {
			return
		}
		switch field.name {
		case "tabs":
			p.value.Tabs = append(p.value.Tabs, Point{})
		case "indexEntries":
			p.value.IndexEntries = append(p.value.IndexEntries, ParaIndexEntry{})
		case "runs":
			p.value.Runs = append(p.value.Runs, ParaRun{})
		}
		return
	}
	word := int32(value.word)
	switch scope {
	case "color":
		switch field.name {
		case "selector":
			p.value.Color.Selector = uint32(word)
		case "value":
			p.value.Color.Value = uint32(word)
		}
		return
	case "flowMethod":
		if field.name == "flowMethodWord" {
			p.value.FlowMethod, p.value.FlowMethodOffset, p.value.FlowMethodPresent = word, value.start, true
		}
		return
	case "tabs":
		if len(p.value.Tabs) == 0 {
			return
		}
		tab := &p.value.Tabs[len(p.value.Tabs)-1]
		if field.name == "x" {
			tab.X = word
		} else if field.name == "y" {
			tab.Y = word
		}
		return
	case "indexEntries":
		if len(p.value.IndexEntries) == 0 {
			return
		}
		entry := &p.value.IndexEntries[len(p.value.IndexEntries)-1]
		switch field.name {
		case "childCount":
			entry.ChildCount = word
		case "mode":
			entry.Mode = word
		case "value":
			entry.Value = word
		case "text":
			entry.Text = value.text.string()
		}
		return
	case "indexChildren":
		if len(p.value.IndexEntries) == 0 {
			return
		}
		entry := &p.value.IndexEntries[len(p.value.IndexEntries)-1]
		if len(entry.Children) == 0 {
			return
		}
		child := &entry.Children[len(entry.Children)-1]
		switch field.name {
		case "mode":
			child.Mode = word
		case "value":
			child.Value = word
		case "text":
			child.Text = value.text.string()
		}
		return
	case "runs":
		if len(p.value.Runs) == 0 {
			return
		}
		run := &p.value.Runs[len(p.value.Runs)-1]
		switch field.name {
		case "kind":
			run.Kind = word
		case "text":
			run.Text = value.text.string()
		case "Word1":
			run.Word1 = word
		case "Field1":
			run.Field1 = word
		case "Field2":
			run.Field2 = word
		case "Field3":
			run.Field3 = word
		case "Text2":
			run.Text2 = value.text.string()
		case "Field4":
			run.Field4 = word
		case "Field5":
			run.Field5 = word
		case "Field6":
			run.Field6 = word
		case "Field7":
			run.Field7 = word
		}
		return
	case "":
	default:
		return
	}

	if field.inWords {
		p.value.Words = append(p.value.Words, word)
	}
	switch field.name {
	case "textIndent":
		p.value.TextIndent = word
	case "startIndent":
		p.value.StartIndent = word
	case "endIndent":
		p.value.EndIndent = word
	case "spaceBefore":
		p.value.SpaceBefore = word
	case "spaceAfter":
		p.value.SpaceAfter = word
	case "lineHeight":
		p.value.LineHeight = word
	case "lineSpacing":
		p.value.LineSpacing = word
	case "defaultTab":
		p.value.DefaultTab = word
	case "align":
		p.value.Align = word
	case "listType":
		p.value.ListType, p.value.ListTypeOffset = word, value.start
	case "numberType":
		p.value.NumberType = word
	case "numberValue":
		p.value.NumberValue = word
	case "numberCountMode":
		p.value.NumberCountMode = word
	case "numberIndent":
		p.value.NumberIndent = word
	case "numberCounter":
		p.value.NumberCounter, p.value.NumberCounterOffset = word, value.start
	case "numberLevel":
		p.value.NumberLevel, p.value.NumberLevelOffset = word, value.start
	case "numberColor":
		p.value.NumberColor = word
	case "bulletFontIndex":
		p.value.BulletFontIndex = word
	case "numberString":
		p.value.NumberString, p.value.HasNumberString, p.value.NumberStringOffset = value.text.string(), true, value.start
	case "tocSelector":
		p.value.TOCEntrySelector, p.value.TOCEntryOffset = word, value.start
		if word != 0 {
			p.value.TOCEntry = &ParaTOCEntry{Selector: word}
		}
	case "tocLegacyMode":
		p.legacyMode = word
		p.setLegacyTOCMode()
	case "tocLegacyValue":
		if p.value.TOCEntry != nil {
			p.value.TOCEntry.Value = word
			p.setLegacyTOCMode()
		}
	case "tocLegacyText":
		if p.value.TOCEntry != nil {
			p.value.TOCEntry.Text = value.text.string()
		}
	case "tocMode":
		if p.value.TOCEntry != nil {
			p.value.TOCEntry.Mode = word
		}
	case "tocText":
		if p.value.TOCEntry != nil {
			p.value.TOCEntry.Text = value.text.string()
		}
	case "tocValue":
		if p.value.TOCEntry != nil {
			p.value.TOCEntry.Value = word
		}
	case "indexCount":
		p.value.IndexEntryCount, p.value.IndexEntryOffset = word, value.start
	case "color", "metadata", "block102", "pdfBookmark", "flowMethod", "block106", "block107", "block108":
	case "runs":
		if p.value.Runs == nil {
			p.value.Runs = make([]ParaRun, 0)
		}
	case "keepWithNext":
		p.value.KeepWithNext = word
	case "refFlag":
		p.value.RefFlag = word
	case "refVariable":
		p.value.RefVariable = word
	case "refWord":
		p.value.RefWord = word
	case "Word1":
		p.value.Word1 = word
	case "Word2":
		p.value.Word2 = word
	case "Word3":
		p.value.Word3 = word
	case "styleOI":
		p.value.StyleOI, p.value.StyleOIPresent, p.value.StyleOIOffset = word, true, value.start
	case "Word4":
		p.value.Word4 = word
	case "Word5":
		p.value.Word5 = word
	case "Word6":
		p.value.Word6 = word
	case "Word7":
		p.value.Word7 = word
	case "Word8":
		p.value.Word8 = word
	case "spaceBetween":
		p.value.SpaceBetween = word
	case "keepTogether":
		p.value.KeepTogether = word
	case "ruleIndex":
		p.value.RuleIndex = word
	case "Word9":
		p.value.Word9 = word
	}
	switch field.name {
	case "keepWithNext":
		p.value.ScalarTailOffsets[0] = value.start
	case "Word1":
		p.value.ScalarTailOffsets[1] = value.start
	case "Word2":
		p.value.ScalarTailOffsets[2] = value.start
	case "Word3":
		p.value.ScalarTailOffsets[3] = value.start
	case "Word4":
		p.value.ScalarTailOffsets[4] = value.start
	case "Word5":
		p.value.ScalarTailOffsets[5] = value.start
	case "Word6":
		p.value.ScalarTailOffsets[6] = value.start
	case "Word7":
		p.value.ScalarTailOffsets[7] = value.start
	case "Word8":
		p.value.ScalarTailOffsets[8] = value.start
	case "spaceBetween":
		p.value.ScalarTailOffsets[9] = value.start
	}
}

func (p *paragraphFormatProjection) setLegacyTOCMode() {
	if p.value.TOCEntry == nil {
		return
	}
	switch {
	case p.legacyMode != 0:
		p.value.TOCEntry.Mode = 2
	case p.value.TOCEntry.Value < 1:
		p.value.TOCEntry.Mode = 0
	default:
		p.value.TOCEntry.Mode = 1
	}
}
