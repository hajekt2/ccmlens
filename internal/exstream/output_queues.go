package exstream

import (
	"context"
	"strings"
)

func (s Store) outputQueueDetails(ctx context.Context, object ObjectRef, row map[string]string) (OutputQueueDetails, error) {
	folderPath := ""
	var folderRef *ObjectRef
	if folderOI := parseInt(row["FOLDER_OI"]); folderOI != 0 {
		folders, err := s.folders(ctx)
		if err != nil {
			return OutputQueueDetails{}, err
		}
		folderPath = resolveFolderPath(folders, folderOI)
		folderRef = folderObjectRef(folders, folderOI)
	}

	details := OutputQueueDetails{
		Summary: OutputQueueSummary{
			OI:             object.OI,
			Version:        object.Version,
			DisplayVersion: object.DisplayVersion,
			Name:           object.Name,
			Description:    row["DESCRIPTION"],
			FolderOI:       row["FOLDER_OI"],
			FolderPath:     folderPath,
			Folder:         folderRef,
		},
		Lifecycle: VariableLifecycle{
			Status:             object.Status,
			StatusLabel:        object.StatusLabel,
			VersionDescription: row["VERSION_DESCRIPT"],
			Created:            row["EDIT_CREATED"],
			CreatedBy:          row["EDIT_CREATEDBY"],
			EditCount:          row["EDIT_EDITCOUNT"],
			EditedBy:           row["EDIT_EDITEDBY"],
			LastEdited:         row["EDIT_LASTEDITED"],
			SubmittedBy:        row["VERS_SUBMITTEDBY"],
			Submitted:          row["VERS_SUBMITTED"],
			ApprovedBy:         row["VERSION_APPROVEDBY"],
			Approved:           row["VERSION_APPROVED"],
			CheckoutStatus:     row["CHECKOUTSTATUS"],
			CheckoutUser:       row["CHECKOUTUSER"],
			CheckoutDate:       row["CHECKOUTDATE"],
			QuickfixStatus:     row["QUICKFIX_STATUS"],
			QuickfixVersion:    row["QUICKFIX_VERSION"],
		},
		Basic: OutputQueueBasic{
			UseCode:                row["QUEUETYPE"],
			Use:                    outputQueueEnumLabel("QUEUETYPE", row["QUEUETYPE"]),
			OutputOI:               row["PRINTER_OI"],
			RuleOI:                 row["RULE_OI"],
			TestFile:               row["LOCALFILE"],
			ProductionFile:         row["FILESPEC"],
			FilenameVariableOI:     row["FILENAMEVAR_OI"],
			DoNotCreatePrintCode:   row["DISABLEPRINT"],
			DoNotCreatePrint:       outputQueueEnumLabel("BOOL", row["DISABLEPRINT"]),
			RecordPrefixVariableOI: row["RECORDPREFIXVAR_OI"],
			JoggingCode:            row["JOGTYPE"],
			Jogging:                outputQueueEnumLabel("JOGTYPE", row["JOGTYPE"]),
			DynamicSizeKB:          row["DYNKBYTES"],
		},
		Breaks: OutputQueueBreaks{
			Pages:                  row["NUMPAGES"],
			Documents:              row["NUMDOCS"],
			Customers:              row["PLACEAFTER"],
			SplitAfterEventCode:    row["PLACEAFTER"],
			SplitAfterEvent:        outputQueueEnumLabel("PLACEAFTER", row["PLACEAFTER"]),
			CanSplitCustomersCode:  row["CANSPLITDOC"],
			CanSplitCustomers:      outputQueueEnumLabel("BOOL", row["CANSPLITDOC"]),
			VariableChangeOI:       row["CHANGEVAR_OI"],
			BreakRuleOI:            row["BREAK_RULE_OI"],
			CustomerFileMethodCode: row["WHOLECUSTFILES"],
			CustomerFileMethod:     outputQueueEnumLabel("WHOLECUSTFILES", row["WHOLECUSTFILES"]),
		},
		Reports: OutputQueueReports{
			ReportFileOI:                 row["REPORTFILE_OI"],
			TestFile:                     row["LOCALREPORTFILE"],
			ProductionFile:               row["REPORTFILE"],
			FilenameVariableOI:           row["REPNAMEVAR_OI"],
			BreakMethodCode:              row["REPFILEBREAK"],
			BreakMethod:                  outputQueueEnumLabel("REPFILEBREAK", row["REPFILEBREAK"]),
			HeaderEveryPageCode:          row["HEADEREVERYPAGE"],
			HeaderEveryPage:              outputQueueEnumLabel("BOOL", row["HEADEREVERYPAGE"]),
			DynamicSizeKB:                row["DYNKBYTESREP"],
			TestDataSourceTypeCode:       row["TEST_ESIG_DS_TYPE"],
			TestDataSourceType:           outputQueueEnumLabel("DATASOURCETYPE", row["TEST_ESIG_DS_TYPE"]),
			ProductionDataSourceTypeCode: row["PROD_ESIG_DS_TYPE"],
			ProductionDataSourceType:     outputQueueEnumLabel("DATASOURCETYPE", row["PROD_ESIG_DS_TYPE"]),
		},
		SortingBundling: OutputQueueSortingBundling{
			PageSortingCode:          row["PAGESORTING"],
			PageSorting:              outputQueueEnumLabel("PAGESORTING", row["PAGESORTING"]),
			SortOutputCode:           row["SORTOUTPUT"],
			SortOutput:               outputQueueEnumLabel("BOOL", row["SORTOUTPUT"]),
			SortFileOI:               row["SORTFILE_OI"],
			SortDataFile:             row["SORTDATAFILE"],
			SortIndexFile:            row["SORTINDEXFILE"],
			UseConvenienceBreaksCode: row["BREAKSPRESORT"],
			UseConvenienceBreaks:     outputQueueEnumLabel("BOOL", row["BREAKSPRESORT"]),
		},
		Delivery: OutputQueueDelivery{
			ToStatic:             row["DEL_TO_STATIC"],
			ToVariableOI:         row["DEL_TO_VAR_OI"],
			FromStatic:           row["DEL_FROM_STATIC"],
			FromVariableOI:       row["DEL_FROM_VAR_OI"],
			SubjectStatic:        row["DEL_SUB_STATIC"],
			SubjectVariableOI:    row["DEL_SUB_VAR_OI"],
			CCStatic:             row["DEL_CC_STATIC"],
			CCVariableOI:         row["DEL_CC_VAR_OI"],
			BCCStatic:            row["DEL_BCC_STATIC"],
			BCCVariableOI:        row["DEL_BCC_VAR_OI"],
			AttachmentStatic:     row["DEL_ATTACH_STATIC"],
			AttachmentVariableOI: row["DEL_ATTACH_VAR_OI"],
		},
		MultipleUp: OutputQueueMultipleUp{
			MethodCode:                  row["MUPUSE"],
			Method:                      outputQueueEnumLabel("MUPUSE", row["MUPUSE"]),
			PageCreep:                   row["PAGECREEP"],
			SequentiallyReorderCode:     row["SEQ_NS_MUP"],
			SequentiallyReorder:         outputQueueEnumLabel("BOOL", row["SEQ_NS_MUP"]),
			UseCustomerBreakAsGroupCode: row["BRK_CST_IS_MUP_GRP"],
			UseCustomerBreakAsGroup:     outputQueueEnumLabel("BOOL", row["BRK_CST_IS_MUP_GRP"]),
		},
	}

	if err := s.enrichOutputQueueRefs(ctx, &details); err != nil {
		return details, err
	}
	if err := s.enrichOutputQueueChildren(ctx, &details); err != nil {
		return details, err
	}
	whereUsed, err := s.outputQueueWhereUsed(ctx, object.OI)
	if err != nil {
		return details, err
	}
	details.WhereUsed = whereUsed
	details.Warnings = outputQueueEnumWarnings(row)
	return details, nil
}

