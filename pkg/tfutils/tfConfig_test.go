package tfutils

import (
	"fmt"
	"github.com/SAP/terraform-exporter-btp/pkg/files"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/stretchr/testify/require"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSetupConfigDir(t *testing.T) {

	t.Setenv("BTP_USERNAME", "username")
	t.Setenv("BTP_PASSWORD", "password")
	t.Setenv("BTP_GLOBALACCOUNT", "ga")

	t.Chdir(t.TempDir())
	curWd, _ := os.Getwd()
	root, err := SetupConfigDir("configFolder", true, SubaccountLevel)
	require.NoError(t, err)
	require.NoError(t, root.Close())
	if _, err := os.Stat(filepath.Join(curWd, "configFolder")); os.IsNotExist(err) {
		t.Errorf("Directory should have been created")
	}

	if _, err := os.Stat(filepath.Join(curWd, "configFolder", "provider.tf")); os.IsNotExist(err) {
		t.Errorf("File should have been copied to existing directory")
	}

	_ = os.RemoveAll(filepath.Join(curWd, "configFolder"))
	cleanup()
}

func TestNormalizeGeneratedResourceAddresses(t *testing.T) {
	tempDir := t.TempDir()
	resources := `resource "btp_subaccount" "export_0" {
  description = "btp_subaccount.export_0 must stay unchanged in strings"
}

resource "btp_subaccount_service_instance" "export_2" {
  depends_on = [btp_subaccount.export_0]
}

resource "cloudfoundry_user_cf" "export_3" {}
resource "btp_directory" "custom_name" {}
resource "other_resource" "export_4" {}
`
	imports := `import {
  to = btp_subaccount.export_0
  id = "subaccount-id"
}

import {
  to = cloudfoundry_user_cf.export_3
  id = "user-id"
}
`
	if err := os.WriteFile(filepath.Join(tempDir, "resources.tf"), []byte(resources), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tempDir, "imports.tf"), []byte(imports), 0600); err != nil {
		t.Fatal(err)
	}

	if err := normalizeGeneratedResourceAddresses(openTestRoot(t, tempDir)); err != nil {
		t.Fatalf("normalizeGeneratedResourceAddresses() error = %v", err)
	}

	resourceResult, err := os.ReadFile(filepath.Join(tempDir, "resources.tf"))
	if err != nil {
		t.Fatal(err)
	}
	resourceText := string(resourceResult)
	for _, expected := range []string{
		`resource "btp_subaccount" "subaccount_0"`,
		`resource "btp_subaccount_service_instance" "subaccount_service_instance_2"`,
		`depends_on = [btp_subaccount.subaccount_0]`,
		`resource "cloudfoundry_user_cf" "user_cf_3"`,
		`resource "btp_directory" "custom_name"`,
		`resource "other_resource" "export_4"`,
		`"btp_subaccount.export_0 must stay unchanged in strings"`,
	} {
		if !strings.Contains(resourceText, expected) {
			t.Errorf("resources.tf does not contain %q:\n%s", expected, resourceText)
		}
	}

	importResult, err := os.ReadFile(filepath.Join(tempDir, "imports.tf"))
	if err != nil {
		t.Fatal(err)
	}
	importText := string(importResult)
	for _, expected := range []string{
		"to = btp_subaccount.subaccount_0",
		"to = cloudfoundry_user_cf.user_cf_3",
	} {
		if !strings.Contains(importText, expected) {
			t.Errorf("imports.tf does not contain %q:\n%s", expected, importText)
		}
	}
}

func TestNormalizeGeneratedResourceAddressesRejectsCollision(t *testing.T) {
	tempDir := t.TempDir()
	config := `resource "btp_subaccount" "export_0" {}
resource "btp_subaccount" "subaccount_0" {}
`
	configPath := filepath.Join(tempDir, "resources.tf")
	if err := os.WriteFile(configPath, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}

	err := normalizeGeneratedResourceAddresses(openTestRoot(t, tempDir))
	if err == nil || !strings.Contains(err.Error(), "target resource address already exists") {
		t.Fatalf("normalizeGeneratedResourceAddresses() error = %v, want collision error", err)
	}
}

