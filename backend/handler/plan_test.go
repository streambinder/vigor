package handler

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/database"
)

func TestPlanRoutes(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	setupHandlerKnowledge(t)
	userID := seedHandlerUser(t, db, "plan@example.com", "")
	auth := authHeader(t, db, userID)
	auth["X-Timezone"] = "Europe/Rome"
	if err := database.Knowledge.Exec("DELETE FROM muscles").Error; err != nil {
		t.Fatalf("clear muscles: %v", err)
	}

	gymID := uuid.New()
	if err := db.Exec(`INSERT INTO gyms (id, user_id, name, equipment)
		VALUES (?, ?, 'Gym', '{dumbbell}')`,
		gymID.String(), userID.String()).Error; err != nil {
		t.Fatalf("seed gym: %v", err)
	}

	days := `[{"id":"day-a","label":"A","warmup":[],"work":[{"id":"section-a","blocks":[{"id":"block-a","repeats":3,"slots":[{"id":"slot-a","alternatives":[{"exercise_id":"squat","reps":8},{"exercise_id":"push-up","reps":12}]}]}]}],"cooldown":[]}]`
	create := `{"name":"Plan","days":` + days + `}`

	status, body := doReq(t, app, http.MethodPost, "/plan", []byte("{"), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost, "/plan", []byte(create), auth)
	expectStatus(t, status, http.StatusOK, body)
	var created struct {
		Plan struct {
			ID        string `json:"id"`
			NextDayID string `json:"next_day_id"`
		} `json:"plan"`
	}
	if err := json.Unmarshal(body, &created); err != nil || created.Plan.ID == "" {
		t.Fatalf("created plan: %s %v", body, err)
	}
	if created.Plan.NextDayID != "day-a" {
		t.Fatalf("next day: %q", created.Plan.NextDayID)
	}
	path := "/plan/" + created.Plan.ID

	status, body = doReq(t, app, http.MethodGet, "/plan", nil, auth)
	expectStatus(t, status, http.StatusOK, body)
	status, body = doReq(t, app, http.MethodGet, "/plan/not-a-uuid", nil, auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodGet, "/plan/"+uuid.NewString(), nil, auth)
	expectStatus(t, status, http.StatusNotFound, body)
	status, body = doReq(t, app, http.MethodGet, path, nil, auth)
	expectStatus(t, status, http.StatusOK, body)

	status, body = doReq(t, app, http.MethodPut, path, []byte("{"), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPut, path,
		[]byte(`{"name":"Plan 2"}`), auth)
	expectStatus(t, status, http.StatusOK, body)

	status, body = doReq(t, app, http.MethodPost, path+"/generate",
		[]byte(`{"day_id":"day-x"}`), auth)
	expectStatus(t, status, http.StatusNotFound, body)
	status, body = doReq(t, app, http.MethodPost, path+"/generate", nil, auth)
	expectStatus(t, status, http.StatusOK, body)
	var generated struct {
		Training *struct {
			PlanDayID string `json:"plan_day_id"`
		} `json:"training"`
	}
	if err := json.Unmarshal(body, &generated); err != nil ||
		generated.Training == nil || generated.Training.PlanDayID != "day-a" {
		t.Fatalf("generated: %s %v", body, err)
	}

	status, body = doReq(t, app, http.MethodPut, path,
		[]byte(`{"archived":true}`), auth)
	expectStatus(t, status, http.StatusOK, body)
	status, body = doReq(t, app, http.MethodPost, path+"/generate", nil, auth)
	expectStatus(t, status, http.StatusConflict, body)

	status, body = doReq(t, app, http.MethodGet, "/exercise", nil, auth)
	expectStatus(t, status, http.StatusOK, body)
	status, body = doReq(t, app, http.MethodGet, "/exercises/catalog", nil, auth)
	expectStatus(t, status, http.StatusNotFound, body)

	// error paths
	status, body = doReq(t, app, http.MethodPut, "/plan/not-a-uuid",
		[]byte(`{}`), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPut, "/plan/"+uuid.NewString(),
		[]byte(`{"name":"X"}`), auth)
	expectStatus(t, status, http.StatusNotFound, body)
	status, body = doReq(t, app, http.MethodPost,
		"/plan/not-a-uuid/generate", nil, auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost,
		"/plan/"+uuid.NewString()+"/generate", nil, auth)
	expectStatus(t, status, http.StatusNotFound, body)
	status, body = doReq(t, app, http.MethodPost, path+"/generate",
		[]byte("{"), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost, "/plan",
		[]byte(`{"name":"Bad","gym_id":"`+gymID.String()+
			`","days":[{"id":"d","label":"A","warmup":[],"work":[],"cooldown":[]}]}`),
		auth)
	expectStatus(t, status, http.StatusBadRequest, body)

	// plan template share link, public read, import claim
	status, body = doReq(t, app, http.MethodPost,
		"/plan/share/"+created.Plan.ID, nil, auth)
	expectStatus(t, status, http.StatusOK, body)
	var share struct {
		Token string `json:"token"`
		URL   string `json:"url"`
	}
	if err := json.Unmarshal(body, &share); err != nil || share.Token == "" {
		t.Fatalf("share plan: %s %v", body, err)
	}
	status, body = doReq(t, app, http.MethodGet,
		"/plan/shared/"+share.Token, nil, nil)
	expectStatus(t, status, http.StatusOK, body)
	var public struct {
		Plan struct {
			Name string `json:"name"`
			Days []struct {
				ID string `json:"id"`
			} `json:"days"`
		} `json:"plan"`
	}
	if err := json.Unmarshal(body, &public); err != nil ||
		public.Plan.Name == "" || len(public.Plan.Days) == 0 {
		t.Fatalf("shared plan: %s %v", body, err)
	}
	for _, leaked := range []string{"gym_id", "user_id", "next_day_id"} {
		if strings.Contains(string(body), leaked) {
			t.Fatalf("shared plan leaks %s: %s", leaked, body)
		}
	}
	otherID := seedHandlerUser(t, db, "plan-import@example.com", "")
	otherAuth := authHeader(t, db, otherID)
	status, body = doReq(t, app, http.MethodPost,
		"/plan/share/"+created.Plan.ID, nil, otherAuth)
	expectStatus(t, status, http.StatusNotFound, body)
	status, body = doReq(t, app, http.MethodPost,
		"/plan/shared/"+share.Token+"/claim", nil, otherAuth)
	expectStatus(t, status, http.StatusCreated, body)
	var claimed struct {
		Plan struct {
			ID string `json:"id"`
		} `json:"plan"`
	}
	if err := json.Unmarshal(body, &claimed); err != nil ||
		claimed.Plan.ID == "" || claimed.Plan.ID == created.Plan.ID {
		t.Fatalf("claimed plan: %s %v", body, err)
	}
	// the session gym is training context only: a known gym
	// rides the training, an unknown one fails cleanly
	status, body = doReq(t, app, http.MethodPut, path,
		[]byte(`{"archived":false}`), auth)
	expectStatus(t, status, http.StatusOK, body)
	status, body = doReq(t, app, http.MethodPost, path+"/generate",
		[]byte(`{"gym_id":"`+gymID.String()+`"}`), auth)
	expectStatus(t, status, http.StatusOK, body)
	status, body = doReq(t, app, http.MethodPost, path+"/generate",
		[]byte(`{"gym_id":"`+uuid.NewString()+`"}`), auth)
	expectStatus(t, status, http.StatusBadRequest, body)

	// plan list, share OG page and share error paths
	status, body = doReq(t, app, http.MethodGet, "/plan", nil, auth)
	expectStatus(t, status, http.StatusOK, body)
	status, body = doReq(t, app, http.MethodGet,
		"/p/"+share.Token, nil, nil)
	expectStatus(t, status, http.StatusOK, body)
	status, body = doReq(t, app, http.MethodGet, "/p/nope", nil, nil)
	expectStatus(t, status, http.StatusFound, body)
	status, body = doReq(t, app, http.MethodGet,
		"/plan/shared/nope", nil, nil)
	expectStatus(t, status, http.StatusNotFound, body)
	status, body = doReq(t, app, http.MethodPost,
		"/plan/shared/"+share.Token+"/claim", nil, auth)
	expectStatus(t, status, http.StatusForbidden, body)
	status, body = doReq(t, app, http.MethodPost,
		"/plan/shared/nope/claim", nil, otherAuth)
	expectStatus(t, status, http.StatusNotFound, body)
}
