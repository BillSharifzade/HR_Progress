// Command sortexperience puts every employee's work history in card order —
// the current or latest job first — using the rules in internal/experience.
// It is meant for rows stored before the profile kept them in order; the
// questionnaire import, HR edits and card merges keep the order since.
//
// It is a dry run unless -commit is given: the report lists every card whose
// order would change, before and after, and what decided the new order.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hrprogress/internal/experience"
)

func main() {
	dsn := flag.String("dsn", os.Getenv("DATABASE_URL"), "Postgres connection string")
	commit := flag.Bool("commit", false, "write the new order (default: dry run)")
	flag.Parse()
	if *dsn == "" {
		fmt.Fprintln(os.Stderr, "set -dsn or DATABASE_URL")
		os.Exit(2)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, *dsn)
	if err != nil {
		fail(err)
	}
	defer pool.Close()
	if err := run(ctx, pool, *commit); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}

var basisText = map[experience.Basis]string{
	experience.BasisDates:     "по датам",
	experience.BasisTitles:    "по росту должностей (дат нет)",
	experience.BasisAsWritten: "дат и явного роста должностей нет — порядок анкеты сохранён",
	experience.BasisSorted:    "уже по порядку",
	experience.BasisSingle:    "одна запись",
}

func run(ctx context.Context, pool *pgxpool.Pool, commit bool) error {
	rows, err := pool.Query(ctx, `
		SELECT e.user_id, u.full_name
		  FROM user_work_experience e JOIN users u ON u.id = e.user_id
		 GROUP BY 1, 2 HAVING count(*) > 1
		 ORDER BY 2`)
	if err != nil {
		return err
	}
	type person struct {
		id   uuid.UUID
		name string
	}
	var people []person
	for rows.Next() {
		var p person
		if err := rows.Scan(&p.id, &p.name); err != nil {
			return err
		}
		people = append(people, p)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	mode := "DRY RUN — nothing written"
	if commit {
		mode = "COMMIT"
	}
	fmt.Printf("=== Work history order (%s) ===\n", mode)

	counts := map[string]int{}
	var moved, renumbered int
	now := time.Now()
	for _, p := range people {
		tx, err := pool.Begin(ctx)
		if err != nil {
			return err
		}
		ch, err := experience.Plan(ctx, tx, p.id, true, now)
		if err == nil && commit && ch.Changed {
			err = experience.Apply(ctx, tx, ch)
		}
		if err == nil && commit {
			err = tx.Commit(ctx)
		}
		_ = tx.Rollback(ctx)
		if err != nil {
			return fmt.Errorf("%s: %w", p.name, err)
		}

		key := string(ch.Basis)
		if ch.Reverse {
			key += ", reversed"
		}
		counts[key]++
		if !ch.Moved {
			if ch.Changed {
				renumbered++
			}
			continue
		}
		moved++
		how := basisText[ch.Basis]
		if ch.Reverse {
			how += "; анкета была написана от старого к новому"
		}
		fmt.Printf("\n%s — %s\n", p.name, how)
		for i := range ch.After {
			fmt.Printf("   %d. %-60s ← было %d. %s\n", i+1, ch.After[i].Label(), i+1, ch.Before[i].Label())
		}
	}

	fmt.Printf("\npeople with 2+ rows : %d\n", len(people))
	fmt.Printf("order changed       : %d\n", moved)
	fmt.Printf("renumbered only     : %d  (same order, tied positions made distinct)\n", renumbered)
	for _, k := range []string{"dates, reversed", "dates", "titles, reversed", "titles", "as_written", "sorted"} {
		if counts[k] > 0 {
			fmt.Printf("  %-18s: %d\n", k, counts[k])
		}
	}
	if !commit {
		fmt.Println("\nNothing was written. Re-run with -commit to apply.")
	}
	return nil
}
