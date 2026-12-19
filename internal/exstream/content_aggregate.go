package exstream

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode/utf16"
)

const defaultContentSearchLimit = 100

// ContentPayloadAccounting reports whether selected CONTENT rows were fully
// searchable, partly searchable, or not searchable with the current decoder.
type ContentPayloadAccounting struct {
	PayloadRows int `json:"payload_rows"`
	Decoded     int `json:"decoded"`
	// DecodedNoText counts the rows this build decodes and that carry no
	// wording: an image or a shape. They are a subset of Decoded, and they used
	// to be reported as Unknown by a projector that only knew text components.
	DecodedNoText int `json:"decoded_no_text"`
	Partial       int `json:"partial"`
	Unknown       int `json:"unknown"`
}

// ContentObjectLocation identifies one ordered object use in an application
// hierarchy. Seq is the owning relation's sequence number.
type ContentObjectLocation struct {
	Name    string `json:"name"`
	OI      int64  `json:"oi"`
	Version int64  `json:"version"`
	Seq     int64  `json:"seq"`
}

// ContentTextLocation is the hierarchy path for one message-owned payload.
//
// The owner is named by the class its own row states, never by the edge that
// reached it, because one MESSAGE table stores pages, paragraphs and the
// message class and `MSGPAGETYPE` tells them apart. An application draws the
// third class through its campaigns, so a campaign-drawn payload names its
// owner in `message` and carries no document: CAMPAIGN_X_MESSAGE is the only
// edge to it. The field is appended rather than placed beside `page` so every
// key an existing reader indexes keeps its position.
type ContentTextLocation struct {
	Application ContentObjectLocation   `json:"application"`
	Document    *ContentObjectLocation  `json:"document,omitempty"`
	Page        *ContentObjectLocation  `json:"page,omitempty"`
	Sections    []ContentObjectLocation `json:"sections,omitempty"`
	Paragraph   *ContentObjectLocation  `json:"paragraph,omitempty"`
	Libraries   []ContentObjectLocation `json:"library_components,omitempty"`
	OwnerKind   string                  `json:"owner_kind"`
	Message     *ContentObjectLocation  `json:"message,omitempty"`
	// Function and Rule name the object whose stored source column holds the text:
	// a function's `EFUNCTION.CODE_TEXT` or a rule's `LIBRARYRULE.RULE_TEXT`. No
	// application path draws either object, so a match in their body names its own
	// object and no application. That is not the "no application draws it" claim,
	// which is about wording a hierarchy could have reached and did not; and a
	// source column holds no decoded runs, so a match here names no run and no
	// literal locator. The fields are appended for the same reason `message`
	// is: every key an existing reader indexes keeps its position.
	Function *ContentObjectLocation `json:"function,omitempty"`
	Rule     *ContentObjectLocation `json:"rule,omitempty"`
}

// ContentTextFragment is one independently decoded, ordered text slice. Runs
// retain variable OIs and blocks retain the paragraph layout the decoder
// already proved for that slice.
type ContentTextFragment struct {
	Kind        string                              `json:"kind"`
	Ordinal     int                                 `json:"ordinal"`
	MemberIndex *int                                `json:"member_index,omitempty"`
	TableColumn int64                               `json:"table_column,omitempty"`
	TableRow    int64                               `json:"table_row,omitempty"`
	Text        string                              `json:"text"`
	Runs        []DecodedContentTextRun             `json:"runs,omitempty"`
	Blocks      Reported[[]DecodedContentTextBlock] `json:"blocks,omitzero"`
	// TextOccurrence is which text body of the owning component's CONTENT holds
	// this wording, counted in stored order. A paragraph and a page text box
	// hold one text body, and a
	// table names each cell's body by its stream order. A component group's
	// members carry no occurrence, because this reader does not prove a member's
	// order among the group's text bodies.
	TextOccurrence *int `json:"text_occurrence,omitempty"`
}

// ContentTextItem is one searchable/extractable text slice with its repository
// owner and decode completeness.
type ContentTextItem struct {
	Order         int64               `json:"order"`
	Location      ContentTextLocation `json:"location"`
	LanguageOI    int64               `json:"language_oi"`
	ComponentSeq  int64               `json:"component_seq"`
	ComponentType int64               `json:"component_type"`
	DecodeStatus  string              `json:"decode_status"`
	MatchStart    *int                `json:"match_start,omitempty"`
	MatchEnd      *int                `json:"match_end,omitempty"`
	MatchRunIndex *int                `json:"match_run_index,omitempty"`
	// MatchRunKind is the kind of the run the match landed in, "literal" or
	// "variable". A variable run holds the variable's design-time text, which is
	// not wording: this reader reports a literal run's text and leaves a
	// variable's stored text alone.
	MatchRunKind string `json:"match_run_kind,omitempty"`
	// LiteralLocator places the match in the stored wording, using the names and
	// the counting the locator contract defines. It reports a position only.
	LiteralLocator *ContentLiteralLocator `json:"literal_locator,omitempty"`
	// Unreached marks a match in wording no application draws. Its location
	// names the owner and carries no application, because there is none.
	Unreached bool                `json:"unreached,omitempty"`
	Fragment  ContentTextFragment `json:"fragment"`
}

// ContentLiteralLocator is where one match sits in stored wording:
// BlockOccurrence counts body block markers rather than paragraph-value
// indices, LiteralRun counts only literal runs inside that occurrence, and
// StartUnit and UnitLength are UTF-16 code units inside the literal run. It
// reports a position this reader proved from the decoded body.
type ContentLiteralLocator struct {
	// TextOccurrence selects which text body of the owner's CONTENT to open.
	TextOccurrence int `json:"text_occurrence"`
	// BlockOccurrence and LiteralRun select which literal of which block holds
	// the span.
	BlockOccurrence int `json:"block_occurrence"`
	LiteralRun      int `json:"literal_run"`
	// StartUnit and UnitLength measure the span from the start of that literal
	// in UTF-16 code units. A search match reports byte offsets in the fragment
	// text, which is a different measure.
	StartUnit  int `json:"start_unit"`
	UnitLength int `json:"unit_length"`
}

type ContentSearchScope struct {
	Application ContentObjectLocation    `json:"application"`
	Mode        string                   `json:"mode"`
	Accounting  ContentPayloadAccounting `json:"accounting"`
	Matches     int                      `json:"matches"`
}

// ContentSearchUnreached reports the wording no application draws, which a
// per-application search cannot return at all. It carries its own accounting
// because those payload rows belong to no scope.
type ContentSearchUnreached struct {
	Accounting ContentPayloadAccounting `json:"accounting"`
	Matches    int                      `json:"matches"`
}

type ContentSearchSummary struct {
	Applications    int                      `json:"applications"`
	Accounting      ContentPayloadAccounting `json:"accounting"`
	Matches         int                      `json:"matches"`
	ReturnedMatches int                      `json:"returned_matches"`
	Truncated       bool                     `json:"truncated"`
	// Owners counts the text owners a repository-wide search named, and
	// Unreached reports what the ones no application reaches held. Both are
	// absent for an application-scoped search, which covers one application.
	Owners    *ContentOwnerInventory  `json:"owners,omitempty"`
	Unreached *ContentSearchUnreached `json:"unreached,omitempty"`
}

