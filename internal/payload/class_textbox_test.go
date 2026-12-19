package payload

import (
	"encoding/binary"
	"testing"
)

func TestReadTextBoxRecordVersionGatesTrailingFields(t *testing.T) {
	wordData := func(values ...int32) []byte {
		data := make([]byte, len(values)*4)
		for index, value := range values {
			binary.LittleEndian.PutUint32(data[index*4:], uint32(value))
		}
		return data
	}
	zeroList := []byte{0, 0, 0, 0}

	withoutTrailer := ReadTextBoxRecord(New(nil), -0x12)
	if withoutTrailer.End != 0 || withoutTrailer.HasWrapAroundCode || withoutTrailer.HasPolyTextFlag || withoutTrailer.HasDocxPartCode {
		t.Fatalf("version -0x12 unexpectedly carried trailer fields: %+v", withoutTrailer)
	}

	data := append(append([]byte(nil), zeroList...), wordData(11, 22)...)
	wordPair := ReadTextBoxRecord(New(data), -0x14)
	if wordPair.End != len(data) || !wordPair.HasWrapAroundCode || !wordPair.HasPolyTextFlag || wordPair.HasDocxPartCode ||
		wordPair.WrapAroundCode != 11 || wordPair.PolyTextFlag != 22 {
		t.Fatalf("version -0x14 trailer fields = %+v, want the first pair only", wordPair)
	}

	data = append(append([]byte(nil), zeroList...), zeroList...)
	data = append(data, wordData(11, 22, 33)...)
	allFields := ReadTextBoxRecord(New(data), -0x9e)
	if allFields.End != len(data) || !allFields.HasWrapAroundCode || !allFields.HasPolyTextFlag || !allFields.HasDocxPartCode ||
		allFields.WrapAroundCode != 11 || allFields.PolyTextFlag != 22 || allFields.DocxPartCode != 33 {
		t.Fatalf("version -0x9e trailer fields = %+v, want all fields", allFields)
	}
}
