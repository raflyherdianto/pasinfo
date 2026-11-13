package handlers

import (
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
	"wildan-news-backend/internal/database"
	"wildan-news-backend/internal/models"
	"wildan-news-backend/internal/utils"
)

func GetNews(c *fiber.Ctx) error {
	return listNews(c, true)
}

func GetAllNews(c *fiber.Ctx) error {
	return listNews(c, false)
}

func listNews(c *fiber.Ctx, publishedOnly bool) error {
	var news []models.News
	query := database.DB.Preload("Author").Preload("Category").Preload("Images")
	if publishedOnly {
		query = query.Where("status = ?", "published").Order("COALESCE(published_at, created_at) DESC").Order("id DESC")
	} else {
		query = query.Order("created_at DESC").Order("id DESC")
	}

	q := c.Query("q")
	if q != "" {
		query = query.Where("LOWER(title) LIKE ?", "%"+strings.ToLower(q)+"%")
	}

	if err := query.Find(&news).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"success": false, "message": "Failed to fetch news"})
	}

	response := make([]models.NewsResponse, 0, len(news))
	for _, n := range news {
		var imgPaths []string
		var imgCaptions []string
		for _, img := range n.Images {
			imgPaths = append(imgPaths, img.ImagePath)
			imgCaptions = append(imgCaptions, img.ImageCaption)
		}
		response = append(response, models.NewsResponse{
			ID:            n.ID,
			Judul:         n.Title,
			Kategori:      n.Category.Name,
			Konten:        n.Content,
			ProvinceID:    n.ProvinceID,
			RegencyID:     n.RegencyID,
			DistrictID:    n.DistrictID,
			VillageID:     n.VillageID,
			Images:        imgPaths,
			ImageCaptions: imgCaptions,
			Penulis:       formatAuthorName(n),
			Waktu:         formatWaktuWIB(n.CreatedAt),
			SourceURL:     n.SourceURL,
			Source:        n.Source,
			Status:        n.Status,
			Views:         n.Views,
			Kota:          getRegencyName(n.RegencyID),
			CreatedAt:     n.CreatedAt,
			UpdatedAt:     n.UpdatedAt,
			WaktuUpdate:   formatWaktuWIB(n.UpdatedAt),
		})
	}

	return c.JSON(fiber.Map{
		"success": true,
		"data":    response,
	})
}

func GetNewsByCategory(c *fiber.Ctx) error {
	category := c.Params("category")
	var cat models.Category
	if err := database.DB.Where("slug = ? OR name = ?", category, category).First(&cat).Error; err != nil {
		return c.Status(404).JSON(fiber.Map{"success": false, "message": "Category not found"})
	}

	var news []models.News
	if err := database.DB.Preload("Author").Preload("Category").Preload("Images").
		Where("category_id = ? AND status = ?", cat.ID, "published").
		Order("COALESCE(published_at, created_at) DESC").Order("id DESC").Find(&news).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"success": false, "message": "Failed to fetch news"})
	}

	response := make([]models.NewsResponse, 0, len(news))
	for _, n := range news {
		var imgPaths []string
		var imgCaptions []string
		for _, img := range n.Images {
			imgPaths = append(imgPaths, img.ImagePath)
			imgCaptions = append(imgCaptions, img.ImageCaption)
		}
		response = append(response, models.NewsResponse{
			ID:            n.ID,
			Judul:         n.Title,
			Kategori:      n.Category.Name,
			Konten:        n.Content,
			ProvinceID:    n.ProvinceID,
			RegencyID:     n.RegencyID,
			DistrictID:    n.DistrictID,
			VillageID:     n.VillageID,
			Images:        imgPaths,
			ImageCaptions: imgCaptions,
			Penulis:       formatAuthorName(n),
			Waktu:         formatWaktuWIB(n.CreatedAt),
			SourceURL:     n.SourceURL,
			Source:        n.Source,
			Status:        n.Status,
			Views:         n.Views,
			Kota:          getRegencyName(n.RegencyID),
			CreatedAt:     n.CreatedAt,
			UpdatedAt:     n.UpdatedAt,
			WaktuUpdate:   formatWaktuWIB(n.UpdatedAt),
		})
	}

	return c.JSON(fiber.Map{
		"success": true,
		"data":    response,
	})
}

