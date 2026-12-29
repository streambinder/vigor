package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/streambinder/vigor/model"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// TestMain starts the embedding stub the bootstrap calls need. The
// address matches the INFINITY_TIERS value CI exports for every Go
// test process; another package's identical stub may already own it.
// soReusePort is SO_REUSEPORT on Linux (the syscall package does
// not export the constant; golang.org/x/sys/unix would, but the
// tests stay on the standard library).
const soReusePort = 15

// listenStubPort opens a listener with SO_REUSEPORT. Every test
// binary that needs a stub owns its own listener for its whole
// lifetime; the kernel load-balances between the identical stubs
// of parallel test processes, and one process exiting never takes
// the port away from the others.
func listenStubPort(addr string) (net.Listener, error) {
	lc := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) error {
		var setErr error
		if err := c.Control(func(fd uintptr) {
			setErr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, soReusePort, 1)
		}); err != nil {
			return err
		}
		return setErr
	}}
	return lc.Listen(context.Background(), "tcp", addr)
}

func TestMain(m *testing.M) {
	listener, err := listenStubPort("127.0.0.1:18741")
	if err == nil {
		mux := http.NewServeMux()
		mux.HandleFunc("/", knowledgeEmbeddingStub)
		server := &http.Server{Handler: mux}
		go func() { _ = server.Serve(listener) }()
		defer func() { _ = server.Close() }()
	}
	os.Exit(m.Run())
}