func (s Store) outputQueueWhereUsed(ctx context.Context, oi int64) (OutputQueueWhereUsed, error) {
	var result OutputQueueWhereUsed
	appOIs, err := s.refOwnerOIs(ctx, "APPL_X_QUEUE", "REF_OI", oi)
	if err != nil {
		return result, err
	}
	result.Applications, err = s.resolveOIs(ctx, "application", "APPLICATION", appOIs)
	if err != nil {
		return result, err
	}
	searchKeyAppOIs, err := s.refOwnerOIs(ctx, "APPL_SEARCHKEY", "OUTPUTQUEUE_OI", oi)
	if err != nil {
		return result, err
	}
	result.SearchKeyApplications, err = s.resolveOIs(ctx, "application", "APPLICATION", searchKeyAppOIs)
	if err != nil {
		return result, err
	}
	// Every library search key whose OUTPUTQUEUE_OI names this queue, at whatever
	// version stores it: the read is uncapped because one queue can carry more
	// search keys than a page of physical rows, and a describe list that stops at
	// a page hides users the caller cannot tell are missing.
	librarySearchKeyOIs, err := s.refObjectOwnerOIs(ctx, "E_LIBSEARCHKEY", "OUTPUTQUEUE_OI", oi)
	if err != nil {
		return result, err
	}
	result.LibrarySearchKeys, err = s.resolveOIs(ctx, "search_key", "E_LIBSEARCHKEY", librarySearchKeyOIs)
	return result, err
}

