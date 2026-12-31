package kor

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/olekukonko/tablewriter"
	"github.com/olekukonko/tablewriter/tw"
	"sigs.k8s.io/yaml"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/utils"
)

type ResourceInfo struct {
	Name   string `json:"name"`
	Reason string `json:"reason,omitempty"`
}

func newTableWriter(w io.Writer) *tablewriter.Table {
	return tablewriter.NewTable(
		w,
		tablewriter.WithSymbols(tw.NewSymbols(tw.StyleASCII)),
		tablewriter.WithColumnMax(60),
	)
}

func setTableHeader(table *tablewriter.Table, header []string) {
	headerArgs := make([]any, len(header))
	for i, column := range header {
		headerArgs[i] = column
	}
	table.Header(headerArgs...)
}

func getTableRow(index int, columns ...string) []string {
	row := make([]string, 0, len(columns)+1)
	row = append(row, fmt.Sprintf("%d", index+1))
	row = append(row, columns...)
	return row
}

func unusedResourceFormatter(outputFormat string, outputBuffer bytes.Buffer, opts common.Opts, jsonResponse []byte) (string, error) {
	switch outputFormat {
	case "table":
		if opts.WebhookURL == "" && (opts.Channel == "" || opts.Token == "") {
			return outputBuffer.String(), nil
		}
		slackOutput := outputBuffer.String()
		if opts.ClusterName != "" {
			slackOutput = fmt.Sprintf("Cluster: %s\n\n%s", opts.ClusterName, slackOutput)
		}
		if err := utils.SendToSlack(utils.SlackMessage{}, opts, slackOutput); err != nil {
			return "", fmt.Errorf("failed to send message to slack: %w", err)
		}
		return outputBuffer.String(), nil
	case "json", "yaml":
		var resources map[string]map[string][]ResourceInfo
		if err := json.Unmarshal(jsonResponse, &resources); err != nil {
			return "", err
		}

		if !opts.ShowReason {
			// Create a map of namespaces with their corresponding maps of resource types and lists of resource names
			namespaces := make(map[string]map[string][]string)
			for namespace, resourceMap := range resources {
				for resourceType, infoSlice := range resourceMap {
					for _, info := range infoSlice {
						if _, ok := namespaces[namespace]; !ok {
							namespaces[namespace] = make(map[string][]string)
						}
						namespaces[namespace][resourceType] = append(namespaces[namespace][resourceType], info.Name)
					}
				}
			}
			// Marshal the map to JSON format
			modifiedJSONResponse, err := json.MarshalIndent(namespaces, "", "  ")
			if err != nil {
				return "", err
			}
			if outputFormat == "yaml" {
				modifiedJSONResponse, err = yaml.JSONToYAML(modifiedJSONResponse)
				if err != nil {
					return "", err
				}
			}
			return string(modifiedJSONResponse), nil
		}

		modifiedJSONResponse, err := json.MarshalIndent(resources, "", "  ")
		if err != nil {
			return "", err
		}
		if outputFormat == "yaml" {
			modifiedJSONResponse, err = yaml.JSONToYAML(modifiedJSONResponse)
			if err != nil {
				return "", err
			}
		}
		return string(modifiedJSONResponse), nil
	default:
		return "", fmt.Errorf("unsupported output format: %s", outputFormat)
	}
}

func FormatOutput(resources map[string]map[string][]ResourceInfo, opts common.Opts) bytes.Buffer {
	var output bytes.Buffer
	switch opts.GroupBy {
	case "namespace":
		for namespace, diffs := range resources {
			output.WriteString(formatOutputForNamespace(namespace, diffs, opts))
		}
	case "resource":
		for resource, diffs := range resources {
			output.WriteString(formatOutputForResource(resource, diffs, opts))
		}
	}
	return output
}

