package exstream

import (
	"context"
	"fmt"
)

func (s Store) styleUses(ctx context.Context, owner ObjectRef) ([]StyleUse, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("style uses require the shared read model")
	}
	facts, _, err := s.readModel.StyleUses(ctx, owner.OI, owner.Version)
	if err != nil {
		return nil, err
	}
	result := make([]StyleUse, 0, len(facts))
	for _, fact := range facts {
		row := map[string]string{}
		for field, value := range fact.ReadFields() {
			row[field] = valueString(value)
		}
		item := StyleUse{
			Seq:               parseInt(row["SEQ_NUM"]),
			Color:             row["COLOR"],
			ColorType:         row["COLORTYPE"],
			InternalStyle:     row["ISTYLE"],
			InternalTracking:  row["ITRACKING"],
			BulletColor:       row["BULLETCOLOR"],
			BulletColorType:   row["BULLETCOLORTYPE"],
			UnderlineWeight:   row["UNDERWGT"],
			UnderlinePosition: row["UNDERPOS"],
			Superscript:       truthyDBValue(row["SUPERSCRIPT"]),
			Subscript:         truthyDBValue(row["SUBSCRIPT"]),
			StyleBlobBytes:    int64(len(row["STYLEBLOB"])),
		}
		if oi := parseInt(row["STYLE_OI"]); oi != 0 {
			ref, err := s.lookupObjectRef(ctx, "style", "STYLES", "style", oi)
			if err != nil {
				return nil, err
			}
			item.Style = &ref
		}
		if oi := parseInt(row["FONT_OI"]); oi != 0 {
			ref, err := s.lookupObjectRef(ctx, "font", "FONT", "font", oi)
			if err != nil {
				return nil, err
			}
			item.Font = &ref
		}
		if oi := parseInt(row["BULLETFONT_OI"]); oi != 0 {
			ref, err := s.lookupObjectRef(ctx, "font", "FONT", "bullet_font", oi)
			if err != nil {
				return nil, err
			}
			item.BulletFont = &ref
		}
		result = append(result, item)
	}
	return result, nil
}
