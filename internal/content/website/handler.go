package website

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/persist"
)

const sessionCookie = "osrs_session"
const sessionTTL = 7 * 24 * time.Hour

type session struct {
	username string
	expires  time.Time
}

type handler struct {
	seams    Seams
	news     *NewsStore
	mu       sync.Mutex
	sessions map[string]session
	// loginFails rate-limits password guessing: key ip|username,
	// value failure timestamps inside the window.
	loginFails map[string][]time.Time
	// playDir is the resolved browser-client build dir ("" =
	// none), resolved once on first /play request.
	playDir         string
	playDirResolved bool
}

// NewHandler builds the website HTTP handler from seams.
func NewHandler(s Seams) http.Handler {
	dir := s.NewsDir
	if dir == "" {
		dir = "data/news"
	}
	return &handler{
		seams:      s,
		news:       &NewsStore{Dir: dir},
		sessions:   map[string]session{},
		loginFails: map[string][]time.Time{},
	}
}

func (h *handler) worldName() string {
	if h.seams.WorldName != "" {
		return h.seams.WorldName
	}
	return "Old School RuneScape"
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.URL.Path == "/play" || strings.HasPrefix(r.URL.Path, "/play/") {
		h.play(w, r)
		return
	}
	switch r.URL.Path {
	case "/":
		h.home(w, r)
	case "/news":
		h.newsPage(w, r)
	case "/highscores":
		h.highscores(w, r)
	case "/player":
		h.player(w, r)
	case "/login":
		h.login(w, r)
	case "/logout":
		h.logout(w, r)
	case "/account":
		h.account(w, r)
	case "/account/password":
		h.changePassword(w, r)
	case "/api/highscores.json":
		h.highscoresJSON(w, r)
	default:
		h.page(w, r, http.StatusNotFound, "Not found", template.HTML("<p>That page does not exist.</p>"))
	}
}

// --- highscores data ---

// Entry is one highscores row computed from a save.
type Entry struct {
	Name       string `json:"name"`
	TotalLevel int    `json:"totalLevel"`
	TotalXP    int64  `json:"totalXp"`
	Combat     int    `json:"combatLevel"`
	Levels     []int  `json:"levels"`
	Experience []int  `json:"experience"`
}

func entryFromSave(save *persist.PlayerSave) Entry {
	e := Entry{Name: save.DisplayName, Levels: make([]int, persist.SkillCount), Experience: make([]int, persist.SkillCount)}
	for i := 0; i < persist.SkillCount; i++ {
		if i < len(save.Skills.MaxLevel) {
			e.Levels[i] = save.Skills.MaxLevel[i]
		}
		if i < len(save.Skills.Experience) {
			e.Experience[i] = save.Skills.Experience[i]
		}
		e.TotalLevel += e.Levels[i]
		e.TotalXP += int64(e.Experience[i])
	}
	e.Combat = game.CalculateCombatLevel(e.Levels)
	return e
}