func GetNewsDetail(c *fiber.Ctx) error {
	id := c.Params("id")
	var n models.News
	result := database.DB.Preload("Author").Preload("Category").Preload("Images").Where("status = ?", "published").First(&n, id)
	if result.Error != nil {
		return c.Status(404).JSON(fiber.Map{
			"success": false,
			"message": "News not found",
		})
	}

	if err := database.DB.Model(&models.News{}).Where("id = ? AND status = ?", n.ID, "published").
		UpdateColumn("views", gorm.Expr("views + 1")).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"success": false, "message": "Failed to update news views"})
	}
	n.Views++

	var imgPaths []string
	var imgCaptions []string
	for _, img := range n.Images {
		imgPaths = append(imgPaths, img.ImagePath)
		imgCaptions = append(imgCaptions, img.ImageCaption)
	}

	response := models.NewsResponse{
		ID:            n.ID,
		Judul:         n.Title,
		Kategori:      n.Category.Name,
		Konten:        n.Content,
		ProvinceID:    n.ProvinceID,
		RegencyID:     n.RegencyID,
		DistrictID:    n.DistrictID,
		VillageID:     n.VillageID,
		Images:        imgPaths,
		ImageCaptions: imgCaptions,
		Penulis:       formatAuthorName(n),
		Waktu:         formatWaktuWIB(n.CreatedAt),
		SourceURL:     n.SourceURL,
		Source:        n.Source,
		Status:        n.Status,
		Views:         n.Views,
		Kota:          getRegencyName(n.RegencyID),
		CreatedAt:     n.CreatedAt,
		UpdatedAt:     n.UpdatedAt,
		WaktuUpdate:   formatWaktuWIB(n.UpdatedAt),
	}

	return c.JSON(fiber.Map{
		"success": true,
		"data":    response,
	})
}

func formatAuthorName(n models.News) string {
	if strings.TrimSpace(n.Author.Name) != "" {
		return strings.TrimSpace(n.Author.Name)
	}
	if strings.TrimSpace(n.Source) != "" {
		return strings.TrimSpace(n.Source)
	}
	return "Redaksi Pasinfo"
}

// helper to format time to WIB
func formatWaktuWIB(t time.Time) string {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err == nil {
		t = t.In(loc)
	} else {
		t = t.Add(7 * time.Hour)
	}

	months := []string{
		"", "Januari", "Februari", "Maret", "April", "Mei", "Juni",
		"Juli", "Agustus", "September", "Oktober", "November", "Desember",
	}

	return fmt.Sprintf("%d %s %d, %02d:%02d WIB", t.Day(), months[t.Month()], t.Year(), t.Hour(), t.Minute())
}

func getRegencyName(regencyID string) string {
	if regencyID == "" {
		return "PASURUAN"
	}
	var reg models.Regency
	if database.DB.Where("code = ?", regencyID).First(&reg).Error == nil {
		name := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(reg.Name, "KABUPATEN ", ""), "KOTA ", ""))
		return strings.ToUpper(name)
	}
	return "PASURUAN"
}

type CreateNewsRequest struct {
	Title         string   `json:"title"`
	Content       string   `json:"content"`
	CategoryID    uint     `json:"category_id"`
	ProvinceID    string   `json:"province_id"`
	RegencyID     string   `json:"regency_id"`
	DistrictID    string   `json:"district_id"`
	VillageID     string   `json:"village_id"`
	Images        []string `json:"images"`
	ImageCaptions []string `json:"image_captions"`
	AuthorID      uint     `json:"author_id"`
	Status        string   `json:"status"`
}

func validateNewsChange(c *fiber.Ctx, news models.News, target, message string) *fiber.Error {
	if target != "draft" && target != "pending" && target != "revision" && target != "published" {
		return fiber.NewError(400, "Status berita tidak valid")
	}

	role, _ := c.Locals("role").(string)
	if role == "penulis" {
		userID, _ := c.Locals("user_id").(float64)
		if news.AuthorID != uint(userID) {
			return fiber.NewError(403, "Anda hanya dapat mengubah berita milik sendiri")
		}
		if target != "draft" && target != "pending" {
			return fiber.NewError(403, "Berita harus diverifikasi editor sebelum diterbitkan")
		}
		if news.Status != "" && news.Status != "draft" && news.Status != "revision" {
			return fiber.NewError(409, "Berita yang sedang direview atau sudah terbit tidak dapat diubah penulis")
		}
		return nil
	}
	if role != "editor" && role != "admin" {
		return fiber.NewError(403, "Hanya editor atau admin yang dapat memoderasi berita")
	}
	if target != news.Status {
		if target == "published" && news.Status != "pending" {
			return fiber.NewError(409, "Hanya berita yang menunggu review dapat disetujui")
		}
		if target == "revision" {
			if news.Status != "pending" {
				return fiber.NewError(409, "Hanya berita yang menunggu review dapat dikembalikan untuk revisi")
			}
			if strings.TrimSpace(message) == "" {
				return fiber.NewError(400, "Alasan revisi wajib diisi")
			}
		}
	}
	return nil
}