// knowledgeEmbeddingStub returns one deterministic vector per input,
// in the OpenAI-compatible shape the infinity provider parses.
func knowledgeEmbeddingStub(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Input []string `json:"input"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	data := make([]map[string]any, 0, len(req.Input))
	for i := range req.Input {
		data = append(data, map[string]any{
			"embedding": []float32{float32(i + 1), 0.5, 0.25},
		})
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Connection", "close")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

// openKnowledgeDB returns a gorm DB speaking to a fresh fake wire
// server, plus the server itself for statement assertions.
func openKnowledgeDB(t *testing.T) (*gorm.DB, *fakePGServer) {
	t.Helper()
	server := startFakePGServer(t)
	db, err := gorm.Open(postgres.Open(server.dsn("knowledge")), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db, server
}

// packageDir is the knowledge module directory, captured before
// any test moves the working directory.
var packageDir, _ = os.Getwd()

// fakeExerciseJSON is a clearly fake catalog record that passes
// bootstrap validation against the real vocabularies.
const fakeExerciseJSON = `{
  "id": "fake-press",
  "name": "Fake Press",
  "equipment": [],
  "type": "bodyweight",
  "flags": [],
  "muscles": ["chest"],
  "movementPattern": ["Push"],
  "mechanic": "compound",
  "force": "push",
  "primaryMuscles": ["chest"],
  "secondaryMuscles": [],
  "instructions": ["brace", "press up"],
  "difficulty": 10,
  "is_mobility": false,
  "mode": "reps"
}`

// fakeEquipmentJSON is a minimal equipment vocabulary that passes
// the cycle 029 catalog validation beside fakeExerciseJSON: one
// generic entry with ten structured names, no dedicated machines.
const fakeEquipmentJSON = `[{
  "id": "fake equipment",
  "names": {"en": "Fake Equipment", "it": "Attrezzo Finto",
    "es": "Equipo Inventado", "fr": "Équipement Factice",
    "de": "Falsches Gerät", "pt": "Equipamento Inventado",
    "ru": "Фальшивое оборудование", "zh": "假器械",
    "ja": "偽の器具", "ko": "가짜 장비"},
  "aliases": ["fake gear"],
  "dedicated": false,
  "loadable": false
}]`

// chdirFeatures moves the test into a scratch directory whose
// features folder holds the given files (name → content, nested
// names create their folders); empty content copies the real
// catalog file.
func chdirFeatures(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "features"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		if content == "" {
			raw, err := os.ReadFile(filepath.Join(packageDir, "features", name))
			if err != nil {
				t.Fatal(err)
			}
			content = string(raw)
		}
		path := filepath.Join(dir, "features", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(packageDir) })
	return dir
}

func TestBootstrapCatalogsCoverage(t *testing.T) {
	db, server := openKnowledgeDB(t)

	if err := bootstrapMethodologies(db); err != nil {
		t.Fatalf("bootstrapMethodologies: %v", err)
	}
	if err := bootstrapMuscles(db); err != nil {
		t.Fatalf("bootstrapMuscles: %v", err)
	}
	if err := bootstrapLoadClasses(db); err != nil {
		t.Fatalf("bootstrapLoadClasses: %v", err)
	}
	if err := bootstrapAliasEmbeddings(db); err != nil {
		t.Fatalf("bootstrapAliasEmbeddings: %v", err)
	}
	if err := bootstrapEquipment(db); err != nil {
		t.Fatalf("bootstrapEquipment: %v", err)
	}
	if err := bootstrapGoals(db); err != nil {
		t.Fatalf("bootstrapGoals: %v", err)
	}
	if err := bootstrapModifiers(db); err != nil {
		t.Fatalf("bootstrapModifiers: %v", err)
	}
	if err := bootstrapExerciseTypes(db); err != nil {
		t.Fatalf("bootstrapExerciseTypes: %v", err)
	}
	if err := bootstrapExerciseFlags(db); err != nil {
		t.Fatalf("bootstrapExerciseFlags: %v", err)
	}
	for _, table := range []string{
		"methodologies", "muscles", "load_classes", "alias_embeddings",
		"equipment", "equipment_embeddings",
		"goals", "goal_embeddings",
		"modifiers", "modifier_embeddings",
		"exercise_types", "exercise_flags",
	} {
		if !server.saw(`insert into "` + table + `"`) {
			t.Fatalf("no insert into %s recorded", table)
		}
	}
}

// TestAliasCoverage guards the ten-language alias data: every
// equipment, muscle, methodology and pattern row carries forms in
// all ten languages, and a missing area file fails the bootstrap
// instead of shipping an empty correlation index.
func TestAliasCoverage(t *testing.T) {
	if err := validateAliasCoverage(); err != nil {
		t.Fatalf("validateAliasCoverage: %v", err)
	}
	db, _ := openKnowledgeDB(t)
	chdirFeatures(t, map[string]string{})
	if err := bootstrapAliasEmbeddings(db); err == nil {
		t.Fatal("bootstrapAliasEmbeddings without the files succeeded, want error")
	}
	chdirFeatures(t, map[string]string{"equipment.json": "{bad"})
	if err := bootstrapAliasEmbeddings(db); err == nil {
		t.Fatal("bootstrapAliasEmbeddings with malformed data succeeded, want error")
	}
	if err := os.Chdir(packageDir); err != nil {
		t.Fatal(err)
	}
	// pattern rows are exactly the movement pattern labels
	rows, err := aliasRows(aliasArea{area: "pattern", file: "patterns.json"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(model.MovementPatternLabels) {
		t.Fatalf("pattern rows = %d, want %d", len(rows), len(model.MovementPatternLabels))
	}
	for _, label := range model.MovementPatternLabels {
		if _, ok := rows[label]; !ok {
			t.Errorf("pattern %q missing from patterns.json", label)
		}
	}
}

func TestBootstrapExercisesCoverage(t *testing.T) {
	db, server := openKnowledgeDB(t)
	if err := bootstrapEquipment(db); err != nil {
		t.Fatalf("bootstrapEquipment: %v", err)
	}
	if err := boostrapExercises(db); err != nil {
		t.Fatalf("boostrapExercises: %v", err)
	}
	if !server.saw(`insert into "exercises"`) {
		t.Fatal("no exercise inserts recorded")
	}
	if !server.saw(`insert into "exercise_embeddings"`) {
		t.Fatal("no exercise embedding inserts recorded")
	}
}

// TestBootstrapExercisesTypeRejection guards the bootstrap
// validation: an exercise with an unknown Type, a missing Type, or
// an unknown Flag fails the bootstrap instead of shipping.
func TestBootstrapExercisesTypeRejection(t *testing.T) {
	cases := map[string]string{
		"unknown type":            strings.Replace(fakeExerciseJSON, `"type": "bodyweight"`, `"type": "nope"`, 1),
		"missing type":            strings.Replace(fakeExerciseJSON, `  "type": "bodyweight",`+"\n", "", 1),
		"unknown flag":            strings.Replace(fakeExerciseJSON, `"flags": []`, `"flags": ["nope"]`, 1),
		"removed type":            strings.Replace(fakeExerciseJSON, `"type": "bodyweight"`, `"type": "mixed"`, 1),
		"unknown pattern":         strings.Replace(fakeExerciseJSON, `"movementPattern": ["Push"]`, `"movementPattern": ["Nope"]`, 1),
		"unknown mechanic":        strings.Replace(fakeExerciseJSON, `"mechanic": "compound"`, `"mechanic": "nope"`, 1),
		"missing force":           strings.Replace(fakeExerciseJSON, `  "force": "push",`+"\n", "", 1),
		"missing primary muscles": strings.Replace(fakeExerciseJSON, `"primaryMuscles": ["chest"]`, `"primaryMuscles": []`, 1),
		"overlapping muscles":     strings.Replace(fakeExerciseJSON, `"secondaryMuscles": []`, `"secondaryMuscles": ["chest"]`, 1),
		"unknown primary muscle":  strings.Replace(fakeExerciseJSON, `"primaryMuscles": ["chest"]`, `"primaryMuscles": ["nope"]`, 1),
		"unknown secondary muscle": strings.Replace(fakeExerciseJSON,
			`"secondaryMuscles": []`, `"secondaryMuscles": ["nope"]`, 1),
		"no movement pattern": strings.Replace(fakeExerciseJSON,
			`"movementPattern": ["Push"]`, `"movementPattern": []`, 1),
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			if content == fakeExerciseJSON {
				t.Fatal("substitution did not change the record")
			}
			db, _ := openKnowledgeDB(t)
			chdirFeatures(t, map[string]string{
				"types.json":                   "",
				"flags.json":                   "",
				"muscles.json":                 "",
				"exercises/fake-press/en.json": content,
			})
			if err := boostrapExercises(db); err == nil {
				t.Fatalf("boostrapExercises must fail on %s", name)
			}
		})
	}
}

func TestBootstrapFactsCoverage(t *testing.T) {
	db, server := openKnowledgeDB(t)
	if err := boostrapFacts(db); err != nil {
		t.Fatalf("boostrapFacts: %v", err)
	}
	if !server.saw(`insert into "facts"`) {
		t.Fatal("no fact inserts recorded")
	}
	if !server.saw(`insert into "fact_embeddings"`) {
		t.Fatal("no fact embedding inserts recorded")
	}
}

func TestBootstrapFileErrorsCoverage(t *testing.T) {
	db, _ := openKnowledgeDB(t)

	// a directory without the catalog files fails every bootstrap
	// at the read step
	chdirFeatures(t, map[string]string{})
	for name, fn := range map[string]func(*gorm.DB) error{
		"methodologies": bootstrapMethodologies,
		"muscles":       bootstrapMuscles,
		"loadClasses":   bootstrapLoadClasses,
		"equipment":     bootstrapEquipment,
		"goals":         bootstrapGoals,
		"modifiers":     bootstrapModifiers,
		"exerciseTypes": bootstrapExerciseTypes,
		"exerciseFlags": bootstrapExerciseFlags,
		"exercises":     boostrapExercises,
		"facts":         boostrapFacts,
	} {
		if err := fn(db); err == nil {
			t.Fatalf("%s must fail without its catalog file", name)
		}
	}
}

func TestBootstrapBadJSONCoverage(t *testing.T) {
	db, _ := openKnowledgeDB(t)
	chdirFeatures(t, map[string]string{
		"methodologies.json":           "{bad",
		"muscles.json":                 "{bad",
		"load_classes.json":            "{bad",
		"equipment.json":               "{bad",
		"goals.json":                   "{bad",
		"modifiers.json":               "{bad",
		"types.json":                   "{bad",
		"flags.json":                   "{bad",
		"exercises/fake-press/en.json": "{bad",
		"facts.json":                   "{bad",
	})
	for name, fn := range map[string]func(*gorm.DB) error{
		"methodologies": bootstrapMethodologies,
		"muscles":       bootstrapMuscles,
		"loadClasses":   bootstrapLoadClasses,
		"equipment":     bootstrapEquipment,
		"goals":         bootstrapGoals,
		"modifiers":     bootstrapModifiers,
		"exerciseTypes": bootstrapExerciseTypes,
		"exerciseFlags": bootstrapExerciseFlags,
		"exercises":     boostrapExercises,
		"facts":         boostrapFacts,
	} {
		if err := fn(db); err == nil {
			t.Fatalf("%s must fail on malformed JSON", name)
		}
	}
}

func TestBootstrapStoreErrorsCoverage(t *testing.T) {
	db, server := openKnowledgeDB(t)
	server.failOn = "INSERT INTO"
	for name, fn := range map[string]func(*gorm.DB) error{
		"methodologies": bootstrapMethodologies,
		"muscles":       bootstrapMuscles,
		"loadClasses":   bootstrapLoadClasses,
		"equipment":     bootstrapEquipment,
		"goals":         bootstrapGoals,
		"modifiers":     bootstrapModifiers,
		"exercises":     boostrapExercises,
		"facts":         boostrapFacts,
	} {
		if err := fn(db); err == nil {
			t.Fatalf("%s must fail when inserts fail", name)
		}
	}
}

func TestCreateVectorIndexesCoverage(t *testing.T) {
	db, server := openKnowledgeDB(t)
	if err := createVectorIndexes(db); err != nil {
		t.Fatalf("createVectorIndexes: %v", err)
	}
	if !server.saw("CREATE INDEX") {
		t.Fatal("no index DDL recorded")
	}

	db, server = openKnowledgeDB(t)
	server.failOn = "CREATE INDEX"
	if err := createVectorIndexes(db); err == nil {
		t.Fatal("createVectorIndexes must fail when the DDL fails")
	}
}

// The embedding cleanup in boostrapExercises returns the delete
// error when the wire refuses the statement. The other bootstraps
// do not check the cleanup result; their unchecked calls are
// production behavior, not a test gap.
func TestBootstrapDeleteErrorsCoverage(t *testing.T) {
	db, server := openKnowledgeDB(t)
	server.failOn = "DELETE FROM"
	if err := boostrapExercises(db); err == nil {
		t.Fatal("boostrapExercises must fail when the embedding cleanup fails")
	}
}

// Replacing the exercise equipment association returns the wire
// error from the join table statements.
func TestBootstrapAssociationErrorCoverage(t *testing.T) {
	db, server := openKnowledgeDB(t)
	server.failOn = "exercise_equipment"
	if err := boostrapExercises(db); err == nil {
		t.Fatal("boostrapExercises must fail when the association write fails")
	}
}

// writeAnimations fills the animations folder of the scratch
// directory chdirFeatures prepared with the given files.
func writeAnimations(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "animations"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, "animations", name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBootstrapAnimationsCoverage(t *testing.T) {
	db, server := openKnowledgeDB(t)
	dir := chdirFeatures(t, map[string]string{})
	writeAnimations(t, dir, map[string]string{
		"barbell-full-squat.json": `{"schema":"vigor-exercise-animation/1"}`,
		"burpee.json":             `{"schema":"vigor-exercise-animation/1"}`,
		"notes.txt":               "not an animation",
	})
	if err := bootstrapAnimations(db); err != nil {
		t.Fatalf("bootstrapAnimations: %v", err)
	}
	if !server.saw(`insert into "exercise_animations"`) {
		t.Fatal("no animation inserts recorded")
	}
}

// Without the animations directory the bootstrap skips the step:
// the catalog ships without animations, not with a failed build.
func TestBootstrapAnimationsMissingDirCoverage(t *testing.T) {
	db, server := openKnowledgeDB(t)
	chdirFeatures(t, map[string]string{})
	if err := bootstrapAnimations(db); err != nil {
		t.Fatalf("bootstrapAnimations without directory: %v", err)
	}
	if server.saw(`insert into "exercise_animations"`) {
		t.Fatal("animation inserts recorded without a directory")
	}
}

func TestBootstrapAnimationsBadJSONCoverage(t *testing.T) {
	db, _ := openKnowledgeDB(t)
	dir := chdirFeatures(t, map[string]string{})
	writeAnimations(t, dir, map[string]string{"burpee.json": "{bad"})
	if err := bootstrapAnimations(db); err == nil {
		t.Fatal("bootstrapAnimations must fail on a malformed document")
	}
}

func TestBootstrapAnimationsStoreErrorCoverage(t *testing.T) {
	db, server := openKnowledgeDB(t)
	dir := chdirFeatures(t, map[string]string{})
	writeAnimations(t, dir, map[string]string{
		"burpee.json": `{"schema":"vigor-exercise-animation/1"}`,
	})
	server.failOn = "INSERT INTO"
	if err := bootstrapAnimations(db); err == nil {
		t.Fatal("bootstrapAnimations must fail when inserts fail")
	}
}

// testMannequinManifest is the manifest the models tests use: the real
// mannequin GLB and licence file, copied from the repository.
const testMannequinManifest = `{"models":[{"id":"quaternius-mannequin","displayName":"Quaternius Mannequin","licence":"CC0 1.0 Universal","source":"Universal Animation Library [Standard] (Quaternius)","file":"quaternius-mannequin.glb","licenceFile":"LICENSE-quaternius.txt"}]}`

// writeModels fills the models folder of the scratch directory
// chdirFeatures prepared with the given manifest and files.
func writeModels(t *testing.T, dir, manifest string, files map[string][]byte) {
	t.Helper()
	modelsDir := filepath.Join(dir, "features", "models")
	if err := os.MkdirAll(modelsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modelsDir, "manifest.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(modelsDir, name), content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// readPackageModel reads a committed file from features/models.
func readPackageModel(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(packageDir, "features", "models", name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// buildTestGLB frames the given node names as a minimal GLB file.
func buildTestGLB(t *testing.T, nodeNames []string) []byte {
	t.Helper()
	nodes := make([]map[string]string, 0, len(nodeNames))
	for _, name := range nodeNames {
		nodes = append(nodes, map[string]string{"name": name})
	}
	doc, err := json.Marshal(map[string]any{"asset": map[string]string{"version": "2.0"}, "nodes": nodes})
	if err != nil {
		t.Fatal(err)
	}
	for len(doc)%4 != 0 {
		doc = append(doc, ' ')
	}
	out := make([]byte, 0, 20+len(doc))
	out = append(out, []byte("glTF")...)
	version := make([]byte, 4)
	binary.LittleEndian.PutUint32(version, 2)
	out = append(out, version...)
	total := make([]byte, 4)
	binary.LittleEndian.PutUint32(total, uint32(20+len(doc)))
	out = append(out, total...)
	chunkLen := make([]byte, 4)
	binary.LittleEndian.PutUint32(chunkLen, uint32(len(doc)))
	out = append(out, chunkLen...)
	out = append(out, 0x4A, 0x53, 0x4F, 0x4E)
	out = append(out, doc...)
	return out
}

func TestBootstrapModelsCoverage(t *testing.T) {
	db, server := openKnowledgeDB(t)
	dir := chdirFeatures(t, map[string]string{})
	writeModels(t, dir, testMannequinManifest, map[string][]byte{
		"quaternius-mannequin.glb": readPackageModel(t, "quaternius-mannequin.glb"),
		"LICENSE-quaternius.txt":   readPackageModel(t, "LICENSE-quaternius.txt"),
	})
	if err := bootstrapModels(db); err != nil {
		t.Fatalf("bootstrapModels: %v", err)
	}
	if !server.saw(`insert into "exercise_models"`) {
		t.Fatal("no model inserts recorded")
	}
}

func TestBootstrapModelsMissingDirCoverage(t *testing.T) {
	db, server := openKnowledgeDB(t)
	chdirFeatures(t, map[string]string{})
	if err := bootstrapModels(db); err != nil {
		t.Fatalf("bootstrapModels without manifest: %v", err)
	}
	if server.saw(`insert into "exercise_models"`) {
		t.Fatal("model inserts recorded without a manifest")
	}
}

func TestBootstrapModelsBadManifestCoverage(t *testing.T) {
	db, _ := openKnowledgeDB(t)
	dir := chdirFeatures(t, map[string]string{})
	writeModels(t, dir, "{bad", map[string][]byte{})
	if err := bootstrapModels(db); err == nil {
		t.Fatal("bootstrapModels must fail on a malformed manifest")
	}
}

func TestBootstrapModelsEntryErrorCoverage(t *testing.T) {
	db, _ := openKnowledgeDB(t)
	dir := chdirFeatures(t, map[string]string{})
	writeModels(t, dir, `{"models":[{"id":"model-a"}]}`, map[string][]byte{})
	if err := bootstrapModels(db); err == nil {
		t.Fatal("bootstrapModels must fail on a manifest entry without a file")
	}
	dir = chdirFeatures(t, map[string]string{})
	writeModels(t, dir, `{"models":[{"file":"model-a.glb"}]}`, map[string][]byte{})
	if err := bootstrapModels(db); err == nil {
		t.Fatal("bootstrapModels must fail on a manifest entry without an id")
	}
}

func TestBootstrapModelsLicenceMissingCoverage(t *testing.T) {
	db, _ := openKnowledgeDB(t)
	dir := chdirFeatures(t, map[string]string{})
	writeModels(t, dir, testMannequinManifest, map[string][]byte{
		"quaternius-mannequin.glb": readPackageModel(t, "quaternius-mannequin.glb"),
	})
	if err := bootstrapModels(db); err == nil {
		t.Fatal("bootstrapModels must fail when the licence file is missing")
	}
}

func TestBootstrapModelsFileMissingCoverage(t *testing.T) {
	db, _ := openKnowledgeDB(t)
	dir := chdirFeatures(t, map[string]string{})
	writeModels(t, dir, testMannequinManifest, map[string][]byte{
		"LICENSE-quaternius.txt": readPackageModel(t, "LICENSE-quaternius.txt"),
	})
	if err := bootstrapModels(db); err == nil {
		t.Fatal("bootstrapModels must fail when the GLB file is missing")
	}
}

func TestBootstrapModelsMissingJointCoverage(t *testing.T) {
	db, _ := openKnowledgeDB(t)
	dir := chdirFeatures(t, map[string]string{})
	writeModels(t, dir, `{"models":[{"id":"stub","file":"stub.glb"}]}`, map[string][]byte{
		"stub.glb": buildTestGLB(t, []string{"pelvis", "spine_01"}),
	})
	if err := bootstrapModels(db); err == nil {
		t.Fatal("bootstrapModels must fail on a model missing a required joint")
	}
}

func TestBootstrapModelsBadGLBCoverage(t *testing.T) {
	db, _ := openKnowledgeDB(t)
	dir := chdirFeatures(t, map[string]string{})
	writeModels(t, dir, `{"models":[{"id":"stub","file":"stub.glb"}]}`, map[string][]byte{
		"stub.glb": []byte("not a glb"),
	})
	if err := bootstrapModels(db); err == nil {
		t.Fatal("bootstrapModels must fail on a malformed GLB")
	}
}

func TestBootstrapModelsStoreErrorCoverage(t *testing.T) {
	db, server := openKnowledgeDB(t)
	dir := chdirFeatures(t, map[string]string{})
	writeModels(t, dir, testMannequinManifest, map[string][]byte{
		"quaternius-mannequin.glb": readPackageModel(t, "quaternius-mannequin.glb"),
		"LICENSE-quaternius.txt":   readPackageModel(t, "LICENSE-quaternius.txt"),
	})
	server.failOn = "INSERT INTO"
	if err := bootstrapModels(db); err == nil {
		t.Fatal("bootstrapModels must fail when inserts fail")
	}
}

func TestGLBNodeNamesCoverage(t *testing.T) {
	names, err := glbNodeNames(buildTestGLB(t, []string{"pelvis", "Head"}))
	if err != nil {
		t.Fatalf("glbNodeNames: %v", err)
	}
	if len(names) != 2 || names[0] != "pelvis" || names[1] != "Head" {
		t.Fatalf("glbNodeNames = %v", names)
	}
	for name, data := range map[string][]byte{
		"short":       []byte("glTF"),
		"bad magic":   []byte("XXXX00000000000000000000"),
		"bad json":    append(append([]byte("glTF"), 2, 0, 0, 0, 24, 0, 0, 0, 4, 0, 0, 0, 0x4A, 0x53, 0x4F, 0x4E), []byte("{bad")...),
		"overrun":     append(append([]byte("glTF"), 2, 0, 0, 0, 24, 0, 0, 0, 255, 255, 0, 0, 0x4A, 0x53, 0x4F, 0x4E), []byte("{}")...),
		"wrong chunk": append(append([]byte("glTF"), 2, 0, 0, 0, 24, 0, 0, 0, 2, 0, 0, 0, 0x4E, 0x49, 0x42, 0x00), []byte("{}")...),
	} {
		if _, err := glbNodeNames(data); err == nil {
			t.Fatalf("glbNodeNames must fail on %s", name)
		}
	}
}

// testWebP builds a minimal valid WebP file with the given canvas
// dimensions, VP8X chunk only: RIFF size + WEBP magic + VP8X
// header. The bytes carry a decodable header, not a viewable image.
func testWebP(width, height int) []byte {
	data := make([]byte, 30)
	copy(data[0:4], "RIFF")
	binary.LittleEndian.PutUint32(data[4:8], uint32(len(data)-8))
	copy(data[8:12], "WEBP")
	copy(data[12:16], "VP8X")
	binary.LittleEndian.PutUint32(data[16:20], 10)
	data[24] = byte(width - 1)
	data[25] = byte((width - 1) >> 8)
	data[26] = byte((width - 1) >> 16)
	data[27] = byte(height - 1)
	data[28] = byte((height - 1) >> 8)
	data[29] = byte((height - 1) >> 16)
	return data
}

func TestWebPDimensionsCoverage(t *testing.T) {
	vp8 := testWebP(256, 256)
	copy(vp8[12:16], "VP8 ")
	vp8[20], vp8[21], vp8[22] = 0, 0, 0
	vp8[23], vp8[24], vp8[25] = 0x9d, 0x01, 0x2a
	binary.LittleEndian.PutUint16(vp8[26:28], 256)
	binary.LittleEndian.PutUint16(vp8[28:30], 128)
	vp8l := testWebP(256, 256)[:25]
	binary.LittleEndian.PutUint32(vp8l[4:8], uint32(len(vp8l)-8))
	copy(vp8l[12:16], "VP8L")
	vp8l[20] = 0x2f
	binary.LittleEndian.PutUint32(vp8l[21:25], 255|(127<<14))
	if width, height, err := webpDimensions(testWebP(256, 256)); err != nil || width != 256 || height != 256 {
		t.Fatalf("webpDimensions VP8X = %dx%d, %v", width, height, err)
	}
	if width, height, err := webpDimensions(vp8); err != nil || width != 256 || height != 128 {
		t.Fatalf("webpDimensions VP8 = %dx%d, %v", width, height, err)
	}
	if width, height, err := webpDimensions(vp8l); err != nil || width != 256 || height != 128 {
		t.Fatalf("webpDimensions VP8L = %dx%d, %v", width, height, err)
	}
	for name, data := range map[string][]byte{
		"short":        []byte("RIFF"),
		"bad magic":    append([]byte("XXXX"), testWebP(256, 256)[4:]...),
		"truncated":    append(testWebP(256, 256)[:20], 0xff, 0xff, 0xff, 0xff),
		"unknown":      func() []byte { d := testWebP(256, 256); copy(d[12:16], "ABCD"); return d }(),
		"VP8X short":   testWebP(256, 256)[:24],
		"VP8 bad code": func() []byte { d := testWebP(256, 256); copy(d[12:16], "VP8 "); return d }(),
		"VP8 zero": func() []byte {
			d := testWebP(256, 256)
			copy(d[12:16], "VP8 ")
			d[23], d[24], d[25] = 0x9d, 0x01, 0x2a
			return d
		}(),
		"VP8L bad signature": func() []byte { d := testWebP(256, 256)[:25]; copy(d[12:16], "VP8L"); return d }(),
	} {
		if _, _, err := webpDimensions(data); err == nil {
			t.Fatalf("webpDimensions must fail on %s", name)
		}
	}
}

// writeStills fills one exercise folder's still directory in the
// scratch directory chdirFeatures prepared (variant file name →
// content).
func writeStills(t *testing.T, dir, exerciseID string, files map[string]string) {
	t.Helper()
	stillDir := filepath.Join(dir, "features", "exercises", exerciseID, "still")
	if err := os.MkdirAll(stillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(stillDir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBootstrapStillsCoverage(t *testing.T) {
	db, server := openKnowledgeDB(t)
	dir := chdirFeatures(t, map[string]string{
		"exercises/fake-press/en.json": fakeExerciseJSON,
	})
	writeStills(t, dir, "fake-press", map[string]string{
		"female.webp": string(testWebP(256, 256)),
		"male.webp":   string(testWebP(256, 256)),
		"notes.txt":   "not a still",
	})
	if err := os.MkdirAll(filepath.Join(dir, "features", "exercises",
		"fake-press", "still", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := bootstrapStills(db); err != nil {
		t.Fatalf("bootstrapStills: %v", err)
	}
	if !server.saw(`insert into "exercise_stills"`) {
		t.Fatal("no still inserts recorded")
	}
}

// Without the exercises directory the bootstrap skips the step:
// the catalog ships without stills, not with a failed build. An
// exercise folder without a still directory has no blobs.
func TestBootstrapStillsMissingDirCoverage(t *testing.T) {
	db, server := openKnowledgeDB(t)
	chdirFeatures(t, map[string]string{})
	if err := bootstrapStills(db); err != nil {
		t.Fatalf("bootstrapStills without directory: %v", err)
	}
	if server.saw(`insert into "exercise_stills"`) {
		t.Fatal("still inserts recorded without a directory")
	}

	db, server = openKnowledgeDB(t)
	chdirFeatures(t, map[string]string{
		"exercises/fake-press/en.json": fakeExerciseJSON,
	})
	if err := bootstrapStills(db); err != nil {
		t.Fatalf("bootstrapStills without still directory: %v", err)
	}
	if server.saw(`insert into "exercise_stills"`) {
		t.Fatal("still inserts recorded without a still directory")
	}
}

func TestBootstrapStillsBadWebP(t *testing.T) {
	db, _ := openKnowledgeDB(t)
	dir := chdirFeatures(t, map[string]string{
		"exercises/fake-press/en.json": fakeExerciseJSON,
	})
	writeStills(t, dir, "fake-press", map[string]string{"female.webp": "not a webp at all"})
	if err := bootstrapStills(db); err == nil {
		t.Fatal("bootstrapStills must fail on a malformed WebP")
	}
}

func TestBootstrapStillsBadName(t *testing.T) {
	db, _ := openKnowledgeDB(t)
	dir := chdirFeatures(t, map[string]string{
		"exercises/fake-press/en.json": fakeExerciseJSON,
	})
	writeStills(t, dir, "fake-press", map[string]string{"front.webp": string(testWebP(256, 256))})
	if err := bootstrapStills(db); err == nil {
		t.Fatal("bootstrapStills must fail on a file that is not a catalog variant")
	}
}

func TestBootstrapStillsStoreErrorCoverage(t *testing.T) {
	db, server := openKnowledgeDB(t)
	dir := chdirFeatures(t, map[string]string{
		"exercises/fake-press/en.json": fakeExerciseJSON,
	})
	writeStills(t, dir, "fake-press", map[string]string{
		"female.webp": string(testWebP(256, 256)),
	})
	server.failOn = "INSERT INTO"
	if err := bootstrapStills(db); err == nil {
		t.Fatal("bootstrapStills must fail when inserts fail")
	}
}

// TestValidateKnowledgeFiles guards the shipped mapped core and
// authored context (cycle 024): the real files validate, and each
// mutation class fails the image build instead of shipping.
func TestValidateKnowledgeFiles(t *testing.T) {
	if err := validateKnowledgeFiles(); err != nil {
		t.Fatalf("validateKnowledgeFiles on shipped files: %v", err)
	}

	files := []string{"facts.json", "methodologies.json", "goals.json", "types.json", "flags.json", "muscles.json"}
	load := func(t *testing.T) map[string][]map[string]any {
		t.Helper()
		loaded := make(map[string][]map[string]any, len(files))
		for _, name := range files {
			raw, err := os.ReadFile(filepath.Join(packageDir, "features", name))
			if err != nil {
				t.Fatal(err)
			}
			var rows []map[string]any
			if err := json.Unmarshal(raw, &rows); err != nil {
				t.Fatal(err)
			}
			loaded[name] = rows
		}
		return loaded
	}
	run := func(t *testing.T, mutate func(map[string][]map[string]any)) {
		t.Helper()
		loaded := load(t)
		mutate(loaded)
		contents := make(map[string]string, len(files))
		for _, name := range files {
			raw, err := json.Marshal(loaded[name])
			if err != nil {
				t.Fatal(err)
			}
			contents[name] = string(raw)
		}
		chdirFeatures(t, contents)
		if err := validateKnowledgeFiles(); err == nil {
			t.Fatal("validateKnowledgeFiles must fail on the mutation")
		}
	}

	cases := map[string]func(map[string][]map[string]any){
		"duplicate slug": func(loaded map[string][]map[string]any) {
			loaded["facts.json"][1]["id"] = loaded["facts.json"][0]["id"]
		},
		"duplicate claim": func(loaded map[string][]map[string]any) {
			loaded["facts.json"][1]["content"] = loaded["facts.json"][0]["content"]
		},
		"nutrition area": func(loaded map[string][]map[string]any) {
			loaded["facts.json"][0]["area"] = "nutrition"
		},
		"supplement advice": func(loaded map[string][]map[string]any) {
			loaded["facts.json"][0]["content"] = "Take creatine before training."
		},
		"unknown node": func(loaded map[string][]map[string]any) {
			loaded["facts.json"][0]["primary_node"] = "NOWHERE"
		},
		"pinned fills cap": func(loaded map[string][]map[string]any) {
			for _, fact := range loaded["facts.json"] {
				if fact["primary_node"] == "TARGET_MUSCLES" {
					fact["pinned"] = true
				}
			}
		},
		"missing context": func(loaded map[string][]map[string]any) {
			delete(loaded["muscles.json"][0], "context")
		},
		"context item over cap": func(loaded map[string][]map[string]any) {
			ctx := loaded["muscles.json"][0]["context"].(map[string]any)
			ctx["applies_when"] = []any{"one two three four five six seven eight nine ten eleven twelve thirteen"}
		},
		"unresolved evidence": func(loaded map[string][]map[string]any) {
			ctx := loaded["methodologies.json"][0]["context"].(map[string]any)
			ctx["evidence"] = []any{map[string]any{"fact_id": "missing-fact"}}
		},
		"unknown pair": func(loaded map[string][]map[string]any) {
			ctx := loaded["methodologies.json"][0]["context"].(map[string]any)
			ctx["pairs_with"] = []any{"missingelement"}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) { run(t, mutate) })
	}
}

func TestValidateDifficulty(t *testing.T) {
	for _, difficulty := range []int{5, 45, 100} {
		if err := validateDifficulty(model.Exercise{ID: "fixture", Difficulty: difficulty}); err != nil {
			t.Errorf("difficulty %d: %v, want accepted", difficulty, err)
		}
	}
	for _, difficulty := range []int{0, 3, 48, 105} {
		if err := validateDifficulty(model.Exercise{ID: "fixture", Difficulty: difficulty}); err == nil {
			t.Errorf("difficulty %d accepted, want rejection", difficulty)
		}
	}
}
