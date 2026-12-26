package cmd

import (
	"testing"

	"github.com/kiwifs/kiwifs/internal/config"
	"github.com/spf13/cobra"
)

func TestApplyAuthFlagsSurvivesReload(t *testing.T) {
	cmd := &cobra.Command{}
	cmd.Flags().String("auth", "none", "")
	cmd.Flags().String("api-key", "", "")
	cmd.Flags().String("oidc-issuer", "", "")
	cmd.Flags().String("oidc-client-id", "", "")
	if err := cmd.Flags().Parse([]string{"--auth", "perspace"}); err != nil {
		t.Fatal(err)
	}

	// A config file without [auth] type, as reloaded on SIGHUP.
	reloaded := &config.Config{}
	reloaded.Auth.APIKeys = []config.APIKeyEntry{{Key: "k"}}
	applyAuthFlags(cmd, reloaded)
	if reloaded.Auth.Type != "perspace" {
		t.Fatalf("reloaded auth type = %q, want perspace from --auth", reloaded.Auth.Type)
	}

	fresh := &config.Config{}
	fresh.Auth.Type = "apikey"
	other := &cobra.Command{}
	other.Flags().String("auth", "none", "")
	other.Flags().String("api-key", "", "")
	other.Flags().String("oidc-issuer", "", "")
	other.Flags().String("oidc-client-id", "", "")
	applyAuthFlags(other, fresh)
	if fresh.Auth.Type != "apikey" {
		t.Fatalf("config auth type overridden by an unset flag: %q", fresh.Auth.Type)
	}
}