type ContentSearchResult struct {
	Pattern      string               `json:"pattern,omitempty"`
	Variable     string               `json:"variable,omitempty"`
	VariableOI   int64                `json:"variable_oi,omitempty"`
	VariableName string               `json:"variable_name,omitempty"`
	MatchMode    string               `json:"match_mode"`
	App          string               `json:"app,omitempty"`
	Mode         string               `json:"mode"`
	Limit        int                  `json:"limit"`
	Summary      ContentSearchSummary `json:"summary"`
	Scopes       []ContentSearchScope `json:"scopes"`
	Matches      []ContentTextItem    `json:"matches"`
	// spool, when it is set, holds the matches this answer counts. It is how the
	// answer is written rather than part of it: the document lists matches exactly
	// as it does for a result whose matches are in memory, and WithMatchSpool is
	// the only way to set it. See content_search_stream.go.
	spool *ContentItemSpool
}

type ContentExtractResult struct {
	Application ContentObjectLocation    `json:"application"`
	Mode        string                   `json:"mode"`
	Accounting  ContentPayloadAccounting `json:"accounting"`
	TextItems   int                      `json:"text_items"`
	Items       []ContentTextItem        `json:"items"`
	// spool, when it is set, holds the items this answer counts. It is how the
	// answer is written rather than part of it: the document names text_items and
	// items exactly as it does for a result whose items are in memory, and
	// WithItemSpool is the only way to set it. See content_extract_stream.go.
	spool *ContentItemSpool
}

type contentPayloadScope struct {
	Application ContentObjectLocation
	Mode        string
}

type contentPayloadRow struct {
	Location      ContentTextLocation
	OwnerOI       int64
	OwnerVersion  int64
	LanguageOI    int64
	ComponentSeq  int64
	ComponentType int64
	OwnerTable    string
	OwnerTN       int64
	DirectLibrary bool
	Payload       []byte
	// Placements runs parallel to Location.Libraries: entry i says where the
	// container above Libraries[i] draws it, which is the COMPTYPE 19 row's own
	// language and sequence. The walk itself needs no such thing - it visits a
	// placed component after the owner that placed it - but a composed stream
	// has to put the component's wording at the place it is drawn rather than
	// after everything the owner authored, and this is the only edge that says
	// where that is.
	Placements []contentPlacement
}

// contentPlacement is one COMPTYPE 19 row read as a position: the language
// record it belongs to and its sequence within it.
type contentPlacement struct {
	LanguageOI int64
	Seq        int64
}

type contentPayloadSource interface {
	ContentScopes(context.Context, string, string) ([]contentPayloadScope, error)
	VisitContentPayloads(context.Context, contentPayloadScope, func(contentPayloadRow) error) error
	ResolveContentVariable(context.Context, string, string) (ObjectRef, error)
}

type contentPayloadBatchSource interface {
	VisitContentPayloadBatches(context.Context, contentPayloadScope, func(contentPayloadBatch) error) error
}

// contentPayloadBatch keeps composition-only traversal events beside the
// physical payload rows without pretending those events are payloads. Search,
// extraction, and decode accounting consume rows; the design-state snapshot
// also consumes the cycle locations to fail the composed stream closed.
type contentPayloadBatch struct {
	rows              []contentPayloadRow
	compositionCycles []ContentTextLocation
}

// contentFontSource is the optional half of a content source: the ability to
// resolve the FONT rows the decoded runs name.
//
// It is optional because a source that only replays payload rows has no font
// table behind it, and requiring one would make every such source carry a
// database it does not need. A source that cannot resolve fonts leaves the runs
// naming their font by OI, which the caller declares rather than filling in.
type contentFontSource interface {
	ResolveContentFonts(context.Context, []int64) (map[int64]*DecodedContentFont, error)
}

type ContentSearchOptions struct {
	Pattern      string
	Variable     string
	Application  string
	Mode         string
	Limit        int
	ResolveNames bool
}

func (s Store) SearchContent(ctx context.Context, pattern, application, mode string, limit int) (ContentSearchResult, error) {
	s = s.WithMode(mode)
	return s.SearchContentWithOptions(ctx, ContentSearchOptions{Pattern: pattern, Application: application, Mode: mode, Limit: limit})
}

func (s Store) SearchContentWithOptions(ctx context.Context, options ContentSearchOptions) (ContentSearchResult, error) {
	return searchContentEmitting(ctx, storeContentPayloadSource{store: s}, NewContentPayloadDecoder(), options, nil)
}

// SearchContentStream searches exactly as SearchContentWithOptions does, handing
// each match to emit as it is found instead of collecting it. The result names
// the scope, summaries and counts of the search and leaves Matches empty.
//
// It exists for a caller that writes the answer out: a large --limit repeats each
// match's whole fragment, and a caller that writes the matches as they arrive
// never holds the document. A caller that wants the matches kept wants
// SearchContentWithOptions.
//
// It is the same search, so it resolves a numeric variable OI through the store's
// own mode, never through options.Mode: a store mode the caller did not set
// would otherwise change which row a variable OI names.
func (s Store) SearchContentStream(ctx context.Context, options ContentSearchOptions, emit func(ContentTextItem) error) (ContentSearchResult, error) {
	return searchContentEmitting(ctx, storeContentPayloadSource{store: s}, NewContentPayloadDecoder(), options, emit)
}

func (s Store) ExtractContent(ctx context.Context, application, mode string) (ContentExtractResult, error) {
	s = s.WithMode(mode)
	var items []ContentTextItem
	result, err := extractContent(ctx, storeContentPayloadSource{store: s}, NewContentPayloadDecoder(), application, mode,
		func(item ContentTextItem) error {
			items = append(items, item)
			return nil
		})
	result.Items = items
	return result, err
}

// ExtractContentStream extracts one application's text, handing each item to emit
// as it is decoded instead of collecting it. The result names the scope, the
// accounting and the number of items emitted, and leaves Items empty.
//
// It exists for a caller that writes the answer out: an application's items can
// be hundreds of megabytes, and a caller that writes them as they arrive never
// holds the document. A caller that wants the items kept wants ExtractContent.
func (s Store) ExtractContentStream(ctx context.Context, application, mode string, emit func(ContentTextItem) error) (ContentExtractResult, error) {
	s = s.WithMode(mode)
	return extractContent(ctx, storeContentPayloadSource{store: s}, NewContentPayloadDecoder(), application, mode, emit)
}

