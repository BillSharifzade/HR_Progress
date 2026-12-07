// Command mergeaccounts finds employee cards that duplicate a 1F card and
// merges them into it (see internal/accounts). The 1F sync does the same at
// the end of every run; this command is for looking first.
//
//	mergeaccounts            # dry run: what would be merged, and what needs a human
//	mergeaccounts -commit    # merge
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"hrprogress/internal/accounts"
	"hrprogress/internal/db"
)

func main() {
	var (
		commit = flag.Bool("commit", false, "merge; without this the run is a dry run")
		dsn    = flag.String("dsn", os.Getenv("DATABASE_URL"), "Postgres connection string")
	)
	flag.Parse()
	if *dsn == "" {
		flag.Usage()
		fmt.Fprintln(os.Stderr, "\nDATABASE_URL (or -dsn) must be set")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	pool, err := db.NewPool(ctx, *dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, "connect:", err)
		os.Exit(1)
	}
	defer pool.Close()

	rep, err := accounts.NewMerger(pool).Run(ctx, *commit)
	if err != nil {
		fmt.Fprintln(os.Stderr, "merge failed:", err)
		os.Exit(1)
	}
	fmt.Print(rep)
	if !*commit {
		fmt.Println("\nNothing was written. Re-run with -commit to merge.")
	}
}