func formatOutputForNamespace(namespace string, resources map[string][]ResourceInfo, opts common.Opts) string {
	var buf strings.Builder
	table := newTableWriter(&buf)
	setTableHeader(table, getTableHeader(opts.GroupBy, opts.ShowReason))
	allEmpty := true
	var index int
	for resourceType, diff := range resources {
		for _, info := range diff {
			row := getTableRow(index, resourceType, info.Name)
			if opts.ShowReason && info.Reason != "" {
				row = append(row, info.Reason)
			}
			_ = table.Append(row)
			allEmpty = false
			index++
		}
	}
	if allEmpty {
		if opts.Verbose {
			return fmt.Sprintf("No unused resources found in the namespace: %q\n", namespace)
		}
		return ""
	}

	_ = table.Render()
	return fmt.Sprintf("Unused resources in namespace: %q\n%s\n", namespace, buf.String())
}

// pluralResourceType returns the plural of a type name used in the results, for
// people to read: "ConfigMaps" for "ConfigMap" and "PVCs" for "Pvc".
func pluralResourceType(resourceType string) string {
	switch resourceType {
	case "Crd", "Hpa", "Pdb", "Pv", "Pvc":
		return strings.ToUpper(resourceType) + "s"
	}
	if stem, found := strings.CutSuffix(resourceType, "y"); found {
		return stem + "ies"
	}
	if strings.HasSuffix(resourceType, "s") {
		return resourceType + "es"
	}
	return resourceType + "s"
}

func formatOutputForResource(resource string, resources map[string][]ResourceInfo, opts common.Opts) string {
	if len(resources) == 0 {
		if opts.Verbose {
			return fmt.Sprintf("No unused %s found\n", pluralResourceType(resource))
		}
		return ""
	}
	var buf bytes.Buffer
	table := newTableWriter(&buf)
	setTableHeader(table, getTableHeader(opts.GroupBy, opts.ShowReason))
	var index int
	for ns, infos := range resources {
		for _, info := range infos {
			row := getTableRow(index, ns, info.Name)
			if opts.ShowReason && info.Reason != "" {
				row = append(row, info.Reason)
			}
			_ = table.Append(row)
			index++
		}
	}
	_ = table.Render()
	return fmt.Sprintf("Unused %s:\n%s\n", pluralResourceType(resource), buf.String())
}

func appendResources(resources map[string]map[string][]ResourceInfo, resourceType, namespace string, diff []ResourceInfo) {
	for _, d := range diff {
		if _, ok := resources[resourceType]; !ok {
			resources[resourceType] = make(map[string][]ResourceInfo)
		}
		resources[resourceType][namespace] = append(resources[resourceType][namespace], d)
	}
}

func getTableHeader(groupBy string, showReason bool) []string {
	switch groupBy {
	case "namespace":
		if showReason {
			return []string{
				"#",
				"RESOURCE TYPE",
				"RESOURCE NAME",
				"REASON",
			}
		}
		return []string{
			"#",
			"RESOURCE TYPE",
			"RESOURCE NAME",
		}
	case "resource":
		if showReason {
			return []string{
				"#",
				"NAMESPACE",
				"RESOURCE NAME",
				"REASON",
			}
		}
		return []string{
			"#",
			"NAMESPACE",
			"RESOURCE NAME",
		}
	default:
		return nil
	}
}

func getTableRowResourceInfo(index int, resourceType string, resource ResourceInfo, ShowReason bool) []string {
	row := []string{
		fmt.Sprintf("%d", index+1),
		resourceType,
		resource.Name,
	}
	if ShowReason && resource.Reason != "" {
		row = append(row, resource.Reason)
	}
	return row
}

func FormatOutputAll(namespace string, allDiffs []ResourceDiff, opts common.Opts) string {
	var buf strings.Builder
	table := newTableWriter(&buf)
	setTableHeader(table, getTableHeader(opts.GroupBy, opts.ShowReason))
	allEmpty := true
	var index int
	for _, data := range allDiffs {
		for _, info := range data.diff {
			row := getTableRowResourceInfo(index, data.resourceType, info, opts.ShowReason)
			_ = table.Append(row)
			allEmpty = false
			index++
		}
	}
	if allEmpty {
		if opts.Verbose {
			return fmt.Sprintf("No unused resources found in the namespace: %q\n", namespace)
		}
		return ""
	}

	_ = table.Render()
	return fmt.Sprintf("Unused resources in namespace: %q\n%s\n", namespace, buf.String())
}
