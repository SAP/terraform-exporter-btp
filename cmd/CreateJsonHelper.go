package cmd

import (
	"encoding/json"
	"fmt"
	"log"

	files "github.com/SAP/terraform-exporter-btp/pkg/files"
	output "github.com/SAP/terraform-exporter-btp/pkg/output"
	tfutils "github.com/SAP/terraform-exporter-btp/pkg/tfutils"
)

func createJson(subaccount string, directory string, organization string, fileName string, resources []string) {
	if len(resources) == 0 {
		fmt.Print("\r\n")
		log.Fatal("please provide the btp resources you want to get using --resources flag or provide 'all' to get all resources")
	}

	level, _ := tfutils.GetExecutionLevelAndId(subaccount, directory, organization, "")

	tfutils.ConfigureProvider(level)

	spinner := output.StartSpinner("collecting resources")

	result, err := tfutils.ReadListResources(subaccount, directory, organization, resources)
	if err != nil {
		tfutils.CleanupProviderConfig()
		fmt.Print("\r\n")
		log.Fatalf("error querying resources: %v", err)
	}

	jsonBytes, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		tfutils.CleanupProviderConfig()
		fmt.Print("\r\n")
		log.Fatalf("error processing query results: %s", err)
	}

	err = files.CreateFileWithContent(fileName, string(jsonBytes))
	if err != nil {
		tfutils.CleanupProviderConfig()
		fmt.Print("\r\n")
		log.Fatalf("create file %s failed: %v", fileName, err)
	}

	tfutils.CleanupProviderConfig()

	output.StopSpinner(spinner)
}
