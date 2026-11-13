package routes

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"wildan-news-backend/internal/database"
	"wildan-news-backend/internal/middleware"
	"wildan-news-backend/internal/models"
)

type newsTestApp struct {
	app *fiber.App
	db  *gorm.DB
}

func setupNewsTest(t *testing.T) newsTestApp {
	t.Helper()
	t.Setenv("JWT_SECRET", "news-workflow-test-secret-at-least-32-characters")
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "news.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.User{}, &models.Category{}, &models.News{}, &models.NewsImage{}, &models.Notification{}, &models.Regency{}, &models.History{}); err != nil {
		t.Fatal(err)
	}
	previous := database.DB
	database.DB = db
	t.Cleanup(func() {
		database.DB = previous
		sqlDB, err := db.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	})
	for _, user := range []models.User{
		{ID: 1, Name: "Penulis Satu", Role: "penulis"},
		{ID: 2, Name: "Penulis Dua", Role: "penulis"},
		{ID: 3, Name: "Editor", Role: "editor"},
		{ID: 4, Name: "Admin", Role: "admin"},
		{ID: 5, Name: "Member", Role: "member"},
	} {
		// Empty emails prevent test requests from sending notifications over SMTP.
		user.Email = fmt.Sprintf("user-%d", user.ID)
		if err := db.Create(&user).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Model(&models.User{}).Where("id > 0").Update("email", nil).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.Category{ID: 1, Name: "Lokal", Slug: "lokal"}).Error; err != nil {
		t.Fatal(err)
	}
	app := fiber.New()
	SetupRoutes(app)
	return newsTestApp{app: app, db: db}
}

func (env newsTestApp) news(t *testing.T, status string, authorID uint) models.News {
	t.Helper()
	var count int64
	if err := env.db.Model(&models.News{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	n := models.News{Title: "Berita " + status, Content: "Isi berita", AuthorID: authorID, CategoryID: 1, Status: status, SourceURL: fmt.Sprintf("test-%d", count+1)}
	if err := env.db.Create(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func (env newsTestApp) request(t *testing.T, method, path, role string, userID uint, payload any) (int, []byte) {
	t.Helper()
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(data)
	}
	req := httptest.NewRequest(method, path, body)
	req.Header.Set("Content-Type", "application/json")
	if role != "" {
		token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"user_id": userID, "role": role, "exp": time.Now().Add(time.Hour).Unix()})
		signed, err := token.SignedString(middleware.GetJWTSecret())
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+signed)
	}
	res, err := env.app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, data
}

func newsList(t *testing.T, data []byte) []models.NewsResponse {
	t.Helper()
	var result struct {
		Success bool                  `json:"success"`
		Data    []models.NewsResponse `json:"data"`
	}
	if err := json.Unmarshal(data, &result); err != nil || !result.Success || result.Data == nil {
		t.Fatalf("expected successful news array, got %s (error %v)", data, err)
	}
	return result.Data
}

func TestNewsPublicReadsOnlyPublished(t *testing.T) {
	env := setupNewsTest(t)
	published := env.news(t, "published", 1)
	for _, status := range []string{"draft", "pending", "revision", "invalid"} {
		n := env.news(t, status, 1)
		code, data := env.request(t, http.MethodGet, fmt.Sprintf("/api/v1/news/%d", n.ID), "", 0, nil)
		if code != http.StatusNotFound {
			t.Errorf("%s detail: expected 404, got %d: %s", status, code, data)
		}
		var saved models.News
		env.db.First(&saved, n.ID)
		if saved.Views != 0 {
			t.Errorf("hidden %s news accumulated views", status)
		}
	}
	for _, path := range []string{"/api/v1/news", "/api/v1/news?q=Berita", "/api/v1/news?status=draft", "/api/v1/news/category/lokal"} {
		code, data := env.request(t, http.MethodGet, path, "", 0, nil)
		if code != http.StatusOK {
			t.Fatalf("%s returned %d: %s", path, code, data)
		}
		list := newsList(t, data)
		if len(list) != 1 || list[0].ID != published.ID {
			t.Errorf("%s leaked non-published news: %s", path, data)
		}
	}
	code, data := env.request(t, http.MethodGet, fmt.Sprintf("/api/v1/news/%d", published.ID), "", 0, nil)
	if code != http.StatusOK {
		t.Fatalf("published detail returned %d: %s", code, data)
	}
	var saved models.News
	env.db.First(&saved, published.ID)
	if saved.Views != 1 || saved.Status != "published" {
		t.Fatalf("published detail did not increment views safely: %+v", saved)
	}
}

