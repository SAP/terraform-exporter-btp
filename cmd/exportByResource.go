package cmd

import (
	"fmt"
	"log"
	"strings"

	"github.com/SAP/terraform-exporter-btp/pkg/output"
	"github.com/SAP/terraform-exporter-btp/pkg/resume"
	tfcleantypes "github.com/SAP/terraform-exporter-btp/pkg/tfcleanup/generic_tools"
	tfcleanorchestrator "github.com/SAP/terraform-exporter-btp/pkg/tfcleanup/orchestrator"
	"github.com/SAP/terraform-exporter-btp/pkg/tfutils"

	"github.com/spf13/cobra"
)

// exportByResourceCmd represents the exportAll command
var exportByResourceCmd = &cobra.Command{
	Use:               "export",
	Short:             "Export resources from SAP BTP",
	DisableAutoGenTag: true,
	Run: func(cmd *cobra.Command, args []string) {
		subaccount, _ := cmd.Flags().GetString("subaccount")
		directory, _ := cmd.Flags().GetString("directory")
		organization, _ := cmd.Flags().GetString("org")
		target, err := tfutils.ResolveExecutionTarget(subaccount, directory, organization)
		if err != nil {
			log.Fatalln(err)
		}
		subaccount, directory, organization = target.SubaccountID, target.DirectoryID, target.OrgID
		configDir, _ := cmd.Flags().GetString("config-dir")
		importsOnly, _ := cmd.Flags().GetBool("imports-only")
		resources, _ := cmd.Flags().GetString("resources")

		backendPath, _ := cmd.Flags().GetString("backend-path")
		backendType, _ := cmd.Flags().GetString("backend-type")
		backendConfigOptions, _ := cmd.Flags().GetStringSlice("backend-config")
		backendConfig := tfutils.BackendConfig{
			PathToBackendConfig: backendPath,
			BackendType:         backendType,
			BackendConfig:       backendConfigOptions,
		}

		space := ""

		resultStore := make(map[string]int)

		level, iD := tfutils.GetExecutionLevelAndId(subaccount, directory, organization, space)

		if !isValidUuid(iD) {
			log.Fatalln(getUuidError(level, iD))
		}

		if configDir == configDirDefault {
			configDirParts := strings.Split(configDir, "_")
			configDir = configDirParts[0] + "_" + configDirParts[1] + "_" + iD
		}

		output.PrintExportStartMessage()
		exportDir, err := tfutils.SetupConfigDir(configDir, true, level)
		if err != nil {
			tfutils.CleanupProviderConfig()
			log.Fatal(err)
		}
		defer func() { _ = exportDir.Close() }()
		if err := tfutils.WriteExecutionTargetTFVars(exportDir, target); err != nil {
			tfutils.CleanupProviderConfig()
			log.Fatalf("error writing %s: %v", "terraform.tfvars", err)
		}

		resourcesList := tfutils.GetResourcesList(resources, level)

		exportLog, _ := resume.GetExistingExportLog(exportDir)

		var fullExportLog resume.Log
		if len(exportLog) > 0 {
			resourcesList = tfutils.FilterResourcesListByLog(resourcesList, exportLog)
			fullExportLog, _ = resume.GetExistingExportLogComplete(exportDir)
		}

		for _, resourceToImport := range resourcesList {
			resourceType, count := generateConfigForResource(resourceToImport, nil, subaccount, directory, organization, space, exportDir, tfConfigFileName, importsOnly)
			resultStore[resourceType] = count
			_ = resume.WriteExportLog(exportDir, resourceToImport, resourceType, count)
		}

		levelIds := tfcleantypes.LevelIds{
			SubaccountId: subaccount,
			DirectoryId:  directory,
			CfOrgId:      organization,
		}

		tfcleanorchestrator.CleanUpGeneratedCode(exportDir, level, levelIds, &resultStore, backendConfig, importsOnly)
		tfutils.FinalizeTfConfig(exportDir, target, importsOnly)
		if !importsOnly {
			generateNextStepsDocument(exportDir, configDir, subaccount, directory, organization, space)
		}
		tfutils.CleanupProviderConfig()
		_ = resume.RemoveExportLog(exportDir)
		resultStoreNew := resume.MergeSummaryTable(resultStore, fullExportLog)
		output.RenderSummaryTable(resultStoreNew)
		output.PrintExportSuccessMessage(configDir)
	},
}