// Entries lists ranked characters. skill < 0 ranks overall (total
// level, then total XP); otherwise by that skill's XP, then level.
func (h *handler) entries(skill int) ([]Entry, error) {
	if h.seams.ListSaves == nil {
		return nil, nil
	}
	saves, err := h.seams.ListSaves()
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, save := range saves {
		if save == nil || save.DisplayName == "" || save.Unmade {
			continue
		}
		out = append(out, entryFromSave(save))
	}
	sort.Slice(out, func(i, j int) bool {
		if skill >= 0 && skill < persist.SkillCount {
			if out[i].Experience[skill] != out[j].Experience[skill] {
				return out[i].Experience[skill] > out[j].Experience[skill]
			}
			if out[i].Levels[skill] != out[j].Levels[skill] {
				return out[i].Levels[skill] > out[j].Levels[skill]
			}
		} else {
			if out[i].TotalLevel != out[j].TotalLevel {
				return out[i].TotalLevel > out[j].TotalLevel
			}
			if out[i].TotalXP != out[j].TotalXP {
				return out[i].TotalXP > out[j].TotalXP
			}
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func skillParam(r *http.Request) int {
	raw := r.URL.Query().Get("skill")
	if raw == "" {
		return -1
	}
	if n, err := strconv.Atoi(raw); err == nil && n >= 0 && n < persist.SkillCount {
		return n
	}
	for i, name := range SkillNames {
		if strings.EqualFold(name, raw) {
			return i
		}
	}
	return -1
}

// --- pages ---

func (h *handler) home(w http.ResponseWriter, r *http.Request) {
	online := 0
	if h.seams.PlayersOnline != nil {
		online = h.seams.PlayersOnline()
	}
	posts, _ := h.news.List()
	if len(posts) > 5 {
		posts = posts[:5]
	}
	entries, _ := h.entries(-1)
	if len(entries) > 10 {
		entries = entries[:10]
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<section class="hero"><h2>Welcome to %s</h2><p class="online">%d player(s) online</p><p><a href="/play/"><button type="button">Play now</button></a></p></section>`,
		template.HTMLEscapeString(h.worldName()), online)
	b.WriteString(`<section><h3>Latest news</h3>`)
	if len(posts) == 0 {
		b.WriteString(`<p>No news yet.</p>`)
	}
	for _, post := range posts {
		b.WriteString(renderPost(post))
	}
	b.WriteString(`<p><a href="/news">All news</a></p></section><section><h3>Top players</h3>`)
	b.WriteString(renderTable(entries, -1))
	b.WriteString(`<p><a href="/highscores">Full highscores</a></p></section>`)
	h.page(w, r, http.StatusOK, h.worldName(), template.HTML(b.String()))
}

func (h *handler) newsPage(w http.ResponseWriter, r *http.Request) {
	posts, err := h.news.List()
	if err != nil {
		h.page(w, r, http.StatusInternalServerError, "News", "<p>News is unavailable.</p>")
		return
	}
	var b strings.Builder
	b.WriteString(`<h2>News</h2>`)
	if len(posts) == 0 {
		b.WriteString(`<p>No news yet.</p>`)
	}
	for _, post := range posts {
		b.WriteString(renderPost(post))
	}
	h.page(w, r, http.StatusOK, "News", template.HTML(b.String()))
}

func renderPost(post Post) string {
	var b strings.Builder
	b.WriteString(`<article class="post"><h4>`)
	b.WriteString(template.HTMLEscapeString(post.Title))
	b.WriteString(`</h4><p class="meta">`)
	b.WriteString(post.CreatedAt.Format("2 January 2006"))
	if post.Author != "" {
		b.WriteString(" — " + template.HTMLEscapeString(post.Author))
	}
	b.WriteString(`</p>`)
	for _, para := range strings.Split(strings.TrimSpace(post.Body), "\n\n") {
		b.WriteString("<p>" + strings.ReplaceAll(template.HTMLEscapeString(strings.TrimSpace(para)), "\n", "<br>") + "</p>")
	}
	b.WriteString(`</article>`)
	return b.String()
}

func renderTable(entries []Entry, skill int) string {
	if len(entries) == 0 {
		return `<p>No ranked players yet.</p>`
	}
	var b strings.Builder
	b.WriteString(`<div class="scroll"><table><thead><tr><th>Rank</th><th>Name</th>`)
	if skill >= 0 {
		fmt.Fprintf(&b, `<th>%s level</th><th>%s XP</th>`, SkillNames[skill], SkillNames[skill])
	} else {
		b.WriteString(`<th>Total level</th><th>Total XP</th><th>Combat</th>`)
	}
	b.WriteString(`</tr></thead><tbody>`)
	for i, e := range entries {
		fmt.Fprintf(&b, `<tr><td>%d</td><td><a href="/player?name=%s">%s</a></td>`,
			i+1, template.URLQueryEscaper(e.Name), template.HTMLEscapeString(e.Name))
		if skill >= 0 {
			fmt.Fprintf(&b, `<td>%d</td><td>%s</td>`, e.Levels[skill], comma(int64(e.Experience[skill])))
		} else {
			fmt.Fprintf(&b, `<td>%d</td><td>%s</td><td>%d</td>`, e.TotalLevel, comma(e.TotalXP), e.Combat)
		}
		b.WriteString(`</tr>`)
	}
	b.WriteString(`</tbody></table></div>`)
	return b.String()
}

func comma(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	out := strings.Join(parts, ",")
	if neg {
		out = "-" + out
	}
	return out
}

func (h *handler) highscores(w http.ResponseWriter, r *http.Request) {
	skill := skillParam(r)
	entries, err := h.entries(skill)
	if err != nil {
		h.page(w, r, http.StatusInternalServerError, "Highscores", "<p>Highscores are unavailable.</p>")
		return
	}
	var b strings.Builder
	b.WriteString(`<h2>Highscores</h2><nav class="skills"><a href="/highscores">Overall</a>`)
	for i, name := range SkillNames {
		fmt.Fprintf(&b, ` <a href="/highscores?skill=%d">%s</a>`, i, name)
	}
	b.WriteString(`</nav>`)
	if skill >= 0 {
		fmt.Fprintf(&b, `<h3>%s</h3>`, SkillNames[skill])
	}
	b.WriteString(renderTable(entries, skill))
	h.page(w, r, http.StatusOK, "Highscores", template.HTML(b.String()))
}

func (h *handler) highscoresJSON(w http.ResponseWriter, r *http.Request) {
	entries, err := h.entries(skillParam(r))
	if err != nil {
		http.Error(w, `{"error":"highscores unavailable"}`, http.StatusInternalServerError)
		return
	}
	if entries == nil {
		entries = []Entry{}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"world": h.worldName(), "entries": entries})
}

func (h *handler) player(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" || h.seams.LoadSave == nil {
		h.page(w, r, http.StatusNotFound, "Player", "<p>Player not found.</p>")
		return
	}
	save, err := h.seams.LoadSave(name)
	if err != nil || save == nil {
		h.page(w, r, http.StatusNotFound, "Player", "<p>Player not found.</p>")
		return
	}
	e := entryFromSave(save)
	var b strings.Builder
	fmt.Fprintf(&b, `<h2>%s</h2><p>Total level %d · Total XP %s · Combat level %d</p>`,
		template.HTMLEscapeString(e.Name), e.TotalLevel, comma(e.TotalXP), e.Combat)
	b.WriteString(`<div class="scroll"><table><thead><tr><th>Skill</th><th>Level</th><th>XP</th></tr></thead><tbody>`)
	for i, skill := range SkillNames {
		fmt.Fprintf(&b, `<tr><td>%s</td><td>%d</td><td>%s</td></tr>`, skill, e.Levels[i], comma(int64(e.Experience[i])))
	}
	b.WriteString(`</tbody></table></div>`)
	h.page(w, r, http.StatusOK, e.Name, template.HTML(b.String()))
}

// --- account ---

func (h *handler) currentUser(r *http.Request) string {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || cookie.Value == "" {
		return ""
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	s, ok := h.sessions[cookie.Value]
	if !ok || time.Now().After(s.expires) {
		delete(h.sessions, cookie.Value)
		return ""
	}
	return s.username
}

func (h *handler) login(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		if h.currentUser(r) != "" {
			http.Redirect(w, r, "/account", http.StatusSeeOther)
			return
		}
		h.page(w, r, http.StatusOK, "Log in", loginForm(""))
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")
	key := clientIP(r) + "|" + strings.ToLower(username)
	if h.rateLimited(key) {
		h.page(w, r, http.StatusTooManyRequests, "Log in", loginForm("Too many failed attempts. Wait a few minutes and try again."))
		return
	}
	save, err := h.loadForAuth(username)
	if err != nil || save == nil || !persist.CheckPassword(password, save.PasswordHashWithSalt) {
		h.recordFail(key)
		h.page(w, r, http.StatusUnauthorized, "Log in", loginForm("Invalid username or password."))
		return
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	token := hex.EncodeToString(raw[:])
	h.mu.Lock()
	h.sessions[token] = session{username: save.DisplayName, expires: time.Now().Add(sessionTTL)}
	h.mu.Unlock()
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/",
		HttpOnly: true, SameSite: http.SameSiteLaxMode,
		MaxAge: int(sessionTTL.Seconds()),
	})
	http.Redirect(w, r, "/account", http.StatusSeeOther)
}

func (h *handler) loadForAuth(username string) (*persist.PlayerSave, error) {
	if h.seams.LoadSave == nil || username == "" || len(username) > 64 {
		return nil, fmt.Errorf("no save")
	}
	return h.seams.LoadSave(username)
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (h *handler) rateLimited(key string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	cutoff := time.Now().Add(-10 * time.Minute)
	kept := h.loginFails[key][:0]
	for _, t := range h.loginFails[key] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	h.loginFails[key] = kept
	return len(kept) >= 10
}

func (h *handler) recordFail(key string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.loginFails[key] = append(h.loginFails[key], time.Now())
}

func loginForm(errMsg string) template.HTML {
	var b strings.Builder
	b.WriteString(`<h2>Log in</h2><p>Use your in-game username and password. New accounts are created by logging in to the game first.</p>`)
	if errMsg != "" {
		b.WriteString(`<p class="error">` + template.HTMLEscapeString(errMsg) + `</p>`)
	}
	b.WriteString(`<form method="post" action="/login">
<label>Username <input name="username" autocomplete="username" required maxlength="64"></label>
<label>Password <input name="password" type="password" autocomplete="current-password" required maxlength="128"></label>
<button type="submit">Log in</button></form>`)
	return template.HTML(b.String())
}

func (h *handler) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		h.mu.Lock()
		delete(h.sessions, cookie.Value)
		h.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", HttpOnly: true, MaxAge: -1})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *handler) account(w http.ResponseWriter, r *http.Request) {
	user := h.currentUser(r)
	if user == "" {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	h.accountPage(w, r, user, "", "")
}

func (h *handler) accountPage(w http.ResponseWriter, r *http.Request, user, errMsg, okMsg string) {
	save, _ := h.loadForAuth(user)
	var b strings.Builder
	fmt.Fprintf(&b, `<h2>Account: %s</h2>`, template.HTMLEscapeString(user))
	if save != nil {
		e := entryFromSave(save)
		fmt.Fprintf(&b, `<p>Total level %d · Total XP %s · Combat level %d</p><p><a href="/player?name=%s">View highscores profile</a></p>`,
			e.TotalLevel, comma(e.TotalXP), e.Combat, template.URLQueryEscaper(e.Name))
		if save.CreationDate > 0 {
			fmt.Fprintf(&b, `<p>Account created %s</p>`, time.UnixMilli(save.CreationDate).Format("2 January 2006"))
		}
	}
	if errMsg != "" {
		b.WriteString(`<p class="error">` + template.HTMLEscapeString(errMsg) + `</p>`)
	}
	if okMsg != "" {
		b.WriteString(`<p class="ok">` + template.HTMLEscapeString(okMsg) + `</p>`)
	}
	b.WriteString(`<h3>Change password</h3>
<p>Log out of the game first; the change is refused while your character is online.</p>
<form method="post" action="/account/password">
<label>Current password <input name="current" type="password" autocomplete="current-password" required maxlength="128"></label>
<label>New password <input name="new" type="password" autocomplete="new-password" required minlength="4" maxlength="128"></label>
<label>Confirm new password <input name="confirm" type="password" autocomplete="new-password" required maxlength="128"></label>
<button type="submit">Change password</button></form>
<p><a href="/logout">Log out</a></p>`)
	h.page(w, r, http.StatusOK, "Account", template.HTML(b.String()))
}

func (h *handler) changePassword(w http.ResponseWriter, r *http.Request) {
	user := h.currentUser(r)
	if user == "" {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	current, next, confirm := r.FormValue("current"), r.FormValue("new"), r.FormValue("confirm")
	fail := func(msg string) { h.accountPage(w, r, user, msg, "") }
	if len(next) < 4 || len(next) > 128 {
		fail("New password must be 4-128 characters.")
		return
	}
	if next != confirm {
		fail("New passwords do not match.")
		return
	}
	if h.seams.IsOnline != nil && h.seams.IsOnline(user) {
		fail("Your character is online. Log out of the game, then change your password.")
		return
	}
	save, err := h.loadForAuth(user)
	if err != nil || save == nil || !persist.CheckPassword(current, save.PasswordHashWithSalt) {
		fail("Current password is incorrect.")
		return
	}
	hash, err := persist.HashPassword(next)
	if err != nil || h.seams.SaveSave == nil {
		fail("Password change is unavailable.")
		return
	}
	save.PasswordHashWithSalt = hash
	if err := h.seams.SaveSave(save, "website-password-change"); err != nil {
		fail("Could not save the new password.")
		return
	}
	// Invalidate other sessions for this account.
	cookie, _ := r.Cookie(sessionCookie)
	h.mu.Lock()
	for token, s := range h.sessions {
		if s.username == user && (cookie == nil || token != cookie.Value) {
			delete(h.sessions, token)
		}
	}
	h.mu.Unlock()
	h.accountPage(w, r, user, "", "Password changed. Use the new password next time you log in to the game.")
}

// --- layout ---

var layout = template.Must(template.New("layout").Parse(`<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} — {{.World}}</title>
<style>
body{margin:0;font-family:Georgia,serif;background:#1a1207;color:#e8dcc0}
header{background:linear-gradient(#3a2a12,#241a0a);border-bottom:3px solid #8a6d2f;padding:14px 16px}
header h1{margin:0;font-size:26px;color:#ffcf5c;letter-spacing:1px}
nav.main{margin-top:8px} nav.main a{color:#e8dcc0;margin-right:16px;text-decoration:none;font-weight:bold}
nav.main a:hover{color:#ffcf5c}
main{max-width:860px;margin:0 auto;padding:16px}
section,.post{background:#2b1f0e;border:1px solid #8a6d2f;border-radius:6px;padding:14px 16px;margin:0 0 16px}
h2,h3,h4{color:#ffcf5c} a{color:#ffcf5c}
.hero{text-align:center} .online{font-size:18px}
.meta{color:#b8a67f;font-size:14px}
.scroll{overflow-x:auto} table{border-collapse:collapse;width:100%}
th,td{padding:6px 10px;text-align:left;border-bottom:1px solid #55431f}
th{color:#ffcf5c}
nav.skills a{margin-right:10px;line-height:1.9}
form label{display:block;margin:12px 0}
input{display:block;width:100%;max-width:340px;padding:10px;margin-top:4px;border-radius:4px;border:1px solid #8a6d2f;background:#17100a;color:#e8dcc0;font-size:16px}
button{background:#8a6d2f;color:#17100a;border:0;border-radius:4px;padding:11px 22px;font-size:16px;font-weight:bold;cursor:pointer}
.error{color:#ff8a7a} .ok{color:#9fe89f}
footer{text-align:center;color:#b8a67f;padding:18px;font-size:14px}
</style></head><body>
<header><h1>{{.World}}</h1>
<nav class="main"><a href="/">Home</a><a href="/play/">Play</a><a href="/news">News</a><a href="/highscores">Highscores</a>{{if .User}}<a href="/account">Account ({{.User}})</a><a href="/logout">Log out</a>{{else}}<a href="/login">Log in</a>{{end}}</nav>
</header><main>{{.Body}}</main>
<footer>{{.World}} — fan-made private server. Not affiliated with Jagex.</footer>
</body></html>`))

func (h *handler) page(w http.ResponseWriter, r *http.Request, status int, title string, body template.HTML) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = layout.Execute(w, map[string]any{
		"Title": title, "World": h.worldName(), "Body": body, "User": h.currentUser(r),
	})
}
