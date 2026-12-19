package payload

import "strconv"

// The name a Font object goes by, owned once.
//
// A Font row has no name. Neither source stores one: the repository's FONT
// table carries FACENAME, POINTSIZE2X, BOLD and ITALIC and no NAME column, and
// a package catalog's font row carries the same four fields. Every artifact
// that has to name a font therefore renders one:
//
//	Font  Arial 6pt ()
//	Font  Arial 9.5pt Bold Italic ()
//	Font  Times New Roman 10pt ()
//
// The grammar is the face, the point size with a pt suffix, then Bold and
// Italic in that order when the flags are set, then the angle list in
// parentheses. The angle list is empty, because a font's stored angle data
// is not decoded on either side; the parentheses are still present, so the
// label ends in () rather than in the last style word.
//
// The size is stored in tenths of a point on both sides. It prints one decimal
// only when there is one, so 125 is 12.5pt and 60 is 6pt.
//
// It lives in payload rather than in either CLI, as MessagePageTypes does: it
// is knowledge about what the artifacts store, and the same rendering has to
// reach both CLIs, so a repository and its package give one object one name.
//
// No value is special-cased. A row with a zero point size renders 0pt, because
// the label states what the columns hold and the two sides must state it
// identically.
func FontLabel(face string, pointSizeTenths int64, bold, italic bool) string {
	label := face + " " + formatPointSize(pointSizeTenths) + "pt"
	if bold {
		label += " Bold"
	}
	if italic {
		label += " Italic"
	}
	return label + " ()"
}

// FontPointSizePT renders the stored tenths-of-a-point value with the two
// decimal places used by the repository text decoder. The package catalog and
// the repository FONT table store the same integer, so this is the shared
// presentation that lets a run compare its size without going through the
// human-facing FontLabel grammar.
func FontPointSizePT(pointSizeTenths int64) string {
	sign := ""
	if pointSizeTenths < 0 {
		sign, pointSizeTenths = "-", -pointSizeTenths
	}
	fraction := strconv.FormatInt((pointSizeTenths%10)*10, 10)
	if len(fraction) == 1 {
		fraction = "0" + fraction
	}
	return sign + strconv.FormatInt(pointSizeTenths/10, 10) + "." + fraction + "pt"
}

// formatPointSize renders tenths of a point the way the label does: one
// decimal place, dropped when it is zero.
func formatPointSize(tenths int64) string {
	sign := ""
	if tenths < 0 {
		sign, tenths = "-", -tenths
	}
	whole := strconv.FormatInt(tenths/10, 10)
	if tenths%10 == 0 {
		return sign + whole
	}
	return sign + whole + "." + strconv.FormatInt(tenths%10, 10)
}
