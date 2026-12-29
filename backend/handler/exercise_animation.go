package handler

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/handler/middleware"
	"github.com/streambinder/vigor/llm/rag"
	"github.com/streambinder/vigor/model"
	"gorm.io/gorm"
)

// knowledgeExerciseAnimation is one generated exercise animation in the
// knowledge database, keyed by the catalog exercise it illustrates. The
// table is image-owned: the backend reads it and never migrates it.
type knowledgeExerciseAnimation struct {
	ExerciseID string `gorm:"primaryKey;column:exercise_id"`
	Animation  string `gorm:"column:animation"`
}

// TableName pins the image-owned table name.
func (knowledgeExerciseAnimation) TableName() string { return "exercise_animations" }

// knowledgeExerciseStill is one WebP still blob in the knowledge
// database, keyed by the catalog file stem
// (<exercise-id>-female or <exercise-id>-male). The exercise id
// is the reference: the backend loads both variants from it. The
// table is image-owned: the backend reads it and never migrates it.
type knowledgeExerciseStill struct {
	BlobID string `gorm:"primaryKey;column:blob_id"`
	Bytes  []byte `gorm:"column:bytes"`
	Hash   string `gorm:"column:hash"`
}

// TableName pins the image-owned table name.
func (knowledgeExerciseStill) TableName() string { return "exercise_stills" }

// knowledgeExerciseModel is one renderable model in the knowledge
// database, keyed by its identifier. The table is image-owned: the
// backend reads it and never migrates it.
type knowledgeExerciseModel struct {
	ModelID     string `gorm:"primaryKey;column:model_id"`
	DisplayName string `gorm:"column:display_name"`
	Model       []byte `gorm:"column:model"`
	Licence     string `gorm:"column:licence"`
	Source      string `gorm:"column:source"`
	MD5         string `gorm:"column:md5"`
}

// TableName pins the image-owned table name.
func (knowledgeExerciseModel) TableName() string { return "exercise_models" }

// animatedExerciseStill is one animated exercise with its still, as the
// app thumbnails consume it. The still is the male variant, base64
// encoded WebP: the default variant (Q-006, decided 2026-12-14).
type animatedExerciseStill struct {
	ExerciseID string `gorm:"column:exercise_id" json:"exercise_id"`
	Still      string `gorm:"column:still" json:"still"`
}

// exerciseStillVariants is one exercise with its still variants, as the
// app stills fetch consumes it. Each variant is the base64 encoded
// WebP bytes, or null when the catalog has no still for that variant.
type exerciseStillVariants struct {
	ExerciseID string  `json:"exercise_id"`
	Female     *string `json:"female"`
	Male       *string `json:"male"`
}

// exerciseModelMeta is one model without its bytes, as the model list
// consumes it.
type exerciseModelMeta struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	Licence     string `json:"licence"`
	Source      string `json:"source"`
	MD5         string `json:"md5"`
}

func initExerciseAnimations(app *fiber.App) {
	app.Get("/exercises/:id/animation", middleware.Authorized(), getExerciseAnimation)
	app.Get("/exercises/animated", middleware.Authorized(), getAnimatedExercises)
	app.Get("/exercises/stills", middleware.Authorized(), getExerciseStills)
	app.Get("/exercises/:id/still", middleware.Authorized(), getExerciseStill)
	app.Get("/exercises/available-types", getAvailableExerciseTypes)
	app.Get("/exercises/models", middleware.Authorized(), getExerciseModels)
	app.Get("/exercises/models/:id", middleware.Authorized(), getExerciseModel)
}

// getAvailableExerciseTypes lists the training Types servable with
// the equipment the caller passes (?equipment=a&equipment=b, or a
// comma-separated list), with their work-pool exercise counts, in
// vocabulary order. The app shows only the listed Types in its Type
// selector; an empty equipment list means bodyweight only.
func getAvailableExerciseTypes(c *fiber.Ctx) error {
	var equipment []string
	for _, raw := range c.Context().QueryArgs().PeekMulti("equipment") {
		for _, id := range strings.Split(string(raw), ",") {
			if id = strings.TrimSpace(id); id != "" {
				equipment = append(equipment, id)
			}
		}
	}
	types, err := rag.AvailableExerciseTypes(equipment, model.MethodologyWork{})
	if err != nil {
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	if types == nil {
		types = []rag.TypeAvailability{}
	}
	return c.JSON(fiber.Map{"types": types})
}

func getExerciseAnimation(c *fiber.Ctx) error {
	var row knowledgeExerciseAnimation
	err := database.Knowledge.Where("exercise_id = ?", database.ResolveExerciseID(c.Params("id"))).First(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "animation not found"})
		}
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
	return c.Send([]byte(row.Animation))
}

