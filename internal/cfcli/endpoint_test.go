package cfcli

import "testing"

func TestValidateEndpoint(t *testing.T) {
	for url, ok := range map[string]bool{
		"https://api.cf.example.com": true,
		"http://127.0.0.1:8080":      true,
		"http://localhost":           true,
		"http://api.cf.example.com":  false,
		"https://user:pw@evil.com":   false,
		"ftp://api.example.com":      false,
		"api.example.com":            false,
		"https://":                   false,
	} {
		if err := ValidateEndpoint(url); (err == nil) != ok {
			t.Errorf("%q: got err=%v, want ok=%v", url, err, ok)
		}
	}
}
