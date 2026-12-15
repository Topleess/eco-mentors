package staffemail

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/url"
	"strings"
)

const JobType = "staff_email_change"

const ConfirmationPath = "/admin/staff/confirm-email"

type Job struct {
	Type        string `json:"type"`
	ChallengeID string `json:"challenge_id"`
	Code        string `json:"code"`
	Origin      string `json:"origin"`
}

func NewCode() string {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("cannot generate staff email code")
	}
	return "sec_" + hex.EncodeToString(b[:])
}

func Hash(code string) ([]byte, bool) {
	if len(code) != 68 || !strings.HasPrefix(code, "sec_") {
		return nil, false
	}
	if _, err := hex.DecodeString(code[4:]); err != nil {
		return nil, false
	}
	hash := sha256.Sum256([]byte(code))
	return hash[:], true
}

func SiteOrigin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if !staffOriginSchemeAllowed(u.Scheme, host) {
		return ""
	}
	port := u.Port()
	defaultPort := "443"
	if u.Scheme == "http" {
		defaultPort = "80"
	}
	if port != "" && port != defaultPort {
		return u.Scheme + "://" + net.JoinHostPort(host, port)
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return u.Scheme + "://" + host
}

func staffOriginSchemeAllowed(scheme, host string) bool {
	if scheme == "https" {
		return true
	}
	return scheme == "http" && (host == "localhost" || host == "127.0.0.1" || host == "::1")
}