func setNewsStatus(news *models.News, status string) {
	if status == "published" && news.Status != "published" {
		now := time.Now()
		news.PublishedAt = &now
	} else if status != "published" {
		news.PublishedAt = nil
	}
	news.Status = status
}

func replaceNewsImages(tx *gorm.DB, newsID uint, paths, captions []string) error {
	if paths == nil {
		return nil
	}
	if err := tx.Where("news_id = ?", newsID).Delete(&models.NewsImage{}).Error; err != nil {
		return err
	}
	for i, path := range paths {
		caption := ""
		if i < len(captions) {
			caption = captions[i]
		}
		if err := tx.Create(&models.NewsImage{NewsID: newsID, ImagePath: path, ImageCaption: caption}).Error; err != nil {
			return err
		}
	}
	return nil
}

func CreateNews(c *fiber.Ctx) error {
	var req CreateNewsRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{"success": false, "message": "Invalid request payload"})
	}

	userIDFloat := c.Locals("user_id").(float64)
	authorID := uint(userIDFloat)

	var authorUser models.User
	if err := database.DB.First(&authorUser, authorID).Error; err != nil {
		return c.Status(401).JSON(fiber.Map{"success": false, "message": "Akun penulis tidak ditemukan, silakan masuk kembali"})
	}

	statusTarget := req.Status
	if statusTarget == "" {
		statusTarget = "draft"
	}
	if err := validateNewsChange(c, models.News{AuthorID: authorID}, statusTarget, ""); err != nil {
		return c.Status(err.Code).JSON(fiber.Map{"success": false, "message": err.Message})
	}
	if strings.TrimSpace(req.Title) == "" {
		return c.Status(400).JSON(fiber.Map{"success": false, "message": "Judul berita wajib diisi"})
	}

	// Validate Category ID exists in DB, fallback to ID 1 if invalid
	categoryID := req.CategoryID
	if categoryID == 0 {
		categoryID = 1
	}
	var cat models.Category
	if err := database.DB.First(&cat, categoryID).Error; err != nil {
		var firstCat models.Category
		if database.DB.First(&firstCat).Error == nil {
			categoryID = firstCat.ID
		}
	}

	news := models.News{
		Title:      req.Title,
		Content:    req.Content,
		CategoryID: categoryID,
		ProvinceID: req.ProvinceID,
		RegencyID:  req.RegencyID,
		DistrictID: req.DistrictID,
		VillageID:  req.VillageID,
		AuthorID:   authorID,
		Status:     statusTarget,
		SourceURL:  fmt.Sprintf("manual-%d-%d", authorID, time.Now().UnixNano()),
		Source:     "Pasinfo",
	}

	if err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&news).Error; err != nil {
			return err
		}
		return replaceNewsImages(tx, news.ID, req.Images, req.ImageCaptions)
	}); err != nil {
		log.Printf("[CreateNews DB Error] %v", err)
		return c.Status(500).JSON(fiber.Map{"success": false, "message": "Failed to create news"})
	}

	database.DB.Preload("Author").Preload("Category").Preload("Images").First(&news, news.ID)

	if statusTarget == "pending" {
		var authorUser models.User
		database.DB.First(&authorUser, authorID)
		authorName := authorUser.Name
		if authorName == "" {
			authorName = "Penulis"
		}
		categoryName := news.Category.Name
		if categoryName == "" {
			var cat models.Category
			database.DB.First(&cat, news.CategoryID)
			categoryName = cat.Name
		}

		// In-app notifications to editors & admins
		var editors []models.User
		database.DB.Where("role IN ('editor', 'admin')").Find(&editors)
		for _, ed := range editors {
			notif := models.Notification{
				UserID:  ed.ID,
				NewsID:  &news.ID,
				Title:   "Artikel Baru Menunggu Review",
				Message: fmt.Sprintf("%s mengajukan artikel '%s'", authorName, news.Title),
				Type:    "info",
			}
			database.DB.Create(&notif)

			if ed.Email != "" {
				go func(edEmail, edName, authName, title, cat string) {
					wibTime := utils.FormatWIB(time.Now())
					if err := utils.SendNewsSubmittedEditorEmail(edEmail, edName, authName, title, cat, wibTime); err != nil {
						log.Printf("[Email Error] Failed to send draft notice to editor %s: %v", edEmail, err)
					}
				}(ed.Email, ed.Name, authorName, news.Title, categoryName)
			}
		}

		// Email to author
		if authorUser.Email != "" {
			go func(authorEmail, authName, title, cat string) {
				wibTime := utils.FormatWIB(time.Now())
				if err := utils.SendNewsSubmittedAuthorEmail(authorEmail, authName, title, cat, wibTime); err != nil {
					log.Printf("[Email Error] Failed to send submission confirmation to author %s: %v", authorEmail, err)
				}
			}(authorUser.Email, authorName, news.Title, categoryName)
		}
	}

	return c.Status(201).JSON(fiber.Map{
		"success": true,
		"message": "News created successfully",
		"data":    news,
	})
}

