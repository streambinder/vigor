package handler

import (
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/streambinder/vigor/database"
	"github.com/streambinder/vigor/model"
)

const (
	exercisePlayerDoc         = `{"version":"vigor-exercise-animation/1","displayName":"Squat"}`
	exercisePlayerStillFemale = "fake-webp-female"
	exercisePlayerStillMale   = "fake-webp-male"
	exercisePlayerGLB         = "fake-glb-bytes"
	exercisePlayerName        = "Quaternius Mannequin"
)

// seedExercisePlayerData migrates the image-owned player tables into the
// test knowledge database and seeds two animations (one with both still
// variants, one without a still), one still-only exercise with a female
// variant, and one model.
func seedExercisePlayerData(t *testing.T) string {
	t.Helper()
	if err := database.Knowledge.AutoMigrate(&knowledgeExerciseAnimation{}, &knowledgeExerciseStill{}, &knowledgeExerciseModel{}); err != nil {
		t.Fatalf("migrate player tables: %v", err)
	}
	for _, row := range []knowledgeExerciseAnimation{
		{ExerciseID: "squat", Animation: exercisePlayerDoc},
		{ExerciseID: "deadlift", Animation: exercisePlayerDoc},
	} {
		if err := database.Knowledge.Create(&row).Error; err != nil {
			t.Fatalf("seed animation %s: %v", row.ExerciseID, err)
		}
	}
	for _, row := range []knowledgeExerciseStill{
		{BlobID: "squat-female", Bytes: []byte(exercisePlayerStillFemale), Hash: "female-hash"},
		{BlobID: "squat-male", Bytes: []byte(exercisePlayerStillMale), Hash: "male-hash"},
		{BlobID: "lunge-female", Bytes: []byte(exercisePlayerStillFemale), Hash: "female-hash"},
	} {
		if err := database.Knowledge.Create(&row).Error; err != nil {
			t.Fatalf("seed still %s: %v", row.BlobID, err)
		}
	}
	sum := md5.Sum([]byte(exercisePlayerGLB))
	md5sum := hex.EncodeToString(sum[:])
	if err := database.Knowledge.Create(&knowledgeExerciseModel{
		ModelID:     "quaternius-mannequin",
		DisplayName: exercisePlayerName,
		Model:       []byte(exercisePlayerGLB),
		Licence:     "CC0 1.0 Universal",
		Source:      "Universal Animation Library [Standard] (Quaternius)",
		MD5:         md5sum,
	}).Error; err != nil {
		t.Fatalf("seed model: %v", err)
	}
	return md5sum
}

func TestGetExerciseAnimation(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	seedExercisePlayerData(t)
	userID := seedHandlerUser(t, db, "player@example.com", "")
	auth := authHeader(t, db, userID)

	req := httptest.NewRequest(http.MethodGet, "/exercises/squat/animation", nil)
	for k, v := range auth {
		req.Header.Set(k, v)
	}
	resp, err := app.Test(req, 30000)
	if err != nil {
		t.Fatalf("animation request: %v", err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read animation body: %v", err)
	}
	expectStatus(t, resp.StatusCode, http.StatusOK, respBody)
	if resp.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("content type = %s, want application/json", resp.Header.Get("Content-Type"))
	}
	if string(respBody) != exercisePlayerDoc {
		t.Fatalf("animation body = %s, want byte-identical %s", respBody, exercisePlayerDoc)
	}
	status, body := doReq(t, app, http.MethodGet, "/exercises/squat/animation", nil, nil)
	expectStatus(t, status, http.StatusUnauthorized, body)

	status, body = doReq(t, app, http.MethodGet, "/exercises/nope/animation", nil, auth)
	expectStatus(t, status, http.StatusNotFound, body)
}