func TestNewsPublicEmptyLists(t *testing.T) {
	env := setupNewsTest(t)
	env.news(t, "pending", 1)
	for _, path := range []string{"/api/v1/news", "/api/v1/news/category/lokal", "/api/v1/news?q=missing"} {
		_, data := env.request(t, http.MethodGet, path, "", 0, nil)
		if list := newsList(t, data); len(list) != 0 {
			t.Fatalf("expected empty array for %s: %s", path, data)
		}
	}
}

func TestNewsManagementListRequiresModerator(t *testing.T) {
	env := setupNewsTest(t)
	for _, status := range []string{"draft", "pending", "revision", "published"} {
		env.news(t, status, 1)
	}
	for _, tc := range []struct {
		role string
		id   uint
		want int
	}{{"", 0, 401}, {"member", 5, 403}, {"penulis", 1, 403}, {"editor", 3, 200}, {"admin", 4, 200}} {
		code, data := env.request(t, http.MethodGet, "/api/v1/news/all", tc.role, tc.id, nil)
		if code != tc.want {
			t.Errorf("%s management list: got %d, want %d: %s", tc.role, code, tc.want, data)
		} else if code == 200 && len(newsList(t, data)) != 4 {
			t.Errorf("moderator cannot see every status: %s", data)
		}
	}
}

func TestNewsWriterCannotBypassReview(t *testing.T) {
	for _, target := range []string{"published", "revision", "invalid"} {
		t.Run("create-"+target, func(t *testing.T) {
			env := setupNewsTest(t)
			code, data := env.request(t, http.MethodPost, "/api/v1/news", "penulis", 1, fiber.Map{"title": "Berita", "content": "Isi", "category_id": 1, "status": target})
			if code < 400 || code >= 500 {
				t.Fatalf("writer created %s news: %d %s", target, code, data)
			}
			var count int64
			env.db.Model(&models.News{}).Count(&count)
			if count != 0 {
				t.Fatal("rejected create persisted news")
			}
		})
	}
	for _, suffix := range []string{"", "/status"} {
		for _, tc := range []struct {
			name, current, target string
			authorID              uint
		}{{"own-publish", "draft", "published", 1}, {"other-submit", "draft", "pending", 2}, {"pending-edit", "pending", "draft", 1}, {"published-edit", "published", "draft", 1}, {"invalid-status", "draft", "invalid", 1}} {
			t.Run(tc.name+suffix, func(t *testing.T) {
				env := setupNewsTest(t)
				n := env.news(t, tc.current, tc.authorID)
				code, data := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/news/%d%s", n.ID, suffix), "penulis", 1, fiber.Map{"title": "Changed", "content": "Changed", "status": tc.target, "images": []string{"new.jpg"}})
				if code < 400 || code >= 500 {
					t.Fatalf("writer bypassed moderation: %d %s", code, data)
				}
				var saved models.News
				env.db.Preload("Images").First(&saved, n.ID)
				if saved.Status != tc.current || saved.Title != n.Title || len(saved.Images) != 0 {
					t.Fatalf("rejected request changed news: %+v", saved)
				}
			})
		}
	}
}

