package exstream

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
	"github.com/hajekt2/ccmlens/internal/rowstore"
)

type documentSectionTarget struct {
	OI                    int64
	Version               int64
	Name                  string
	Description           string
	Status                int64
	CheckoutStatus        string
	CheckoutUser          string
	Created               string
	LastEdited            string
	RuleOI                string
	DesignPageOI          string
	FlowTargetTypeCode    string
	JurisdictionUseCode   string
	NamedFlowOI           string
	MessageTypeOI         string
	EditablePropertyOI    string
	FrameUsageCode        string
	DataSectionUseCode    string
	DataSectionName       string
	AggregateBoundaryCode string
	CanAggregateCode      string
	HasContent            bool
	ContentBytes          int64
	MaxAllowedParas       string
	SectionNameNode       string
}

// lookupDocumentSectionTarget reads one section row, the latest version of it
// or the approved one, and answers from the store cache once it has.
//
// prefetchDocumentSectionTargets fills that cache for a whole tree level at
// once. The section walk is recursive, so without the prefetch each child read
// would be a round trip for its section target.
func (s Store) lookupDocumentSectionTarget(ctx context.Context, oi int64, mode string) (documentSectionTarget, error) {
	if target, ok := s.cachedDocumentSectionTarget(oi, mode); ok {
		return target, nil
	}
	targets, err := s.loadDocumentSectionTargets(ctx, []int64{oi}, mode)
	if err != nil {
		return documentSectionTarget{}, err
	}
	s.cacheDocumentSectionTargets([]int64{oi}, mode, targets)
	return targets[oi], nil
}

// prefetchDocumentSectionTargets reads every section row it is given that the
// store has not read yet, in bounded batches.
func (s Store) prefetchDocumentSectionTargets(ctx context.Context, ois []int64, mode string) error {
	if s.cache == nil {
		return nil
	}
	var pending []int64
	seen := map[int64]bool{}
	for _, oi := range ois {
		if oi == 0 || seen[oi] {
			continue
		}
		seen[oi] = true
		if _, cached := s.cachedDocumentSectionTarget(oi, mode); cached {
			continue
		}
		pending = append(pending, oi)
	}
	for start := 0; start < len(pending); start += s.batchSize() {
		end := min(start+s.batchSize(), len(pending))
		batch := pending[start:end]
		targets, err := s.loadDocumentSectionTargets(ctx, batch, mode)
		if err != nil {
			return err
		}
		s.cacheDocumentSectionTargets(batch, mode, targets)
	}
	return nil
}

func (s Store) cachedDocumentSectionTarget(oi int64, mode string) (documentSectionTarget, bool) {
	if s.cache == nil || s.cache.sectionTargets == nil {
		return documentSectionTarget{}, false
	}
	target, ok := s.cache.sectionTargets[mode+":"+strconv.FormatInt(oi, 10)]
	return target, ok
}

// cacheDocumentSectionTargets records a miss as an empty target, the same
// answer the single-row read gives for an OI the SECTION table does not hold.
func (s Store) cacheDocumentSectionTargets(ois []int64, mode string, targets map[int64]documentSectionTarget) {
	if s.cache == nil {
		return
	}
	if s.cache.sectionTargets == nil {
		s.cache.sectionTargets = map[string]documentSectionTarget{}
	}
	for _, oi := range ois {
		s.cache.sectionTargets[mode+":"+strconv.FormatInt(oi, 10)] = targets[oi]
	}
}

// loadDocumentSectionTargets reads a batch of section rows and keeps the first
// row each OI produces, which the version ordering makes the same row the
// single-OI read returned.
func (s Store) loadDocumentSectionTargets(ctx context.Context, ois []int64, mode string) (map[int64]documentSectionTarget, error) {
	result := map[int64]documentSectionTarget{}
	if len(ois) == 0 {
		return result, nil
	}
	rows, err := s.sectionTargets(ctx, ois, designmodel.SectionTargetColumns(), mode, true)
	if err != nil {
		return result, err
	}
	for _, section := range rows {
		item := documentSectionTarget{
			OI: section.Integer("OI"), Version: section.Integer("VERSION"),
			Name: section.Text("NAME"), Description: section.Text("DESCRIPTION"), Status: section.Integer("VERSION_STATUS"),
			CheckoutStatus: section.Text("CHECKOUTSTATUS"), CheckoutUser: section.Text("CHECKOUTUSER"),
			Created: section.Text("EDIT_CREATED"), LastEdited: section.Text("EDIT_LASTEDITED"),
			RuleOI: section.Text("RULE_OI"), DesignPageOI: section.Text("DESIGNPAGE_OI"),
			FlowTargetTypeCode: section.Text("FLOWTARGETTYPE"), JurisdictionUseCode: section.Text("JURISDICTIONUSE"),
			NamedFlowOI: section.Text("NAMEDFLOW_OI"), MessageTypeOI: section.Text("MESSTYPE_OI"), EditablePropertyOI: section.Text("EDITABLE_PROP_OI"),
			FrameUsageCode: section.Text("FRAMEUSAGE"), DataSectionUseCode: section.Text("DATASECTIONUSE"), DataSectionName: section.Text("DATASECTIONNAME"),
			AggregateBoundaryCode: section.Text("AGGR_GROUP"), CanAggregateCode: section.Text("CAN_AGGREGATE"),
			HasContent: section.Integer(rowstore.SectionContentPresent) == 1, ContentBytes: section.Integer(rowstore.SectionContentBytes),
			MaxAllowedParas: section.Text("MAX_ALLOWED_PARAS"), SectionNameNode: section.Text("SEC_NAME_NODE_LOC"),
		}
		result[item.OI] = item
	}
	return result, nil
}

