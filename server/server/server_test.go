package server

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/require"

	"github.com/root-gg/plik/server/common"
	data_test "github.com/root-gg/plik/server/data/testing"
	"github.com/root-gg/plik/server/metadata"
)

func newPlikServer() (ps *PlikServer) {
	ps = NewPlikServer(getTestConfig())
	ps.config.ListenAddress = "127.0.0.1"
	ps.config.ListenPort = common.APIMockServerDefaultPort
	ps.config.AutoClean(false)

	metadataBackendConfig := metadata.NewConfig(ps.config.MetadataBackendConfig)
	metadataBackendConfig.EraseFirst = true
	metadataBackend, err := metadata.NewBackend(metadataBackendConfig, ps.config.NewLogger())
	if err != nil {
		panic(err)
	}
	ps.WithMetadataBackend(metadataBackend)

	err = ps.initializeDataBackend()
	if err != nil {
		panic(err)
	}

	ps.WithStreamBackend(data_test.NewBackend())

	return ps
}

func getTestConfig() (testConfig *common.Configuration) {
	testConfigPath := os.Getenv("PLIKD_CONFIG")
	if testConfigPath == "" {
		testConfig = common.NewConfiguration()
		testConfig.DataBackend = "testing"
	}

	fmt.Println("loading test config : " + testConfigPath)
	testConfig, err := common.LoadConfiguration(testConfigPath)
	if err != nil {
		fmt.Printf("Unable to load test configuration : %s\n", err)
		os.Exit(1)
	}

	return testConfig
}

// Some data backend return an error on GetFile and some delay that to the first read on the reader
func getTestFile(t *testing.T, ps *PlikServer, file *common.File, content string) (err error) {
	reader, err := ps.dataBackend.GetFile(file)
	if err != nil {
		return err
	}
	require.NotNil(t, reader, "missing file reader")
	defer reader.Close()

	result, err := io.ReadAll(reader)
	if err != nil {
		return err
	}

	require.Equal(t, content, string(result), "invalid file content")
	return nil
}

func TestNewPlikServer(t *testing.T) {
	config := common.NewConfiguration()
	ps := NewPlikServer(config)
	require.NotNil(t, ps, "invalid nil Plik server")
	require.NotNil(t, ps.GetConfig(), "invalid nil configuration")
}

func TestStartShutdownPlikServer(t *testing.T) {
	ps := newPlikServer()
	defer ps.ShutdownNow()

	err := ps.Start()
	require.NoError(t, err, "unable to start plik server")

	err = ps.Start()
	require.Error(t, err, "should not be able to start plik server twice")
	require.Equal(t, "can't start a Plik server twice", err.Error(), "invalid error")

	err = ps.ShutdownNow()
	require.NoError(t, err, "unable to shutdown plik server")

	err = ps.ShutdownNow()
	require.Error(t, err, "should not be able to shutdown plik server twice")
	require.Equal(t, "can't shutdown a Plik server twice", err.Error(), "invalid error")

	err = ps.Start()
	require.Error(t, err, "should not be able to start a shutdown plik server")
	require.Equal(t, "can't start a shutdown Plik server", err.Error(), "invalid error")
}

// The metrics server is closed first : it used to exit the process before the end of the uploads
func TestShutdownWithMetrics(t *testing.T) {
	ps := newPlikServer()
	ps.config.MetricsAddress = "127.0.0.1"
	ps.config.MetricsPort = ps.config.ListenPort + 1
	require.NoError(t, ps.Start(), "unable to start plik server")
	require.Eventually(t, func() bool {
		resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d", ps.config.MetricsPort))
		if err != nil {
			return false
		}
		return resp.Body.Close() == nil
	}, 5*time.Second, 10*time.Millisecond, "unable to start metrics server")

	require.NoError(t, ps.Shutdown(time.Second), "unable to shutdown plik server")
	time.Sleep(100 * time.Millisecond)
}

func TestNewPlikServerNoHTTPSCertificates(t *testing.T) {
	ps := newPlikServer()
	defer ps.ShutdownNow()

	ps.config.SslEnabled = true
	err := ps.Start()
	require.Error(t, err, "unable to start plik server without ssl certificates")
}

