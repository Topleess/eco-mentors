package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/openmentor-io/openmentor/api/internal/staffemail"
	"github.com/openmentor-io/openmentor/api/pkg/logger"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

const webAdminAuth = "/api/admin/auth/"

func TestStaffEmailChangeThroughNextBFF(t *testing.T) {
	dir := os.Getenv("OPENMENTOR_STAFF_NEXT_DIR")
	if dir == "" {
		t.Skip("set OPENMENTOR_STAFF_NEXT_DIR to an isolated copy of web with installed dependencies")
	}
	var lc net.ListenConfig
	portReservation, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = portReservation.Close() })
	addr := portReservation.Addr().(*net.TCPAddr)
	origin := "http://" + addr.String()
	f := newStaffChangeTest(t, origin, "")
	api := httptest.NewServer(f.router)
	t.Cleanup(api.Close)
	require.NoError(t, portReservation.Close())
	startStaffNext(t, dir, api.URL, origin, addr)

	finished := make(chan struct{}, 8)
	logger.Log = zap.New(zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), zapcore.AddSync(io.Discard), zap.InfoLevel), zap.Hooks(func(entry zapcore.Entry) error {
		switch entry.Message {
		case "Trigger URL called successfully", "Trigger URL returned non-success status", "Failed to call trigger URL":
			finished <- struct{}{}
		}
		return nil
	}))
	_, adminAddress, _ := f.seed(t, "Approver", "admin")
	target, old, _ := f.seed(t, "Account owner", "moderator")
	const replacement = "verified-next@example.invalid"
	admin := newStaffWebClient(t, origin)
	staff := newStaffWebClient(t, origin)
	anon := newStaffWebClient(t, origin)
	login := func(client staffWebClient, address string) string {
		code := requestStaffWebLogin(t, client, f.mail, address, finished)
		response, _ := client.post(t, webAdminAuth+"verify", origin, "token", code)
		require.Equal(t, 200, response.StatusCode)
		return code
	}
	login(admin, adminAddress)
	login(staff, old)
	start := "/api/admin/staff/" + target + "/email-change"
	confirm := "/api/admin/staff/email-change/confirm"
	wrongOrigin, _ := admin.post(t, start, "https://untrusted.example.invalid", "email", replacement)
	require.Equal(t, 403, wrongOrigin.StatusCode)
	issued, body := admin.post(t, start, origin, "email", replacement)
	require.Equal(t, 202, issued.StatusCode, body)
	require.Equal(t, "no-store", issued.Header.Get("Cache-Control"))
	code := receiveStaffChangeCode(t, f.mail, replacement, origin)
	require.NotContains(t, body, code)
	page, html := anon.call(t, http.MethodGet, staffemail.ConfirmationPath, "", "")
	require.Equal(t, 200, page.StatusCode)
	require.Equal(t, "no-referrer", page.Header.Get("Referrer-Policy"))
	require.NotContains(t, html, code)
	oldLogin := requestStaffWebLogin(t, anon, f.mail, old, finished)
	denied, _ := anon.post(t, confirm, origin, "token", code)
	require.Equal(t, 401, denied.StatusCode)
	denied, _ = admin.post(t, confirm, origin, "token", code)
	require.Equal(t, 409, denied.StatusCode)
	if python := os.Getenv("OPENMENTOR_STAFF_TEST_PYTHON"); python != "" {
		confirmStaffEmailInBrowser(t, python, dir, staff, code)
	} else {
		accepted, body := staff.post(t, confirm, origin, "token", code)
		require.Equal(t, 200, accepted.StatusCode, body)
		require.NotContains(t, body, replacement)
		require.NotContains(t, body, code)
		require.Contains(t, accepted.Header.Get("Set-Cookie"), "admin_session=;")
		require.Contains(t, accepted.Header.Get("Set-Cookie"), "Max-Age=0")
	}
	oldVerify, _ := anon.post(t, webAdminAuth+"verify", origin, "token", oldLogin)
	require.Equal(t, 401, oldVerify.StatusCode)
	login(staff, replacement)
	active, session := staff.call(t, http.MethodGet, webAdminAuth+"session", "", "")
	require.Equal(t, 200, active.StatusCode)
	require.Contains(t, session, replacement)
	require.NotContains(t, session, old)
	denied, _ = staff.post(t, confirm, origin, "token", code)
	require.Equal(t, 409, denied.StatusCode)
}