// searchContentEmitting searches CONTENT and hands each match to emit; a nil
// emit keeps the matches in the answer.
func searchContentEmitting(ctx context.Context, source contentPayloadSource, decoder ContentPayloadDecoder, options ContentSearchOptions, emit func(ContentTextItem) error) (ContentSearchResult, error) {
	result := ContentSearchResult{
		Pattern:   options.Pattern,
		Variable:  options.Variable,
		MatchMode: "literal_case_insensitive",
		App:       options.Application,
		Mode:      options.Mode,
		Limit:     options.Limit,
	}
	if options.Limit <= 0 {
		options.Limit = defaultContentSearchLimit
		result.Limit = options.Limit
	}
	var variable ObjectRef
	var err error
	if options.Variable != "" {
		variable, err = source.ResolveContentVariable(ctx, options.Variable, options.Mode)
		if err != nil {
			return result, err
		}
		result.MatchMode = "variable"
		result.VariableOI = variable.OI
		result.VariableName = variable.Name
	}
	matcher, err := literalContentMatcher(options.Pattern)
	if err != nil {
		return result, err
	}
	search := contentSearchAccumulator{
		ctx: ctx, result: result, options: options, source: source, matcher: matcher, variable: variable, emit: emit,
		variableNames: map[int64]string{}, decodedRows: map[contentPayloadRowKey]decodedContentTextRow{},
	}
	if variable.OI != 0 {
		search.variableNames[variable.OI] = variable.Name
	}
	// A repository-backed source names the text owners once, so a payload row
	// several applications draw is decoded once and the wording no application
	// draws is still searched. A source that can only replay rows per scope keeps
	// the per-scope walk.
	if walker, ok := source.(contentOwnerWalkSource); ok {
		if options.Application == "" {
			// A repository-wide search reports both halves: how many text owners
			// were named, and what the ones no application reaches accounted for.
			search.result.Summary.Unreached = &ContentSearchUnreached{}
		}
		inventory, err := walker.VisitContentOwnerBatches(ctx, options.Application, options.Mode, search.decodedRows, search.visitor())
		if err != nil {
			return search.result, err
		}
		if options.Application == "" {
			search.result.Summary.Owners = &inventory
		}
	} else if err := searchContentScopes(ctx, &search, decoder); err != nil {
		return search.result, err
	}
	return search.finish(), nil
}

// contentOwnerWalkSource is the repository-wide half of a content source: it
// names every text owner of the selected mode instead of walking one
// application at a time, and it names the owners no application reaches.
type contentOwnerWalkSource interface {
	VisitContentOwnerBatches(ctx context.Context, application, mode string,
		cache map[contentPayloadRowKey]decodedContentTextRow, visitor contentOwnerWalkVisitor) (ContentOwnerInventory, error)
}

// contentSearchAccumulator holds what one search gathers as it walks.
//
// The decoded-row cache spans the whole search, which is the point: a paragraph
// placed by twenty applications is one payload and must be decoded once. The
// per-scope accounting beside it stays per scope, because that is what a scope
// reports.
type contentSearchAccumulator struct {
	ctx           context.Context
	result        ContentSearchResult
	options       ContentSearchOptions
	source        contentPayloadSource
	matcher       *regexp.Regexp
	variable      ObjectRef
	variableNames map[int64]string
	decodedRows   map[contentPayloadRowKey]decodedContentTextRow
	scopes        []*contentSearchScopeAccounting
	scopesByApp   map[contentApplicationKey]*contentSearchScopeAccounting
	unreached     map[contentPayloadRowKey]bool
	order         int64
	// emit takes each match as it is found, and returned counts them. A search
	// that hands its matches out never appends to result.Matches, and the limit
	// is counted the same way either way.
	emit     func(ContentTextItem) error
	returned int
}

// contentSearchScopeAccounting is one application's contribution. It is keyed by
// the application identity rather than by visit order, because a repository-wide
// read may return the tail of one application and the head of the next in one
// batch, and each row still belongs to the application its location names.
type contentSearchScopeAccounting struct {
	result    ContentSearchScope
	accounted map[contentPayloadRowKey]bool
}

type contentApplicationKey struct {
	OI      int64
	Version int64
}

func contentApplicationKeyOf(location ContentObjectLocation) contentApplicationKey {
	return contentApplicationKey{OI: location.OI, Version: location.Version}
}

func (search *contentSearchAccumulator) visitor() contentOwnerWalkVisitor {
	visitor := contentOwnerWalkVisitor{
		Scope: search.beginScope,
		Reached: func(row contentPayloadRow, decoded decodedContentTextRow) error {
			return search.addReachedRow(row, decoded)
		},
		Unreached: func(row contentPayloadRow, decoded decodedContentTextRow) error {
			return search.addRow(row, decoded, nil)
		},
	}
	// Stored function and rule source can answer a text pattern and nothing else.
	// A `--variable` search asks which decoded runs reference the variable, and a
	// source column holds no runs, so such a search cannot be answered from source
	// columns. Leaving `Source` nil is how the walk is told to read neither code
	// table.
	if search.options.Variable == "" {
		visitor.Source = search.addSourceRow
	}
	return visitor
}

// beginScope registers an application that will be reported even when it draws
// no payload row at all.
func (search *contentSearchAccumulator) beginScope(scope contentPayloadScope) error {
	search.scopeAccounting(scope)
	return nil
}

func (search *contentSearchAccumulator) scopeAccounting(scope contentPayloadScope) *contentSearchScopeAccounting {
	if search.scopesByApp == nil {
		search.scopesByApp = map[contentApplicationKey]*contentSearchScopeAccounting{}
	}
	key := contentApplicationKeyOf(scope.Application)
	if existing, ok := search.scopesByApp[key]; ok {
		return existing
	}
	accounting := &contentSearchScopeAccounting{
		result:    ContentSearchScope{Application: scope.Application, Mode: scope.Mode},
		accounted: map[contentPayloadRowKey]bool{},
	}
	search.scopesByApp[key] = accounting
	search.scopes = append(search.scopes, accounting)
	return accounting
}

// addReachedRow accounts a row against the application its location names.
func (search *contentSearchAccumulator) addReachedRow(row contentPayloadRow, decoded decodedContentTextRow) error {
	return search.addRow(row, decoded, search.scopeAccounting(contentPayloadScope{
		Application: row.Location.Application, Mode: search.options.Mode,
	}))
}

func (search *contentSearchAccumulator) addRow(row contentPayloadRow, decoded decodedContentTextRow, scope *contentSearchScopeAccounting) error {
	return search.placeRow(row, decoded, contentRowPlacement{scope: scope, payload: true})
}

// addSourceRow reports a function's or rule's stored source. The row is neither a
// CONTENT payload nor wording an application failed to draw, so it joins no
// accounting and is not marked unreached; its matches still join the search's
// total, which is what tells a caller the term was found.
func (search *contentSearchAccumulator) addSourceRow(row contentPayloadRow, decoded decodedContentTextRow) error {
	return search.placeRow(row, decoded, contentRowPlacement{})
}

// contentRowPlacement says which accounting a visited row joins and which half of
// the answer its matches belong to.
//
// A CONTENT payload row belongs either to the application whose hierarchy drew it
// or, when no application drew it, to the unreached half. A stored source row
// belongs to neither: it is a column and not a payload, and its owner is a
// function or a rule no application was ever asked about.
type contentRowPlacement struct {
	// scope is the application accounting the row joins, nil for a row that has no
	// application to account against.
	scope *contentSearchScopeAccounting
	// payload marks a CONTENT payload row, the only kind either accounting counts.
	payload bool
}

