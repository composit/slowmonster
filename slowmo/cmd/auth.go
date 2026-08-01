package cmd

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

func newAuthCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auth",
		Short: "Manage CLI authentication state",
	}

	cmd.AddCommand(
		newAuthStatusCmd(),
		newAuthListCmd(),
		newAuthRevokeCmd(),
	)

	return cmd
}

func newAuthStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show the currently authenticated user and token",
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			resp, err := app.Client.Whoami(cmd.Context())
			if err != nil {
				return fmt.Errorf("whoami: %w", err)
			}

			app.UI.Displayf("Logged in as: %s\n", resp.GetUsername())

			if name := resp.GetCurrentTokenName(); name != "" {
				app.UI.Displayf("Current token: %s (id=%s)\n", name, resp.GetCurrentTokenId())
				app.UI.Displayf("  created:   %s\n", time.Unix(0, resp.GetCurrentTokenCreatedAt()))
				app.UI.Displayf("  last used: %s\n", time.Unix(0, resp.GetCurrentTokenLastUsedAt()))
			} else {
				app.UI.Displayln("Current token: (none — authenticated via web JWT)")
			}

			return nil
		},
	}
}

func newAuthListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List all CLI tokens issued to your account",
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := appFromCmd(cmd)

			resp, err := app.Client.ListTokens(cmd.Context())
			if err != nil {
				return fmt.Errorf("list tokens: %w", err)
			}

			tokens := resp.GetTokens()
			if len(tokens) == 0 {
				app.UI.Displayln("No CLI tokens.")

				return nil
			}

			for _, t := range tokens {
				marker := "  "
				if t.GetIsCurrent() {
					marker = "* "
				}

				state := "active"
				if t.GetRevoked() {
					state = "revoked"
				}

				app.UI.Displayf(
					"%s%s\t%s\tlast_used=%s\tcreated=%s\t[%s]\n",
					marker,
					t.GetId(),
					t.GetName(),
					time.Unix(0, t.GetLastUsedAt()).Format(time.RFC3339),
					time.Unix(0, t.GetCreatedAt()).Format(time.RFC3339),
					state,
				)
			}

			return nil
		},
	}
}

func newAuthRevokeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "revoke <name-or-id>",
		Short: "Revoke a CLI token by name or id",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			app := appFromCmd(cmd)
			arg := args[0]

			req := &api.RevokeTokenRequest{}
			if _, err := uuid.Parse(arg); err == nil {
				req.Id = arg
			} else {
				req.Name = arg
			}

			if err := app.Client.RevokeToken(cmd.Context(), req); err != nil {
				return fmt.Errorf("revoke: %w", err)
			}

			app.UI.Displayln("Revoked.")

			return nil
		},
	}
}