func (s Store) enrichDocumentRule(ctx context.Context, doc *DocumentVersion) error {
	oi := parseInt(doc.RuleOI)
	if oi == 0 {
		return nil
	}
	ref, ruleText, err := s.lookupLibraryRule(ctx, oi)
	if err != nil {
		return err
	}
	doc.Rule = ruleFindingRef(ref)
	doc.RuleText = ruleText
	doc.HasRuleText = strings.TrimSpace(ruleText) != ""
	return nil
}

func (s Store) enrichSectionRules(ctx context.Context, sections []DocumentSection) error {
	designPageNames := map[int64]string{}
	namedFlowNames := map[int64]string{}
	messageTypeNames := map[int64]string{}
	if err := s.prefetchSectionRuleRefs(ctx, sections); err != nil {
		return err
	}
	for i := range sections {
		oi := parseInt(sections[i].RuleOI)
		if oi != 0 {
			ref, ruleText, err := s.lookupLibraryRule(ctx, oi)
			if err != nil {
				return err
			}
			sections[i].Rule = ruleFindingRef(ref)
			sections[i].RuleText = ruleText
			sections[i].HasRuleText = strings.TrimSpace(ruleText) != ""
		}
		designPageOI := parseInt(sections[i].DesignPageOI)
		if designPageOI != 0 {
			if name, ok := designPageNames[designPageOI]; ok {
				sections[i].DesignPageName = name
			} else {
				name, err := s.lookupNameByOI(ctx, "MESSAGE", designPageOI)
				if err != nil {
					return err
				}
				designPageNames[designPageOI] = name
				sections[i].DesignPageName = name
			}
		}
		namedFlowOI := parseInt(sections[i].NamedFlowOI)
		if namedFlowOI != 0 {
			if name, ok := namedFlowNames[namedFlowOI]; ok {
				sections[i].NamedFlowName = name
			} else {
				name, err := s.lookupNameByOI(ctx, "NAMED_FLOW", namedFlowOI)
				if err != nil {
					return err
				}
				namedFlowNames[namedFlowOI] = name
				sections[i].NamedFlowName = name
			}
		}
		messageTypeOI := parseInt(sections[i].MessageTypeOI)
		if messageTypeOI != 0 {
			if name, ok := messageTypeNames[messageTypeOI]; ok {
				sections[i].MessageTypeName = name
			} else {
				name, err := s.lookupNameByOI(ctx, "MESSAGETYPE", messageTypeOI)
				if err != nil {
					return err
				}
				messageTypeNames[messageTypeOI] = name
				sections[i].MessageTypeName = name
			}
		}
	}
	return nil
}

// prefetchSectionRuleRefs loads the rules and the named references of a whole
// level of sections before the loop below reads them one section at a time.
// Every lookup it warms is cache-backed, so this changes round trips only.
func (s Store) prefetchSectionRuleRefs(ctx context.Context, sections []DocumentSection) error {
	if len(sections) <= 1 || s.cache == nil {
		return nil
	}
	var ruleOIs, designPageOIs, namedFlowOIs, messageTypeOIs []int64
	for i := range sections {
		appendNonZeroOI(&ruleOIs, sections[i].RuleOI)
		appendNonZeroOI(&designPageOIs, sections[i].DesignPageOI)
		appendNonZeroOI(&namedFlowOIs, sections[i].NamedFlowOI)
		appendNonZeroOI(&messageTypeOIs, sections[i].MessageTypeOI)
	}
	if err := s.prefetchLibraryRules(ctx, ruleOIs); err != nil {
		return err
	}
	for _, group := range []struct {
		kind, table string
		ois         []int64
	}{
		{"page", "MESSAGE", designPageOIs},
		{"named_flow", "NAMED_FLOW", namedFlowOIs},
		{"message_type", "MESSAGETYPE", messageTypeOIs},
	} {
		if err := s.prefetchObjectRefs(ctx, group.kind, group.table, group.ois); err != nil {
			return err
		}
	}
	return nil
}

// appendNonZeroOI collects an OI column that the row model carries as text.
func appendNonZeroOI(target *[]int64, value string) {
	if oi := parseInt(value); oi != 0 {
		*target = append(*target, oi)
	}
}

