package tfutils

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestTerraformEnvironment(t *testing.T) {
	for _, value := range []string{"", "test-PEM\nwith=newline-and-equals"} {
		t.Run(value, func(t *testing.T) {
			for _, name := range []string{"BTP_TLS_CLIENT_CERTIFICATE", "BTP_TLS_CLIENT_KEY"} {
				t.Setenv(name, value)
				t.Setenv("TF_VAR_"+strings.ToLower(name), "existing-value")
			}
			t.Setenv("BTP_PASSWORD", "btp-password")
			t.Setenv("CF_ACCESS_TOKEN", "cf-access-token")
			t.Setenv("BTP_APPEND_USER_AGENT", "terraform_exporter_btp")

			cmd := exec.Command("terraform")
			cmd.Env = terraformEnvironment()
			env := make(map[string]string)
			for _, entry := range cmd.Environ() {
				name, value, _ := strings.Cut(entry, "=")
				env[name] = value
			}
			for _, name := range []string{"BTP_TLS_CLIENT_CERTIFICATE", "BTP_TLS_CLIENT_KEY"} {
				variable := "TF_VAR_" + strings.ToLower(name)
				want := value
				if want == "" {
					want = "existing-value"
				}
				if env[variable] != want {
					t.Errorf("child %s = %q, want %q", variable, env[variable], want)
				}
				if got := os.Getenv(variable); got != "existing-value" {
					t.Errorf("parent %s = %q, want unchanged value", variable, got)
				}
			}
			for _, name := range []string{"BTP_PASSWORD", "CF_ACCESS_TOKEN", "BTP_APPEND_USER_AGENT"} {
				if env[name] != os.Getenv(name) {
					t.Errorf("child environment did not preserve %s", name)
				}
			}
		})
	}
}