func (search *contentSearchAccumulator) placeRow(row contentPayloadRow, decoded decodedContentTextRow, at contentRowPlacement) error {
	unreached := search.accountRow(row, decoded, at)
	for _, fragment := range decoded.fragments {
		span, matched := contentFragmentMatch(fragment, search.matcher, search.variable.OI)
		if !matched {
			continue
		}
		if search.options.ResolveNames || search.variable.OI != 0 {
			if err := resolveContentRunNames(search.ctx, search.source, search.options.Mode, fragment.Runs, search.variableNames); err != nil {
				return err
			}
		}
		search.result.Summary.Matches++
		switch {
		case unreached:
			if search.result.Summary.Unreached != nil {
				search.result.Summary.Unreached.Matches++
			}
		case at.scope != nil:
			at.scope.result.Matches++
		}
		if search.returned >= search.options.Limit {
			continue
		}
		search.order++
		item := contentTextItem(search.order, row, decoded.status, fragment)
		matchStart, matchEnd := span.start, span.end
		item.MatchStart = &matchStart
		item.MatchEnd = &matchEnd
		contentNameMatchRun(&item, fragment, span)
		item.Unreached = unreached
		search.returned++
		if err := search.keepMatch(item); err != nil {
			return err
		}
	}
	return nil
}

// accountRow records that this row was visited, once per row key, in whichever
// accounting its placement names, and reports whether the row is wording no
// application reaches. A stored source row is in neither accounting, so neither
// its identity nor its text joins a payload count.
func (search *contentSearchAccumulator) accountRow(row contentPayloadRow, decoded decodedContentTextRow, at contentRowPlacement) bool {
	key := row.key()
	if at.payload && at.scope == nil {
		if search.unreached == nil {
			search.unreached = map[contentPayloadRowKey]bool{}
		}
		if !search.unreached[key] {
			search.unreached[key] = true
			if search.result.Summary.Unreached != nil {
				addContentAccounting(&search.result.Summary.Unreached.Accounting, decoded.status)
			}
		}
		return true
	}
	if at.scope != nil && !at.scope.accounted[key] {
		addContentAccounting(&at.scope.result.Accounting, decoded.status)
		at.scope.accounted[key] = true
	}
	return false
}

// keepMatch hands one returned match to the caller or appends it to the answer.
func (search *contentSearchAccumulator) keepMatch(item ContentTextItem) error {
	if search.emit == nil {
		search.result.Matches = append(search.result.Matches, item)
		return nil
	}
	return search.emit(item)
}

// searchContentScopes walks one application at a time, for a source that cannot
// name owners repository-wide.
func searchContentScopes(ctx context.Context, search *contentSearchAccumulator, decoder ContentPayloadDecoder) error {
	scopes, err := search.source.ContentScopes(ctx, search.options.Application, search.options.Mode)
	if err != nil {
		return err
	}
	for _, scope := range scopes {
		accounting := search.scopeAccounting(scope)
		if err := visitDecodedContentPayloads(ctx, search.source, scope, decoder, search.decodedRows, func(row contentPayloadRow, decoded decodedContentTextRow) error {
			return search.addRow(row, decoded, accounting)
		}, nil); err != nil {
			return err
		}
	}
	return nil
}

func (search *contentSearchAccumulator) finish() ContentSearchResult {
	for _, accounting := range search.scopes {
		addAccounting(&search.result.Summary.Accounting, accounting.result.Accounting)
		search.result.Scopes = append(search.result.Scopes, accounting.result)
	}
	search.result.Summary.Applications = len(search.result.Scopes)
	search.result.Summary.ReturnedMatches = search.returned
	search.result.Summary.Truncated = search.result.Summary.Matches > search.result.Summary.ReturnedMatches
	return search.result
}

func literalContentMatcher(pattern string) (*regexp.Regexp, error) {
	if pattern == "" {
		return nil, nil
	}
	return regexp.Compile("(?i)" + regexp.QuoteMeta(pattern))
}

// contentMatchSpan is one search hit inside one fragment: the byte span in
// `text`, and the decoded run that span landed in. The fragment text is the
// runs' stored text joined in body order, so the run follows from the offsets
// the match already produced. `run` is -1 when no run names the span, and
// `single` is false when the span crosses a run boundary, which no one run and
// therefore no single literal run selects.
type contentMatchSpan struct {
	start, end, run int
	single          bool
}

func contentFragmentMatch(fragment ContentTextFragment, matcher *regexp.Regexp, variableOI int64) (contentMatchSpan, bool) {
	if variableOI == 0 {
		location := matcher.FindStringIndex(fragment.Text)
		if location == nil {
			return contentMatchSpan{run: -1}, false
		}
		run, single := contentSpanRun(fragment.Runs, location[0], location[1])
		return contentMatchSpan{start: location[0], end: location[1], run: run, single: single}, true
	}
	offset := 0
	for index, run := range fragment.Runs {
		if run.VariableOI == variableOI {
			return contentMatchSpan{start: offset, end: offset + len(run.StoredText), run: index, single: true}, true
		}
		if run.Kind == "block-break" {
			offset++
		} else {
			offset += len(run.StoredText)
		}
	}
	return contentMatchSpan{run: -1}, false
}

// contentSpanRun names the run the matched span begins in. A block break sits
// in the fragment text as one newline byte, which is how contentRunsText joins
// it, so it is measured the same way here and there.
func contentSpanRun(runs []DecodedContentTextRun, start, end int) (int, bool) {
	offset := 0
	for index, run := range runs {
		width := len(run.StoredText)
		if run.Kind == "block-break" {
			width = 1
		}
		if start < offset+width {
			return index, end <= offset+width
		}
		offset += width
	}
	return -1, false
}

// contentLiteralLocator places one match span in the stored wording, or reports
// nothing when a fact needed for the locator is not proven for this fragment:
// the span must sit in one literal run, the owner must name which of its text
// bodies holds the wording, and the decoded blocks must identify the block
// markers the locator counts. Each of those is a measured property of the
// payload rather than a judgement about the owner or its kind, and the same
// reasoning applies to a page, a paragraph, a table, a library component and a
// component group alike.
// contentNameMatchRun records which decoded run a search match landed in, and
// the literal position when one literal run holds the whole span.
func contentNameMatchRun(item *ContentTextItem, fragment ContentTextFragment, span contentMatchSpan) {
	if span.run < 0 {
		return
	}
	runIndex := span.run
	item.MatchRunIndex = &runIndex
	item.MatchRunKind = fragment.Runs[span.run].Kind
	item.LiteralLocator = contentLiteralLocator(fragment, span)
}

// contentBlockOccurrence is the position of the block marker that owns a run, or
// -1 when no marker does. The reported run ranges are grouped by the
// paragraph-value index each marker carries rather than by the marker's own
// position, so they name the occurrence the locator counts only while the index and
// the position agree, which they do not when a body reuses or skips an index.
func contentBlockOccurrence(blocks []DecodedContentTextBlock, run int) int {
	occurrence := -1
	for index, block := range blocks {
		if block.Index != index {
			return -1
		}
		if run >= block.FirstRunIndex && run <= block.LastRunIndex && occurrence < 0 {
			occurrence = index
		}
	}
	return occurrence
}