func confirmStaffEmailInBrowser(t *testing.T, python, dir string, c staffWebClient, code string) {
	t.Helper()
	u, err := url.Parse(c.origin)
	require.NoError(t, err)
	var session string
	for _, cookie := range c.client.Jar.Cookies(u) {
		if cookie.Name == "admin_session" {
			session = cookie.Value
		}
	}
	require.NotEmpty(t, session)
	data, err := json.Marshal(map[string]string{"origin": c.origin, "session": session, "code": code})
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, filepath.Join(dir, "scripts", "staff-email-change-browser.py"))
	cmd.Stdin = strings.NewReader(string(data))
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s", out)
}

func startStaffNext(t *testing.T, dir, api, origin string, addr *net.TCPAddr) {
	t.Helper()
	log, err := os.Create(filepath.Join(t.TempDir(), "next.log"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = log.Close() })
	// The test uses a disposable web directory so dev compilation cannot alter the real .next.
	cmd := exec.CommandContext(t.Context(), "node", "node_modules/next/dist/bin/next", "dev", "-H", addr.IP.String(), "-p", strconv.Itoa(addr.Port))
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = log, log
	cmd.Env = append(os.Environ(), "NEXT_PUBLIC_GO_API_URL="+api, "DOMAIN="+origin,
		"NEXT_TELEMETRY_DISABLED=1", "NEXT_PUBLIC_ANALYTICS_PROVIDER=none", "NEXT_PUBLIC_FARO_COLLECTOR_URL=",
		"POSTHOG_PERSONAL_API_KEY=", "POSTHOG_PROJECT_ID=", "O11Y_EXPORTER_ENDPOINT=http://127.0.0.1:1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	require.NoError(t, cmd.Start())
	pid := cmd.Process.Pid
	t.Cleanup(func() { _ = syscall.Kill(-pid, syscall.SIGKILL); _ = cmd.Wait() })
	t.Cleanup(func() {
		if t.Failed() {
			data, _ := os.ReadFile(log.Name())
			t.Log(string(data))
		}
	})
	var dialer net.Dialer
	require.Eventually(t, func() bool {
		conn, err := dialer.DialContext(t.Context(), "tcp", addr.String())
		if err != nil {
			return false
		}
		_ = conn.Close()
		return true
	}, 20*time.Second, 100*time.Millisecond, "Next failed to start; log at %s", log.Name())
}

type staffWebClient struct {
	origin string
	client *http.Client
}

func newStaffWebClient(t *testing.T, origin string) staffWebClient {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	return staffWebClient{origin, &http.Client{Jar: jar, Timeout: 45 * time.Second}}
}

type staffWebResponse struct {
	StatusCode int
	Header     http.Header
}

func (c staffWebClient) post(t *testing.T, path, origin, key, value string) (staffWebResponse, string) {
	t.Helper()
	data, err := json.Marshal(map[string]string{key: value})
	require.NoError(t, err)
	return c.call(t, http.MethodPost, path, origin, string(data))
}

func (c staffWebClient) call(t *testing.T, method, path, origin, data string) (staffWebResponse, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, c.origin+path, strings.NewReader(data))
	require.NoError(t, err)
	if data != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	res, err := c.client.Do(req)
	require.NoError(t, err)
	defer res.Body.Close() //nolint:errcheck
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	return staffWebResponse{res.StatusCode, res.Header}, string(body)
}

var staffLoginLink = regexp.MustCompile(`/admin/auth/callback\?token=(\S+)`)

func requestStaffWebLogin(t *testing.T, c staffWebClient, mail *staffChangeSES, address string, finished <-chan struct{}) string {
	t.Helper()
	res, _ := c.post(t, webAdminAuth+"request-login", c.origin, "email", address)
	require.Equal(t, 200, res.StatusCode)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	select {
	case <-finished:
	case <-ctx.Done():
		t.Fatal("the real staff login worker request did not finish")
	}
	link := staffLoginLink.FindString(mail.receive(t, address))
	u, err := url.Parse(link)
	require.NoError(t, err)
	code := u.Query().Get("token")
	require.NotEmpty(t, code)
	return code
}
