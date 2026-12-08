package btpcli

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"sync"
	"testing"
)

var (
	clientMu     sync.Mutex
	cachedClient *ClientFacade
)

// GetLoggedInClient returns one logged-in client per process, so a run opens a
// single BTP CLI server session instead of one per call. Failed logins are not cached.
func GetLoggedInClient() (*ClientFacade, error) {
	clientMu.Lock()
	defer clientMu.Unlock()

	if cachedClient != nil {
		return cachedClient, nil
	}

	client, err := newLoggedInClient()
	if err != nil {
		return nil, err
	}

	cachedClient = client
	return client, nil
}

// LogoutLoggedInClient ends the server session of the cached client, if any.
// Call once when the process is done; it is a no-op for borrowed btp CLI sessions.
func LogoutLoggedInClient(ctx context.Context) error {
	clientMu.Lock()
	defer clientMu.Unlock()

	if cachedClient == nil {
		return nil
	}

	err := cachedClient.Logout(ctx)
	cachedClient = nil
	return err
}

func newLoggedInClient() (*ClientFacade, error) {
	ctx := context.Background()

	username := os.Getenv("BTP_USERNAME")
	password := os.Getenv("BTP_PASSWORD")
	cliServerUrl := os.Getenv("BTP_CLI_SERVER_URL")
	globalAccount := os.Getenv("BTP_GLOBALACCOUNT")
	idp := os.Getenv("BTP_IDP")
	tlsClientCertificate := os.Getenv("BTP_TLS_CLIENT_CERTIFICATE")
	tlsClientKey := os.Getenv("BTP_TLS_CLIENT_KEY")
	tlsIdpURL := os.Getenv("BTP_TLS_IDP_URL")
	useBtpCLiSession := os.Getenv("USE_BTPCLI_SESSION")
	btpCliCustomConfigPath := os.Getenv("BTPCLI_CONFIG_PATH")

	if cliServerUrl == "" {
		cliServerUrl = DefaultServerURL
	}

	if err := requireHTTPS(cliServerUrl); err != nil {
		return nil, fmt.Errorf("invalid BTP CLI server URL: %w", err)
	}

	u, err := url.Parse(cliServerUrl)
	if err != nil {
		return nil, fmt.Errorf("invalid BTP CLI server URL %q: %w", cliServerUrl, err)
	}

	client := NewClientFacade(NewV2ClientWithHttpClient(http.DefaultClient, u))

	client.UserAgent = "terraform_exporter_btp"

	if username != "" && password != "" {

		if _, err := client.Login(ctx, NewLoginRequestWithCustomIDP(idp, globalAccount, username, password)); err != nil {
			return nil, fmt.Errorf("error logging in: %w", err)
		}
	}

	if tlsClientCertificate != "" && tlsClientKey != "" && tlsIdpURL != "" {

		if err := requireHTTPS(tlsIdpURL); err != nil {
			return nil, fmt.Errorf("invalid BTP TLS IDP URL: %w", err)
		}

		passcodeLoginReq := &PasscodeLoginRequest{
			GlobalAccountSubdomain: globalAccount,
			IdentityProvider:       idp,
			IdentityProviderURL:    tlsIdpURL,
			Username:               username,
			PEMEncodedPrivateKey:   tlsClientKey,
			PEMEncodedCertificate:  tlsClientCertificate,
		}

		if _, err := client.PasscodeLogin(ctx, passcodeLoginReq); err != nil {
			return nil, fmt.Errorf("error logging in: %w", err)
		}
	}

	if useBtpCLiSession == "true" {
		if _, err := client.BtpCliSessionLogin(ctx, NewBtpCliSessionLoginRequest(globalAccount, btpCliCustomConfigPath, idp)); err != nil {
			return nil, fmt.Errorf("error logging in: %w", err)
		}
	}

	return client, nil
}

func GetGlobalAccountId(client *ClientFacade) (string, error) {

	cliRes, _, err := client.Accounts.GlobalAccount.Get(context.Background())

	if err != nil {
		return "", fmt.Errorf("error getting global account id: %w", err)
	}

	return cliRes.Guid, nil
}

