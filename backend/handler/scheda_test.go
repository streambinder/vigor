package handler

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/streambinder/vigor/database"
)

func TestSchedaRoutes(t *testing.T) {
	app := Init()
	db := setupHandlerDB(t)
	setupHandlerKnowledge(t)
	userID := seedHandlerUser(t, db, "scheda@example.com", "")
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
	create := `{"name":"Scheda","gym_id":"` + gymID.String() + `","days":` + days + `}`

	status, body := doReq(t, app, http.MethodPost, "/scheda", []byte("{"), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost, "/scheda",
		[]byte(`{"name":"Scheda","days":`+days+`}`), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost, "/scheda", []byte(create), auth)
	expectStatus(t, status, http.StatusOK, body)
	var created struct {
		Scheda struct {
			ID        string `json:"id"`
			NextDayID string `json:"next_day_id"`
		} `json:"scheda"`
	}
	if err := json.Unmarshal(body, &created); err != nil || created.Scheda.ID == "" {
		t.Fatalf("created scheda: %s %v", body, err)
	}
	if created.Scheda.NextDayID != "day-a" {
		t.Fatalf("next day: %q", created.Scheda.NextDayID)
	}
	path := "/scheda/" + created.Scheda.ID

	status, body = doReq(t, app, http.MethodGet, "/scheda", nil, auth)
	expectStatus(t, status, http.StatusOK, body)
	status, body = doReq(t, app, http.MethodGet, "/scheda/not-a-uuid", nil, auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodGet, "/scheda/"+uuid.NewString(), nil, auth)
	expectStatus(t, status, http.StatusNotFound, body)
	status, body = doReq(t, app, http.MethodGet, path, nil, auth)
	expectStatus(t, status, http.StatusOK, body)

	status, body = doReq(t, app, http.MethodPut, path, []byte("{"), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPut, path,
		[]byte(`{"name":"Scheda 2"}`), auth)
	expectStatus(t, status, http.StatusOK, body)

	status, body = doReq(t, app, http.MethodPost, path+"/generate",
		[]byte(`{"day_id":"day-x"}`), auth)
	expectStatus(t, status, http.StatusNotFound, body)
	status, body = doReq(t, app, http.MethodPost, path+"/generate", nil, auth)
	expectStatus(t, status, http.StatusOK, body)
	var generated struct {
		Training *struct {
			SchedaDayID string `json:"scheda_day_id"`
		} `json:"training"`
	}
	if err := json.Unmarshal(body, &generated); err != nil ||
		generated.Training == nil || generated.Training.SchedaDayID != "day-a" {
		t.Fatalf("generated: %s %v", body, err)
	}

	status, body = doReq(t, app, http.MethodPut, path,
		[]byte(`{"archived":true}`), auth)
	expectStatus(t, status, http.StatusOK, body)
	status, body = doReq(t, app, http.MethodPost, path+"/generate", nil, auth)
	expectStatus(t, status, http.StatusConflict, body)

	status, body = doReq(t, app, http.MethodGet, "/exercises/catalog", nil, auth)
	expectStatus(t, status, http.StatusOK, body)

	// error paths
	status, body = doReq(t, app, http.MethodPut, "/scheda/not-a-uuid",
		[]byte(`{}`), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPut, "/scheda/"+uuid.NewString(),
		[]byte(`{"name":"X"}`), auth)
	expectStatus(t, status, http.StatusNotFound, body)
	status, body = doReq(t, app, http.MethodPut, path,
		[]byte(`{"gym_id":"`+uuid.NewString()+`"}`), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost,
		"/scheda/not-a-uuid/generate", nil, auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost,
		"/scheda/"+uuid.NewString()+"/generate", nil, auth)
	expectStatus(t, status, http.StatusNotFound, body)
	status, body = doReq(t, app, http.MethodPost, path+"/generate",
		[]byte("{"), auth)
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = doReq(t, app, http.MethodPost, "/scheda",
		[]byte(`{"name":"Bad","gym_id":"`+gymID.String()+
			`","days":[{"id":"d","label":"A","warmup":[],"work":[],"cooldown":[]}]}`),
		auth)
	expectStatus(t, status, http.StatusBadRequest, body)
}
