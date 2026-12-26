package database

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/glebarez/sqlite"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"wildan-news-backend/internal/models"
)

const seedTestPassword = "seed-test-password"

func setupSeedTest(t *testing.T) {
	t.Helper()
	t.Setenv("APP_ENV", "production")
	t.Setenv("SEED_USER_PASSWORD", seedTestPassword)
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "seed.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.User{}, &models.Category{}); err != nil {
		t.Fatal(err)
	}
	previous := DB
	DB = db
	t.Cleanup(func() {
		DB = previous
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
}

func seededRows(t *testing.T) ([]models.User, []models.Category) {
	t.Helper()
	var users []models.User
	var categories []models.Category
	if err := DB.Order("id").Find(&users).Error; err != nil {
		t.Fatal(err)
	}
	if err := DB.Order("id").Find(&categories).Error; err != nil {
		t.Fatal(err)
	}
	return users, categories
}

func TestSeedDatabaseFillsEmptyDatabase(t *testing.T) {
	setupSeedTest(t)

	SeedDatabase()

	users, categories := seededRows(t)
	if len(users) != 4 || len(categories) != 10 {
		t.Fatalf("got %d users and %d categories, want 4 and 10", len(users), len(categories))
	}
	for _, u := range users {
		if bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(seedTestPassword)) != nil {
			t.Errorf("%s cannot log in with SEED_USER_PASSWORD", u.Email)
		}
	}
}

func TestSeedDatabaseKeepsExistingData(t *testing.T) {
	setupSeedTest(t)
	SeedDatabase()

	steps := []error{
		DB.Where("slug = ?", "wisata").Delete(&models.Category{}).Error,
		DB.Model(&models.User{}).Where("email = ?", "admin@pasuruaninfo.com").Update("password", "changed-by-admin").Error,
		DB.Where("email = ?", "member@pasuruaninfo.com").Delete(&models.User{}).Error,
		DB.Create(&models.User{Name: "Pembaca", Email: "pembaca@example.com", Password: "hash", Role: "member"}).Error,
	}
	for i, err := range steps {
		if err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
	}
	wantUsers, wantCategories := seededRows(t)

	SeedDatabase()

	gotUsers, gotCategories := seededRows(t)
	if !reflect.DeepEqual(gotUsers, wantUsers) {
		t.Errorf("a restart changed the users:\n got %+v\nwant %+v", gotUsers, wantUsers)
	}
	if !reflect.DeepEqual(gotCategories, wantCategories) {
		t.Errorf("a restart changed the categories:\n got %+v\nwant %+v", gotCategories, wantCategories)
	}
}

// The local setup in the README creates users with cmd/seed_users before the API starts.
func TestSeedDatabaseFillsCategoriesWhenOnlyUsersExist(t *testing.T) {
	setupSeedTest(t)
	if err := DB.Create(&models.User{Name: "Admin", Email: "admin@pasuruaninfo.com", Password: "hash", Role: "admin"}).Error; err != nil {
		t.Fatal(err)
	}
	wantUsers, _ := seededRows(t)

	SeedDatabase()

	gotUsers, categories := seededRows(t)
	if !reflect.DeepEqual(gotUsers, wantUsers) {
		t.Errorf("existing users changed: got %+v, want %+v", gotUsers, wantUsers)
	}
	if len(categories) != 10 {
		t.Errorf("got %d categories, want 10", len(categories))
	}
}

func TestSeedDatabaseCreatesNoUsersWithoutPasswordInProduction(t *testing.T) {
	setupSeedTest(t)
	t.Setenv("SEED_USER_PASSWORD", "")

	SeedDatabase()

	if users, _ := seededRows(t); len(users) != 0 {
		t.Errorf("got %d users without SEED_USER_PASSWORD, want 0", len(users))
	}
}