// prefetchSectionLevel reads what a whole level of the section tree is about to
// ask for one section at a time: each section's child rows, the section rows
// those children name, each section's paragraphs, and the components those
// paragraphs own.
//
// The walk below is recursive and reads per section, which on a design with
// deep or wide section trees is four round trips per section - the largest
// block of queries left after the batching of the surrounding reads. Every read
// warmed here is cache-backed and keyed by the same identity the per-section
// call uses, so the walk gets the same rows and only the round trips change.
func (s Store) prefetchSectionLevel(ctx context.Context, sections []DocumentSection, mode string) error {
	if len(sections) <= 1 || s.cache == nil {
		return nil
	}
	owners := make([]objectVersion, 0, len(sections))
	for i := range sections {
		if sections[i].OI == 0 || sections[i].Version == 0 {
			continue
		}
		owners = append(owners, objectVersion{OI: sections[i].OI, Version: sections[i].Version})
	}
	if err := s.prefetchSectionChildRefs(ctx, owners); err != nil {
		return err
	}
	var childOIs []int64
	for _, owner := range owners {
		refs, _ := s.cachedSectionChildRefs(owner.OI, owner.Version)
		for _, ref := range refs {
			childOIs = append(childOIs, ref.refOI)
		}
	}
	if err := s.prefetchDocumentSectionTargets(ctx, childOIs, mode); err != nil {
		return err
	}
	if err := s.prefetchSectionParagraphs(ctx, owners, mode); err != nil {
		return err
	}
	var paragraphOwners []componentRefOwner
	for _, owner := range owners {
		paragraphs, ok := s.cachedSectionParagraphs(owner.OI, owner.Version, mode)
		if !ok {
			continue
		}
		for _, paragraph := range paragraphs {
			if paragraph.Version == 0 || paragraph.RefOI == 0 {
				continue
			}
			paragraphOwners = append(paragraphOwners, componentRefOwner{OI: paragraph.RefOI, Version: paragraph.Version, TN: "21", ParagraphSeq: paragraph.Seq})
		}
	}
	if len(paragraphOwners) == 0 {
		return nil
	}
	_, err := s.componentRefsForOwnerVersions(ctx, paragraphOwners)
	return err
}

func (s Store) enrichDocumentSectionTree(ctx context.Context, sections []DocumentSection, mode string, options documentDescriptionOptions, seen map[string]bool) error {
	if len(sections) == 0 {
		return nil
	}
	if err := s.enrichSectionRules(ctx, sections); err != nil {
		return err
	}
	if err := s.prefetchSectionLevel(ctx, sections, mode); err != nil {
		return err
	}
	for i := range sections {
		key := fmt.Sprintf("%d:%d", sections[i].OI, sections[i].Version)
		if sections[i].OI != 0 && sections[i].Version != 0 {
			if seen[key] {
				continue
			}
			seen[key] = true
		}
		var err error
		sections[i].Paragraphs, err = s.sectionParagraphs(ctx, sections[i].OI, sections[i].Version, mode)
		if err != nil {
			return err
		}
		sections[i].ComponentRefs, err = s.sectionComponents(ctx, sections[i].Paragraphs)
		if err != nil {
			return err
		}
		sections[i].Paragraphs = enrichParagraphs(sections[i].Paragraphs, sections[i].ComponentRefs)
		if options.includeComponentFindings {
			sections[i].ComponentFindings, err = s.componentFindings(ctx, sections[i].ComponentRefs)
			if err != nil {
				return err
			}
		}
		sections[i].Sections, err = s.sectionChildSections(ctx, sections[i], mode)
		if err != nil {
			return err
		}
		if err := s.enrichDocumentSectionTree(ctx, sections[i].Sections, mode, options, seen); err != nil {
			return err
		}
	}
	return nil
}

// sectionParagraphs answers with the paragraphs of one section, reading them
// once per store and from the cache afterwards. prefetchSectionParagraphs fills
// that cache for a whole tree level in one read.
func (s Store) sectionParagraphs(ctx context.Context, sectionOI, sectionVersion int64, mode string) ([]SectionParagraph, error) {
	if items, ok := s.cachedSectionParagraphs(sectionOI, sectionVersion, mode); ok {
		return items, nil
	}
	items, err := s.readSectionParagraphs(ctx, sectionOI, sectionVersion, mode)
	if err != nil {
		return items, err
	}
	s.cacheSectionParagraphs(sectionOI, sectionVersion, mode, items)
	cached, _ := s.cachedSectionParagraphs(sectionOI, sectionVersion, mode)
	if cached == nil && items != nil {
		return items, nil
	}
	return cached, nil
}

// cachedSectionParagraphs answers with a copy: enrichParagraphs edits the
// paragraphs its caller was handed, and the next caller for the same section
// must not see those edits.
func (s Store) cachedSectionParagraphs(oi, version int64, mode string) ([]SectionParagraph, bool) {
	if s.cache == nil || s.cache.sectionParagraphs == nil {
		return nil, false
	}
	items, ok := s.cache.sectionParagraphs[mode+":"+objectVersionKey(oi, version)]
	if !ok {
		return nil, false
	}
	if len(items) == 0 {
		return nil, true
	}
	result := make([]SectionParagraph, len(items))
	copy(result, items)
	return result, true
}

