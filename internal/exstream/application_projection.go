package exstream

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hajekt2/ccmlens/internal/designmodel"
)

func (s Store) readApplication(ctx context.Context, name, mode string, properties bool) (*designmodel.ApplicationScalars, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("application reads require the shared read model")
	}
	app, _, err := s.readModel.SelectApplication(ctx, name, mode, properties)
	if err != nil {
		return nil, err
	}
	if app == nil {
		label := fmt.Sprintf("%q", name)
		if oi, err := strconv.ParseInt(strings.TrimSpace(name), 10, 64); err == nil && oi > 0 {
			label = fmt.Sprintf("OI %d", oi)
		}
		if mode == "approved" {
			latest, _, err := s.readModel.SelectApplication(ctx, name, "latest", false)
			if err != nil {
				return nil, err
			}
			if latest != nil {
				return nil, notFoundf("application %s has no approved version", label)
			}
		}
		return nil, notFoundf("application %s not found for mode %q", label, mode)
	}
	return app, nil
}

// applicationRows retains the exact-pair batching of snapshot/relation reads.
func (s Store) applicationRows(ctx context.Context, fields []string, owners []objectVersion) ([]designmodel.ApplicationScalars, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("application reads require the shared read model")
	}
	owners = uniqueObjectVersions(owners)
	sortObjectVersions(owners)
	var result []designmodel.ApplicationScalars
	for start := 0; start < len(owners); start += s.batchSize() {
		var pairs []designmodel.ObjectVersion
		for _, owner := range owners[start:min(start+s.batchSize(), len(owners))] {
			if owner.OI == 0 || owner.Version == 0 || owner.OI < math.MinInt32 || owner.OI > math.MaxInt32 || owner.Version < math.MinInt32 || owner.Version > math.MaxInt32 {
				continue
			}
			pairs = append(pairs, designmodel.ObjectVersion{OI: int32(owner.OI), Version: int32(owner.Version)})
		}
		apps, _, err := s.readModel.ApplicationRows(ctx, fields, pairs)
		if err != nil {
			return nil, err
		}
		result = append(result, apps...)
	}
	return result, nil
}

func (s Store) contentTreeApplicationColumnRefs(ctx context.Context, owners []objectVersion, refs []contentTreeColumnRef) ([]ObjectRef, error) {
	fields := make([]string, len(refs))
	for i, ref := range refs {
		fields[i] = ref.Column
	}
	apps, err := s.applicationRows(ctx, fields, owners)
	if err != nil {
		return nil, err
	}
	var result []ObjectRef
	for _, app := range apps {
		for _, field := range refs {
			if oi := app.Integer(field.Column); oi != 0 {
				ref, err := s.lookupObjectRef(ctx, field.Kind, field.TargetTable, field.Role, oi)
				if err != nil {
					return result, err
				}
				result = append(result, ref)
			}
		}
	}
	return result, nil
}

func (s Store) applicationOwnerRefs(ctx context.Context, relation string, reference int64, mode string) ([]ApplicationRef, error) {
	if s.readModel == nil {
		return nil, fmt.Errorf("application reads require the shared read model")
	}
	selection := designmodel.ModeLatest
	if mode == "approved" {
		selection = designmodel.ModeApproved
	}
	owners, _, err := s.readModel.ApplicationOwners(ctx, relation, reference, selection)
	if err != nil {
		return nil, err
	}
	var result []ApplicationRef
	for _, owner := range owners {
		app := projectApplicationVersion(owner.Application)
		result = append(result, ApplicationRef{DXFElement: "application", Seq: owner.Sequence, OI: app.OI, Version: app.Version, DisplayVersion: app.DisplayVersion, Name: app.Name, Status: app.Status, StatusLabel: app.StatusLabel})
	}
	return result, nil
}

func applicationNullableIntegerText(app designmodel.ApplicationScalars, column string) string {
	if !app.Present(column) || app.Stored(column).IsNull() {
		return ""
	}
	return strconv.FormatInt(app.Integer(column), 10)
}

