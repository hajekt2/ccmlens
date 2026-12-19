package exstream

import (
	"context"
	"fmt"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/designstate"
)

// MessagePageTypes reads the stored MSGPAGETYPE of the MESSAGE rows named.
//
// One table holds three design object classes - pages, paragraphs, and the
// message class - and MSGPAGETYPE is the column that tells them apart.
// Nothing in a traversal says which of the three a row is: the same row is
// reached as a page through a document, as a paragraph through a section, and
// as a bare reference through an inventory. A consumer that has to name the
// object rather than the route it arrived by needs this column, and reading it
// is one indexed lookup over a handful of OIs.
//
// A row whose versions disagree about their page type is left out rather than
// resolved to one of them. That would be a row that changed class between
// versions, which nothing in the design model allows, so reporting it as either
// class would be a guess; the caller keeps whatever it already knew.
//
// The result holds only the OIs the table actually has. An OI absent from the
// map was not a MESSAGE row - OI spaces are per table, so the same number is a
// different object in PAGETEMPLATE - and a caller must not read absence as a
// class.
func (s Store) MessagePageTypes(ctx context.Context, ois []int64) (map[int64]int64, error) {
	pending := make([]int64, 0, len(ois))
	for _, oi := range uniqueInt64s(ois) {
		if oi != 0 {
			pending = append(pending, oi)
		}
	}
	if len(pending) == 0 {
		return map[int64]int64{}, nil
	}
	exists, err := s.tableExists(ctx, "MESSAGE")
	if err != nil || !exists {
		return map[int64]int64{}, err
	}
	if s.readModel == nil {
		return nil, fmt.Errorf("MESSAGE page types require the shared read model")
	}
	result, _, err := s.readModel.MessagePageTypes(ctx, pending)
	return result, err
}

// messageKindRefusal keeps a page or paragraph read honest for MESSAGE, the one
// table that stores three objects: the row read must be the class the caller
// named, or the read refuses instead of answering that row under the wrong
// class. The accepted class is the identity registry's own subtype selector, the
// one `object list` selects and the stored selector uses, so describe and where-used
// cannot name one row's class differently. Paragraphs are MSGPAGETYPE 8 and
// pages are every other stored class.
//
// A kind whose identity carries no subtype selector passes unchanged. A row holds
// no stated class when its stored histories disagree about it or store none;
// absence is not a class, so that row answers either kind rather than being
// refused on a guess.
func (s Store) messageKindRefusal(ctx context.Context, kind string, oi int64, name string) error {
	identity, registered := designmodel.KindIdentityForKind(kind)
	if !registered || identity.Subtype == nil {
		return nil
	}
	pageTypes, err := s.MessagePageTypes(ctx, []int64{oi})
	if err != nil {
		return err
	}
	pageType, held := pageTypes[oi]
	if !held || identity.MatchesSubtype(int32(pageType)) {
		return nil
	}
	actual := "paragraph"
	if kind == "paragraph" {
		actual = "page"
	}
	return notFoundf("%q is a %s, not a %s", name, actual, kind)
}

// supportUseOwnerKind names the design object a reference's owner is, and it
// asks that question of the owner's own row rather than of the route.
//
// A SupportObjectUse carries two words: what the reference points at, and the
// route that reached the owner (`use.Role`, for instance "page_rule" for
// MESSAGE.RULE_OI). For every owner table that holds one class, the route word
// names that class correctly. MESSAGE is the exception: it stores pages,
// paragraphs and the message class side by side, and the MSGPAGETYPE on
// the owner's own row says which of the three that row is. Naming a MESSAGE
// owner by its route would publish the paragraph that owns an inline rule as a
// page, so one row would be a paragraph under `object where-used` and a page
// under `object describe`.
//
// The class comes from `designstate.ObjectTypeForMessagePageType`, the
// classifier the published design state and the where-used walk already use, so
// one row cannot be given one class by one command and another class by the
// next. ok=false is the case that classifier refuses - the row holds no page
// type, or a code the format's enumeration does not cover, or versions that
// disagree about it - and the owner is then named by the message class, the one
// word true of all three. The caller decides how much more to say: the
// where-used walk adds an entry to `unknown`, and a describe has no such field
// and publishes the message class alone.
func supportUseOwnerKind(use SupportObjectUse, ownerOI int64, pageTypes map[int64]int64) (kind string, ok bool) {
	if use.Table != "MESSAGE" {
		return use.Kind, true
	}
	pageType, held := pageTypes[ownerOI]
	if !held {
		return "message", false
	}
	class, stated := designstate.ObjectTypeForMessagePageType(pageType)
	if !stated {
		return "message", false
	}
	return class, true
}