func TestNewPlikServerWithCustomBackends(t *testing.T) {
	ps := newPlikServer()
	defer ps.ShutdownNow()

	ps.WithDataBackend(data_test.NewBackend())
	err := ps.initializeDataBackend()
	require.NoError(t, err, "invalid error")
	require.NotNil(t, ps.GetDataBackend(), "missing data backend")

	ps.WithStreamBackend(data_test.NewBackend())
	require.NotNil(t, ps.GetStreamBackend(), "missing stream backend")

	err = ps.initializeMetadataBackend()
	require.NoError(t, err, "invalid error")
	require.NotNil(t, ps.GetMetadataBackend(), "missing metadata backend")

}

// The streams created before the feature was disabled can still be deleted
func TestStreamBackendFeatureDisabled(t *testing.T) {
	ps := newPlikServer()
	defer ps.ShutdownNow()

	ps.streamBackend = nil
	ps.config.FeatureStream = common.FeatureDisabled
	require.NoError(t, ps.Start(), "unable to start plik server")
	require.NotNil(t, ps.GetStreamBackend(), "missing stream backend")
}

func TestDataBackend(t *testing.T) {
	ps := newPlikServer()
	defer ps.ShutdownNow()

	upload := &common.Upload{}
	file := upload.NewFile()
	file.Status = common.FileUploaded
	upload.InitializeForTests()

	content := "data data data"
	err := ps.dataBackend.AddFile(file, bytes.NewBufferString(content))
	require.NoError(t, err, "unable to save file")

	err = getTestFile(t, ps, file, content)
	require.NoError(t, err, "unable to get file")

	err = getTestFile(t, ps, file, content)
	require.NoError(t, err, "unable to get file")

	err = ps.dataBackend.DeleteFile(file)
	require.NoError(t, err, "unable to remove file")

	err = getTestFile(t, ps, file, content)
	require.Error(t, err, "able to get removed file")

	// Test remove file twice
	err = ps.dataBackend.DeleteFile(file)
	require.NoError(t, err, "unable to remove removed file")

	err = getTestFile(t, ps, file, content)
	require.Error(t, err, "able to get removed file")
}

