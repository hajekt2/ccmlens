package exstream

// Format-and-reason entry points for the live-control, barcode-use, and
// text-frame families.
//
// The sequential adapters own their production decode.

const (
	controlSequentialStopReason   = "the implemented live-control classes did not consume the payload exactly"
	barcodeSequentialStopReason   = "the implemented barcode classes did not consume the payload exactly"
	textFrameSequentialStopReason = "the implemented text-frame classes did not consume the payload exactly"
)

func decodeComponentControlPayload(componentType int64, _ []byte, result ContentPayloadDecodeResult) ContentPayloadDecodeResult {
	result.Format = controlPayloadFormat(int32(componentType))
	result.Reason = controlSequentialStopReason
	result.Button = ReportedUnknown[DecodedContentButton](controlSequentialStopReason)
	return result
}

func decodeComponentBarcodeUsePayload(_ []byte, result ContentPayloadDecodeResult) ContentPayloadDecodeResult {
	result.Format = "exstream-component-0xffffff48-barcode-use"
	result.Reason = barcodeSequentialStopReason
	return result
}

func decodeComponentTextFramePayload(_ []byte, result ContentPayloadDecodeResult) ContentPayloadDecodeResult {
	result.Format = "exstream-component-0xffffff48-text-frame"
	result.Reason = textFrameSequentialStopReason
	result.TextFrame = ReportedUnknown[DecodedContentTextFrame](textFrameSequentialStopReason)
	return result
}
