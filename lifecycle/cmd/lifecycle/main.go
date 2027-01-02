// Command lifecycle runs one simulated user life against Vigor.
// Manual only: no CI workflow launches it.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/streambinder/vigor/lifecycle/actor"
	"github.com/streambinder/vigor/lifecycle/coverage"
	"github.com/streambinder/vigor/lifecycle/engine"
	"github.com/streambinder/vigor/lifecycle/profiles"
	"github.com/streambinder/vigor/lifecycle/vigor"
)

var exit = os.Exit

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "lifecycle:", err)
		exit(1)
	}
}

func run(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("lifecycle", flag.ContinueOnError)
	fs.SetOutput(out)
	profileID := fs.String("profile", "experienced-hypertrophy-posture", "seed profile ID")
	length := fs.String("length", "1m", "run length: 1w, 1m, 6m, or 1y")
	seed := fs.Int64("seed", 1, "run seed")
	startText := fs.String("start", "2027-01-04", "simulated start date YYYY-MM-DD")
	outDir := fs.String("out", "", "run output directory (default lifecycle/runs/<profile>-<length>-<seed>)")
	actorKind := fs.String("actor", "provider", "actor: provider or stub (stub is an explicit test double)")
	vigorKind := fs.String("vigor", "real", "adapter: real or fake (fake is an explicit test double)")
	features := fs.String("features", filepath.Join("..", "knowledge", "features"), "knowledge features directory")
	feedback := fs.String("feedback", engine.FeedbackBoth, "feedback variant: both, slider-only, or challenge-only")
	coverageCheck := fs.String("coverage-check", "", "comma-separated complete run directories to gate for feature coverage, then exit")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *coverageCheck != "" {
		summary, err := coverage.CheckDirs(strings.Split(*coverageCheck, ","))
		if summary != "" {
			fmt.Fprint(out, summary)
		}
		return err
	}
	profile, ok := profiles.ByID(*profileID)
	if !ok {
		return fmt.Errorf("unknown profile %q", *profileID)
	}
	start, err := time.Parse("2006-01-02", *startText)
	if err != nil {
		return fmt.Errorf("start date: %w", err)
	}
	var act actor.Actor
	switch *actorKind {
	case "provider":
		cfg, err := actor.ConfigFromEnv()
		if err != nil {
			return err
		}
		act = actor.NewProvider(cfg)
	case "stub":
		act = actor.NewStub(*seed)
	default:
		return fmt.Errorf("unknown actor %q: use provider or stub", *actorKind)
	}
	var adapter engine.Adapter
	switch *vigorKind {
	case "real":
		adapter = vigor.NewReal()
	case "fake":
		adapter = vigor.NewFake()
	default:
		return fmt.Errorf("unknown vigor adapter %q: use real or fake", *vigorKind)
	}
	manifest, err := engine.Run(context.Background(), engine.Config{
		Profile: profile, Length: *length, Seed: *seed, Start: start,
		Actor: act, Adapter: adapter, OutDir: *outDir, FeaturesDir: *features,
		Feedback: *feedback,
	})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "profile=%s length=%s days=%d sessions=%d anomalies=%d actor=%s vigor=%s\n",
		manifest.Profile, manifest.Length, manifest.Days, manifest.Sessions,
		manifest.Anomalies, manifest.Actor, manifest.Vigor)
	return err
}