func TestConfigureProviderBtp(t *testing.T) {
	t.Cleanup(cleanup)

	t.Setenv("BTP_USERNAME", "testuser")
	t.Setenv("BTP_PASSWORD", "testpass")
	t.Setenv("BTP_GLOBALACCOUNT", "testaccount")
	t.Setenv("BTP_CLI_SERVER_URL", "https://test.com")

	ConfigureProvider(SubaccountLevel)
	expectedFilePath := filepath.Join(providerDirectory.Root.Name(), "provider.tf")
	if _, err := os.Stat(expectedFilePath); os.IsNotExist(err) {
		t.Errorf("Expected file %s does not exist", expectedFilePath)
	}

	expectedContent := `terraform {
required_providers {
btp = {
source  = "SAP/btp"
version = "[VERSION]"
}
}
}

provider "btp" {
globalaccount = "testaccount"
cli_server_url="https://test.com"
}`

	expectedContent = strings.ReplaceAll(expectedContent, "[VERSION]", BtpProviderVersion[1:])
	content, err := os.ReadFile(expectedFilePath)
	if err != nil {
		t.Fatalf("Failed to read file %s: %v", expectedFilePath, err)
	}

	if string(content) != expectedContent {
		t.Errorf("Content of the file %s does not match expected content.\nGot:\n%s\nExpected:\n%s", expectedFilePath, string(content), expectedContent)
	}
}

func TestConfigureProviderCF(t *testing.T) {
	t.Cleanup(cleanup)

	t.Setenv("CF_USER", "testuser")
	t.Setenv("CF_PASSWORD", "testpass")
	t.Setenv("CF_API_URL", "https://test.com")

	ConfigureProvider(OrganizationLevel)
	expectedFilePath := filepath.Join(providerDirectory.Root.Name(), "provider.tf")
	if _, err := os.Stat(expectedFilePath); os.IsNotExist(err) {
		t.Errorf("Expected file %s does not exist", expectedFilePath)
	}

	expectedContent := `terraform {
required_providers {
cloudfoundry = {
source  = "cloudfoundry/cloudfoundry"
version = "1.19.0"
}
}
}

provider "cloudfoundry" {
api_url = "https://test.com"
}`

	expectedContent = strings.ReplaceAll(expectedContent, "[VERSION]", CfProviderVersion[1:])
	content, err := os.ReadFile(expectedFilePath)
	if err != nil {
		t.Fatalf("Failed to read file %s: %v", expectedFilePath, err)
	}

	if string(content) != expectedContent {
		t.Errorf("Content of the file %s does not match expected content.\nGot:\n%s\nExpected:\n%s", expectedFilePath, string(content), expectedContent)
	}
}
func TestValidateCfApiUrl(t *testing.T) {
	// Test case where CF_API_URL is set
	t.Run("CF_API_URL is set", func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("validateCfApiUrl() panicked when CF_API_URL was set")
			}
		}()
		validateCfApiUrl("https://api.example.com")
	})

}

func TestValidateCfAuthenticationData(t *testing.T) {
	// Test case where all authentication data is provided
	t.Run("All authentication data provided", func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("validateCfAuthenticationData() panicked when all authentication data was provided")
			}
		}()
		validateCfAuthenticationData("username", "password", "accessToken", "refreshToken", "clientId", "clientSecret")
	})

	// Test case where only username and password are provided
	t.Run("Only username and password provided", func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("validateCfAuthenticationData() panicked when only username and password were provided")
			}
		}()
		validateCfAuthenticationData("username", "password", "", "", "", "")
	})

	// Test case where only client ID and client secret are provided
	t.Run("Only client ID and client secret provided", func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("validateCfAuthenticationData() panicked when only client ID and client secret were provided")
			}
		}()
		validateCfAuthenticationData("", "", "", "", "clientId", "clientSecret")
	})
}
func TestValidateGlobalAccount(t *testing.T) {
	// Test case where global account is provided
	t.Run("Global account provided", func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("validateGlobalAccount() panicked when global account was provided")
			}
		}()
		validateGlobalAccount("testGlobalAccount")
	})

}
func TestValidateBtpAuthenticationData(t *testing.T) {
	// Test case where username and password are provided
	t.Run("Username and password provided", func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("validateBtpAuthenticationData() panicked when username and password were provided")
			}
		}()
		validateBtpAuthenticationData("username", "password", "", "", "", "", "")
	})

	// Test case where TLS client certificate, key, and IDP URL are provided
	t.Run("TLS client certificate, key, and IDP URL provided", func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("validateBtpAuthenticationData() panicked when TLS client certificate, key, and IDP URL were provided")
			}
		}()
		validateBtpAuthenticationData("", "", "tlsClientCertificate", "tlsClientKey", "tlsIdpURL", "", "")
	})

	t.Run("btp CLI Session reuse", func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("validateBtpAuthenticationData() panicked when TLS client certificate, key, and IDP URL were provided")
			}
		}()
		validateBtpAuthenticationData("", "", "tlsClientCertificate", "tlsClientKey", "tlsIdpURL", "", "")
	})
}
func TestAllStringsEmpty(t *testing.T) {
	// Test case where all strings are empty
	t.Run("All strings empty", func(t *testing.T) {
		result := allStringsEmpty("", " ", "   ")
		if !result {
			t.Errorf("Expected true, got false")
		}
	})

	// Test case where one string is not empty
	t.Run("One string not empty", func(t *testing.T) {
		result := allStringsEmpty("", "not empty", "   ")
		if result {
			t.Errorf("Expected false, got true")
		}
	})

	// Test case where all strings are not empty
	t.Run("All strings not empty", func(t *testing.T) {
		result := allStringsEmpty("a", "b", "c")
		if result {
			t.Errorf("Expected false, got true")
		}
	})

	// Test case where no strings are provided
	t.Run("No strings provided", func(t *testing.T) {
		result := allStringsEmpty()
		if !result {
			t.Errorf("Expected true, got false")
		}
	})
}