func (s Store) cacheSectionParagraphs(oi, version int64, mode string, items []SectionParagraph) {
	if s.cache == nil {
		return
	}
	if s.cache.sectionParagraphs == nil {
		s.cache.sectionParagraphs = map[string][]SectionParagraph{}
	}
	stored := make([]SectionParagraph, len(items))
	copy(stored, items)
	s.cache.sectionParagraphs[mode+":"+objectVersionKey(oi, version)] = stored
}

// prefetchSectionParagraphs reads the paragraphs of a whole level of sections
// in bounded batches, along with the references those paragraphs name.
func (s Store) prefetchSectionParagraphs(ctx context.Context, owners []objectVersion, mode string) error {
	if s.cache == nil {
		return nil
	}
	var pending []objectVersion
	seen := map[string]bool{}
	for _, owner := range owners {
		key := objectVersionKey(owner.OI, owner.Version)
		if owner.OI == 0 || owner.Version == 0 || seen[key] {
			continue
		}
		seen[key] = true
		if _, cached := s.cachedSectionParagraphs(owner.OI, owner.Version, mode); cached {
			continue
		}
		pending = append(pending, owner)
	}
	for start := 0; start < len(pending); start += s.batchSize() {
		end := min(start+s.batchSize(), len(pending))
		batch := pending[start:end]
		items, err := s.loadSectionParagraphs(ctx, batch, mode)
		if err != nil {
			return err
		}
		for _, owner := range batch {
			s.cacheSectionParagraphs(owner.OI, owner.Version, mode, items[objectVersionKey(owner.OI, owner.Version)])
		}
	}
	return nil
}

// sectionParagraphFromTarget maps a resolved paragraph row onto the placement
// that names it. It is the assembly both dialects share; the field list is
// identical either way, so there is one copy.
func sectionParagraphFromTarget(seq, refOI int64, target sectionParagraphTarget) SectionParagraph {
	var item SectionParagraph
	item.Seq = seq
	item.RefOI = refOI
	item.DXFElement = "paragraph"
	item.SourceTable = "MESSAGE"
	item.OI = target.OI
	item.Version = target.Version
	item.DisplayVersion = displayVersion(item.Version)
	item.Name = target.Name
	item.Status = target.Status
	item.StatusLabel = VersionStatusLabel(item.Status)
	item.CheckoutStatus = target.CheckoutStatus
	item.CheckoutUser = target.CheckoutUser
	item.Created = target.Created
	item.LastEdited = target.LastEdited
	item.TypeCode = target.TypeCode
	item.Type = pageEnumLabel("MSGPAGETYPE", item.TypeCode)
	item.TemplateOI = target.TemplateOI
	item.MessageTypeOI = target.MessageTypeOI
	item.PageTemplateOI = target.PageTemplateOI
	item.PaperTypeOI = target.PaperTypeOI
	item.PaperTypeVariableOI = target.PaperTypeVariableOI
	item.EditablePropertyOI = target.EditablePropertyOI
	item.IDVariableOI = target.IDVariableOI
	item.InitFunctionOI = target.InitFunctionOI
	item.ValidateFunctionOI = target.ValidateFunctionOI
	item.RuleOI = target.RuleOI
	item.StyleSheetOI = target.StyleSheetOI
	item.FlowTypeCode = target.FlowTypeCode
	item.FlowType = pageEnumLabel("FLOWTYPE", item.FlowTypeCode)
	item.FlowToPageOI = target.FlowToPageOI
	item.OrientationCode = target.OrientationCode
	item.Orientation = pageEnumLabel("PAGEORIENTATION", item.OrientationCode)
	item.DuplexCode = target.DuplexCode
	item.Duplex = pageEnumLabel("BOOL", item.DuplexCode)
	item.PagePlacementCode = target.PagePlacementCode
	item.PagePlacement = pageEnumLabel("PAGEPLACEMENT", item.PagePlacementCode)
	item.RenumberTextCode = target.RenumberTextCode
	item.RenumberText = pageEnumLabel("BOOL", item.RenumberTextCode)
	item.SendDefaultCode = target.SendDefaultCode
	item.SendDefault = pageEnumLabel("BOOL", item.SendDefaultCode)
	item.ChecksumCode = target.ChecksumCode
	item.Checksum = pageEnumLabel("BOOL", item.ChecksumCode)
	item.DefaultBackgroundCode = target.DefaultBackgroundCode
	item.DefaultBackground = pageEnumLabel("BOOL", item.DefaultBackgroundCode)
	item.CanSplitTextCode = target.CanSplitTextCode
	item.CanSplitText = pageEnumLabel("BOOL", item.CanSplitTextCode)
	item.InternetCode = target.InternetCode
	item.Internet = pageEnumLabel("BOOL", item.InternetCode)
	item.JurisdictionUseCode = target.JurisdictionUseCode
	item.JurisdictionUse = documentEnumLabel("JURISDICTIONUSE", item.JurisdictionUseCode)
	item.AggregateDataCode = target.AggregateDataCode
	item.AggregateData = paragraphEnumLabel("CAN_AGGR", item.AggregateDataCode)
	item.KeepWithNextCode = target.KeepWithNextCode
	item.KeepWithNext = pageEnumLabel("BOOL", item.KeepWithNextCode)
	item.KeepWithPreviousCode = target.KeepWithPreviousCode
	item.KeepWithPrevious = pageEnumLabel("BOOL", item.KeepWithPreviousCode)
	item.WidowOrphan = target.WidowOrphan
	item.TopFlowMargin = target.TopFlowMargin
	item.BottomFlowMargin = target.BottomFlowMargin
	item.TrackingLevel = target.TrackingLevel
	item.TrackBegin = target.TrackBegin
	item.TrackEnd = target.TrackEnd
	item.HyperlinkType = target.HyperlinkType
	item.HyperlinkTypeLabel = paragraphEnumLabel("HYPERLINK_TYPE", item.HyperlinkType)
	item.HyperlinkVarOI = target.HyperlinkVarOI
	item.HyperlinkOpensWindowCode = target.HyperlinkOpensWindowCode
	item.HyperlinkOpensWindow = pageEnumLabel("BOOL", item.HyperlinkOpensWindowCode)
	item.URL = target.URL
	item.UserIdentifier = target.UserIdentifier
	item.FormType = target.FormType
	item.TypeNameCode = target.TypeNameCode
	item.TypeName = paragraphEnumLabel("TYPE_NAME", item.TypeNameCode)
	item.GroupRequiredCode = target.GroupRequiredCode
	item.GroupRequired = pageEnumLabel("BOOL", item.GroupRequiredCode)
	item.RevisionTrackingCode = target.RevisionTrackingCode
	item.RevisionTracking = pageEnumLabel("BOOL", item.RevisionTrackingCode)
	item.InteractiveInterviewCode = target.InteractiveInterviewCode
	item.InteractiveInterview = paragraphEnumLabel("BINTERVIEW", item.InteractiveInterviewCode)
	item.WebFormCode = target.WebFormCode
	item.WebForm = pageEnumLabel("BOOL", item.WebFormCode)
	item.AccessibilityLanguageOptionCode = target.AccessibilityLanguageOptionCode
	item.AccessibilityLanguageOption = pageEnumLabel("ACCESS_LANG_OPTION", item.AccessibilityLanguageOptionCode)
	item.AccessibilityLanguageVariableOI = target.AccessibilityLanguageVariableOI
	item.UseForCBDOnlyCode = target.UseForCBDOnlyCode
	item.UseForCBDOnly = pageEnumLabel("BOOL", item.UseForCBDOnlyCode)
	item.SizeX = target.SizeX
	item.SizeY = target.SizeY
	item.DesignResolution = target.DesignResolution
	item.HasContent = target.HasContent
	item.ContentBytes = target.ContentBytes
	return item
}