func projectApplicationVersion(app designmodel.ApplicationScalars) ApplicationVersion {
	status, version := app.Integer("VERSION_STATUS"), app.Integer("VERSION")
	return ApplicationVersion{
		OI: app.Integer("OI"), Version: version, Name: app.Text("NAME"),
		Status: status, StatusLabel: VersionStatusLabel(status), DisplayVersion: displayVersion(version),
		FolderOI: applicationNullableIntegerText(app, "FOLDER_OI"), CheckoutStatus: applicationNullableIntegerText(app, "CHECKOUTSTATUS"),
		CheckoutUser: app.Text("CHECKOUTUSER"), Created: app.Text("EDIT_CREATED"), LastEdited: app.Text("EDIT_LASTEDITED"),
	}
}

// Labels, omission rules and public field names belong to this projection.
// Selection and stored scalar interpretation belong to designmodel.
func projectApplicationProperties(app designmodel.ApplicationScalars) ApplicationProperties {
	item := ApplicationProperties{ApplicationVersion: projectApplicationVersion(app)}
	item.DXFElement = "application"
	item.Description = app.Text("DESCRIPTION")
	item.VersionDescription = app.Text("VERSION_DESCRIPT")
	item.EditCreatedBy = app.Text("EDIT_CREATEDBY")
	item.EditCount = app.Text("EDIT_EDITCOUNT")
	item.EditEditedBy = app.Text("EDIT_EDITEDBY")
	item.SubmittedBy = app.Text("VERS_SUBMITTEDBY")
	item.Submitted = app.Text("VERS_SUBMITTED")
	item.ApprovedBy = app.Text("VERSION_APPROVEDBY")
	item.Approved = app.Text("VERSION_APPROVED")
	item.LocaleOI = app.Text("LOCALE_OI")
	item.DocumentSource = app.Text("DOCSOURCE")
	item.DocumentSourceLabel = applicationEnumLabel("DOCSOURCE", item.DocumentSource)
	item.LastPublished = app.Text("LASTPUBLISHED")
	item.LastPublishProfileOI = app.Text("LAST_PUB_PROFILEOI")
	item.PublishedBy = app.Text("PUBLISHEDBY")
	item.PublishedByOI = app.Text("PUBLISHEDBYOI")
	item.DefaultPublishFile = app.Text("DEFAULT_PUB_FILE")
	item.MaxPages = app.Text("MAXPAGES")
	item.MaxAddedPages = app.Text("MAXADDEDPAGES")
	item.MaxWeightAmount = app.Text("MAXWEIGHT_AMT")
	item.MaxWeightUnit = app.Text("MAXWEIGHT_UOM")
	item.BreakType = app.Text("BREAKTYPE")
	item.BreakTypeLabel = applicationEnumLabel("BREAKTYPE", item.BreakType)
	item.WeightUnits = app.Text("WEIGHTUNITS")
	item.WeightUnitsLabel = applicationEnumLabel("WEIGHTUNITS", item.WeightUnits)
	item.WeightBreaks = compactStringSlice(app.Text("WEIGHTBREAK1"), app.Text("WEIGHTBREAK2"), app.Text("WEIGHTBREAK3"), app.Text("WEIGHTBREAK4"), app.Text("WEIGHTBREAK5"))
	item.CampaignSorts = compactStringSlice(app.Text("CAMPAIGNSORT1"), app.Text("CAMPAIGNSORT2"), app.Text("CAMPAIGNSORT3"))
	item.CampaignAscending = compactStringSlice(app.Text("CAMPAIGNASCEND1"), app.Text("CAMPAIGNASCEND2"), app.Text("CAMPAIGNASCEND3"))
	item.PageCountMethod = app.Text("PAGECOUNTMETHOD")
	item.PageCountMethodLabel = applicationEnumLabel("PAGECOUNTMETHOD", item.PageCountMethod)
	item.AllowMustGo = app.Text("ALLOWMUSTGO")
	item.AllowMustGoLabel = applicationEnumLabel("ALLOWMUSTGO", item.AllowMustGo)
	item.DocumentFootnotes = app.Text("DOCFOOTNOTES")
	item.DocumentFootnotesOn = applicationEnumLabel("DOCFOOTNOTES", item.DocumentFootnotes)
	item.FootnoteFontName = app.Text("FNFONTNAME")
	item.TargetFlow = app.Text("TARGETFLOW")
	item.TargetFlowLabel = applicationEnumLabel("TARGETFLOW", item.TargetFlow)
	item.DuplicateFootnotes = app.Text("DUPFOOTNOTES")
	item.DuplicateFootnotesOn = applicationEnumLabel("DUPFOOTNOTES", item.DuplicateFootnotes)
	item.UseFirstQueue = app.Text("USEFIRSTQUEUE")
	item.UseFirstQueueLabel = applicationEnumLabel("USEFIRSTQUEUE", item.UseFirstQueue)
	item.QuickfixStatus = app.Text("QUICKFIX_STATUS")
	item.QuickfixStatusLabel = applicationEnumLabel("QUICKFIX_STATUS", item.QuickfixStatus)
	item.QuickfixVersion = app.Text("QUICKFIX_VERSION")
	item.ResourcePackOI = app.Text("RESOURCE_PACK_OI")
	item.CASTemplateID = app.Text("CAS_TEMPLATE_ID")
	item.BodySize = app.Text("BODYSIZE")
	item.IDSize = app.Text("IDSIZE")
	item.RefSize = app.Text("REFSIZE")
	item.BodyBold = app.Text("BODYBOLD")
	item.IDBold = app.Text("IDBOLD")
	item.RefBold = app.Text("REFBOLD")
	item.BodyItalic = app.Text("BODYITALIC")
	item.IDItalic = app.Text("IDITALIC")
	item.RefItalic = app.Text("REFITALIC")
	item.TaggedTextOI = app.Text("TAGGEDTEXT_OI")
	item.LiveIVDocumentOI = app.Text("LIVEIVDOC_OI")
	item.DefaultFormFieldOI = app.Text("DEFFORMFIELD_OI")
	item.TCPreviewPointerOI = app.Text("TC_PREVIEW_PNTR_OI")
	item.BannerCounting = app.Text("BANNERCOUNTING")
	item.BannerCountingLabel = applicationEnumLabel("BANNERCOUNTING", item.BannerCounting)
	item.LDPackaging = app.Text("LDPACKAGING")
	item.LDPackagingLabel = applicationEnumLabel("LDPACKAGING", item.LDPackaging)
	item.EInsertVars = app.Text("EINSERTVARS")
	item.EInsertVarsLabel = applicationEnumLabel("EINSERTVARS", item.EInsertVars)
	item.BSignOnMenu = app.Text("BSIGONMENU")
	item.BSignOnMenuLabel = applicationEnumLabel("BSIGONMENU", item.BSignOnMenu)
	item.BSignHistory = app.Text("BSIGHISTORY")
	item.BSignHistoryLabel = applicationEnumLabel("BSIGHISTORY", item.BSignHistory)
	item.PackageAllChars = app.Text("PACKAGE_ALL_CHARS")
	item.PackageAllCharsLabel = applicationEnumLabel("PACKAGE_ALL_CHARS", item.PackageAllChars)
	item.EndTagsRevert = app.Text("END_TAGS_REVERT")
	item.EndTagsRevertLabel = applicationEnumLabel("END_TAGS_REVERT", item.EndTagsRevert)
	item.VariableOIs = compactStringMap(map[string]string{
		"customer": app.Text("CUSTVAR_OI"), "customer_key": app.Text("CUSTKEYVAR_OI"),
		"document_include": app.Text("DOCINCVAR_OI"), "document_sort": app.Text("DOCSORTVAR_OI"),
		"application_title": app.Text("APPTITLEVAR_OI"), "customer_output_name": app.Text("CUSTOUTNAMEVAR_OI"),
		"document_output_name": app.Text("DOCOUTNAMEVAR_OI"), "page_output_name": app.Text("PAGEOUTNAMEVAR_OI"),
		"jurisdiction": app.Text("JURISDICTVAR_OI"),
	})
	return item
}