func init() {
	templateOptionsHelp := generateCmdHelpOptions{
		Description:     getExportByResourceCmdDescription,
		DescriptionNote: getExportCmdDescriptionNote,
		Examples:        getExportByResourceCmdExamples,
	}

	templateOptionsUsage := generateCmdHelpOptions{
		Description:     getEmtptySection,
		DescriptionNote: getEmtptySection,
		Examples:        getExportByResourceCmdExamples,
		Debugging:       getEmtptySection,
		Footer:          getEmtptySection,
	}

	var resources string
	var configDir string
	var subaccount string
	var directory string
	var organization string
	var backendPath string
	var backendType string

	exportByResourceCmd.Flags().StringVarP(&subaccount, "subaccount", "s", "", "ID of the subaccount")
	exportByResourceCmd.Flags().StringVarP(&directory, "directory", "d", "", "ID of the directory")
	exportByResourceCmd.Flags().StringVarP(&organization, "org", "o", "", "ID of the Cloud Foundry org")
	exportByResourceCmd.MarkFlagsMutuallyExclusive("subaccount", "directory", "org")

	exportByResourceCmd.Flags().Bool("imports-only", false, "Keep imports and provider configuration without resource configuration or NextSteps.md")
	exportByResourceCmd.Flags().StringVarP(&configDir, "config-dir", "c", configDirDefault, "Relative subdirectory of the working directory for the Terraform code")
	exportByResourceCmd.Flags().StringVarP(&resources, "resources", "r", "all", "Comma-separated list of resources to be included")

	exportByResourceCmd.Flags().StringVarP(&backendPath, "backend-path", "b", "", "Path to the Terraform backend configuration file")
	exportByResourceCmd.Flags().StringVar(&backendType, "backend-type", "", "Type of the Terraform backend")
	exportByResourceCmd.Flags().StringSlice("backend-config", []string{}, "Backend configuration")
	exportByResourceCmd.MarkFlagsMutuallyExclusive("backend-path", "backend-type")
	exportByResourceCmd.MarkFlagsRequiredTogether("backend-type", "backend-config")

	rootCmd.AddCommand(exportByResourceCmd)

	exportByResourceCmd.SetHelpTemplate(generateCmdHelp(exportByResourceCmd, templateOptionsHelp))
	exportByResourceCmd.SetUsageTemplate(generateCmdHelp(exportByResourceCmd, templateOptionsUsage))
}

func getExportByResourceCmdDescription(c *cobra.Command) string {

	var resources string
	for i, resource := range tfutils.AllowedResourcesSubaccount {
		if i == 0 {
			resources = resource
		} else {
			resources = resources + ", " + resource
		}
	}

	var resourcesDir string
	for i, resource := range tfutils.AllowedResourcesDirectory {
		if i == 0 {
			resourcesDir = resource
		} else {
			resourcesDir = resourcesDir + ", " + resource
		}
	}

	var resourcesEnv string
	for i, resource := range tfutils.AllowedResourcesOrganization {
		if i == 0 {
			resourcesEnv = resource
		} else {
			resourcesEnv = resourcesEnv + ", " + resource
		}
	}

	mainText := `Use this command to export resources from SAP BTP per account level (subaccount, directory, or Cloud Foundry org). The command will create a folder with the Terraform configuration files and import blocks for the following resources in your specified account level:`
	return generateCmdHelpDescription(mainText,
		[]string{
			formatHelpNote(
				fmt.Sprint("For directories: " + resourcesDir),
			),
			formatHelpNote(
				fmt.Sprint("For subaccounts: " + resources),
			),
			formatHelpNote(
				"For Cloud Foundry orgs: " + resourcesEnv,
			),
		})
}