// readSectionParagraphs answers with the paragraphs of one section.
//
// Both dialects take the same batched path - a relation read, then one batched
// target read - because a joined statement would resolve the version with a
// correlated subquery in its ON clause, which Jet rejects. Access therefore
// pays no round trip per paragraph.
func (s Store) readSectionParagraphs(ctx context.Context, sectionOI, sectionVersion int64, mode string) ([]SectionParagraph, error) {
	items, err := s.loadSectionParagraphs(ctx, []objectVersion{{OI: sectionOI, Version: sectionVersion}}, mode)
	if err != nil {
		return nil, err
	}
	return items[objectVersionKey(sectionOI, sectionVersion)], nil
}

// loadSectionParagraphs reads the paragraph rows of a batch of sections, then
// resolves the references of every paragraph it read in one pass.
//
// The placements and the paragraph rows are read separately rather than joined:
// a join needs a correlated max(VERSION) in its ON clause, which not every
// backend accepts, and two batched reads cost less than a per-row subquery did.
func (s Store) loadSectionParagraphs(ctx context.Context, owners []objectVersion, mode string) (map[string][]SectionParagraph, error) {
	result := map[string][]SectionParagraph{}
	if len(owners) == 0 {
		return result, nil
	}
	rows, err := s.readRelationRows(ctx, designmodel.RelationRead{Table: "SECTION_X_PARA", Owners: relationOwners(owners), WithVersion: true, Order: []rowstore.OrderTerm{{Column: "OWNER_OI"}, {Column: "OWNER_VERSION"}, {Column: "SEQ_NUM"}}})
	if err != nil {
		return result, err
	}
	type placement struct {
		ownerKey string
		seq      int64
		refOI    int64
	}
	var placements []placement
	for _, row := range rows {
		if row["SEQ_NUM"].IsNull() || row["REF_OI"].IsNull() {
			return result, fmt.Errorf("section paragraph placement requires non-NULL sequence/reference")
		}
		values := make([]int64, 4)
		for i, field := range []string{"OWNER_OI", "OWNER_VERSION", "SEQ_NUM", "REF_OI"} {
			values[i], err = designmodel.RelationLong(row[field])
			if err != nil {
				return result, err
			}
		}
		placements = append(placements, placement{ownerKey: objectVersionKey(values[0], values[1]), seq: values[2], refOI: values[3]})
	}
	// Drained and closed before the target read, so the batch does not share a
	// connection with an open cursor.
	ois := make([]int64, 0, len(placements))
	for _, p := range placements {
		ois = append(ois, p.refOI)
	}
	if err := s.prefetchSectionParagraphTargets(ctx, ois, mode); err != nil {
		return result, err
	}
	for _, p := range placements {
		target, err := s.lookupSectionParagraphTarget(ctx, p.refOI, mode)
		if err != nil {
			return result, err
		}
		result[p.ownerKey] = append(result[p.ownerKey], sectionParagraphFromTarget(p.seq, p.refOI, target))
	}
	// The references of every paragraph the batch returned are resolved
	// together: enrichSectionParagraphRefs reads one paragraph at a time from
	// caches this pass fills, so a batch of sections costs one read per table
	// rather than one per paragraph.
	var batch []SectionParagraph
	for _, owner := range owners {
		batch = append(batch, result[objectVersionKey(owner.OI, owner.Version)]...)
	}
	if err := s.prefetchSectionParagraphRefs(ctx, batch); err != nil {
		return result, err
	}
	for _, owner := range owners {
		items := result[objectVersionKey(owner.OI, owner.Version)]
		for i := range items {
			if err := s.enrichSectionParagraphRefs(ctx, &items[i]); err != nil {
				return result, err
			}
			if oi := parseInt(items[i].StyleSheetOI); oi != 0 {
				if items[i].StyleSheetName, err = s.lookupNameByOI(ctx, "STYLE_SHEET", oi); err != nil {
					return result, err
				}
			}
		}
	}
	return result, nil
}