func TestHandleReturnWoInput(t *testing.T) {
	t.Run("Error is unexpected newline", func(t *testing.T) {
		err := fmt.Errorf("unexpected newline")
		choice := handleReturnWoInput(err)
		if choice != "N" {
			t.Errorf("Expected choice to be 'N', got '%s'", choice)
		}
	})

}

func TestGetResourcesList(t *testing.T) {
	t.Run("Resources string is 'all'", func(t *testing.T) {
		level := SubaccountLevel
		expectedResources := GetValidResourcesByLevel(level)
		resources := GetResourcesList("all", level)
		if !slices.Equal(resources, expectedResources) {
			t.Errorf("Expected resources %v, got %v", expectedResources, resources)
		}
	})

	t.Run("Resources string contains valid resources", func(t *testing.T) {
		level := SubaccountLevel
		expectedResources := []string{CmdSubaccountParameter, CmdEntitlementParameter}
		resourcesString := strings.Join(expectedResources, ",")
		resources := GetResourcesList(resourcesString, level)
		if !slices.Equal(resources, expectedResources) {
			t.Errorf("Expected resources %v, got %v", expectedResources, resources)
		}
	})
}

func TestGetValidResourcesByLevel(t *testing.T) {
	t.Run("Subaccount level", func(t *testing.T) {
		expectedResources := AllowedResourcesSubaccount
		resources := GetValidResourcesByLevel(SubaccountLevel)
		if !slices.Equal(resources, expectedResources) {
			t.Errorf("Expected resources %v, got %v", expectedResources, resources)
		}
	})

	t.Run("Directory level", func(t *testing.T) {
		expectedResources := AllowedResourcesDirectory
		resources := GetValidResourcesByLevel(DirectoryLevel)
		if !slices.Equal(resources, expectedResources) {
			t.Errorf("Expected resources %v, got %v", expectedResources, resources)
		}
	})

	t.Run("Organization level", func(t *testing.T) {
		expectedResources := AllowedResourcesOrganization
		resources := GetValidResourcesByLevel(OrganizationLevel)
		if !slices.Equal(resources, expectedResources) {
			t.Errorf("Expected resources %v, got %v", expectedResources, resources)
		}
	})

	t.Run("Invalid level", func(t *testing.T) {
		expectedResources := []string{}
		resources := GetValidResourcesByLevel("invalidLevel")
		if !slices.Equal(resources, expectedResources) {
			t.Errorf("Expected resources %v, got %v", expectedResources, resources)
		}
	})
}