func GetMyNews(c *fiber.Ctx) error {
	userIDFloat := c.Locals("user_id").(float64)
	userID := uint(userIDFloat)

	news := make([]models.News, 0)
	if err := database.DB.Preload("Category").Preload("Images").Where("author_id = ?", userID).Order("created_at desc").Find(&news).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"success": false, "message": "Failed to fetch your news"})
	}

	return c.JSON(fiber.Map{
		"success": true,
		"data":    news,
	})
}

func GetPendingNews(c *fiber.Ctx) error {
	news := make([]models.News, 0)
	if err := database.DB.Preload("Author").Preload("Category").Preload("Images").Where("status = ?", "pending").Order("created_at asc").Find(&news).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"success": false, "message": "Failed to fetch pending news"})
	}

	return c.JSON(fiber.Map{
		"success": true,
		"data":    news,
	})
}

type UpdateStatusRequest struct {
	Status  string `json:"status"`  // "pending", "revision", "published", "draft"
	Message string `json:"message"` // Reason for revision or rejection
}

func UpdateNewsStatus(c *fiber.Ctx) error {
	id := c.Params("id")
	var req UpdateStatusRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{"success": false, "message": "Invalid request"})
	}

	var news models.News
	if err := database.DB.Preload("Author").Preload("Category").First(&news, id).Error; err != nil {
		return c.Status(404).JSON(fiber.Map{"success": false, "message": "News not found"})
	}

	if req.Status == "" {
		return c.Status(400).JSON(fiber.Map{"success": false, "message": "Status berita wajib diisi"})
	}
	if err := validateNewsChange(c, news, req.Status, req.Message); err != nil {
		return c.Status(err.Code).JSON(fiber.Map{"success": false, "message": err.Message})
	}
	oldStatus := news.Status
	setNewsStatus(&news, req.Status)
	if err := database.DB.Omit("Author", "Category", "Images").Save(&news).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"success": false, "message": "Failed to update news status"})
	}
	if oldStatus != news.Status {
		notifyNewsStatusChange(c, news, req.Message)
	}
	return c.JSON(fiber.Map{
		"success": true,
		"message": fmt.Sprintf("Status changed from %s to %s", oldStatus, news.Status),
	})
}

