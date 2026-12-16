package worldadmin

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// Access resolution: port of Access.WorldAdmin.js. Own listener on
// loopback by default, a token on every request (any web page the
// host visits can send requests to localhost), Host pinned to
// localhost in loopback mode (DNS rebinding), same-origin writes,
// no CORS headers.

const (
	defaultPort = 49600
	loopback    = "127.0.0.1"
)

var tokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{24,}$`)

// Access is the resolved listener configuration.
type Access struct {
	Port int
	Host string
	// Loopback reports whether Host is a loopback address (Host
	// pinning applies only then, as upstream).
	Loopback bool
	Token    string
	// TokenSource is "env", "file", or "memory".
	TokenSource string
	// Notes are warnings for the startup log (never contain the token).
	Notes []string
}

func cookieName(port int) string { return fmt.Sprintf("wa_token_%d", port) }

func resolvePort(raw, slot string) int {
	if strings.TrimSpace(raw) == "" {
		if strings.TrimSpace(slot) != "" {
			if n, err := strconv.Atoi(strings.TrimSpace(slot)); err == nil && n >= 1 && n <= 99 {
				return defaultPort + n
			}
		}
		return defaultPort
	}
	port, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || port < 0 || port > 65535 {
		return defaultPort
	}
	return port
}

func isLoopbackHost(host string) bool {
	return host == loopback || host == "localhost" || host == "::1"
}

// storedToken returns the generated token kept in tokenFile (mode
// 0600) so the page's cookie survives restarts, falling back to a
// per-start token when the file cannot be read or written.
func storedToken(tokenFile string, notes *[]string) (token string, saved bool) {
	generate := func() string {
		raw := make([]byte, 24)
		if _, err := rand.Read(raw); err != nil {
			// crypto/rand failure is effectively impossible; a
			// zero token would be guessable, so fail loudly.
			panic(fmt.Sprintf("worldadmin: generating token: %v", err))
		}
		return base64.RawURLEncoding.EncodeToString(raw)
	}
	if tokenFile == "" {
		return generate(), false
	}
	if existing, err := os.ReadFile(tokenFile); err == nil {
		if trimmed := strings.TrimSpace(string(existing)); tokenPattern.MatchString(trimmed) {
			return trimmed, true
		}
	} else if !os.IsNotExist(err) {
		*notes = append(*notes, fmt.Sprintf("could not read %s (%v); using a new token", tokenFile, err))
	}
	token = generate()
	if err := os.WriteFile(tokenFile, []byte(token+"\n"), 0o600); err != nil {
		*notes = append(*notes, fmt.Sprintf("could not save the token to %s (%v); set WORLD_ADMIN_TOKEN to use the page", tokenFile, err))
		return token, false
	}
	// WriteFile only applies the mode on creation; tighten an
	// existing file too (upstream chmods unconditionally).
	_ = os.Chmod(tokenFile, 0o600)
	return token, true
}

// ResolveAccess reads listener settings from getenv (os.Getenv in
// production). tokenFile is where the generated token is kept when
// WORLD_ADMIN_TOKEN is unset.
func ResolveAccess(getenv func(string) string, tokenFile string) Access {
	var notes []string
	configured := getenv("WORLD_ADMIN_TOKEN")
	host := loopback
	if bind := getenv("WORLD_ADMIN_BIND"); bind != "" {
		switch {
		case configured == "":
			notes = append(notes, fmt.Sprintf("WORLD_ADMIN_BIND ignored: it needs WORLD_ADMIN_TOKEN set; listening on %s only", loopback))
		case !isLoopbackHost(bind) && !tokenPattern.MatchString(configured):
			notes = append(notes, "WORLD_ADMIN_BIND ignored: WORLD_ADMIN_TOKEN must be at least 24 characters of A-Z, a-z, 0-9, _ or - to listen beyond this machine; listening on "+loopback+" only")
		default:
			host = bind
		}
	}
	access := Access{
		Port:     resolvePort(getenv("WORLD_ADMIN_PORT"), getenv("WT_SLOT")),
		Host:     host,
		Loopback: isLoopbackHost(host),
		Notes:    notes,
	}
	if configured != "" {
		access.Token = configured
		access.TokenSource = "env"
	} else {
		token, saved := storedToken(tokenFile, &access.Notes)
		access.Token = token
		if saved {
			access.TokenSource = "file"
		} else {
			access.TokenSource = "memory"
		}
	}
	return access
}

// tokenMatches is the constant-time token compare. The length check
// first matches upstream (timingSafeEqual requires equal lengths).
func tokenMatches(candidate, token string) bool {
	if candidate == "" || len(candidate) != len(token) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(candidate), []byte(token)) == 1
}

// hasToken reports whether the request carries the token as a
// wa_token_<port> cookie or an Authorization: Bearer header.
func hasToken(r *http.Request, token string, port int) bool {
	auth := r.Header.Get("Authorization")
	if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
		if tokenMatches(strings.TrimSpace(auth[7:]), token) {
			return true
		}
	}
	if cookie, err := r.Cookie(cookieName(port)); err == nil {
		return tokenMatches(cookie.Value, token)
	}
	return false
}

// hostAllowed pins Host to localhost forms in loopback mode.
func hostAllowed(r *http.Request, port int, loopbackMode bool) bool {
	if !loopbackMode {
		return true
	}
	host := strings.ToLower(r.Host)
	return host == fmt.Sprintf("localhost:%d", port) ||
		host == fmt.Sprintf("127.0.0.1:%d", port) ||
		host == fmt.Sprintf("[::1]:%d", port)
}

// originAllowed accepts writes with no Origin (curl, some same-origin
// fetches) or the page's own origin only.
func originAllowed(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	return origin == "http://"+r.Host
}

func sessionCookie(token string, port int) string {
	return fmt.Sprintf("%s=%s; HttpOnly; SameSite=Strict; Path=/", cookieName(port), token)
}
