package exstream

import (
	"context"
)

type documentDescriptionOptions struct {
	componentDepth           int
	includeUsedBy            bool
	includeUnresolvedRefs    bool
	includeLifecycleFindings bool
	includeComponentFindings bool
}

func (s Store) DocumentDescription(ctx context.Context, name, mode string) (DocumentDescription, error) {
	s = s.WithMode(mode)
	return s.documentDescription(ctx, name, mode, documentDescriptionOptions{
		componentDepth:           1,
		includeUsedBy:            true,
		includeUnresolvedRefs:    true,
		includeLifecycleFindings: true,
		includeComponentFindings: true,
	})
}

func (s Store) documentContentTreeDescription(ctx context.Context, name, mode string, maxDepth int) (DocumentDescription, error) {
	return s.documentDescription(ctx, name, mode, documentDescriptionOptions{
		componentDepth: maxDepth,
	})
}

func (s Store) documentDescription(ctx context.Context, name, mode string, options documentDescriptionOptions) (DocumentDescription, error) {
	doc, err := s.selectDocument(ctx, name, mode)
	if err != nil {
		return DocumentDescription{}, err
	}

	result := DocumentDescription{
		Document: doc,
		Mode:     mode,
	}
	if err := s.enrichDocumentRule(ctx, &result.Document); err != nil {
		return result, err
	}

	if options.includeUsedBy {
		result.UsedBy, err = s.documentApplications(ctx, doc.OI, mode)
		if err != nil {
			return result, err
		}
	}
	result.Pages, err = s.documentPages(ctx, doc, mode)
	if err != nil {
		return result, err
	}
	pageOwners := make([]componentRefOwner, 0, len(result.Pages))
	pageIndexes := make([]int, 0, len(result.Pages))
	for index := range result.Pages {
		if result.Pages[index].OI == 0 || result.Pages[index].Version == 0 {
			continue
		}
		pageIndexes = append(pageIndexes, index)
		pageOwners = append(pageOwners, componentRefOwner{OI: result.Pages[index].OI, Version: result.Pages[index].Version, TN: "21"})
	}
	pageRefs, err := s.componentRefsForOwnerVersions(ctx, pageOwners)
	if err != nil {
		return result, err
	}
	var allPageRefs []ComponentRef
	for ownerIndex := range pageIndexes {
		allPageRefs = append(allPageRefs, pageRefs[ownerIndex]...)
	}
	if err := s.prefetchComponentFindings(ctx, allPageRefs, 0); err != nil {
		return result, err
	}
	for ownerIndex, pageIndex := range pageIndexes {
		result.Pages[pageIndex].Components, err = s.contentComponents(ctx, pageRefs[ownerIndex], 0, 0, options.componentDepth, map[string]bool{})
		if err != nil {
			return result, err
		}
	}
	result.Sections, err = s.documentSections(ctx, doc, mode)
	if err != nil {
		return result, err
	}
	if err := s.enrichDocumentSectionTree(ctx, result.Sections, mode, options, map[string]bool{}); err != nil {
		return result, err
	}

	if options.includeUnresolvedRefs {
		for _, item := range result.Pages {
			if item.OI == 0 {
				result.UnresolvedRefs = append(result.UnresolvedRefs, UnresolvedRef{Relation: "page", Seq: item.Seq, RefOI: item.RefOI})
			}
		}
		for _, item := range result.Sections {
			if item.OI == 0 {
				result.UnresolvedRefs = append(result.UnresolvedRefs, UnresolvedRef{Relation: "section", Seq: item.Seq, RefOI: item.RefOI})
			}
		}
	}

	if options.includeLifecycleFindings {
		result.LifecycleFindings = documentLifecycleFindings(result)
	}

	return result, nil
}
