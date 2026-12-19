package designstate

// Label resolves a stored code against a format table.
//
// A code outside its table reports nothing rather than a guess, so a repository
// or package version these tables do not cover reports an absent value rather
// than a wrong one. The caller emits no value for the field and, if the
// omission needs explaining, declares it not-decoded.
func Label(labels []string, code int64) (string, bool) {
	if code < 0 || code >= int64(len(labels)) {
		return "", false
	}
	label := labels[code]
	if label == "" {
		return "", false
	}
	return label, true
}