func notifyNewsStatusChange(c *fiber.Ctx, news models.News, message string) {
	userRole, _ := c.Locals("role").(string)
	categoryName := news.Category.Name
	if categoryName == "" {
		var cat models.Category
		database.DB.First(&cat, news.CategoryID)
		categoryName = cat.Name
	}

	if news.Status == "pending" {
		// Notify editors
		var editors []models.User
		database.DB.Where("role IN ('editor', 'admin')").Find(&editors)
		for _, ed := range editors {
			notif := models.Notification{
				UserID:  ed.ID,
				NewsID:  &news.ID,
				Title:   "Artikel Baru Menunggu Review",
				Message: fmt.Sprintf("%s mengajukan artikel '%s'", news.Author.Name, news.Title),
				Type:    "info",
			}
			database.DB.Create(&notif)

			if ed.Email != "" {
				go func(edEmail, edName, authName, title, cat string) {
					wibTime := utils.FormatWIB(time.Now())
					if err := utils.SendNewsSubmittedEditorEmail(edEmail, edName, authName, title, cat, wibTime); err != nil {
						log.Printf("[Email Error] Failed to send draft notice to editor %s: %v", edEmail, err)
					}
				}(ed.Email, ed.Name, news.Author.Name, news.Title, categoryName)
			}
		}

		// Email to author
		if news.Author.Email != "" {
			go func(authorEmail, authName, title, cat string) {
				wibTime := utils.FormatWIB(time.Now())
				if err := utils.SendNewsSubmittedAuthorEmail(authorEmail, authName, title, cat, wibTime); err != nil {
					log.Printf("[Email Error] Failed to send submission notice to author %s: %v", authorEmail, err)
				}
			}(news.Author.Email, news.Author.Name, news.Title, categoryName)
		}
	} else if userRole == "editor" || userRole == "admin" {
		// Notify author
		notif := models.Notification{
			UserID: news.AuthorID,
			NewsID: &news.ID,
			Type:   "info",
		}
		if news.Status == "revision" {
			notif.Title = "Artikel Perlu Direvisi"
			notif.Message = fmt.Sprintf("Artikel '%s' perlu revisi: %s", news.Title, message)
			notif.Type = "warning"

			if news.Author.Email != "" {
				go func(authorEmail, authorName, title, cat, notes string) {
					wibTime := utils.FormatWIB(time.Now())
					if err := utils.SendNewsReviewRevisionEmail(authorEmail, authorName, title, cat, wibTime, notes); err != nil {
						log.Printf("[Email Error] Failed to send revision email to author %s: %v", authorEmail, err)
					}
				}(news.Author.Email, news.Author.Name, news.Title, categoryName, message)
			}
		} else if news.Status == "published" {
			notif.Title = "Artikel Diterbitkan"
			notif.Message = fmt.Sprintf("Selamat! Artikel '%s' telah disetujui dan diterbitkan.", news.Title)
			notif.Type = "success"

			if news.Author.Email != "" {
				go func(authorEmail, authorName, title, cat, notes string) {
					wibTime := utils.FormatWIB(time.Now())
					if err := utils.SendNewsReviewApprovedEmail(authorEmail, authorName, title, cat, wibTime, notes); err != nil {
						log.Printf("[Email Error] Failed to send approved email to author %s: %v", authorEmail, err)
					}
				}(news.Author.Email, news.Author.Name, news.Title, categoryName, message)
			}
		}

		if notif.Title != "" {
			database.DB.Create(&notif)
		}
	}

}

func DeleteNews(c *fiber.Ctx) error {
	id := c.Params("id")
	var news models.News
	if err := database.DB.Preload("Author").Preload("Category").First(&news, id).Error; err != nil {
		return c.Status(404).JSON(fiber.Map{"success": false, "message": "News not found"})
	}

	userRole := ""
	if r, ok := c.Locals("role").(string); ok {
		userRole = r
	}
	userName := "Administrator"
	if uid, ok := c.Locals("user_id").(float64); ok {
		var adminUser models.User
		if database.DB.First(&adminUser, uint(uid)).Error == nil && adminUser.Name != "" {
			userName = adminUser.Name
		}
	}

	// Delete associated records first (cascade)
	database.DB.Where("news_id = ?", news.ID).Delete(&models.NewsImage{})
	database.DB.Where("news_id = ?", news.ID).Delete(&models.History{})
	database.DB.Where("news_id = ?", news.ID).Delete(&models.Notification{})

	if err := database.DB.Delete(&news).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"success": false, "message": "Failed to delete news: " + err.Error()})
	}

	// If deleted by admin and author has email, send deletion notice
	if userRole == "admin" && news.Author.Email != "" {
		go func(authorEmail, authorName, title, admin string) {
			wibTime := utils.FormatWIB(time.Now())
			if err := utils.SendNewsAdminDeletedEmail(authorEmail, authorName, title, wibTime, admin); err != nil {
				log.Printf("[Email Error] Failed to send news deletion email to author %s: %v", authorEmail, err)
			} else {
				log.Printf("[Email Success] News deletion email sent to author %s", authorEmail)
			}
		}(news.Author.Email, news.Author.Name, news.Title, userName)
	}

	return c.JSON(fiber.Map{"success": true, "message": "News deleted successfully"})
}