func TestNewsSubmissionRevisionAndPublication(t *testing.T) {
	for _, reviewSuffix := range []string{"/status", ""} {
		t.Run("review"+reviewSuffix, func(t *testing.T) {
			env := setupNewsTest(t)
			code, data := env.request(t, http.MethodPost, "/api/v1/news", "penulis", 1, fiber.Map{"title": "Berita Baru", "content": "Isi berita", "category_id": 1, "status": "pending", "images": []string{"photo.jpg"}, "image_captions": []string{"Foto berita"}})
			if code != http.StatusCreated {
				t.Fatalf("submission failed: %d %s", code, data)
			}
			var n models.News
			env.db.First(&n)
			_, data = env.request(t, http.MethodGet, "/api/v1/news/pending", "editor", 3, nil)
			var pending struct {
				Data []models.News `json:"data"`
			}
			if err := json.Unmarshal(data, &pending); err != nil || len(pending.Data) != 1 || pending.Data[0].ID != n.ID {
				t.Fatalf("submitted news not in review queue: %s", data)
			}
			_, data = env.request(t, http.MethodGet, "/api/v1/news", "", 0, nil)
			if len(newsList(t, data)) != 0 {
				t.Fatal("pending news appeared publicly")
			}
			path := fmt.Sprintf("/api/v1/news/%d%s", n.ID, reviewSuffix)
			code, data = env.request(t, http.MethodPut, path, "editor", 3, fiber.Map{"title": n.Title, "content": n.Content, "category_id": 1, "status": "revision", "message": "Lengkapi sumber berita"})
			if code != http.StatusOK {
				t.Fatalf("revision failed: %d %s", code, data)
			}
			code, data = env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/news/%d", n.ID), "penulis", 1, fiber.Map{"title": "Berita Diperbaiki", "content": "Isi diperbaiki", "category_id": 1, "status": "pending"})
			if code != http.StatusOK {
				t.Fatalf("resubmission failed: %d %s", code, data)
			}
			code, data = env.request(t, http.MethodPut, path, "editor", 3, fiber.Map{"title": "Berita Diperbaiki", "content": "Isi diperbaiki", "category_id": 1, "status": "published"})
			if code != http.StatusOK {
				t.Fatalf("approval failed: %d %s", code, data)
			}
			for _, publicPath := range []string{"/api/v1/news", "/api/v1/news/category/lokal"} {
				_, data = env.request(t, http.MethodGet, publicPath, "", 0, nil)
				list := newsList(t, data)
				if len(list) != 1 || list[0].ID != n.ID || list[0].Judul != "Berita Diperbaiki" || len(list[0].Images) != 1 || list[0].ImageCaptions[0] != "Foto berita" {
					t.Fatalf("approved news missing or damaged: %s", data)
				}
			}
			var saved models.News
			env.db.First(&saved, n.ID)
			if saved.PublishedAt == nil || saved.Status != "published" {
				t.Fatalf("publication approval was not persisted: %+v", saved)
			}
			var notices []models.Notification
			env.db.Where("user_id = ? AND title = ?", 1, "Artikel Diterbitkan").Find(&notices)
			if len(notices) != 1 {
				t.Fatalf("expected approval notification, got %d", len(notices))
			}
		})
	}
}

func TestNewsModeratorRejectsInvalidTransitions(t *testing.T) {
	for _, role := range []string{"editor", "admin"} {
		for _, suffix := range []string{"", "/status"} {
			for _, tc := range []struct{ current, target, message string }{{"draft", "published", ""}, {"pending", "revision", " "}, {"pending", "invalid", ""}} {
				t.Run(role+suffix+tc.current+tc.target, func(t *testing.T) {
					env := setupNewsTest(t)
					n := env.news(t, tc.current, 1)
					userID := uint(3)
					if role == "admin" {
						userID = 4
					}
					code, data := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/news/%d%s", n.ID, suffix), role, userID, fiber.Map{"title": n.Title, "content": n.Content, "status": tc.target, "message": tc.message})
					if code < 400 || code >= 500 {
						t.Fatalf("invalid review accepted: %d %s", code, data)
					}
					var saved models.News
					env.db.First(&saved, n.ID)
					if saved.Status != tc.current {
						t.Fatalf("invalid review changed status to %s", saved.Status)
					}
				})
			}
		}
	}
}

func TestNewsApprovalOfOldDraftIsNewest(t *testing.T) {
	env := setupNewsTest(t)
	draft := env.news(t, "pending", 1)
	env.db.Model(&draft).Update("created_at", time.Now().Add(-48*time.Hour))
	env.news(t, "published", 2)
	code, data := env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/news/%d/status", draft.ID), "admin", 4, fiber.Map{"status": "published"})
	if code != http.StatusOK {
		t.Fatalf("approval failed: %d %s", code, data)
	}
	_, data = env.request(t, http.MethodGet, "/api/v1/news", "", 0, nil)
	list := newsList(t, data)
	if len(list) != 2 || list[0].ID != draft.ID {
		t.Fatalf("newly approved old draft not newest: %s", data)
	}
}

