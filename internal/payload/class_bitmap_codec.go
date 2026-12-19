package payload

func projectEmbeddedBitmap(v *codecValue) EmbeddedBitmap {
	d := EmbeddedBitmap{LeadVersion: v.u32("LeadVersion"), Field1: v.u32("Field1"), Field2: v.u32("Field2"),
		Field3: v.u32("Field3"), Field4: v.u32("Field4"), Field5: v.u32("Field5"), Field6: v.u32("Field6"),
		Fore: colorMember(v, "Fore"), Back: colorMember(v, "Back"), Tint: colorMember(v, "Tint"),
		Name: v.textAt("Name"), Path: v.textAt("Path"), Original2: v.textAt("Original2")}
	for i, name := range []string{"Palette0", "Palette1", "Palette2"} {
		d.Palette[i] = colorMember(v, name)
	}
	if head := v.field("Head"); head != nil {
		for i, field := range head.children {
			d.Head[i] = int32(field.word)
		}
	}
	if mid := v.field("Mid"); mid != nil {
		for i, field := range mid.children {
			d.Mid[i] = int32(field.word)
		}
	}
	if bits := v.field("Bits"); bits != nil {
		d.Bits, d.BitsAt = bits.resource, bits.start
	}
	if original := v.field("Original"); original != nil {
		d.Original = original.resource
	}
	return d
}
