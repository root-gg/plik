package cmd

import (
	"fmt"

	"github.com/dustin/go-humanize"
	"github.com/root-gg/utils"
	"github.com/spf13/cobra"

	"github.com/root-gg/plik/server/common"
)

type userFlagParams struct {
	provider    string
	login       string
	name        string
	password    string
	email       string
	admin       bool
	maxFileSize string
	maxUserSize string
	maxTTL      string
}

var userParams = userFlagParams{}

// userCmd represents all users command
var userCmd = &cobra.Command{
	Use:              "user",
	Short:            "Manipulate users",
	PersistentPreRun: initializeAccounts,
}

// createUserCmd represents the "user create" command
var createUserCmd = &cobra.Command{
	Use:   "create",
	Short: "Create user",
	Example: `  plikd user create --login admin --password s3cret123 --admin
  plikd user create --provider google --login user@gmail.com --name "John Doe"
  plikd user create --login jane --max-file-size 100MB --max-ttl 7d`,
	Run: createUser,
}

// listUsersCmd represents the "user list" command
var listUsersCmd = &cobra.Command{
	Use:     "list",
	Short:   "List users",
	Example: `  plikd user list`,
	Run:     listUsers,
}

// showUserCmd represents the "user show" command
var showUserCmd = &cobra.Command{
	Use:   "show",
	Short: "Show user info",
	Example: `  plikd user show --login admin
  plikd user show --provider google --login user@gmail.com`,
	Run: showUser,
}

// updateUserCmd represents the "user update" command
var updateUserCmd = &cobra.Command{
	Use:   "update",
	Short: "Update user info",
	Example: `  plikd user update --login admin --admin
  plikd user update --login jane --max-file-size 500MB --max-ttl 14d`,
	Run: updateUser,
}

// deleteUserCmd represents the "user delete" command
var deleteUserCmd = &cobra.Command{
	Use:   "delete",
	Short: "Delete user",
	Example: `  plikd user delete --login admin
  plikd user delete --provider google --login user@gmail.com`,
	Run: deleteUser,
}

func init() {
	rootCmd.AddCommand(userCmd)

	// Here you will define your flags and configuration settings.
	userCmd.PersistentFlags().StringVar(&userParams.provider, "provider", common.ProviderLocal, "user provider [local|google|github|ovh|oidc]")
	userCmd.PersistentFlags().StringVar(&userParams.login, "login", "", "user login")

	userCmd.AddCommand(createUserCmd)
	createUserCmd.Flags().StringVar(&userParams.name, "name", "", "user name")
	createUserCmd.Flags().StringVar(&userParams.email, "email", "", "user email")
	createUserCmd.Flags().StringVar(&userParams.password, "password", "", "user password")
	createUserCmd.Flags().StringVar(&userParams.maxFileSize, "max-file-size", "", "user max file size")
	createUserCmd.Flags().StringVar(&userParams.maxUserSize, "max-user-size", "", "user max user size")
	createUserCmd.Flags().StringVar(&userParams.maxTTL, "max-ttl", "", "user max ttl")
	createUserCmd.Flags().BoolVar(&userParams.admin, "admin", false, "user admin")

	userCmd.AddCommand(updateUserCmd)
	updateUserCmd.Flags().StringVar(&userParams.name, "name", "", "user name")
	updateUserCmd.Flags().StringVar(&userParams.email, "email", "", "user email")
	updateUserCmd.Flags().StringVar(&userParams.password, "password", "", "user password")
	updateUserCmd.Flags().StringVar(&userParams.maxFileSize, "max-file-size", "", "user max file size")
	updateUserCmd.Flags().StringVar(&userParams.maxUserSize, "max-user-size", "", "user max user size")
	updateUserCmd.Flags().StringVar(&userParams.maxTTL, "max-ttl", "", "user max ttl")
	updateUserCmd.Flags().BoolVar(&userParams.admin, "admin", false, "user admin")

	userCmd.AddCommand(listUsersCmd)
	userCmd.AddCommand(showUserCmd)
	userCmd.AddCommand(deleteUserCmd)
}

// initializeAccounts opens the database for the commands about users and tokens
func initializeAccounts(cmd *cobra.Command, args []string) {
	if config.FeatureAuthentication == common.FeatureDisabled {
		exitWithError("Authentication is disabled !")
	}
	initializeMetadataBackend()
}

// getUserID returns the ID of a user from --provider and --login, and exits if one is invalid
func getUserID(provider string, login string) string {
	if login == "" {
		exitWithError("missing login")
	}
	if !common.IsValidProvider(provider) {
		exitWithError("invalid provider")
	}
	return common.GetUserID(provider, login)
}

