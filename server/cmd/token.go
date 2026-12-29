package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/root-gg/plik/server/common"
)

type tokenFlagParams struct {
	login    string
	provider string
	comment  string
	token    string
}

var tokenParams = tokenFlagParams{}

// tokenCmd represents all token command
var tokenCmd = &cobra.Command{
	Use:              "token",
	Short:            "Manipulate tokens",
	PersistentPreRun: initializeAccounts,
}

// createTokenCmd represents the "token create" command
var createTokenCmd = &cobra.Command{
	Use:   "create",
	Short: "Create token",
	Run:   createToken,
}

// listTokenCmd represents the "token list" command
var listTokenCmd = &cobra.Command{
	Use:   "list",
	Short: "List tokens",
	Run:   listTokens,
}

// deleteTokenCmd represents the "token delete" command
var deleteTokenCmd = &cobra.Command{
	Use:   "delete",
	Short: "Delete token",
	Run:   deleteToken,
}

func init() {
	rootCmd.AddCommand(tokenCmd)

	// Here you will define your flags and configuration settings.
	tokenCmd.PersistentFlags().StringVar(&tokenParams.provider, "provider", common.ProviderLocal, "login provider [local|google|github|ovh|oidc]")
	tokenCmd.PersistentFlags().StringVar(&tokenParams.login, "login", "", "user login")

	tokenCmd.AddCommand(createTokenCmd)
	createTokenCmd.Flags().StringVar(&tokenParams.comment, "comment", "", "token comment")

	tokenCmd.AddCommand(deleteTokenCmd)
	deleteTokenCmd.Flags().StringVar(&tokenParams.token, "token", "", "token")

	tokenCmd.AddCommand(listTokenCmd)
}

func createToken(cmd *cobra.Command, args []string) {
	user := getUser(tokenParams.provider, tokenParams.login)

	// Create token
	token := user.NewToken()
	token.Comment = tokenParams.comment

	err := metadataBackend.CreateToken(token)
	if err != nil {
		exitWithError("Unable to create token : %s", err)
	}

	fmt.Printf("Token created : %s\n", token.Token)
}

func listTokens(cmd *cobra.Command, args []string) {
	if !common.IsValidProvider(tokenParams.provider) {
		exitWithError("invalid provider")
	}

	f := func(token *common.Token) error {
		if tokenParams.login != "" {
			userID := common.GetUserID(tokenParams.provider, tokenParams.login)
			if token.UserID != userID {
				return nil
			}
		}

		fmt.Printf("%s %s %s\n", token.UserID, token.Token, token.Comment)

		return nil
	}

	err := metadataBackend.ForEachToken(f)
	if err != nil {
		exitWithError("Unable to list tokens : %s", err)
	}
}

func deleteToken(cmd *cobra.Command, args []string) {
	if tokenParams.token == "" {
		exitWithError("missing token")
	}

	deleted, err := metadataBackend.DeleteToken(tokenParams.token)
	if err != nil {
		exitWithError("Unable to delete token : %s", err)
	}

	if !deleted {
		exitWithError("token %s not found", tokenParams.token)
	}

	fmt.Printf("token %s has been deleted\n", tokenParams.token)
}