func getAnimatedExercises(c *fiber.Ctx) error {
	var blobRows []struct {
		ExerciseID string `gorm:"column:exercise_id"`
		Still      []byte `gorm:"column:still"`
	}
	err := database.Knowledge.Table("exercise_animations").
		Select("exercise_animations.exercise_id, exercise_stills.bytes AS still").
		Joins("JOIN exercise_stills ON exercise_stills.blob_id = exercise_animations.exercise_id || '-male'").
		Order("exercise_animations.exercise_id").
		Scan(&blobRows).Error
	if err != nil {
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	rows := make([]animatedExerciseStill, 0, len(blobRows))
	byID := make(map[string]animatedExerciseStill, len(blobRows))
	for _, blob := range blobRows {
		row := animatedExerciseStill{
			ExerciseID: blob.ExerciseID,
			Still:      base64.StdEncoding.EncodeToString(blob.Still),
		}
		rows = append(rows, row)
		byID[blob.ExerciseID] = row
	}
	// Historical removed ids resolve to the survivor still
	// (cycle 029 merge map).
	if merges, err := database.ExerciseMerges(); err == nil {
		for removed, survivor := range merges {
			if row, ok := byID[survivor]; ok {
				row.ExerciseID = removed
				rows = append(rows, row)
			}
		}
	}
	return c.JSON(rows)
}

// getExerciseStills returns every exercise with at least one still:
// the exercise id and the two variant stills. It does not join to
// exercise_animations: stills exist for every exercise, animations
// for 36. An exercise with no still is absent, never an error; a
// missing variant is null.
func getExerciseStills(c *fiber.Ctx) error {
	var blobs []knowledgeExerciseStill
	if err := database.Knowledge.Order("blob_id").Find(&blobs).Error; err != nil {
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	byExercise := make(map[string]*exerciseStillVariants)
	ids := make([]string, 0, len(blobs))
	for _, blob := range blobs {
		exerciseID, variant, ok := stillVariant(blob.BlobID)
		if !ok {
			continue
		}
		row, found := byExercise[exerciseID]
		if !found {
			row = &exerciseStillVariants{ExerciseID: exerciseID}
			byExercise[exerciseID] = row
			ids = append(ids, exerciseID)
		}
		encoded := base64.StdEncoding.EncodeToString(blob.Bytes)
		switch variant {
		case "female":
			row.Female = &encoded
		case "male":
			row.Male = &encoded
		}
	}
	// Historical removed ids resolve to the survivor stills
	// (cycle 029 merge map).
	if merges, err := database.ExerciseMerges(); err == nil {
		for removed, survivor := range merges {
			if row, ok := byExercise[survivor]; ok {
				alias := *row
				alias.ExerciseID = removed
				byExercise[removed] = &alias
				ids = append(ids, removed)
			}
		}
	}
	sort.Strings(ids)
	rows := make([]exerciseStillVariants, 0, len(ids))
	for _, id := range ids {
		rows = append(rows, *byExercise[id])
	}
	return c.JSON(rows)
}

// getExerciseStill returns one exercise still as binary WebP: the
// requested variant, or the other variant when the catalog has no still
// for it. The blob hash is the ETag and the response is immutable, so
// the app fetches each still once and serves it from its disk cache
// after that, instead of downloading every still up front. The bulk
// /exercises/stills route stays for app versions that still call it.
func getExerciseStill(c *fiber.Ctx) error {
	variant := c.Query("variant", "male")
	if variant != "female" && variant != "male" {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "variant must be female or male"})
	}
	other := "male"
	if variant == "male" {
		other = "female"
	}
	var row knowledgeExerciseStill
	for _, blobID := range []string{c.Params("id") + "-" + variant, c.Params("id") + "-" + other} {
		err := database.Knowledge.Where("blob_id = ?", blobID).First(&row).Error
		if err == nil {
			break
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}
	}
	if row.BlobID == "" {
		return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "still not found"})
	}
	hash := row.Hash
	if hash == "" {
		sum := sha256.Sum256(row.Bytes)
		hash = hex.EncodeToString(sum[:])
	}
	etag := `"` + hash + `"`
	c.Set(fiber.HeaderETag, etag)
	c.Set(fiber.HeaderCacheControl, "private, max-age=31536000, immutable")
	if ifNoneMatch(c.Get(fiber.HeaderIfNoneMatch), etag) {
		return c.SendStatus(http.StatusNotModified)
	}
	c.Set(fiber.HeaderContentType, "image/webp")
	c.Set(fiber.HeaderContentLength, strconv.Itoa(len(row.Bytes)))
	return c.Send(row.Bytes)
}

// ifNoneMatch reports whether an If-None-Match header value matches the
// current ETag, as a single tag, a weak tag, a list, or the wildcard.
func ifNoneMatch(header, etag string) bool {
	for _, candidate := range strings.Split(header, ",") {
		candidate = strings.TrimSpace(candidate)
		candidate = strings.TrimPrefix(candidate, "W/")
		if candidate == "*" || candidate == etag {
			return true
		}
	}
	return false
}

// stillVariant splits a blob id into the exercise id and the variant
// ("female" or "male"). It reports false for a blob id with no
// variant suffix, which the bootstrap never writes.
func stillVariant(blobID string) (string, string, bool) {
	if id, ok := strings.CutSuffix(blobID, "-female"); ok {
		return id, "female", id != ""
	}
	if id, ok := strings.CutSuffix(blobID, "-male"); ok {
		return id, "male", id != ""
	}
	return "", "", false
}

func getExerciseModels(c *fiber.Ctx) error {
	var rows []knowledgeExerciseModel
	if err := database.Knowledge.Order("model_id").Find(&rows).Error; err != nil {
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	metas := make([]exerciseModelMeta, 0, len(rows))
	for _, row := range rows {
		metas = append(metas, exerciseModelMeta{
			ID:          row.ModelID,
			DisplayName: row.DisplayName,
			Licence:     row.Licence,
			Source:      row.Source,
			MD5:         row.MD5,
		})
	}
	return c.JSON(metas)
}

func getExerciseModel(c *fiber.Ctx) error {
	var row knowledgeExerciseModel
	err := database.Knowledge.Where("model_id = ?", c.Params("id")).First(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return c.Status(http.StatusNotFound).JSON(fiber.Map{"error": "model not found"})
		}
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	c.Set(fiber.HeaderContentType, "model/gltf-binary")
	c.Set(fiber.HeaderContentLength, strconv.Itoa(len(row.Model)))
	c.Set(fiber.HeaderETag, `"`+row.MD5+`"`)
	return c.Send(row.Model)
}
