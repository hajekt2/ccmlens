package exstream

import "encoding/json"

// Reported carries a value together with the decoder's verdict about that
// value.
//
// Value is a pointer so a decoded zero value remains distinguishable from an
// unknown value.  Reported values are constructed with ReportedDecoded or
// ReportedUnknown.
type Reported[T any] struct {
	Value  *T     `json:"value,omitzero"`
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

// ReportedDecoded constructs a value established by a complete decode.
func ReportedDecoded[T any](value T) Reported[T] {
	return Reported[T]{Value: &value, Status: "decoded"}
}

// ReportedUnknown constructs an unknown value and preserves the decoder's
// reason for withholding it.
func ReportedUnknown[T any](reason string) Reported[T] {
	return Reported[T]{Status: "unknown", Reason: reason}
}

func reportedPointerState[T any](value *T, status, reason string) Reported[T] {
	if status == "decoded" && value != nil {
		return ReportedDecoded(*value)
	}
	if status == "unknown" {
		if value != nil {
			return Reported[T]{Value: value, Status: status, Reason: reason}
		}
		return ReportedUnknown[T](reason)
	}
	return Reported[T]{Value: value, Status: status, Reason: reason}
}

func reportedSlice[T any](value Reported[[]T]) []T {
	if value.Value == nil {
		return nil
	}
	return *value.Value
}

// UnmarshalJSON accepts the published reported envelope and the bare value
// form, so a source value stored without the envelope can be read.
func (r *Reported[T]) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err == nil && fields != nil {
		if _, hasValue := fields["value"]; hasValue {
			var envelope struct {
				Value  *T     `json:"value,omitzero"`
				Status string `json:"status"`
				Reason string `json:"reason,omitempty"`
			}
			if err := json.Unmarshal(data, &envelope); err != nil {
				return err
			}
			*r = Reported[T]{Value: envelope.Value, Status: envelope.Status, Reason: envelope.Reason}
			return nil
		}
		if _, hasStatus := fields["status"]; hasStatus {
			var envelope struct {
				Value  *T     `json:"value,omitzero"`
				Status string `json:"status"`
				Reason string `json:"reason,omitempty"`
			}
			if err := json.Unmarshal(data, &envelope); err != nil {
				return err
			}
			*r = Reported[T]{Value: envelope.Value, Status: envelope.Status, Reason: envelope.Reason}
			return nil
		}
	}
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*r = ReportedDecoded(value)
	return nil
}
