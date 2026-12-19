package exstream

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

func RenderApplicationReportMarkdown(snapshot ApplicationSnapshot) []byte {
	var output bytes.Buffer
	application := snapshot.Application
	fmt.Fprintf(&output, "# Application Report: %s\n\n", markdownText(application.Name))
	output.WriteString("## Metadata\n\n")
	output.WriteString("| Field | Value |\n| --- | --- |\n")
	reportMetadataRow(&output, "OI", strconv.FormatInt(application.OI, 10))
	reportMetadataRow(&output, "Version", strconv.FormatInt(application.Version, 10))
	reportMetadataRow(&output, "Status", application.StatusLabel)
	reportMetadataRow(&output, "Mode", snapshot.Mode)
	for _, property := range snapshot.Properties {
		reportMetadataRow(&output, property.Name, property.Value)
	}

	output.WriteString("\n## Hierarchy\n\n")
	for _, node := range snapshot.Nodes {
		depth := len(node.Path) - 1
		fmt.Fprintf(&output, "%s- **%s**: %s", strings.Repeat("  ", depth), markdownText(node.Kind), markdownText(node.Name))
		if node.OI != 0 {
			fmt.Fprintf(&output, " (OI %d", node.OI)
			if node.Version != 0 {
				fmt.Fprintf(&output, ", version %d", node.Version)
			}
			output.WriteByte(')')
		}
		if node.Accounting.PayloadRows > 0 {
			fmt.Fprintf(&output, " — decoded %d, partial %d, unknown %d", node.Accounting.Decoded, node.Accounting.Partial, node.Accounting.Unknown)
		}
		output.WriteByte('\n')
	}

	output.WriteString("\n## Decoded Text by Language\n")
	languages := reportTextByLanguage(snapshot)
	if len(languages) == 0 {
		output.WriteString("\n_No validated decoded text._\n")
	}
	for _, language := range languages {
		fmt.Fprintf(&output, "\n### %s\n\n", markdownText(language.Name))
		for _, item := range language.Items {
			fmt.Fprintf(&output, "- `%s` — %s\n", markdownCode(contentLocationLabel(item.Location)), markdownText(item.Fragment.Text))
		}
	}

	renderSnapshotInventory(&output, "Variables", snapshot.Inventories.Variables)
	renderSnapshotInventory(&output, "Rules", snapshot.Inventories.Rules)
	renderSnapshotInventory(&output, "Resources", snapshot.Inventories.Resources)

	output.WriteString("\n## Decode Accounting\n\n")
	fmt.Fprintf(&output, "Payload rows: %d; decoded: %d; partial: %d; unknown: %d.\n", snapshot.Accounting.PayloadRows, snapshot.Accounting.Decoded, snapshot.Accounting.Partial, snapshot.Accounting.Unknown)
	if len(snapshot.AccountingIssues) == 0 {
		output.WriteString("\n_No partial or unknown payload slices._\n")
	} else {
		output.WriteString("\n| Location | Owner | Language | Component | Status | Reason |\n| --- | --- | --- | --- | --- | --- |\n")
		for _, issue := range snapshot.AccountingIssues {
			fmt.Fprintf(&output, "| %s | %s OI %d/version %d | %d | type %d/seq %d | %s | %s |\n",
				markdownTableText(contentLocationLabel(issue.Location)), markdownTableText(issue.OwnerTable), issue.OwnerOI, issue.OwnerVersion,
				issue.LanguageOI, issue.ComponentType, issue.ComponentSeq, markdownTableText(issue.Status), markdownTableText(issue.Reason))
		}
	}
	return output.Bytes()
}

type reportLanguageText struct {
	OI    int64
	Name  string
	Items []ContentTextItem
}

func reportTextByLanguage(snapshot ApplicationSnapshot) []reportLanguageText {
	names := map[int64]string{0: "Default"}
	for _, resource := range snapshot.Inventories.Resources {
		if resource.Kind == "language" && resource.Name != "" {
			names[resource.OI] = resource.Name
		}
	}
	groups := map[int64][]ContentTextItem{}
	var order []int64
	for _, item := range snapshot.TextItems {
		if _, ok := groups[item.LanguageOI]; !ok {
			order = append(order, item.LanguageOI)
		}
		groups[item.LanguageOI] = append(groups[item.LanguageOI], item)
	}
	result := make([]reportLanguageText, 0, len(order))
	for _, oi := range order {
		name := names[oi]
		if name == "" {
			name = fmt.Sprintf("Language OI %d", oi)
		}
		result = append(result, reportLanguageText{OI: oi, Name: name, Items: groups[oi]})
	}
	return result
}

func renderSnapshotInventory(output *bytes.Buffer, title string, items []SnapshotInventoryItem) {
	fmt.Fprintf(output, "\n## %s\n", title)
	if len(items) == 0 {
		output.WriteString("\n_None._\n")
		return
	}
	output.WriteString("\n| Kind | Name | OI | Version | Status |\n| --- | --- | ---: | ---: | --- |\n")
	for _, item := range items {
		fmt.Fprintf(output, "| %s | %s | %d | %d | %s |\n", markdownTableText(item.Kind), markdownTableText(item.Name), item.OI, item.Version, markdownTableText(item.Status))
	}
}

func reportMetadataRow(output *bytes.Buffer, name, value string) {
	if value == "" {
		return
	}
	fmt.Fprintf(output, "| %s | %s |\n", markdownTableText(name), markdownTableText(value))
}

func contentLocationLabel(location ContentTextLocation) string {
	var parts []string
	appendLocation := func(kind string, item *ContentObjectLocation) {
		if item != nil {
			parts = append(parts, kind+":"+item.Name)
		}
	}
	appendLocation("application", &location.Application)
	appendLocation("document", location.Document)
	appendLocation("page", location.Page)
	for _, section := range location.Sections {
		value := section
		appendLocation("section", &value)
	}
	appendLocation("paragraph", location.Paragraph)
	appendLocation("message", location.Message)
	for _, library := range location.Libraries {
		value := library
		appendLocation("library", &value)
	}
	return strings.Join(parts, " / ")
}

func markdownText(value string) string {
	value = strings.ReplaceAll(value, "\r\n", " ")
	value = strings.ReplaceAll(value, "\n", " ")
	return value
}

func markdownTableText(value string) string {
	return strings.ReplaceAll(markdownText(value), "|", "\\|")
}

func markdownCode(value string) string {
	return strings.ReplaceAll(markdownText(value), "`", "'")
}