type sectionParagraphTarget struct {
	OI                              int64
	Version                         int64
	Name                            string
	Status                          int64
	CheckoutStatus                  string
	CheckoutUser                    string
	Created                         string
	LastEdited                      string
	TypeCode                        string
	TemplateOI                      string
	MessageTypeOI                   string
	PageTemplateOI                  string
	PaperTypeOI                     string
	EditablePropertyOI              string
	PaperTypeVariableOI             string
	IDVariableOI                    string
	InitFunctionOI                  string
	ValidateFunctionOI              string
	RuleOI                          string
	StyleSheetOI                    string
	FlowTypeCode                    string
	FlowToPageOI                    string
	OrientationCode                 string
	DuplexCode                      string
	PagePlacementCode               string
	RenumberTextCode                string
	SendDefaultCode                 string
	ChecksumCode                    string
	DefaultBackgroundCode           string
	CanSplitTextCode                string
	InternetCode                    string
	JurisdictionUseCode             string
	AggregateDataCode               string
	KeepWithNextCode                string
	KeepWithPreviousCode            string
	WidowOrphan                     string
	TopFlowMargin                   string
	BottomFlowMargin                string
	TrackingLevel                   string
	TrackBegin                      string
	TrackEnd                        string
	HyperlinkType                   string
	HyperlinkVarOI                  string
	HyperlinkOpensWindowCode        string
	URL                             string
	UserIdentifier                  string
	FormType                        string
	TypeNameCode                    string
	GroupRequiredCode               string
	RevisionTrackingCode            string
	InteractiveInterviewCode        string
	WebFormCode                     string
	AccessibilityLanguageOptionCode string
	AccessibilityLanguageVariableOI string
	UseForCBDOnlyCode               string
	SizeX                           string
	SizeY                           string
	DesignResolution                string
	HasContent                      bool
	ContentBytes                    int64
}

// lookupSectionParagraphTarget reads one MESSAGE row for a paragraph, the
// latest version of it or the approved one, and answers from the store cache
// once it has.
//
// Like the page target read, it writes its content-column expressions through
// the dialect helpers, so every dialect shares this one read.
func (s Store) lookupSectionParagraphTarget(ctx context.Context, oi int64, mode string) (sectionParagraphTarget, error) {
	if target, ok := s.cachedSectionParagraphTarget(oi, mode); ok {
		return target, nil
	}
	targets, err := s.loadSectionParagraphTargets(ctx, []int64{oi}, mode)
	if err != nil {
		return sectionParagraphTarget{}, err
	}
	s.cacheSectionParagraphTargets([]int64{oi}, mode, targets)
	return targets[oi], nil
}

// prefetchSectionParagraphTargets reads every paragraph row it is given that
// the store has not read yet, in bounded batches.
func (s Store) prefetchSectionParagraphTargets(ctx context.Context, ois []int64, mode string) error {
	if s.cache == nil {
		return nil
	}
	var pending []int64
	seen := map[int64]bool{}
	for _, oi := range ois {
		if oi == 0 || seen[oi] {
			continue
		}
		seen[oi] = true
		if _, cached := s.cachedSectionParagraphTarget(oi, mode); cached {
			continue
		}
		pending = append(pending, oi)
	}
	for start := 0; start < len(pending); start += s.batchSize() {
		end := min(start+s.batchSize(), len(pending))
		batch := pending[start:end]
		targets, err := s.loadSectionParagraphTargets(ctx, batch, mode)
		if err != nil {
			return err
		}
		s.cacheSectionParagraphTargets(batch, mode, targets)
	}
	return nil
}

