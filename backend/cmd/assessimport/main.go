// Command assessimport loads the results of an assessment held outside the
// platform as campaigns: assessees, assessors, every mark and comment.
//
//	.tools/venv/bin/python -I scripts/assessment_to_json.py "<folder>" marks.json
//	assessimport -file marks.json -plan plan.json            # dry run: writes nothing
//	assessimport -file marks.json -plan plan.json -commit    # write
//
// The plan (see internal/assessimport.Plan) names the campaigns, the spellings
// the matcher cannot resolve and the people to create first. Creating anyone
// needs -onef, the raw 1F payload, so that nobody 1F already has is made twice.
//
// Campaigns are created under review («admin_review» by default): HR confirms
// and publishes them in the platform, and only then do employees see results.
//
// marks.json and the plan hold personal data: keep them out of git and delete
// the copies made for a production run.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"hrprogress/internal/assessimport"
	"hrprogress/internal/db"
	"hrprogress/internal/profileimport"
)

func main() {
	var (
		file     = flag.String("file", "", "JSON produced by scripts/assessment_to_json.py (required)")
		planFile = flag.String("plan", "", "plan of the run: campaigns, name spellings, people to create (required)")
		commit   = flag.Bool("commit", false, "write the changes; without this the run is a dry run")
		replace  = flag.Bool("replace", false, "delete the plan's campaigns that already exist and load them again (never a confirmed or published one)")
		oneF     = flag.String("onef", "", "raw 1F payload; required when the plan creates anyone")
		dsn      = flag.String("dsn", os.Getenv("DATABASE_URL"), "Postgres connection string")
		timeout  = flag.Duration("timeout", 10*time.Minute, "overall timeout")
	)
	flag.Parse()
	if *file == "" || *planFile == "" || *dsn == "" {
		flag.Usage()
		fmt.Fprintln(os.Stderr, "\n-file and -plan are required, and DATABASE_URL (or -dsn) must be set")
		os.Exit(2)
	}

	parsed, err := assessimport.LoadFile(*file)
	if err != nil {
		fmt.Fprintln(os.Stderr, "read marks file:", err)
		os.Exit(1)
	}
	plan, err := assessimport.LoadPlan(*planFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, "read plan:", err)
		os.Exit(1)
	}
	opt := assessimport.Options{DryRun: !*commit, Replace: *replace}
	if *oneF != "" {
		if opt.Roster, err = profileimport.LoadOneFRoster(*oneF); err != nil {
			fmt.Fprintln(os.Stderr, "read 1F payload:", err)
			os.Exit(1)
		}
		fmt.Printf("1F list: %d people (used to avoid creating duplicates)\n", opt.Roster.Size())
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	pool, err := db.NewPool(ctx, *dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, "connect:", err)
		os.Exit(1)
	}
	defer pool.Close()

	report, err := assessimport.New(pool).Run(ctx, parsed, plan, opt)
	if report != nil {
		fmt.Print(report)
	}
	switch {
	case errors.Is(err, assessimport.ErrNotCommitted):
		fmt.Fprintln(os.Stderr, "\nNothing was written: fix the problems above and run again.")
		os.Exit(1)
	case err != nil:
		fmt.Fprintln(os.Stderr, "import failed:", err)
		os.Exit(1)
	case !*commit && len(report.Problems) > 0:
		fmt.Println("\nDry run: nothing was written. A commit would be refused until the problems above are fixed.")
	case !*commit:
		fmt.Println("\nDry run: nothing was written. Re-run with -commit to apply.")
	}
}