func GetServiceDataByPlanId(client *ClientFacade, subaccountId string, planId string) (planName string, serviceName string, err error) {
	if client == nil {
		return "", "", fmt.Errorf("BTP CLI client is unavailable")
	}
	if subaccountId == "" || planId == "" {
		return "", "", fmt.Errorf("subaccount and service plan IDs are required")
	}

	cliRes, _, err := client.Services.Plan.GetById(context.Background(), subaccountId, planId)

	if err != nil {
		return "", "", fmt.Errorf("error getting service plan name: %w", err)
	}

	if cliRes.Name == "" || cliRes.ServiceOfferingId == "" {
		return "", "", fmt.Errorf("service plan response is missing its name or offering ID")
	}

	cliRes2, _, err := client.Services.Offering.GetById(context.Background(), subaccountId, cliRes.ServiceOfferingId)

	if err != nil {
		return "", "", fmt.Errorf("error getting service offering name: %w", err)
	}

	if cliRes2.Name == "" {
		return "", "", fmt.Errorf("service offering response is missing its name")
	}
	return cliRes.Name, cliRes2.Name, nil
}

func GetDefaultRoleCollectionsBySubaccount(subaccountId string, client *ClientFacade) (defaultRoleCollectionNames []string, err error) {
	var roleCollections []string

	cliRes, _, err := client.Security.RoleCollection.ListBySubaccount(context.Background(), subaccountId)

	if err != nil {
		return roleCollections, fmt.Errorf("error listing role collections for subaccount: %w", err)
	}

	for _, roleCollection := range cliRes {
		// The role collections that are marked as IsReadOnly as they are predefined and need not be exported
		if roleCollection.IsReadOnly {
			roleCollections = append(roleCollections, roleCollection.Name)
		}
	}
	return roleCollections, nil
}

func GetDefaultRoleCollectionsByDirectory(directoryId string, client *ClientFacade) (defaultRoleCollectionNames []string, err error) {
	var roleCollections []string

	cliRes, _, err := client.Security.RoleCollection.ListByDirectory(context.Background(), directoryId)

	if err != nil {
		return roleCollections, fmt.Errorf("error listing role collections for directory: %w", err)
	}

	for _, roleCollection := range cliRes {
		// The role collections that are marked as IsReadOnly as they are predefined and need not be exported
		if roleCollection.IsReadOnly {
			roleCollections = append(roleCollections, roleCollection.Name)
		}
	}
	return roleCollections, nil
}

func GetDefaultRolesBySubaccount(subaccountId string, client *ClientFacade) (defaults []string, err error) {
	// Role names that are provisioned by default but cannot be identified via standard configuration
	var defaultRoleNameSubaccount = []string{
		"Application_Frontend_Developer",
	}

	var roles []string

	cliRes, _, err := client.Security.Role.ListBySubaccount(context.Background(), subaccountId)

	if err != nil {
		return roles, fmt.Errorf("error listing role collections for directory: %w", err)
	}

	for _, role := range cliRes {
		// The roles that are marked as IsReadOnly and contain an empty attribute list are predefined and need not be exported
		if role.IsReadOnly && len(role.AttributeList) == 0 || role.IsReadOnly && slices.Contains(defaultRoleNameSubaccount, role.Name) {
			roles = append(roles, role.Name)
		}
	}
	return roles, nil
}

func GetDefaultRolesByDirectory(directoryId string, client *ClientFacade) (defaultRoles []string, err error) {
	var roles []string

	cliRes, _, err := client.Security.Role.ListByDirectory(context.Background(), directoryId)

	if err != nil {
		return roles, fmt.Errorf("error listing role collections for directory: %w", err)
	}

	for _, role := range cliRes {
		// The roles that are marked as IsReadOnly and contain an empty attribute list are predefined and need not be exported
		if role.IsReadOnly && len(role.AttributeList) == 0 {
			roles = append(roles, role.Name)
		}
	}
	return roles, nil
}

func GetAppNamesBySubaccountAndApp(subaccountId string, appName string, client *ClientFacade) (technicalAppName string, commercialAppName string, err error) {
	if testing.Testing() {
		return appName, appName, nil
	}

	appList, _, err := client.Accounts.Subscription.List(context.Background(), subaccountId)

	if err != nil {
		return "", "", fmt.Errorf("error getting app names: %w", err)
	}

	for _, app := range appList {
		if app.AppName == appName || app.CommercialAppName == appName {
			technicalAppName = app.AppName
			commercialAppName = app.CommercialAppName
			return technicalAppName, commercialAppName, nil
		}
	}

	return appName, appName, nil
}