func (s Store) cachedSectionParagraphTarget(oi int64, mode string) (sectionParagraphTarget, bool) {
	if s.cache == nil || s.cache.paragraphTargets == nil {
		return sectionParagraphTarget{}, false
	}
	target, ok := s.cache.paragraphTargets[mode+":"+strconv.FormatInt(oi, 10)]
	return target, ok
}

// cacheSectionParagraphTargets records a miss as an empty target, the same
// answer the read gives for an OI the MESSAGE table does not hold.
func (s Store) cacheSectionParagraphTargets(ois []int64, mode string, targets map[int64]sectionParagraphTarget) {
	if s.cache == nil {
		return
	}
	if s.cache.paragraphTargets == nil {
		s.cache.paragraphTargets = map[string]sectionParagraphTarget{}
	}
	for _, oi := range ois {
		s.cache.paragraphTargets[mode+":"+strconv.FormatInt(oi, 10)] = targets[oi]
	}
}

// loadSectionParagraphTargets reads a batch of paragraph rows and keeps the
// first row each OI produces, which the version ordering makes the newest one.
func (s Store) loadSectionParagraphTargets(ctx context.Context, ois []int64, mode string) (map[int64]sectionParagraphTarget, error) {
	result := map[int64]sectionParagraphTarget{}
	if len(ois) == 0 {
		return result, nil
	}
	messages, err := s.messageTargets(ctx, sectionParagraphColumns, ois, mode)
	if err != nil {
		return nil, err
	}
	for _, message := range messages {
		item, err := projectSectionParagraphTarget(message)
		if err != nil {
			return nil, err
		}
		if _, held := result[item.OI]; !held {
			result[item.OI] = item
		}
	}
	return result, nil
}

// sectionParagraphRefTarget is one named reference a paragraph row carries: the
// OI column it holds, the table that names it, and where the resolved reference
// belongs on the paragraph's reference set.
type sectionParagraphRefTarget struct {
	name   *string
	oi     string
	kind   string
	table  string
	role   string
	assign func(ObjectRef)
}

// sectionParagraphRefTargets is the one place the paragraph reference columns
// are listed. enrichSectionParagraphRefs walks it for a single paragraph;
// prefetchSectionParagraphRefs walks it across a whole section so the same
// references load in one query per table instead of one per paragraph.
func sectionParagraphRefTargets(item *SectionParagraph, refs *SectionParagraphReferences) []sectionParagraphRefTarget {
	return []sectionParagraphRefTarget{
		{&item.TemplateName, item.TemplateOI, "template", "E_TEMPLATE", "paragraph_template", func(ref ObjectRef) { refs.Template = &ref }},
		{&item.MessageTypeName, item.MessageTypeOI, "message_type", "MESSAGETYPE", "paragraph_message_type", func(ref ObjectRef) { refs.MessageType = &ref }},
		{&item.PageTemplateName, item.PageTemplateOI, "page_template", "PAGETEMPLATE", "paragraph_page_template", func(ref ObjectRef) { refs.PageTemplate = &ref }},
		{&item.PaperTypeName, item.PaperTypeOI, "paper_type", "E_PAPERTYPE", "paragraph_paper_type", func(ref ObjectRef) { refs.PaperType = &ref }},
		{nil, item.PaperTypeVariableOI, "variable", "E_VARIABLE", "paragraph_paper_type_variable", func(ref ObjectRef) { refs.PaperTypeVariable = &ref }},
		{nil, item.IDVariableOI, "variable", "E_VARIABLE", "paragraph_id_variable", func(ref ObjectRef) { refs.IDVariable = &ref }},
		{&item.StyleSheetName, item.StyleSheetOI, "style_sheet", "STYLE_SHEET", "paragraph_style_sheet", func(ref ObjectRef) { refs.StyleSheet = &ref }},
		{&item.FlowToPageName, item.FlowToPageOI, "page", "MESSAGE", "paragraph_flow_to_page", func(ref ObjectRef) { refs.FlowToPage = &ref }},
		{&item.HyperlinkVarName, item.HyperlinkVarOI, "variable", "E_VARIABLE", "paragraph_hyperlink_variable", func(ref ObjectRef) { refs.HyperlinkVariable = &ref }},
		{&item.AccessibilityLanguageVariableName, item.AccessibilityLanguageVariableOI, "variable", "E_VARIABLE", "paragraph_accessibility_language_variable", func(ref ObjectRef) { refs.AccessibilityLanguageVariable = &ref }},
		{nil, item.InitFunctionOI, "function", "EFUNCTION", "paragraph_init_function", func(ref ObjectRef) { refs.InitFunction = &ref }},
		{nil, item.ValidateFunctionOI, "function", "EFUNCTION", "paragraph_validate_function", func(ref ObjectRef) { refs.ValidateFunction = &ref }},
		{nil, item.EditablePropertyOI, "editable_property", "EDITABLE_PROPERTY", "paragraph_editable_property", func(ref ObjectRef) { refs.EditableProperty = &ref }},
	}
}

