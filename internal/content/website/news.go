package website

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Post is one news post. JSON posts are written by WorldAdmin;
// Markdown posts are dropped into the news directory by hand
// (first "# Title" line, rest is the body, file mtime is the date).
type Post struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Author    string    `json:"author,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// NewsStore is the file-backed news directory (data/news).
type NewsStore struct {
	Dir string
}

// List returns all posts, newest first. A missing directory is an
// empty list; unreadable/malformed files are skipped.
func (n *NewsStore) List() ([]Post, error) {
	entries, err := os.ReadDir(n.Dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var posts []Post
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		path := filepath.Join(n.Dir, entry.Name())
		switch strings.ToLower(filepath.Ext(entry.Name())) {
		case ".json":
			raw, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			var post Post
			if json.Unmarshal(raw, &post) != nil || post.Title == "" {
				continue
			}
			if post.ID == "" {
				post.ID = strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
			}
			posts = append(posts, post)
		case ".md":
			raw, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			post := parseMarkdownPost(entry.Name(), string(raw))
			if info, err := entry.Info(); err == nil {
				post.CreatedAt = info.ModTime()
			}
			posts = append(posts, post)
		}
	}
	sort.Slice(posts, func(i, j int) bool {
		return posts[i].CreatedAt.After(posts[j].CreatedAt)
	})
	return posts, nil
}

func parseMarkdownPost(filename, raw string) Post {
	title := strings.TrimSuffix(filename, filepath.Ext(filename))
	body := strings.TrimSpace(raw)
	if strings.HasPrefix(body, "#") {
		if line, rest, ok := strings.Cut(body, "\n"); ok {
			title = strings.TrimSpace(strings.TrimPrefix(line, "#"))
			body = strings.TrimSpace(rest)
		}
	}
	return Post{ID: "md:" + filename, Title: title, Body: body}
}

// Add writes a new JSON post and returns it.
func (n *NewsStore) Add(title, body, author string) (Post, error) {
	title = strings.TrimSpace(title)
	body = strings.TrimSpace(body)
	if title == "" || len(title) > 200 {
		return Post{}, fmt.Errorf("title must be 1-200 characters")
	}
	if body == "" || len(body) > 20000 {
		return Post{}, fmt.Errorf("body must be 1-20000 characters")
	}
	if err := os.MkdirAll(n.Dir, 0o755); err != nil {
		return Post{}, err
	}
	var suffix [4]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return Post{}, err
	}
	now := time.Now().UTC()
	post := Post{
		ID:        now.Format("20060102-150405") + "-" + hex.EncodeToString(suffix[:]),
		Title:     title,
		Body:      body,
		Author:    strings.TrimSpace(author),
		CreatedAt: now,
	}
	raw, err := json.MarshalIndent(post, "", "  ")
	if err != nil {
		return Post{}, err
	}
	path := filepath.Join(n.Dir, post.ID+".json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return Post{}, err
	}
	if err := os.Rename(tmp, path); err != nil {
		return Post{}, err
	}
	return post, nil
}

// Delete removes a JSON post by id. Markdown posts are removed by
// deleting the file; Delete refuses ids that could escape Dir.
func (n *NewsStore) Delete(id string) error {
	if id == "" || strings.ContainsAny(id, `/\`) || strings.HasPrefix(id, "md:") {
		return fmt.Errorf("invalid post id")
	}
	return os.Remove(filepath.Join(n.Dir, id+".json"))
}
