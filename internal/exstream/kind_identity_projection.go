package exstream

import (
	"fmt"

	"github.com/hajekt2/ccmlens/internal/designmodel"
)

// KindIdentityWhere projects a structural subtype selector into the existing
// SQL-backed discovery and approval filters. Selector values come only from the
// design-owned identity registry, never from request input.
func KindIdentityWhere(identity designmodel.KindIdentity) string {
	if identity.Subtype == nil {
		return ""
	}
	selector := identity.Subtype
	return fmt.Sprintf("%s %s %d", selector.Column, selector.Operator, selector.Value)
}