// prefetchSectionParagraphRefs loads the references of every paragraph in a
// section, plus their usage rules, before they are resolved one paragraph at a
// time. The lookups it warms are cache-backed, so only the round trips change.
func (s Store) prefetchSectionParagraphRefs(ctx context.Context, items []SectionParagraph) error {
	if len(items) <= 1 || s.cache == nil {
		return nil
	}
	byTable := map[string][]int64{}
	kindByTable := map[string]string{}
	var ruleOIs []int64
	for i := range items {
		appendNonZeroOI(&ruleOIs, items[i].RuleOI)
		for _, target := range sectionParagraphRefTargets(&items[i], &SectionParagraphReferences{}) {
			oi := parseInt(target.oi)
			if oi == 0 {
				continue
			}
			byTable[target.table] = append(byTable[target.table], oi)
			kindByTable[target.table] = target.kind
		}
	}
	if err := s.prefetchObjectRefs(ctx, "rule", "LIBRARYRULE", ruleOIs); err != nil {
		return err
	}
	tables := make([]string, 0, len(byTable))
	for table := range byTable {
		tables = append(tables, table)
	}
	sort.Strings(tables)
	for _, table := range tables {
		if err := s.prefetchObjectRefs(ctx, kindByTable[table], table, byTable[table]); err != nil {
			return err
		}
	}
	return nil
}

func (s Store) enrichSectionParagraphRefs(ctx context.Context, item *SectionParagraph) error {
	if oi := parseInt(item.RuleOI); oi != 0 {
		ref, err := s.lookupObjectRef(ctx, "rule", "LIBRARYRULE", "usage_rule", oi)
		if err != nil {
			return err
		}
		if ref.OI == 0 {
			ref = ObjectRef{Role: "usage_rule", DXFElement: objectRefDXFElement("rule"), DXFReference: objectRefDXFReference("rule"), OI: oi}
		}
		item.Rule = ref
	}
	refs := &SectionParagraphReferences{}
	items := sectionParagraphRefTargets(item, refs)
	if item.Rule.OI != 0 {
		ref := item.Rule
		refs.Rule = &ref
	}
	for _, item := range items {
		if oi := parseInt(item.oi); oi != 0 {
			if item.name != nil {
				name, err := s.lookupNameByOI(ctx, item.table, oi)
				if err != nil {
					return err
				}
				*item.name = name
			}
			ref, err := s.lookupObjectRef(ctx, item.kind, item.table, item.role, oi)
			if err != nil {
				return err
			}
			if ref.OI != 0 {
				item.assign(ref)
			}
		}
	}
	if refs.Template == nil && refs.MessageType == nil && refs.PageTemplate == nil && refs.PaperType == nil && refs.PaperTypeVariable == nil && refs.IDVariable == nil && refs.Rule == nil && refs.StyleSheet == nil && refs.FlowToPage == nil && refs.HyperlinkVariable == nil && refs.AccessibilityLanguageVariable == nil && refs.InitFunction == nil && refs.ValidateFunction == nil && refs.EditableProperty == nil {
		item.References = nil
	} else {
		item.References = refs
	}
	return nil
}

func enrichParagraphs(paragraphs []SectionParagraph, refs []ComponentRef) []SectionParagraph {
	for i := range paragraphs {
		versions := map[int64]bool{}
		types := map[string]bool{}
		kinds := map[string]bool{}
		languages := map[string]bool{}
		for _, ref := range refs {
			if ref.ParagraphOI != paragraphs[i].RefOI {
				continue
			}
			paragraphs[i].ComponentCount++
			if ref.Version != 0 {
				versions[ref.Version] = true
			}
			if strings.TrimSpace(ref.ComponentType) != "" {
				types[ref.ComponentType] = true
			}
			if strings.TrimSpace(ref.ComponentKind) != "" {
				kinds[ref.ComponentKind] = true
			}
			if strings.TrimSpace(ref.LanguageOI) != "" {
				languages[ref.LanguageOI] = true
			}
		}
		paragraphs[i].ComponentVersions = sortedIntKeys(versions)
		paragraphs[i].ComponentTypes = sortedStringKeys(types)
		paragraphs[i].ComponentKinds = sortedStringKeys(kinds)
		paragraphs[i].LanguageOIs = sortedStringKeys(languages)
	}
	return paragraphs
}

func (s Store) sectionComponents(ctx context.Context, paragraphs []SectionParagraph) ([]ComponentRef, error) {
	owners := make([]componentRefOwner, 0, len(paragraphs))
	for _, para := range paragraphs {
		ownerVersion := para.Version
		if ownerVersion == 0 {
			var err error
			ownerVersion, err = s.latestComponentOwnerVersion(ctx, para.RefOI, "21")
			if err != nil {
				return nil, err
			}
		}
		if ownerVersion == 0 {
			continue
		}
		owners = append(owners, componentRefOwner{OI: para.RefOI, Version: ownerVersion, TN: "21", ParagraphSeq: para.Seq})
	}
	refsByOwner, err := s.componentRefsForOwnerVersions(ctx, owners)
	if err != nil {
		return nil, err
	}
	var items []ComponentRef
	for _, refs := range refsByOwner {
		items = append(items, refs...)
	}
	return items, nil
}