func getExportCmdDescriptionNote(c *cobra.Command) string {
	point1 := formatHelpNote("We recommend to run this command only if you’re familiar with the Terraform resources in your SAP BTP accounts. For a safer approach, use 'btptf export-by-json'.")
	point2 := formatHelpNote("Specify one of --subaccount, --directory, or --org, or define exactly one of subaccount_id, directory_id, or org_id in terraform.tfvars in the current directory.")
	point3 := formatHelpNote("If you already have a remote state backend for SAP BTP resources which you want to use, specify the remote backend by providing the `--backend-path` or `--backend-type` and `--backend-config`.")

	content := fmt.Sprintf("%s\n%s\n%s", point1, point2, point3)

	return getSectionWithHeader("Note", content)
}

func getExportByResourceCmdExamples(c *cobra.Command) string {

	return generateCmdHelpCustomExamplesBlock(map[string]string{
		"Export only imports and provider configuration": fmt.Sprintf("%s %s %s",
			output.ColorStringCyan("btptf export --subaccount"),
			output.ColorStringYellow("<subaccount ID>"),
			output.ColorStringCyan("--imports-only"),
		),
		"Export a directory that manages entitlements, but no users": fmt.Sprintf("%s %s %s %s",
			output.ColorStringCyan("btptf export --directory"),
			output.ColorStringYellow("<directory ID>"),
			output.ColorStringCyan("--resources"),
			output.ColorStringYellow("'directory,entitlements'"),
		),
		"Export a directory that doesn't manage entitlements or users": fmt.Sprintf("%s %s %s %s",
			output.ColorStringCyan("btptf export --directory"),
			output.ColorStringYellow("<directory ID>"),
			output.ColorStringCyan("--resources"),
			output.ColorStringYellow("'directory'"),
		),
		"Export a directory that manages entitlements and users": fmt.Sprintf("%s %s",
			output.ColorStringCyan("btptf export --directory"),
			output.ColorStringYellow("<directory ID>"),
		),
		"Export the entitlements of a subaccount": fmt.Sprintf("%s %s %s %s",
			output.ColorStringCyan("btptf export --subaccount"),
			output.ColorStringYellow("<subaccount ID>"),
			output.ColorStringCyan("--resources"),
			output.ColorStringYellow("'entitlements'"),
		),
		"Export the subscriptions of a subaccount": fmt.Sprintf("%s %s %s %s",
			output.ColorStringCyan("btptf export --subaccount"),
			output.ColorStringYellow("<subaccount ID>"),
			output.ColorStringCyan("--resources"),
			output.ColorStringYellow("'subscriptions'"),
		),
		"Export the roles and role collections of a subaccount": fmt.Sprintf("%s %s %s %s",
			output.ColorStringCyan("btptf export --subaccount"),
			output.ColorStringYellow("<subaccount ID>"),
			output.ColorStringCyan("--resources"),
			output.ColorStringYellow("'roles,role-collections'"),
		),
		"Export a subaccount with a backend configuration file": fmt.Sprintf("%s %s %s %s",
			output.ColorStringCyan("btptf export --subaccount"),
			output.ColorStringYellow("<subaccount ID>"),
			output.ColorStringCyan("--backend-path"),
			output.ColorStringYellow("backend.tf"),
		),
		"Export a subaccount with parameters for the backend configuration": fmt.Sprintf("%s %s %s %s %s %s %s %s",
			output.ColorStringCyan("btptf export --subaccount"),
			output.ColorStringYellow("<subaccount ID>"),
			output.ColorStringCyan("--backend-type"),
			output.ColorStringYellow("azurerm"),
			output.ColorStringCyan("--backend-config"),
			output.ColorStringYellow("'resource_group_name=rg-terraform-state'"),
			output.ColorStringCyan("--backend-config"),
			output.ColorStringYellow("'storage_account_name=terraformstatestorage'"),
		),
		"Export the spaces of a Cloud Foundry org": fmt.Sprintf("%s %s %s %s",
			output.ColorStringCyan("btptf export --org"),
			output.ColorStringYellow("<CF org ID>"),
			output.ColorStringCyan("--resources"),
			output.ColorStringYellow("'spaces'"),
		),
		"Export the users of a Cloud Foundry org": fmt.Sprintf("%s %s %s %s",
			output.ColorStringCyan("btptf export --org"),
			output.ColorStringYellow("<CF org ID>"),
			output.ColorStringCyan("--resources"),
			output.ColorStringYellow("'users'"),
		),
	})
}