func TestGetAnimatedExercises(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	seedExercisePlayerData(t)
	userID := seedHandlerUser(t, db, "player@example.com", "")
	auth := authHeader(t, db, userID)

	status, body := doReq(t, app, http.MethodGet, "/exercises/animated", nil, auth)
	expectStatus(t, status, http.StatusOK, body)
	var rows []animatedExerciseStill
	if err := json.Unmarshal(body, &rows); err != nil {
		t.Fatalf("decode animated: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("animated count = %d, want 1 (only the exercise with a still)", len(rows))
	}
	wantStill := base64.StdEncoding.EncodeToString([]byte(exercisePlayerStillMale))
	if rows[0].ExerciseID != "squat" || rows[0].Still != wantStill {
		t.Fatalf("animated row = %+v, want squat with the male still", rows[0])
	}
	decoded, err := base64.StdEncoding.DecodeString(rows[0].Still)
	if err != nil {
		t.Fatalf("still is not base64: %v", err)
	}
	if string(decoded) != exercisePlayerStillMale {
		t.Fatalf("still decodes to %q, want %q", decoded, exercisePlayerStillMale)
	}

	status, body = doReq(t, app, http.MethodGet, "/exercises/animated", nil, nil)
	expectStatus(t, status, http.StatusUnauthorized, body)
}

func TestStillVariant(t *testing.T) {
	for _, tc := range []struct {
		blobID   string
		wantID   string
		wantKind string
		wantOK   bool
	}{
		{"squat-female", "squat", "female", true},
		{"squat-male", "squat", "male", true},
		{"squat", "", "", false},
		{"-female", "", "female", false},
		{"-male", "", "male", false},
		{"", "", "", false},
	} {
		id, kind, ok := stillVariant(tc.blobID)
		if id != tc.wantID || kind != tc.wantKind || ok != tc.wantOK {
			t.Fatalf("stillVariant(%q) = (%q, %q, %v), want (%q, %q, %v)", tc.blobID, id, kind, ok, tc.wantID, tc.wantKind, tc.wantOK)
		}
	}
}

func TestGetExerciseStills(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	seedExercisePlayerData(t)
	userID := seedHandlerUser(t, db, "player@example.com", "")
	auth := authHeader(t, db, userID)

	status, body := doReq(t, app, http.MethodGet, "/exercises/stills", nil, auth)
	expectStatus(t, status, http.StatusOK, body)
	var rows []exerciseStillVariants
	if err := json.Unmarshal(body, &rows); err != nil {
		t.Fatalf("decode stills: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("stills count = %d, want 2 (squat and lunge; deadlift has no still)", len(rows))
	}
	if rows[0].ExerciseID != "lunge" || rows[1].ExerciseID != "squat" {
		t.Fatalf("stills order = %v, want [lunge squat]", []string{rows[0].ExerciseID, rows[1].ExerciseID})
	}
	wantFemale := base64.StdEncoding.EncodeToString([]byte(exercisePlayerStillFemale))
	wantMale := base64.StdEncoding.EncodeToString([]byte(exercisePlayerStillMale))
	if rows[0].Female == nil || *rows[0].Female != wantFemale || rows[0].Male != nil {
		t.Fatalf("lunge row = %+v, want female only", rows[0])
	}
	if rows[1].Female == nil || *rows[1].Female != wantFemale || rows[1].Male == nil || *rows[1].Male != wantMale {
		t.Fatalf("squat row = %+v, want both variants", rows[1])
	}

	status, body = doReq(t, app, http.MethodGet, "/exercises/stills", nil, nil)
	expectStatus(t, status, http.StatusUnauthorized, body)
}

func TestGetExerciseModels(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	md5sum := seedExercisePlayerData(t)
	userID := seedHandlerUser(t, db, "player@example.com", "")
	auth := authHeader(t, db, userID)

	status, body := doReq(t, app, http.MethodGet, "/exercises/models", nil, auth)
	expectStatus(t, status, http.StatusOK, body)
	var rows []map[string]any
	if err := json.Unmarshal(body, &rows); err != nil {
		t.Fatalf("decode models: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("models count = %d, want 1", len(rows))
	}
	row := rows[0]
	if row["id"] != "quaternius-mannequin" || row["display_name"] != exercisePlayerName || row["licence"] != "CC0 1.0 Universal" || row["md5"] != md5sum {
		t.Fatalf("model meta = %v, want the seeded metadata", row)
	}
	if _, ok := row["model"]; ok {
		t.Fatalf("model list exposes bytes, want metadata only")
	}

	status, body = doReq(t, app, http.MethodGet, "/exercises/models", nil, nil)
	expectStatus(t, status, http.StatusUnauthorized, body)
}

func TestGetExerciseModel(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	md5sum := seedExercisePlayerData(t)
	userID := seedHandlerUser(t, db, "player@example.com", "")
	auth := authHeader(t, db, userID)

	req := httptest.NewRequest(http.MethodGet, "/exercises/models/quaternius-mannequin", nil)
	for k, v := range auth {
		req.Header.Set(k, v)
	}
	resp, err := app.Test(req, 30000)
	if err != nil {
		t.Fatalf("model request: %v", err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read model body: %v", err)
	}
	expectStatus(t, resp.StatusCode, http.StatusOK, respBody)
	if resp.Header.Get("Content-Type") != "model/gltf-binary" {
		t.Fatalf("content type = %s, want model/gltf-binary", resp.Header.Get("Content-Type"))
	}
	if resp.Header.Get("Content-Length") != fmt.Sprint(len(exercisePlayerGLB)) {
		t.Fatalf("content length = %s, want %d", resp.Header.Get("Content-Length"), len(exercisePlayerGLB))
	}
	if resp.Header.Get("ETag") != `"`+md5sum+`"` {
		t.Fatalf("etag = %s, want quoted %s", resp.Header.Get("ETag"), md5sum)
	}
	sum := md5.Sum(respBody)
	if hex.EncodeToString(sum[:]) != md5sum {
		t.Fatalf("model bytes md5 mismatch, want %s", md5sum)
	}

	status, body := doReq(t, app, http.MethodGet, "/exercises/models/quaternius-mannequin", nil, nil)
	expectStatus(t, status, http.StatusUnauthorized, body)

	status, body = doReq(t, app, http.MethodGet, "/exercises/models/nope", nil, auth)
	expectStatus(t, status, http.StatusNotFound, body)
}

// TestGetAvailableExerciseTypes checks the public Type-availability
// endpoint: it lists only the Types servable with the equipment the
// caller passes, with their work-pool counts, in vocabulary order.
func TestGetAvailableExerciseTypes(t *testing.T) {
	app := Init()
	setupHandlerDB(t)
	for id, typ := range map[string]string{
		"squat": "free_weights", "deadlift": "free_weights",
		"push-up": "bodyweight", "plank": "bodyweight",
	} {
		if err := database.Knowledge.Model(&model.Exercise{}).Where("id = ?", id).Update("type", typ).Error; err != nil {
			t.Fatalf("type exercise %s: %v", id, err)
		}
	}
	if err := database.Knowledge.Create(&model.Equipment{ID: "band"}).Error; err != nil {
		t.Fatalf("seed equipment band: %v", err)
	}
	// the servable predicate reads the exercise_equipment join table,
	// not the text array: seed both, as the bootstrap does.
	if err := database.Knowledge.Create(&model.Exercise{
		ID: "band-pull-apart", Name: "Band Pull Apart", Muscles: []string{"back"},
		Equipment: []string{"band"}, EquipmentList: []model.Equipment{{ID: "band"}},
		Mode: "reps", Difficulty: 20, Type: "bands",
	}).Error; err != nil {
		t.Fatalf("seed band exercise: %v", err)
	}

	decode := func(body []byte) map[string]int {
		t.Helper()
		var resp struct {
			Types []struct {
				ID    string `json:"id"`
				Count int    `json:"count"`
			} `json:"types"`
		}
		if err := json.Unmarshal(body, &resp); err != nil {
			t.Fatalf("decode available types: %v", err)
		}
		got := make(map[string]int, len(resp.Types))
		for _, typ := range resp.Types {
			got[typ.ID] = typ.Count
		}
		return got
	}
	check := func(path string, want map[string]int) {
		t.Helper()
		status, body := doReq(t, app, http.MethodGet, path, nil, nil)
		expectStatus(t, status, http.StatusOK, body)
		if got := decode(body); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("GET %s = %v, want %v", path, got, want)
		}
	}

	// no equipment: only the equipment-free exercises are servable,
	// so the band Type stays out.
	check("/exercises/available-types",
		map[string]int{"free_weights": 2, "bodyweight": 2})
	// with a band, the band Type joins the list.
	check("/exercises/available-types?equipment=band",
		map[string]int{"free_weights": 2, "bodyweight": 2, "bands": 1})
	// repeated params and comma-separated lists parse the same way.
	check("/exercises/available-types?equipment=barbell&equipment=band",
		map[string]int{"free_weights": 2, "bodyweight": 2, "bands": 1})
	check("/exercises/available-types?equipment=barbell,band",
		map[string]int{"free_weights": 2, "bodyweight": 2, "bands": 1})
}

func TestGetExerciseStill(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	seedExercisePlayerData(t)
	userID := seedHandlerUser(t, db, "player@example.com", "")
	auth := authHeader(t, db, userID)

	get := func(path string, headers map[string]string) (int, http.Header, []byte) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := app.Test(req, 30000)
		if err != nil {
			t.Fatalf("still request %s: %v", path, err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read still body: %v", err)
		}
		return resp.StatusCode, resp.Header, body
	}

	// binary WebP for the requested variant, with cache headers
	status, header, body := get("/exercises/squat/still?variant=female", auth)
	expectStatus(t, status, http.StatusOK, body)
	if string(body) != exercisePlayerStillFemale {
		t.Fatalf("still body = %q, want the female variant bytes", body)
	}
	if got := header.Get("Content-Type"); got != "image/webp" {
		t.Fatalf("content type = %s, want image/webp", got)
	}
	if got := header.Get("ETag"); got != `"female-hash"` {
		t.Fatalf("etag = %s, want the blob hash quoted", got)
	}
	if got := header.Get("Cache-Control"); got != "private, max-age=31536000, immutable" {
		t.Fatalf("cache control = %s, want private immutable year", got)
	}

	// default variant is male; a missing variant falls back to the other
	_, _, body = get("/exercises/squat/still", auth)
	if string(body) != exercisePlayerStillMale {
		t.Fatalf("default still = %q, want the male variant", body)
	}
	status, header, body = get("/exercises/lunge/still?variant=male", auth)
	expectStatus(t, status, http.StatusOK, body)
	if string(body) != exercisePlayerStillFemale || header.Get("ETag") != `"female-hash"` {
		t.Fatalf("fallback still = %q etag %s, want the female variant", body, header.Get("ETag"))
	}

	// matching If-None-Match revalidates to 304 with no body, in its
	// exact, weak, and list forms
	for _, inm := range []string{`"female-hash"`, `W/"female-hash"`, `"other", "female-hash"`, "*"} {
		headers := map[string]string{"If-None-Match": inm}
		for k, v := range auth {
			headers[k] = v
		}
		status, header, body = get("/exercises/squat/still?variant=female", headers)
		expectStatus(t, status, http.StatusNotModified, body)
		if len(body) != 0 {
			t.Fatalf("304 body = %q, want empty", body)
		}
		if header.Get("ETag") != `"female-hash"` || header.Get("Cache-Control") == "" {
			t.Fatalf("304 headers etag=%s cache=%s, want both set",
				header.Get("ETag"), header.Get("Cache-Control"))
		}
	}
	// a stale tag gets the full body again
	headers := map[string]string{"If-None-Match": `"stale-hash"`}
	for k, v := range auth {
		headers[k] = v
	}
	status, _, body = get("/exercises/squat/still?variant=female", headers)
	expectStatus(t, status, http.StatusOK, body)
	if string(body) != exercisePlayerStillFemale {
		t.Fatalf("stale-tag still = %q, want the full body", body)
	}

	status, _, body = get("/exercises/nope/still", auth)
	expectStatus(t, status, http.StatusNotFound, body)
	status, _, body = get("/exercises/squat/still?variant=side", auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, _, body = get("/exercises/squat/still", nil)
	expectStatus(t, status, http.StatusUnauthorized, body)
}