func DeleteAllNews(c *fiber.Ctx) error {
	// Cascade delete all dependent tables
	if err := database.DB.Exec("DELETE FROM news_images").Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"success": false, "message": "Failed to delete news images: " + err.Error()})
	}
	if err := database.DB.Exec("DELETE FROM histories WHERE news_id IS NOT NULL").Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"success": false, "message": "Failed to delete histories: " + err.Error()})
	}
	if err := database.DB.Exec("DELETE FROM notifications WHERE news_id IS NOT NULL").Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"success": false, "message": "Failed to delete notifications: " + err.Error()})
	}
	if err := database.DB.Exec("DELETE FROM news").Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"success": false, "message": "Failed to delete all news: " + err.Error()})
	}

	return c.JSON(fiber.Map{
		"success": true,
		"message": "Semua artikel berita berhasil dihapus.",
	})
}

type UpdateNewsRequest struct {
	Title         string   `json:"title"`
	Content       string   `json:"content"`
	CategoryID    uint     `json:"category_id"`
	ProvinceID    string   `json:"province_id"`
	RegencyID     string   `json:"regency_id"`
	DistrictID    string   `json:"district_id"`
	VillageID     string   `json:"village_id"`
	Images        []string `json:"images"`
	ImageCaptions []string `json:"image_captions"`
	Status        string   `json:"status"`
	Message       string   `json:"message"`
}

func UpdateNews(c *fiber.Ctx) error {
	id := c.Params("id")
	var req UpdateNewsRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(fiber.Map{"success": false, "message": "Invalid request"})
	}

	userIDFloat := c.Locals("user_id").(float64)
	authorID := uint(userIDFloat)

	var news models.News
	if err := database.DB.Preload("Author").Preload("Category").First(&news, id).Error; err != nil {
		return c.Status(404).JSON(fiber.Map{"success": false, "message": "News not found"})
	}

	userRole := c.Locals("role").(string)
	targetStatus := req.Status
	if targetStatus == "" {
		targetStatus = news.Status
	}
	if err := validateNewsChange(c, news, targetStatus, req.Message); err != nil {
		return c.Status(err.Code).JSON(fiber.Map{"success": false, "message": err.Message})
	}
	if strings.TrimSpace(req.Title) == "" {
		return c.Status(400).JSON(fiber.Map{"success": false, "message": "Judul berita wajib diisi"})
	}
	oldStatus := news.Status

	news.Title = req.Title
	news.Content = req.Content
	if req.CategoryID != 0 {
		news.CategoryID = req.CategoryID
	}
	news.ProvinceID = req.ProvinceID
	news.RegencyID = req.RegencyID
	news.DistrictID = req.DistrictID
	news.VillageID = req.VillageID
	setNewsStatus(&news, targetStatus)

	if news.SourceURL == "" {
		news.SourceURL = fmt.Sprintf("manual-%d-%d", authorID, time.Now().UnixNano())
		news.Source = "Pasinfo"
	}

	if err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Omit("Author", "Category", "Images").Save(&news).Error; err != nil {
			return err
		}
		return replaceNewsImages(tx, news.ID, req.Images, req.ImageCaptions)
	}); err != nil {
		log.Printf("[UpdateNews DB Error] %v", err)
		return c.Status(500).JSON(fiber.Map{"success": false, "message": "Failed to update news"})
	}

	database.DB.Preload("Author").Preload("Category").Preload("Images").First(&news, news.ID)

	categoryName := news.Category.Name
	if categoryName == "" {
		var cat models.Category
		database.DB.First(&cat, news.CategoryID)
		categoryName = cat.Name
	}

	// If edited by admin and author is different, send admin edited notice
	if userRole == "admin" && news.AuthorID != authorID && news.Author.Email != "" {
		var adminUser models.User
		database.DB.First(&adminUser, authorID)
		adminName := adminUser.Name
		if adminName == "" {
			adminName = "Administrator"
		}
		go func(authorEmail, authorName, title, cat, admin string) {
			wibTime := utils.FormatWIB(time.Now())
			if err := utils.SendNewsAdminEditedEmail(authorEmail, authorName, title, cat, wibTime, admin); err != nil {
				log.Printf("[Email Error] Failed to send admin edit notification to %s: %v", authorEmail, err)
			} else {
				log.Printf("[Email Success] Admin edit notification sent to author %s", authorEmail)
			}
		}(news.Author.Email, news.Author.Name, news.Title, categoryName, adminName)
	}

	if oldStatus != news.Status {
		notifyNewsStatusChange(c, news, req.Message)
	}

	return c.JSON(fiber.Map{
		"success": true,
		"message": "News updated successfully",
		"data":    news,
	})
}
