package designstate

import "github.com/hajekt2/ccmlens/internal/payload"

// ProjectRuns resolves the font, the colour and the details shared by both text
// readers. The source callback resolves references and builds its own output
// shape. A font or a colour that does not resolve, or a refusal of the callback,
// discards the complete run collection, preserving the first refusal in body
// order. Details that could not be read do not: the runs keep their wording,
// font and colour, and say what is missing.
// Empty decoded bodies remain an empty collection.
func ProjectRuns[T any](text payload.TextRecord, body payload.TextBody,
	project func(payload.TextBodyRun, RunDetails, payload.TextStyle, payload.Color) (T, string)) ([]T, string) {
	if body.Stopped != "" {
		return nil, body.Stopped
	}
	details := textRunDetails(text, body)
	runs := make([]T, 0, len(body.Runs))
	for i, run := range body.Runs {
		if !run.HasFontIndex || run.FontIndex < 0 || run.FontIndex >= len(text.Styles) {
			return nil, "a body run has no validated font assignment"
		}
		style := text.Styles[run.FontIndex]
		if style.A <= 0 {
			return nil, "a body run selects a font with no identifier"
		}
		color := style.Color
		if run.HasColorIndex {
			if run.ColorIndex < 0 || run.ColorIndex >= len(text.Colors) {
				return nil, "a body run selects a colour the palette does not hold"
			}
			color = text.Colors[run.ColorIndex]
		}
		item, reason := project(run, details[i], style, color)
		if reason != "" {
			return nil, reason
		}
		runs = append(runs, item)
	}
	return runs, ""
}