func TestHealth(t *testing.T) {
	ps := newPlikServer()
	defer ps.ShutdownNow()

	err := ps.Start()
	require.NoError(t, err, "unable to start plik server")

	// Wait for server to start. Proper way is to reimplement ListenAndServe and ListenAndServeTLS
	// so that ps.Start() only return once Listen has been called and the server is ready to accept connections
	time.Sleep(100 * time.Millisecond)

	resp, err := http.Get(ps.config.GetServerURL().String() + "/health")
	require.NoError(t, err, "unable to make HTTP request")

	require.Equal(t, http.StatusOK, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	defer resp.Body.Close()
	require.NoError(t, err, "unable to read HTTP response body")

	require.Equal(t, "ok\n", string(body))
}

func TestWebappCache(t *testing.T) {
	ps := newPlikServer()
	defer ps.ShutdownNow()

	dir := t.TempDir()
	ps.config.WebappDirectory = dir
	for _, file := range []string{"index.html", "themes/light.css", "assets/index-B3Pop25J.js"} {
		path := filepath.Join(dir, file)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
		require.NoError(t, os.WriteFile(path, []byte("content"), 0644))
	}

	for path, cacheControl := range map[string]string{
		"/":                         "no-cache",
		"/themes/light.css":         "no-cache",
		"/assets/index-B3Pop25J.js": "",
	} {
		rr := httptest.NewRecorder()
		ps.getHTTPHandler().ServeHTTP(rr, httptest.NewRequest("GET", path, nil))
		require.Equal(t, http.StatusOK, rr.Code, path)
		require.Equal(t, cacheControl, rr.Header().Get("Cache-Control"), path)
	}
}

func TestClean(t *testing.T) {
	ps := newPlikServer()
	defer ps.ShutdownNow()

	upload := &common.Upload{}
	file := upload.NewFile()
	file.Status = common.FileUploaded
	upload.TTL = 1
	upload.InitializeForTests()
	deadline := time.Now().Add(-10 * time.Minute)
	upload.ExpireAt = &deadline

	require.True(t, upload.IsExpired(), "upload should be expired")

	err := ps.metadataBackend.CreateUpload(upload)
	require.NoError(t, err, "unable to save upload")

	content := "data data data"
	err = ps.dataBackend.AddFile(file, bytes.NewBufferString(content))
	require.NoError(t, err, "unable to save file")

	ps.Clean()

	u, err := ps.metadataBackend.GetUpload(upload.ID)
	require.NoError(t, err, "unexpected unable to get upload")
	require.Nil(t, u, "should be unable to get expired upload after clean")

	err = getTestFile(t, ps, file, content)
	require.Error(t, err, "missing get file error")

	f, err := ps.metadataBackend.GetFile(file.ID)
	require.NoError(t, err, "unable to get file")
	require.Nil(t, f, "the file is still in the database")
}

func TestCleanUploadingFiles(t *testing.T) {
	ps := newPlikServer()
	defer ps.ShutdownNow()

	upload := &common.Upload{}
	file := upload.NewFile()
	file.Status = common.FileUploading
	upload.TTL = 1
	upload.InitializeForTests()
	deadline := time.Now().Add(-10 * time.Minute)
	upload.ExpireAt = &deadline

	require.True(t, upload.IsExpired(), "upload should be expired")

	err := ps.metadataBackend.CreateUpload(upload)
	require.NoError(t, err, "unable to save upload")

	content := "data data data"
	err = ps.dataBackend.AddFile(file, bytes.NewBufferString(content))
	require.NoError(t, err, "unable to save file")

	ps.Clean()

	u, err := ps.metadataBackend.GetUpload(upload.ID)
	require.NoError(t, err, "unexpected unable to get upload")
	require.Nil(t, u, "should be unable to get expired upload after clean")

	err = getTestFile(t, ps, file, content)
	require.Error(t, err, "missing get file error")
}

func TestAutoClean(t *testing.T) {
	ps := newPlikServer()
	defer ps.ShutdownNow()

	ps.cleaningRandomDelay = 1
	ps.cleaningMinOffset = 1
	ps.config.AutoClean(true)

	err := ps.Start()
	require.NoError(t, err, "unable to start plik server")

	upload := &common.Upload{}
	upload.TTL = 1
	upload.InitializeForTests()
	deadline := time.Now().Add(-10 * time.Minute)
	upload.ExpireAt = &deadline

	require.True(t, upload.IsExpired(), "upload should be expired")

	err = ps.metadataBackend.CreateUpload(upload)
	require.NoError(t, err, "unable to save upload")

	time.Sleep(2 * time.Second)

	u, err := ps.metadataBackend.GetUpload(upload.ID)
	require.NoError(t, err, "unexpected unable to get upload")
	require.Nil(t, u, "should be unable to get expired upload after clean")
}

func newPlikServerWithAuth() (ps *PlikServer) {
	ps = newPlikServer()
	ps.config.FeatureAuthentication = common.FeatureEnabled
	ps.config.FeatureLocalLogin = common.FeatureEnabled
	ps.config.LocalAuthentication = true
	return ps
}

func TestAccessRights(t *testing.T) {
	ps := newPlikServerWithAuth()
	ps.config.NoWebInterface = true
	defer ps.ShutdownNow()
	require.NoError(t, ps.initializeAuthenticator(), "unable to initialize authenticator")

	user := common.NewUser(common.ProviderLocal, "user")
	require.NoError(t, ps.metadataBackend.CreateUser(user), "unable to create user")
	token := user.NewToken()
	require.NoError(t, ps.metadataBackend.CreateToken(token), "unable to create token")
	sessionCookie, xsrfCookie, err := ps.authenticator.GenAuthCookies(user)
	require.NoError(t, err, "unable to open a session")

	// The routes for everybody, then for the users. All the others are for the administrators, so that a new one can't be left open
	forAll := regexp.MustCompile(`^/($|{|(config|version|qrcode|health|upload|file|stream|archive|auth)(/|$))`)
	forUsers := regexp.MustCompile(`^/(me|auth/cli/approve)(/|$)`)

	checked := 0
	router := ps.getHTTPHandler().(*mux.Router)
	err = router.Walk(func(route *mux.Route, _ *mux.Router, _ []*mux.Route) error {
		path, _ := route.GetPathTemplate() // "/user/{userID}" is also the address of a user that doesn't exist
		methods, _ := route.GetMethods()
		if forAll.MatchString(path) && !forUsers.MatchString(path) {
			return nil
		}
		checked++

		req := httptest.NewRequest(methods[0], path, nil)
		req.Header.Set("X-PlikToken", token.Token) // only for the uploads
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		require.Equal(t, http.StatusUnauthorized, rr.Code, "%s %s without a session", methods[0], path)

		if !forUsers.MatchString(path) {
			req.AddCookie(sessionCookie)
			req.Header.Set("X-XSRFToken", xsrfCookie.Value)
			rr = httptest.NewRecorder()
			router.ServeHTTP(rr, req)
			require.Equal(t, http.StatusForbidden, rr.Code, "%s %s with a user who is not admin", methods[0], path)
		}
		return nil
	})
	require.NoError(t, err)
	require.Positive(t, checked, "no route checked")
}

func TestEnsureDefaultAdminDisabled(t *testing.T) {
	ps := newPlikServer()
	// DefaultAdminLogin is empty — should be a no-op
	err := ps.ensureDefaultAdmin()
	require.NoError(t, err, "unexpected error when DefaultAdminLogin is empty")

	// No user should have been created
	userID := common.GetUserID(common.ProviderLocal, "admin")
	user, err := ps.metadataBackend.GetUser(userID)
	require.NoError(t, err)
	require.Nil(t, user, "no user should be created when DefaultAdminLogin is empty")
}

func TestEnsureDefaultAdminCreated(t *testing.T) {
	ps := newPlikServerWithAuth()
	ps.config.DefaultAdminLogin = "admin"
	ps.config.DefaultAdminPassword = "s3cr3tpass"

	err := ps.ensureDefaultAdmin()
	require.NoError(t, err, "unable to create default admin")

	userID := common.GetUserID(common.ProviderLocal, "admin")
	user, err := ps.metadataBackend.GetUser(userID)
	require.NoError(t, err)
	require.NotNil(t, user, "default admin user should have been created")
	require.Equal(t, "admin", user.Login)
	require.True(t, user.IsAdmin, "default admin user should have admin flag")
	require.True(t, common.CheckPasswordHash("s3cr3tpass", user.Password), "password should match")
}

func TestEnsureDefaultAdminIdempotent(t *testing.T) {
	ps := newPlikServerWithAuth()
	ps.config.DefaultAdminLogin = "admin"
	ps.config.DefaultAdminPassword = "s3cr3tpass"

	err := ps.ensureDefaultAdmin()
	require.NoError(t, err, "first call should succeed")

	// Second call must be a no-op and not error
	err = ps.ensureDefaultAdmin()
	require.NoError(t, err, "second call should be a no-op")

	userID := common.GetUserID(common.ProviderLocal, "admin")
	user, err := ps.metadataBackend.GetUser(userID)
	require.NoError(t, err)
	require.NotNil(t, user, "admin user should still exist")
	require.True(t, common.CheckPasswordHash("s3cr3tpass", user.Password), "password should be unchanged")
}

func TestEnsureDefaultAdminAutoGeneratesPassword(t *testing.T) {
	ps := newPlikServerWithAuth()
	ps.config.DefaultAdminLogin = "admin"
	// No password set — should auto-generate

	err := ps.ensureDefaultAdmin()
	require.NoError(t, err, "unable to create default admin with auto-generated password")

	userID := common.GetUserID(common.ProviderLocal, "admin")
	user, err := ps.metadataBackend.GetUser(userID)
	require.NoError(t, err)
	require.NotNil(t, user, "default admin user should have been created")
	require.NotEmpty(t, user.Password, "password hash should have been set")
}
