package website

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"osrs-go-server/internal/persist"
)

func testSave(t *testing.T, name, password string, attackXP int) *persist.PlayerSave {
	t.Helper()
	hash, err := persist.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	save := &persist.PlayerSave{
		DisplayName:          name,
		PasswordHashWithSalt: hash,
		Skills:               persist.DefaultSkills(),
	}
	save.Skills.MaxLevel[0] = 50
	save.Skills.Experience[0] = attackXP
	return save
}

func testHandler(t *testing.T) (http.Handler, map[string]*persist.PlayerSave, *bool) {
	t.Helper()
	saves := map[string]*persist.PlayerSave{
		"alice": testSave(t, "Alice", "wonderland", 100000),
		"bob":   testSave(t, "Bob", "builder", 5000),
	}
	online := false
	h := NewHandler(Seams{
		WorldName:     "Test World",
		NewsDir:       t.TempDir(),
		PlayersOnline: func() int { return 3 },
		ListSaves: func() ([]*persist.PlayerSave, error) {
			var out []*persist.PlayerSave
			for _, s := range saves {
				out = append(out, s)
			}
			return out, nil
		},
		LoadSave: func(username string) (*persist.PlayerSave, error) {
			if s, ok := saves[strings.ToLower(username)]; ok {
				return s, nil
			}
			return nil, persist.ErrSaveNotFound
		},
		SaveSave: func(save *persist.PlayerSave, reason string) error {
			saves[strings.ToLower(save.DisplayName)] = save
			return nil
		},
		IsOnline: func(username string) bool { return online },
	})
	return h, saves, &online
}

func get(h http.Handler, path string, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func postForm(h http.Handler, path string, form url.Values, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHomeAndHighscores(t *testing.T) {
	h, _, _ := testHandler(t)
	rec := get(h, "/", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Test World") ||
		!strings.Contains(rec.Body.String(), "3 player(s) online") ||
		!strings.Contains(rec.Body.String(), "Alice") {
		t.Fatalf("home: %d %s", rec.Code, rec.Body.String())
	}
	rec = get(h, "/highscores?skill=Attack", nil)
	body := rec.Body.String()
	if strings.Index(body, "Alice") > strings.Index(body, "Bob") {
		t.Fatalf("attack highscores order wrong: %s", body)
	}
	rec = get(h, "/player?name=Alice", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "100,000") {
		t.Fatalf("player: %d %s", rec.Code, rec.Body.String())
	}
	if rec := get(h, "/player?name=Nobody", nil); rec.Code != 404 {
		t.Fatalf("missing player code %d", rec.Code)
	}
	rec = get(h, "/api/highscores.json", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"Alice"`) {
		t.Fatalf("json: %d %s", rec.Code, rec.Body.String())
	}
}

func TestLoginAndPasswordChange(t *testing.T) {
	h, saves, online := testHandler(t)
	if rec := postForm(h, "/login", url.Values{"username": {"Alice"}, "password": {"wrong"}}, nil); rec.Code != 401 {
		t.Fatalf("bad login code %d", rec.Code)
	}
	rec := postForm(h, "/login", url.Values{"username": {"Alice"}, "password": {"wonderland"}}, nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("login code %d", rec.Code)
	}
	var cookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookie {
			cookie = c
		}
	}
	if cookie == nil || !cookie.HttpOnly {
		t.Fatal("no HttpOnly session cookie")
	}
	if rec := get(h, "/account", cookie); rec.Code != 200 {
		t.Fatalf("account code %d", rec.Code)
	}
	// Refused while online.
	*online = true
	rec = postForm(h, "/account/password", url.Values{
		"current": {"wonderland"}, "new": {"newpass"}, "confirm": {"newpass"},
	}, cookie)
	if !strings.Contains(rec.Body.String(), "online") {
		t.Fatalf("online change not refused: %s", rec.Body.String())
	}
	*online = false
	// Wrong current refused.
	rec = postForm(h, "/account/password", url.Values{
		"current": {"nope"}, "new": {"newpass"}, "confirm": {"newpass"},
	}, cookie)
	if !strings.Contains(rec.Body.String(), "incorrect") {
		t.Fatalf("wrong current not refused: %s", rec.Body.String())
	}
	// Success: hash updated, new password verifies, old does not.
	rec = postForm(h, "/account/password", url.Values{
		"current": {"wonderland"}, "new": {"newpass"}, "confirm": {"newpass"},
	}, cookie)
	if !strings.Contains(rec.Body.String(), "Password changed") {
		t.Fatalf("change failed: %s", rec.Body.String())
	}
	stored := saves["alice"].PasswordHashWithSalt
	if !persist.CheckPassword("newpass", stored) || persist.CheckPassword("wonderland", stored) {
		t.Fatal("stored hash does not match new password only")
	}
	// Account requires login.
	if rec := get(h, "/account", nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("anon account code %d", rec.Code)
	}
}

func TestNewsStore(t *testing.T) {
	dir := t.TempDir()
	store := &NewsStore{Dir: dir}
	post, err := store.Add("Launch <b>day</b>", "Hello\n\nWorld", "Tyler")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hand.md"), []byte("# Hand post\n\nBody text"), 0o644); err != nil {
		t.Fatal(err)
	}
	posts, err := store.List()
	if err != nil || len(posts) != 2 {
		t.Fatalf("list %v %v", posts, err)
	}
	if _, err := store.Add("", "x", ""); err == nil {
		t.Fatal("empty title accepted")
	}
	if err := store.Delete("../escape"); err == nil {
		t.Fatal("path escape accepted")
	}
	if err := store.Delete(post.ID); err != nil {
		t.Fatal(err)
	}
	posts, _ = store.List()
	if len(posts) != 1 || posts[0].Title != "Hand post" {
		t.Fatalf("after delete: %+v", posts)
	}
}

func TestNewsEscapedOnHome(t *testing.T) {
	h, _, _ := testHandler(t)
	// Seed via the handler's store dir through a fresh handler.
	dir := t.TempDir()
	store := &NewsStore{Dir: dir}
	if _, err := store.Add("<script>alert(1)</script>", "body", ""); err != nil {
		t.Fatal(err)
	}
	h = NewHandler(Seams{WorldName: "W", NewsDir: dir})
	body := get(h, "/", nil).Body.String()
	if strings.Contains(body, "<script>alert") || !strings.Contains(body, "&lt;script&gt;") {
		t.Fatalf("news title not escaped: %s", body)
	}
}