func (s Store) enrichOutputQueueRefs(ctx context.Context, details *OutputQueueDetails) error {
	resolve := func(kind, table, role, value string) (*ObjectRef, error) {
		oi := parseInt(value)
		if oi == 0 {
			return nil, nil
		}
		ref, err := s.lookupObjectRef(ctx, kind, table, role, oi)
		if err != nil {
			return nil, err
		}
		return &ref, nil
	}
	var err error
	details.References.Output, err = resolve("output", "OUTDEV", "output", details.Basic.OutputOI)
	if err != nil {
		return err
	}
	details.References.FilenameVariable, err = resolve("variable", "E_VARIABLE", "filename_variable", details.Basic.FilenameVariableOI)
	if err != nil {
		return err
	}
	details.References.RecordPrefixVariable, err = resolve("variable", "E_VARIABLE", "record_prefix_variable", details.Basic.RecordPrefixVariableOI)
	if err != nil {
		return err
	}
	details.References.VariableChange, err = resolve("variable", "E_VARIABLE", "variable_change", details.Breaks.VariableChangeOI)
	if err != nil {
		return err
	}
	details.References.ReportFile, err = resolve("data_file", "EX_DATAFILE", "report_file", details.Reports.ReportFileOI)
	if err != nil {
		return err
	}
	details.References.ReportFilenameVariable, err = resolve("variable", "E_VARIABLE", "report_filename_variable", details.Reports.FilenameVariableOI)
	if err != nil {
		return err
	}
	if details.References.ReportFile != nil && details.References.ReportFile.Name != "" {
		details.Reports.Layout = details.References.ReportFile.Name
	}
	details.References.SortFile, err = resolve("data_file", "EX_DATAFILE", "sort_file", details.SortingBundling.SortFileOI)
	if err != nil {
		return err
	}
	details.References.DeliveryToVariable, err = resolve("variable", "E_VARIABLE", "delivery_to_variable", details.Delivery.ToVariableOI)
	if err != nil {
		return err
	}
	details.References.DeliveryFromVariable, err = resolve("variable", "E_VARIABLE", "delivery_from_variable", details.Delivery.FromVariableOI)
	if err != nil {
		return err
	}
	details.References.DeliverySubjectVariable, err = resolve("variable", "E_VARIABLE", "delivery_subject_variable", details.Delivery.SubjectVariableOI)
	if err != nil {
		return err
	}
	details.References.DeliveryCCVariable, err = resolve("variable", "E_VARIABLE", "delivery_cc_variable", details.Delivery.CCVariableOI)
	if err != nil {
		return err
	}
	details.References.DeliveryBCCVariable, err = resolve("variable", "E_VARIABLE", "delivery_bcc_variable", details.Delivery.BCCVariableOI)
	if err != nil {
		return err
	}
	details.References.DeliveryAttachmentVariable, err = resolve("variable", "E_VARIABLE", "delivery_attachment_variable", details.Delivery.AttachmentVariableOI)
	if err != nil {
		return err
	}
	if ruleOI := parseInt(details.Basic.RuleOI); ruleOI != 0 {
		ref, ruleText, err := s.lookupLibraryRule(ctx, ruleOI)
		if err != nil {
			return err
		}
		ruleRef := ruleFindingRef(ref)
		details.References.Rule = &ruleRef
		details.Basic.RuleText = ruleText
		details.Basic.HasRuleText = strings.TrimSpace(ruleText) != ""
	}
	if ruleOI := parseInt(details.Breaks.BreakRuleOI); ruleOI != 0 {
		ref, ruleText, err := s.lookupLibraryRule(ctx, ruleOI)
		if err != nil {
			return err
		}
		ruleRef := ruleFindingRef(ref)
		details.References.BreakRule = &ruleRef
		details.Breaks.BreakRuleText = ruleText
		details.Breaks.HasBreakRuleText = strings.TrimSpace(ruleText) != ""
	}
	return nil
}

func (s Store) enrichOutputQueueChildren(ctx context.Context, details *OutputQueueDetails) error {
	var err error
	details.Inserters, err = s.lookupOwnedObjectRefs(ctx, "OUTQ_X_INSERTER", "inserter", "INSERT_DEVICE", "inserter", details.Summary.OI, details.Summary.Version)
	if err != nil {
		return err
	}
	details.Banners, err = s.lookupOwnedObjectRefs(ctx, "OUTPUT_Q_X_BANNER", "banner_page", "BANNER_PAGE", "banner_page", details.Summary.OI, details.Summary.Version)
	if err != nil {
		return err
	}
	details.Messages, err = s.lookupOwnedObjectRefs(ctx, "OUTPUT_Q_X_MESSAGE", "message", "MESSAGE", "message", details.Summary.OI, details.Summary.Version)
	return err
}