// getUser returns a user from --provider and --login, and exits if there is none
func getUser(provider string, login string) *common.User {
	userID := getUserID(provider, login)
	user, err := metadataBackend.GetUser(userID)
	if err != nil {
		exitWithError("Unable to get user : %s", err)
	}
	if user == nil {
		// The login of a user can differ from the one in their ID: github:jane, now jane-doe
		exitWithError("User %s not found : run 'plikd user list' and pass the ID part after '%s:' as --login", userID, provider)
	}
	return user
}

// parseMaxSize parses a human-readable byte size flag value.
// Returns -1 for unlimited, 0 for unset, or the parsed byte count.
func parseMaxSize(flagName string, s string) int64 {
	if s == "-1" {
		return -1
	}
	if s != "" {
		v, err := humanize.ParseBytes(s)
		if err != nil {
			exitWithError("Unable to parse %s", flagName)
		}
		return int64(v)
	}
	return 0
}

// parseMaxTTL parses the --max-ttl flag value.
func parseMaxTTL(s string) int {
	if s != "" {
		v, err := common.ParseTTL(s)
		if err != nil {
			exitWithError("Unable to parse max-ttl : %s", err)
		}
		return v
	}
	return 0
}

func createUser(cmd *cobra.Command, args []string) {
	// Get user
	user, err := metadataBackend.GetUser(getUserID(userParams.provider, userParams.login))
	if err != nil {
		exitWithError("Unable to get user : %s", err)
	}

	if user != nil {
		exitWithError("User already exists")
	}

	// Create user
	params := &common.User{
		Provider:    userParams.provider,
		Login:       userParams.login,
		Name:        userParams.name,
		Email:       userParams.email,
		IsAdmin:     userParams.admin,
		MaxFileSize: parseMaxSize("max-file-size", userParams.maxFileSize),
		MaxUserSize: parseMaxSize("max-user-size", userParams.maxUserSize),
		MaxTTL:      parseMaxTTL(userParams.maxTTL),
	}

	if userParams.provider == common.ProviderLocal {
		if userParams.password == "" {
			userParams.password = common.GenerateRandomID(32)
			fmt.Printf("Generated password for user %s is %s\n", userParams.login, userParams.password)
		}
		params.Password = userParams.password
	}

	user, err = common.CreateUserFromParams(params)
	if err != nil {
		exitWithError("unable to create user : %s", err)
	}

	err = metadataBackend.CreateUser(user)
	if err != nil {
		exitWithError("Unable to save user : %s", err)
	}
}

func showUser(cmd *cobra.Command, args []string) {
	user := getUser(userParams.provider, userParams.login)

	utils.Dump(user)
}

func updateUser(cmd *cobra.Command, args []string) {
	user := getUser(userParams.provider, userParams.login)

	params := *user
	params.Password = userParams.password // An empty password doesn't change it
	if cmd.Flags().Changed("name") {
		params.Name = userParams.name
	}
	if cmd.Flags().Changed("email") {
		params.Email = userParams.email
	}
	if cmd.Flags().Changed("admin") {
		params.IsAdmin = userParams.admin
	}
	if cmd.Flags().Changed("max-file-size") {
		params.MaxFileSize = parseMaxSize("max-file-size", userParams.maxFileSize)
	}
	if cmd.Flags().Changed("max-user-size") {
		params.MaxUserSize = parseMaxSize("max-user-size", userParams.maxUserSize)
	}
	if cmd.Flags().Changed("max-ttl") {
		params.MaxTTL = parseMaxTTL(userParams.maxTTL)
	}

	err := common.UpdateUser(user, &params)
	if err != nil {
		exitWithError("Unable to update user : %s", err)
	}

	err = metadataBackend.UpdateUser(user)
	if err != nil {
		exitWithError("Unable to update user : %s", err)
	}

	utils.Dump(user)
}

func listUsers(cmd *cobra.Command, args []string) {
	f := func(user *common.User) error {
		if !cmd.Flag("provider").Changed || user.Provider == userParams.provider {
			fmt.Println(user.String())
		}
		return nil
	}

	err := metadataBackend.ForEachUsers(f)
	if err != nil {
		exitWithError("Unable to get users : %s", err)
	}
}

func deleteUser(cmd *cobra.Command, args []string) {
	userID := getUser(userParams.provider, userParams.login).ID

	confirmOrExit("Do you really want to delete this user %s and all its uploads ?", userID)

	initializeDataBackend()

	deleted, err := metadataBackend.DeleteUser(userID)
	if err != nil {
		exitWithError("Unable to delete user : %s", err)
	}

	if !deleted {
		exitWithError("user %s not found", userID)
	}

	cleanBackends()

	fmt.Printf("user %s has been deleted\n", userID)
}