func TestNewsDraftSubmissionAndWriterIsolation(t *testing.T) {
	env := setupNewsTest(t)
	code, data := env.request(t, http.MethodPost, "/api/v1/news", "penulis", 1, fiber.Map{"title": "Draft", "content": "Isi", "category_id": 1, "author_id": 2})
	if code != http.StatusCreated {
		t.Fatalf("draft creation failed: %d %s", code, data)
	}
	var draft models.News
	env.db.First(&draft)
	if draft.Status != "draft" || draft.AuthorID != 1 || draft.PublishedAt != nil {
		t.Fatalf("default draft or author ownership is incorrect: %+v", draft)
	}
	env.news(t, "draft", 2)
	_, data = env.request(t, http.MethodGet, "/api/v1/news/mine", "penulis", 1, nil)
	var mine struct {
		Data []models.News `json:"data"`
	}
	if err := json.Unmarshal(data, &mine); err != nil || len(mine.Data) != 1 || mine.Data[0].ID != draft.ID {
		t.Fatalf("writer history leaked another author's draft: %s", data)
	}
	code, data = env.request(t, http.MethodPut, fmt.Sprintf("/api/v1/news/%d/status", draft.ID), "penulis", 1, fiber.Map{"status": "pending"})
	if code != http.StatusOK {
		t.Fatalf("draft submission failed: %d %s", code, data)
	}
	var notices int64
	env.db.Model(&models.Notification{}).Where("news_id = ? AND user_id IN ?", draft.ID, []uint{3, 4}).Count(&notices)
	if notices != 2 {
		t.Fatalf("expected submission notification for editor and admin, got %d", notices)
	}
	for _, role := range []string{"penulis", "editor", "admin"} {
		code, data = env.request(t, http.MethodPost, "/api/v1/news", role, 1, fiber.Map{"title": "Bypass", "status": "published"})
		if code < 400 || code >= 500 {
			t.Fatalf("%s created published news without review: %d %s", role, code, data)
		}
	}
	code, data = env.request(t, http.MethodPost, "/api/v1/news", "penulis", 999, fiber.Map{"title": "Stale identity"})
	if code != http.StatusUnauthorized {
		t.Fatalf("missing author fell back to someone else's identity: %d %s", code, data)
	}
}

func TestNewsReaderHistoriesHideUnpublishedNews(t *testing.T) {
	env := setupNewsTest(t)
	for _, status := range []string{"draft", "pending", "revision", "published"} {
		n := env.news(t, status, 1)
		for _, activity := range []string{"read", "bookmark"} {
			code, data := env.request(t, http.MethodPost, "/api/v1/histories", "member", 5, fiber.Map{"news_id": n.ID, "activity_type": activity})
			if status == "published" && code != http.StatusOK {
				t.Fatalf("published news history failed: %d %s", code, data)
			}
			if status != "published" && code != http.StatusNotFound {
				t.Fatalf("hidden news can be read/bookmarked: %d %s", code, data)
			}
		}
		if status == "published" {
			env.db.Model(&n).Update("status", "draft")
		}
	}
	code, data := env.request(t, http.MethodGet, "/api/v1/histories", "member", 5, nil)
	var result struct {
		Data []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(data, &result); err != nil || code != http.StatusOK || result.Data == nil || len(result.Data) != 0 {
		t.Fatalf("withdrawn news remains visible in reader histories: %d %s", code, data)
	}
}

func TestNewsImageFailureRollsBackWrite(t *testing.T) {
	env := setupNewsTest(t)
	n := env.news(t, "draft", 1)
	if err := env.db.Migrator().DropTable(&models.NewsImage{}); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{http.MethodPost, http.MethodPut} {
		path := "/api/v1/news"
		if method == http.MethodPut {
			path += fmt.Sprintf("/%d", n.ID)
		}
		code, data := env.request(t, method, path, "penulis", 1, fiber.Map{"title": "Changed", "content": "Changed", "category_id": 1, "status": "pending", "images": []string{"photo.jpg"}})
		if code != http.StatusInternalServerError {
			t.Errorf("image write failure returned success: %d %s", code, data)
		}
	}
	var saved models.News
	env.db.First(&saved, n.ID)
	var count int64
	env.db.Model(&models.News{}).Count(&count)
	if count != 1 || saved.Title != n.Title || saved.Status != n.Status {
		t.Fatalf("failed image write partially persisted news: count=%d news=%+v", count, saved)
	}
}
