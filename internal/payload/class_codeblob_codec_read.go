package payload

// ReadCodeBlob reads one compiled rule record. The cursor stops after its last
// trace entry, not at the end of the record that holds it.
func ReadCodeBlob(c *Cursor) CodeBlob {
	p := compiledCodeProjection{}
	value := decodeCodecMode(c, &compiledCodeCodec, 0, false, p.observe, "")
	p.blob.Version = int32(value.version)
	p.blob.HasExtra = int32(value.version) >= codeBlobExtraFrom
	finishCompiledCodeRead(c, &p)
	return p.blob
}