func contentLiteralLocator(fragment ContentTextFragment, span contentMatchSpan) *ContentLiteralLocator {
	if !span.single || span.run < 0 || fragment.TextOccurrence == nil {
		return nil
	}
	run := fragment.Runs[span.run]
	if run.Kind != "literal" {
		return nil
	}
	blocks := fragment.Blocks.Value
	if blocks == nil {
		return nil
	}
	occurrence := contentBlockOccurrence(*blocks, span.run)
	if occurrence < 0 {
		return nil
	}
	literalRuns := 0
	for index := (*blocks)[occurrence].FirstRunIndex; index < span.run; index++ {
		if fragment.Runs[index].Kind == "literal" {
			literalRuns++
		}
	}
	runStart := contentRunOffset(fragment.Runs[:span.run])
	text := run.StoredText[span.start-runStart : span.end-runStart]
	length := contentTextUnits(text)
	if length <= 0 {
		return nil
	}
	return &ContentLiteralLocator{
		TextOccurrence:  *fragment.TextOccurrence,
		BlockOccurrence: occurrence,
		LiteralRun:      literalRuns,
		StartUnit:       contentTextUnits(run.StoredText[:span.start-runStart]),
		UnitLength:      length,
	}
}

// contentRunOffset is the byte offset at which a run's stored text begins in the
// fragment text.
func contentRunOffset(runs []DecodedContentTextRun) int {
	offset := 0
	for _, run := range runs {
		if run.Kind == "block-break" {
			offset++
			continue
		}
		offset += len(run.StoredText)
	}
	return offset
}

// contentTextUnits counts the UTF-16 code units a literal locator measures.
func contentTextUnits(text string) int {
	return len(utf16.Encode([]rune(text)))
}

// contentTextOccurrence names the text body an owner that holds exactly one
// holds its wording in, which is the first. A paragraph and a page text box
// store their wording in the one text body of their CONTENT.
func contentTextOccurrence(occurrence int) *int {
	return &occurrence
}

// contentCellTextOccurrence names the text body of a table's CONTENT that holds
// one cell's wording. The table decoder numbers cells by their position in the
// payload's stored cell order, which is the order the locator counts a text
// occurrence by; a cell it did not number carries no locator.
func contentCellTextOccurrence(streamOrdinal int64) *int {
	if streamOrdinal < 1 {
		return nil
	}
	return contentTextOccurrence(int(streamOrdinal) - 1)
}

// pendingContentText is one decoded fragment held back from the snapshot until
// the variables of every run it carries have been read in one batch.
type pendingContentText struct {
	order    int64
	row      contentPayloadRow
	status   string
	fragment ContentTextFragment
}

// prefetchContentRunVariables loads every variable named by a batch of held-back
// fragments, so the naming pass that follows answers without further reads.
func prefetchContentRunVariables(ctx context.Context, source contentPayloadSource, pending []pendingContentText) error {
	batch, ok := source.(contentVariableBatchSource)
	if !ok {
		return nil
	}
	seen := map[int64]bool{}
	var ois []int64
	for index := range pending {
		for _, run := range pending[index].fragment.Runs {
			if run.VariableOI == 0 || seen[run.VariableOI] {
				continue
			}
			seen[run.VariableOI] = true
			ois = append(ois, run.VariableOI)
		}
	}
	return batch.PrefetchContentVariables(ctx, ois)
}

// contentVariableBatchSource is the batch form of ResolveContentVariable that a
// source backed by a repository can offer. Decoded text names one variable per
// run, and resolving them one at a time is a round trip per run; a source that
// can load a whole batch says so here. Sources without it keep working, one
// variable at a time.
type contentVariableBatchSource interface {
	PrefetchContentVariables(context.Context, []int64) error
}

func resolveContentRunNames(ctx context.Context, source contentPayloadSource, mode string, runs []DecodedContentTextRun, names map[int64]string) error {
	if batch, ok := source.(contentVariableBatchSource); ok {
		var pending []int64
		for index := range runs {
			if oi := runs[index].VariableOI; oi != 0 {
				if _, known := names[oi]; !known {
					pending = append(pending, oi)
				}
			}
		}
		if err := batch.PrefetchContentVariables(ctx, pending); err != nil {
			return err
		}
	}
	for index := range runs {
		oi := runs[index].VariableOI
		if oi == 0 {
			continue
		}
		name, ok := names[oi]
		if !ok {
			resolved, err := source.ResolveContentVariable(ctx, strconv.FormatInt(oi, 10), mode)
			if err != nil {
				return err
			}
			name = resolved.Name
			names[oi] = name
		}
		runs[index].VariableName = name
	}
	return nil
}

func extractContent(ctx context.Context, source contentPayloadSource, decoder ContentPayloadDecoder, application, mode string, emit func(ContentTextItem) error) (ContentExtractResult, error) {
	result := ContentExtractResult{Mode: mode}
	scopes, err := source.ContentScopes(ctx, application, mode)
	if err != nil {
		return result, err
	}
	if len(scopes) != 1 {
		return result, fmt.Errorf("application %q resolved to %d content scopes", application, len(scopes))
	}
	result.Application = scopes[0].Application
	var order int64
	accountedRows := map[contentPayloadRowKey]bool{}
	decodedRows := map[contentPayloadRowKey]decodedContentTextRow{}
	err = visitDecodedContentPayloads(ctx, source, scopes[0], decoder, decodedRows, func(row contentPayloadRow, decoded decodedContentTextRow) error {
		key := row.key()
		if !accountedRows[key] {
			addContentAccounting(&result.Accounting, decoded.status)
			accountedRows[key] = true
		}
		for _, fragment := range decoded.fragments {
			order++
			if err := emit(contentTextItem(order, row, decoded.status, fragment)); err != nil {
				return err
			}
			result.TextItems++
		}
		return nil
	}, nil)
	if err != nil {
		return result, err
	}
	return result, nil
}

type contentPayloadRowKey struct {
	OwnerTable    string
	OwnerTN       int64
	OwnerOI       int64
	OwnerVersion  int64
	LanguageOI    int64
	ComponentSeq  int64
	ComponentType int64
}

func (row contentPayloadRow) key() contentPayloadRowKey {
	return contentPayloadRowKey{
		OwnerTable:    row.OwnerTable,
		OwnerTN:       row.OwnerTN,
		OwnerOI:       row.OwnerOI,
		OwnerVersion:  row.OwnerVersion,
		LanguageOI:    row.LanguageOI,
		ComponentSeq:  row.ComponentSeq,
		ComponentType: row.ComponentType,
	}
}

type decodedContentTextRow struct {
	status          string
	rejectionReason ContentDecodeRejectionReason
	cellKind        string
	fragments       []ContentTextFragment
	// refID and children are this row's place in its owner's drawing tree: the
	// identity the payload gives itself, and the identities of the children it
	// declares it draws. A COMPONENT list is flat and the tree lives inside the
	// payloads, so these two are the only edge either source carries between a
	// container and the component it contains. See content_composed.go.
	refID          int64
	children       []contentDrawnChild
	childrenReason string
}

// contentDrawnChild is one component a payload declares it draws.
//
// The type travels with the ref id because the content walk loads only the
// component types that carry wording, so a declared child that is not among the
// loaded rows is either a gap in the read or a component with nothing to
// compose, and only its own type tells the two apart. A table-cell stream
// ordinal is retained because a table's embedded text can be drawn between
// the parent's own cell bodies rather than after the whole table.
type contentDrawnChild struct {
	RefID                  int64
	ComponentType          int64
	TableCellStreamOrdinal int64
}

