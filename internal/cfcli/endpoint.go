package cfcli

import (
	"fmt"
	"net"
	"net/url"
)

// ValidateEndpoint ensures the Cloud Foundry API endpoint is an absolute https
// URL with a host and no embedded credentials, so credentials and tokens are
// never sent in plaintext. Plain http is accepted only for loopback hosts.
func ValidateEndpoint(endpoint string) error {
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" {
		return fmt.Errorf("CF_API_URL is not a valid absolute URL")
	}
	if u.User != nil {
		return fmt.Errorf("CF_API_URL must not contain embedded credentials")
	}
	if u.Scheme == "https" {
		return nil
	}
	if ip := net.ParseIP(u.Hostname()); u.Scheme == "http" && (u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())) {
		return nil
	}
	return fmt.Errorf("CF_API_URL must use https")
}
