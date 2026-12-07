// Command cpsimport loads the approved ЦПС (цифровой профиль сотрудника)
// into the platform: movement history, the approved strengths / areas to
// develop / artifacts / development notes, and ДЧР's corrections of the
// questionnaire answers.
//
//	scripts/cps_to_json.py ЦПС/ cps.json
//	cpsimport -file cps.json            # dry run: matches and counts, writes nothing
//	cpsimport -file cps.json -commit    # write
//
// Safe to re-run with a newer approved file: it replaces its own history
// entries and blocks, and leaves anything HR changed in the platform after
// the file's approval date.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"hrprogress/internal/db"
	"hrprogress/internal/profileimport"
)

func main() {
	var (
		file    = flag.String("file", "", "path to the JSON produced by scripts/cps_to_json.py (required)")
		commit  = flag.Bool("commit", false, "write the changes; without this the run is a dry run")
		dsn     = flag.String("dsn", os.Getenv("DATABASE_URL"), "Postgres connection string")
		timeout = flag.Duration("timeout", 5*time.Minute, "overall timeout")
	)
	flag.Parse()
	if *file == "" || *dsn == "" {
		flag.Usage()
		fmt.Fprintln(os.Stderr, "\n-file is required, and DATABASE_URL (or -dsn) must be set")
		os.Exit(2)
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	parsed, err := profileimport.LoadCPSFile(*file)
	if err != nil {
		fmt.Fprintln(os.Stderr, "read ЦПС file:", err)
		os.Exit(1)
	}
	pool, err := db.NewPool(ctx, *dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, "connect:", err)
		os.Exit(1)
	}
	defer pool.Close()

	report, err := profileimport.NewCPSImporter(pool).Run(ctx, parsed, !*commit)
	if err != nil {
		fmt.Fprintln(os.Stderr, "import failed:", err)
		os.Exit(1)
	}
	fmt.Print(report)
	if !*commit {
		fmt.Println("\nNothing was written. Re-run with -commit to apply.")
	}
}