func decodeContentTextRow(decoder ContentPayloadDecoder, row contentPayloadRow) (result decodedContentTextRow) {
	decoded := decoder.DecodeComponent(row.ComponentType, row.Payload)
	if row.DirectLibrary {
		decoded = decoder.DecodeLibraryComponent(row.ComponentType, row.Payload)
	}
	// The drawing-tree edge is attached whatever the text verdict is. A row that
	// carries no wording still holds a place in the composition, and a container
	// whose own text this build cannot read may still name the children whose
	// text it can.
	defer func() {
		result.refID = decoded.RefID
		result.children = contentDrawnChildren(decoded)
		result.childrenReason = contentDrawingReason(decoded)
	}()
	if decoded.Status != "decoded" {
		rejectionReason := decodeResultRejectionReason(decoded)
		switch row.ComponentType {
		case 5:
			rejectionReason = contentDecodeRejectionReasonOr(rejectionReason, ContentDecodeRejectionTableEnvelopeUnrecognized)
		case 14:
			rejectionReason = contentDecodeRejectionReasonOr(rejectionReason, ContentDecodeRejectionTextEnvelopeUnrecognized)
		case 15:
			rejectionReason = contentDecodeRejectionReasonOr(rejectionReason, ContentDecodeRejectionParagraphBodyUnrecognized)
		case 37:
			rejectionReason = contentDecodeRejectionReasonOr(rejectionReason, ContentDecodeRejectionGroupBodyUnrecognized)
		}
		return decodedContentTextRow{status: "unknown", rejectionReason: rejectionReason}
	}
	switch row.ComponentType {
	case 5:
		return decodedTableText(decoded)
	case 14:
		return decodedTextComponentText(decoded)
	case 15:
		return decodedParagraphText(decoded)
	case 37:
		return decodedComponentGroupText(decoded)
	default:
		// The payload decoded and this projector reads no wording from its type.
		// The four text families are handled above, so what lands here is every
		// other type whose payload decodes: the library image and shape classes
		// (2, 6 and 20, which a library component holds beside its text), and any
		// type that carries no wording of its own rather than belonging in the text
		// families. It is a claim about this projector, not a list of types: a type
		// whose payload does not decode never reaches this case and stays unknown
		// with its reason.
		//
		// Reporting them as unknown would tell a user their wording was unread when it
		// does not exist, and would leave every repository-wide accounting with
		// unknowns whose named rows are all decoded images.
		return decodedContentTextRow{status: contentStatusDecodedNoText}
	}
}

func cachedDecodedContentTextRow(decoder ContentPayloadDecoder, row contentPayloadRow, cache map[contentPayloadRowKey]decodedContentTextRow) decodedContentTextRow {
	key := row.key()
	decoded, ok := cache[key]
	if !ok {
		decoded = decodeContentTextRow(decoder, row)
		cache[key] = decoded
	}
	return cloneDecodedContentTextRow(decoded)
}

// visitDecodedContentPayloads visits every payload row of a scope with its
// decoded text, one chunk of a batch at a time.
func visitDecodedContentPayloads(ctx context.Context, source contentPayloadSource, scope contentPayloadScope,
	decoder ContentPayloadDecoder, cache map[contentPayloadRowKey]decodedContentTextRow,
	visit func(contentPayloadRow, decodedContentTextRow) error,
	visitCompositionCycle func(ContentTextLocation) error) error {

	batchSource, batched := source.(contentPayloadBatchSource)
	_, productionDecoder := decoder.(exstreamContentPayloadDecoder)
	if !batched || !productionDecoder {
		return source.VisitContentPayloads(ctx, scope, func(row contentPayloadRow) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			return visit(row, cachedDecodedContentTextRow(decoder, row, cache))
		})
	}
	return batchSource.VisitContentPayloadBatches(ctx, scope, func(batch contentPayloadBatch) error {
		if visitCompositionCycle != nil {
			for _, location := range batch.compositionCycles {
				if err := visitCompositionCycle(location); err != nil {
					return err
				}
			}
		}
		// One chunk at a time: decoding a whole batch before visiting any of it
		// holds the batch's decoded text - which is several times the payload
		// bytes it was decoded from - while the pass still has nothing to show
		// for it. Visiting a chunk before decoding the next one keeps that text
		// to one chunk, and a chunk is visited in the order it was decoded, so
		// the answer is unchanged.
		for start := 0; start < len(batch.rows); {
			end := contentDecodeChunkEnd(batch.rows, start)
			chunk := batch.rows[start:end]
			decoded, err := decodeContentPayloadRows(ctx, chunk, cache)
			if err != nil {
				return err
			}
			for index, row := range chunk {
				if err := visit(row, decoded[index]); err != nil {
					return err
				}
			}
			start = end
			// A payload this walk has not reached since the last drop is one it
			// reached long ago; the placements that reuse a component name it
			// within a batch or two of each other.
			if len(cache) > contentDecodeCacheRows {
				clear(cache)
			}
		}
		return nil
	})
}

// contentDecodeMaxWorkers bounds how many payloads one chunk decodes at once.
//
// Each worker holds its own decoder, and one decode builds the object graph for
// one payload - the byte cursor, the eArchive framing, the fragments and runs it
// finds - before its result is stored. Sizing that pool by CPU count keeps a
// CPU's worth of those graphs live at the same time, on top of everything the
// command is already retaining, and on the largest inputs the allocator does not
// reclaim them faster than the next payload asks for them.
//
// The pool is capped at eight: more workers hold more decoded graphs for no gain
// in wall time, because the batch read from the database, not the decode it
// feeds, is what the command waits on.
const contentDecodeMaxWorkers = 8

// contentDecodeChunkBytes is how many payload bytes a content walk decodes before
// it visits their decoded text, and contentDecodeChunkRowsMax is how many rows a
// chunk may hold however small its payloads are.
//
// The bound is bytes rather than rows because what a chunk costs in memory is
// several times the payload bytes it decodes, and those bytes are not spread
// evenly: a step of bytes that is mostly one large table expands far more than
// the same bytes in many small payloads. Bounding the bytes keeps a round of
// concurrent decodes to what the pass can afford, while the row bound keeps a
// chunk of small payloads to a bounded number of visits.
//
// One MiB is the chosen bound: two MiB holds more decoded text per round and
// peaks at higher resident memory at the encoding check.
const (
	contentDecodeChunkBytes   = 1 << 20
	contentDecodeChunkRowsMax = 512
)

// contentDecodeChunkEnd names the row that ends the chunk beginning at start. A
// chunk holds at least one row, whatever that row's payload costs.
func contentDecodeChunkEnd(rows []contentPayloadRow, start int) int {
	return contentDecodeChunkEndWithin(rows, start, contentDecodeChunkBytes)
}

// contentDecodeChunkEndWithin is contentDecodeChunkEnd for a bound the caller
// names.
func contentDecodeChunkEndWithin(rows []contentPayloadRow, start, bound int) int {
	end, bytes := start, 0
	for end < len(rows) && end-start < contentDecodeChunkRowsMax && (end == start || bytes < bound) {
		bytes += len(rows[end].Payload)
		end++
	}
	return end
}

// contentDecodeCacheRows bounds how many decoded payloads a content walk keeps
// between chunks.
//
// The cache is what makes a library component that many paragraphs draw cost one
// decode, because a walk reaches a component once per placement. Keeping every
// payload of a large application also holds the whole document's decoded text, so
// this bound keeps the cache proportional without adding CPU work on large or
// small applications.
const contentDecodeCacheRows = 1024