func TestConfigureProviderOmitsSecrets(t *testing.T) {
	for _, level := range []string{SubaccountLevel, DirectoryLevel, OrganizationLevel, SpaceLevel} {
		t.Run(level, func(t *testing.T) {
			t.Cleanup(cleanup)
			t.Chdir(t.TempDir())
			t.Setenv("BTP_ENABLE_SSO", "")
			t.Setenv("BTP_GLOBALACCOUNT", "testaccount")
			t.Setenv("BTP_TLS_IDP_URL", "https://idp.example.com")
			t.Setenv("BTP_IDP", "test-idp")
			t.Setenv("CF_API_URL", "https://api.example.com")
			credentials := map[string]string{
				"BTP_USERNAME":               "btp-test-user",
				"BTP_PASSWORD":               "btp-test-password",
				"BTP_TLS_CLIENT_KEY":         "-----BEGIN PRIVATE KEY-----\nprivate-key-marker\n-----END PRIVATE KEY-----",
				"BTP_TLS_CLIENT_CERTIFICATE": "-----BEGIN CERTIFICATE-----\ncertificate-marker\n-----END CERTIFICATE-----",
				"CF_USER":                    "cf-test-user",
				"CF_PASSWORD":                "cf-test-password",
				"CF_CLIENT_SECRET":           "cf-test-client-secret",
				"CF_ACCESS_TOKEN":            "cf-test-access-token",
				"CF_REFRESH_TOKEN":           "cf-test-refresh-token",
			}
			for name, value := range credentials {
				t.Setenv(name, value)
			}

			ConfigureProvider(level)
			export, err := SetupConfigDir("export", false, level)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, export.Close()) })
			query, err := NewQueryDirectory(level)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, query.Cleanup()) })

			for _, directory := range []*os.Root{providerDirectory.Root, query.Root, export} {
				content, err := directory.ReadFile("provider.tf")
				require.NoError(t, err)
				if level == SubaccountLevel || level == DirectoryLevel {
					for _, attribute := range []string{"tls_client_key", "tls_client_certificate"} {
						require.Contains(t, string(content), attribute+" = var.btp_"+attribute)
						require.Contains(t, string(content), "variable \"btp_"+attribute+"\" {\n  type = string\n  sensitive = true\n  ephemeral = true\n}")
					}
				}
				for name, value := range credentials {
					if strings.Contains(string(content), value) || strings.Contains(string(content), EscapeHclString(value)) {
						t.Errorf("%s/provider.tf contains credential from %s", directory.Name(), name)
					}
				}
				info, err := directory.Stat("provider.tf")
				require.NoError(t, err)
				if info.Mode().Perm() != 0600 {
					t.Errorf("provider.tf mode = %o, want 0600", info.Mode().Perm())
				}
			}
		})
	}
}

func TestConfigureProviderCFOmitsSecrets(t *testing.T) {
	t.Cleanup(cleanup)

	t.Setenv("CF_USER", "testuser")
	t.Setenv("CF_PASSWORD", "testpass")
	t.Setenv("CF_API_URL", "https://test.com")
	t.Setenv("CF_CLIENT_SECRET", "super-secret-value")
	t.Setenv("CF_ACCESS_TOKEN", "access-token-value")
	t.Setenv("CF_REFRESH_TOKEN", "refresh-token-value")

	ConfigureProvider(OrganizationLevel)

	providerPath := filepath.Join(providerDirectory.Root.Name(), "provider.tf")
	content, err := os.ReadFile(providerPath)
	if err != nil {
		t.Fatalf("Failed to read file %s: %v", providerPath, err)
	}

	for _, secret := range []string{"super-secret-value", "access-token-value", "refresh-token-value", "cf_client_secret", "cf_access_token", "cf_refresh_token"} {
		if strings.Contains(string(content), secret) {
			t.Errorf("generated provider.tf must not contain %q, got:\n%s", secret, string(content))
		}
	}

	info, err := os.Stat(providerPath)
	if err != nil {
		t.Fatalf("Failed to stat file %s: %v", providerPath, err)
	}
	if info.Mode().Perm() != 0600 {
		t.Errorf("expected provider.tf mode 0600, got %o", info.Mode().Perm())
	}
}

func TestCleanupRemovesTempDir(t *testing.T) {
	directory, err := files.NewTempDirectory("provider-cleanup-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = directory.Cleanup() })
	providerDirectory = directory
	path := directory.Root.Name()
	cleanup()
	require.NoDirExists(t, path)
	require.Nil(t, providerDirectory)
	cleanup() // Idempotent.
}

func openTestRoot(t *testing.T, path string) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = root.Close() })
	return root
}

func TestConfigureProviderEscapesHostileValues(t *testing.T) {
	t.Cleanup(cleanup)
	t.Setenv("BTP_ENABLE_SSO", "")
	t.Setenv("BTP_USERNAME", "u")
	t.Setenv("BTP_PASSWORD", "p")
	hostile := `x"
}
provider "evil" {}
y = "${file("/etc/passwd")}`
	hostile = strings.ReplaceAll(hostile, "\n", " ") // control chars are rejected separately
	t.Setenv("BTP_GLOBALACCOUNT", hostile)
	t.Setenv("BTP_IDP", hostile)

	ConfigureProvider(SubaccountLevel)

	content, err := providerDirectory.Root.ReadFile("provider.tf")
	require.NoError(t, err)
	file, diags := hclsyntax.ParseConfig(content, "provider.tf", hcl.InitialPos)
	require.False(t, diags.HasErrors(), diags.Error())

	var providers int
	for _, block := range file.Body.(*hclsyntax.Body).Blocks {
		if block.Type != "provider" {
			continue
		}
		providers++
		require.Equal(t, []string{"btp"}, block.Labels)
		value, diags := block.Body.Attributes["globalaccount"].Expr.Value(nil)
		require.False(t, diags.HasErrors(), diags.Error())
		require.Equal(t, hostile, value.AsString())
	}
	require.Equal(t, 1, providers)
}