// decodeContentPayloadRows decodes the payloads of the rows it is given and
// returns the decoded text of each row, in row order.
//
// One decode is shared by the rows that carry the same key, and every row is
// handed a clone of its cached value, so a later mutation of what a caller was
// given cannot reach the cache.
func decodeContentPayloadRows(ctx context.Context, rows []contentPayloadRow, cache map[contentPayloadRowKey]decodedContentTextRow) ([]decodedContentTextRow, error) {
	decoded := make([]decodedContentTextRow, len(rows))
	var pending []int
	seen := map[contentPayloadRowKey]bool{}
	for index, row := range rows {
		key := row.key()
		if _, cached := cache[key]; cached {
			continue
		}
		// One decode per key per chunk, because every row holding the key is
		// served from the cache below.
		if seen[key] {
			continue
		}
		seen[key] = true
		pending = append(pending, index)
	}
	if len(pending) > 0 {
		workers := min(contentDecodeMaxWorkers, len(pending))
		jobs := make(chan int)
		var wait sync.WaitGroup
		for range workers {
			wait.Add(1)
			go func() {
				defer wait.Done()
				decoder := NewContentPayloadDecoder()
				for index := range jobs {
					if ctx.Err() != nil {
						continue
					}
					decoded[index] = decodeContentTextRow(decoder, rows[index])
				}
			}()
		}
		for _, index := range pending {
			jobs <- index
		}
		close(jobs)
		wait.Wait()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	for _, index := range pending {
		cache[rows[index].key()] = decoded[index]
	}
	for index, row := range rows {
		decoded[index] = cloneDecodedContentTextRow(cache[row.key()])
	}
	return decoded, nil
}

// contentDrawnChildren collects, in payload order, every component this payload
// declares it draws.
//
// The three places a wrapper record can sit are a table cell, a component-group
// member, and a text component. They are read together because a container's
// children are one question however the container stores them, and the composed
// stream needs all three. Table-cell stream ordinals are part of that edge
// because they establish where a nested child enters the parent's table-body
// sequence.
func contentDrawnChildren(decoded ContentPayloadDecodeResult) []contentDrawnChild {
	var refs []contentDrawnChild
	appendRefs := func(objects []DecodedContentEmbeddedObject, tableCellStreamOrdinal int64) {
		for _, object := range objects {
			if object.RefID != 0 {
				refs = append(refs, contentDrawnChild{
					RefID: object.RefID, ComponentType: object.ComponentType,
					TableCellStreamOrdinal: tableCellStreamOrdinal,
				})
			}
		}
	}
	if decoded.Table.Value != nil && decoded.Table.Value.Cells.Value != nil {
		for _, cell := range *decoded.Table.Value.Cells.Value {
			appendRefs(cell.EmbeddedObjects, cell.StreamOrdinal)
		}
	}
	for _, member := range decoded.Members {
		appendRefs(member.EmbeddedObjects, 0)
	}
	if decoded.TextComponent != nil {
		appendRefs(decoded.TextComponent.EmbeddedObjects, 0)
	}
	return refs
}

// A decoded body does not prove the drawing edges of an unread slot envelope.
func contentDrawingReason(decoded ContentPayloadDecodeResult) string {
	if decoded.TextComponent != nil && decoded.TextComponent.EmbeddedObjectStatus == "unknown" {
		return composedUnreadChildReason
	}
	if decoded.Table.Value != nil {
		for _, cell := range reportedSlice(decoded.Table.Value.Cells) {
			if cell.EmbeddedObjectStatus == "unknown" {
				return composedUnreadChildReason
			}
		}
	}
	for _, member := range decoded.Members {
		if member.EmbeddedObjectStatus == "unknown" {
			return composedUnreadChildReason
		}
	}
	return ""
}

func cloneDecodedContentTextRow(value decodedContentTextRow) decodedContentTextRow {
	result := value
	result.children = append([]contentDrawnChild(nil), value.children...)
	result.fragments = make([]ContentTextFragment, len(value.fragments))
	for index, fragment := range value.fragments {
		result.fragments[index] = fragment
		result.fragments[index].Runs = append([]DecodedContentTextRun(nil), fragment.Runs...)
		if fragment.Blocks.Value != nil {
			result.fragments[index].Blocks = ReportedDecoded(cloneDecodedContentTextBlocks(*fragment.Blocks.Value))
		}
		if fragment.MemberIndex != nil {
			memberIndex := *fragment.MemberIndex
			result.fragments[index].MemberIndex = &memberIndex
		}
		if fragment.TextOccurrence != nil {
			textOccurrence := *fragment.TextOccurrence
			result.fragments[index].TextOccurrence = &textOccurrence
		}
	}
	return result
}

func decodedParagraphText(decoded ContentPayloadDecodeResult) decodedContentTextRow {
	if decoded.Text.Status == "" {
		text := ""
		if decoded.Text.Value != nil {
			text = *decoded.Text.Value
		}
		return decodedContentTextRow{status: "decoded", fragments: []ContentTextFragment{{Kind: "paragraph_text", Text: text, TextOccurrence: contentTextOccurrence(0)}}}
	}
	if decoded.TextRuns.Status != "decoded" {
		return decodedContentTextRow{status: "unknown", rejectionReason: classifyContentDecodeRejection(decoded.TextRuns.Reason)}
	}
	var runs []DecodedContentTextRun
	if decoded.TextRuns.Value != nil {
		runs = *decoded.TextRuns.Value
	}
	var blocks Reported[[]DecodedContentTextBlock]
	if decoded.TextBlocks.Value != nil {
		blocks = ReportedDecoded(*decoded.TextBlocks.Value)
	}
	return decodedContentTextRow{status: "decoded", fragments: []ContentTextFragment{{
		Kind: "paragraph_runs", Text: contentRunsText(runs), Runs: runs, Blocks: blocks,
		TextOccurrence: contentTextOccurrence(0),
	}}}
}

func decodedTextComponentText(decoded ContentPayloadDecodeResult) decodedContentTextRow {
	if decoded.TextComponent == nil {
		return decodedContentTextRow{status: "unknown", rejectionReason: contentDecodeRejectionOr(decoded.Text.Reason, ContentDecodeRejectionTextBodyUnrecognized)}
	}
	if decoded.TextComponent.BodyStatus != "decoded" {
		return decodedContentTextRow{status: "unknown", rejectionReason: contentDecodeRejectionReasonOr(textComponentBodyRejectionReason(decoded.TextComponent), ContentDecodeRejectionTextBodyUnrecognized)}
	}
	runs := decoded.TextComponent.BodyRuns
	return decodedContentTextRow{status: "decoded", fragments: []ContentTextFragment{{
		Kind: "text_body", Text: contentRunsText(runs), Runs: runs,
		Blocks:         decoded.TextComponent.Blocks,
		TextOccurrence: contentTextOccurrence(0),
	}}}
}

func decodedComponentGroupText(decoded ContentPayloadDecodeResult) decodedContentTextRow {
	if len(decoded.Members) == 0 {
		return decodedContentTextRow{status: "unknown", rejectionReason: decodeResultRejectionReason(decoded)}
	}
	result := decodedContentTextRow{}
	unknown := 0
	for index, member := range decoded.Members {
		if member.TextStatus != "decoded" || member.TextComponent == nil || member.TextComponent.BodyStatus != "decoded" {
			if result.rejectionReason == "" {
				reason := member.TextReason
				if member.TextComponent != nil && member.TextComponent.BodyStatus != "decoded" {
					result.rejectionReason = contentDecodeRejectionReasonOr(textComponentBodyRejectionReason(member.TextComponent), ContentDecodeRejectionGroupBodyUnrecognized)
				} else {
					result.rejectionReason = contentDecodeRejectionOr(reason, ContentDecodeRejectionGroupBodyUnrecognized)
				}
			}
			unknown++
			continue
		}
		memberIndex := index
		runs := member.TextComponent.BodyRuns
		result.fragments = append(result.fragments, ContentTextFragment{
			Kind:        "component_group_member",
			Ordinal:     len(result.fragments),
			MemberIndex: &memberIndex,
			Text:        contentRunsText(runs),
			Runs:        runs,
			Blocks:      member.TextComponent.Blocks,
		})
	}
	result.status = contentSliceStatus(len(result.fragments), unknown)
	ensureTextRowRejectionReason(&result)
	return result
}

func cloneDecodedContentTextBlocks(blocks []DecodedContentTextBlock) []DecodedContentTextBlock {
	if len(blocks) == 0 {
		return nil
	}
	result := make([]DecodedContentTextBlock, len(blocks))
	for index, block := range blocks {
		result[index] = block
		if block.Layout != nil {
			layout := *block.Layout
			if block.Layout.NumberString != nil {
				value := *block.Layout.NumberString
				layout.NumberString = &value
			}
			result[index].Layout = &layout
		}
	}
	return result
}

func decodedTableText(decoded ContentPayloadDecodeResult) decodedContentTextRow {
	if decoded.Table.Value == nil {
		return decodedContentTextRow{status: "unknown", rejectionReason: contentDecodeRejectionOr(decoded.Table.Reason, ContentDecodeRejectionTableEnvelopeUnrecognized)}
	}
	table := decoded.Table.Value
	result := decodedContentTextRow{cellKind: table.CellKind}
	unknown := 0
	var cells []DecodedContentTableCell
	if table.Cells.Value != nil {
		cells = *table.Cells.Value
	}
	for _, cell := range cells {
		if cell.BodyStatus != "decoded" {
			if result.rejectionReason == "" {
				result.rejectionReason = contentDecodeRejectionOr(cell.BodyReason, ContentDecodeRejectionTableBodyStreamUnvalidated)
			}
			unknown++
			continue
		}
		result.fragments = append(result.fragments, ContentTextFragment{
			Kind:        "table_cell",
			Ordinal:     len(result.fragments),
			TableColumn: cell.Column,
			TableRow:    cell.Row,
			Text:        contentRunsText(cell.BodyRuns),
			Runs:        cell.BodyRuns,
			Blocks:      cell.Blocks,
			// A table stores one text body per cell, in stored cell order rather
			// than visual order, which is the order the locator counts.
			TextOccurrence: contentCellTextOccurrence(cell.StreamOrdinal),
		})
	}
	if table.BodyStatus != "decoded" && unknown == 0 {
		unknown = 1
		if table.Cells.Status != "decoded" {
			result.rejectionReason = contentDecodeRejectionOr(table.Cells.Reason, ContentDecodeRejectionTableBodyEnvelopeUnvalidated)
		} else {
			result.rejectionReason = contentDecodeRejectionOr(table.BodyReason, ContentDecodeRejectionTableBodyStreamUnvalidated)
		}
	}
	result.status = contentSliceStatus(len(result.fragments), unknown)
	ensureTextRowRejectionReason(&result)
	return result
}

func decodeResultRejectionReason(decoded ContentPayloadDecodeResult) ContentDecodeRejectionReason {
	if decoded.RejectionReason != "" {
		return decoded.RejectionReason
	}
	return classifyContentDecodeRejection(decoded.Reason)
}

func contentDecodeRejectionOr(reason string, fallback ContentDecodeRejectionReason) ContentDecodeRejectionReason {
	return contentDecodeRejectionReasonOr(classifyContentDecodeRejection(reason), fallback)
}

func contentDecodeRejectionReasonOr(reason, fallback ContentDecodeRejectionReason) ContentDecodeRejectionReason {
	if reason == ContentDecodeRejectionUnattributed {
		return fallback
	}
	return reason
}

func textComponentBodyRejectionReason(text *DecodedContentTextComponent) ContentDecodeRejectionReason {
	if text == nil {
		return ContentDecodeRejectionUnattributed
	}
	reason := text.BodyReason
	if text.VariableUses.Status != "decoded" && text.VariableUses.Reason != "" {
		reason = text.VariableUses.Reason
	}
	return classifyContentDecodeRejection(reason)
}

func ensureTextRowRejectionReason(result *decodedContentTextRow) {
	if result.status != "decoded" && result.rejectionReason == "" {
		result.rejectionReason = ContentDecodeRejectionUnattributed
	}
}

func contentSliceStatus(decoded, unknown int) string {
	switch {
	case decoded > 0 && unknown == 0:
		return "decoded"
	case decoded > 0:
		return "partial"
	default:
		return "unknown"
	}
}

func contentRunsText(runs []DecodedContentTextRun) string {
	var builder strings.Builder
	for _, run := range runs {
		if run.Kind == "block-break" {
			builder.WriteByte('\n')
			continue
		}
		builder.WriteString(run.StoredText)
	}
	return builder.String()
}

func contentTextItem(order int64, row contentPayloadRow, status string, fragment ContentTextFragment) ContentTextItem {
	return ContentTextItem{
		Order:         order,
		Location:      row.Location,
		LanguageOI:    row.LanguageOI,
		ComponentSeq:  row.ComponentSeq,
		ComponentType: row.ComponentType,
		DecodeStatus:  status,
		Fragment:      fragment,
	}
}

// contentStatusDecodedNoText is a decoded row of a component type that holds no
// wording. It counts as decoded, because the payload was read in full, and
// separately, because a caller asking how much text was read wants the two
// apart.
const contentStatusDecodedNoText = "decoded-no-text"

// contentRowDecoded reports whether a payload row was read in full. A row of a
// type that carries no wording was read in full too: it contributes nothing to
// a stream, and treating it as unread refused to compose a page merely because
// an image is drawn on it.
func contentRowDecoded(status string) bool {
	return status == "decoded" || status == contentStatusDecodedNoText
}

func addContentAccounting(accounting *ContentPayloadAccounting, status string) {
	accounting.PayloadRows++
	switch status {
	case "decoded":
		accounting.Decoded++
	case contentStatusDecodedNoText:
		accounting.Decoded++
		accounting.DecodedNoText++
	case "partial":
		accounting.Partial++
	default:
		accounting.Unknown++
	}
}

func addAccounting(target *ContentPayloadAccounting, source ContentPayloadAccounting) {
	target.PayloadRows += source.PayloadRows
	target.Decoded += source.Decoded
	target.DecodedNoText += source.DecodedNoText
	target.Partial += source.Partial
	target.Unknown += source.Unknown
}
