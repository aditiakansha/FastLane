// Command dbcheck proves the Neon connection works end to end. It never prints
// a URL with a password or any secret.
//
//	cd server && go run ./cmd/dbcheck
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"fastlane/internal/config"
	"fastlane/internal/store"
)

func main() {
	loaded, err := config.LoadEnv(".", 3)
	if err != nil {
		fmt.Println("FAIL reading .env:", err)
		os.Exit(1)
	}
	fmt.Println("env files loaded:", loaded)

	failed := false
	for _, name := range []string{"DATABASE_URL", "DATABASE_URL_UNPOOLED"} {
		if !check(name, os.Getenv(name)) {
			failed = true
		}
	}
	if failed {
		os.Exit(1)
	}
	fmt.Println("ALL OK")
}

func check(name, url string) bool {
	fmt.Printf("\n== %s ==\n", name)
	if url == "" {
		fmt.Println("FAIL: not set")
		return false
	}
	fmt.Println("target:", config.RedactURL(url))
	fmt.Println("pooled endpoint:", config.IsPooledHost(url))

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	start := time.Now()
	pool, err := store.NewPool(ctx, url, 2)
	if err != nil {
		fmt.Println("FAIL:", config.Scrub(err.Error(), url))
		return false
	}
	defer pool.Close()

	var version, db, user string
	if err := pool.QueryRow(ctx, "select version(), current_database(), current_user").Scan(&version, &db, &user); err != nil {
		fmt.Println("FAIL query:", config.Scrub(err.Error(), url))
		return false
	}
	fmt.Printf("first query (incl. connect / cold start): %s\n", time.Since(start).Round(time.Millisecond))
	fmt.Println("server:", version)
	fmt.Println("database:", db, "| user:", user)

	// Warm latency.
	t := time.Now()
	for i := 0; i < 5; i++ {
		var one int
		if err := pool.QueryRow(ctx, "select 1").Scan(&one); err != nil {
			fmt.Println("FAIL warm query:", config.Scrub(err.Error(), url))
			return false
		}
	}
	fmt.Printf("warm round trip: %s avg over 5\n", (time.Since(t) / 5).Round(time.Millisecond))

	// Write/read round trip inside a transaction that is always rolled back.
	tx, err := pool.Begin(ctx)
	if err != nil {
		fmt.Println("FAIL begin:", config.Scrub(err.Error(), url))
		return false
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, "create temp table fl_probe (id int primary key, note text) on commit drop"); err != nil {
		fmt.Println("FAIL create temp table:", config.Scrub(err.Error(), url))
		return false
	}
	if _, err := tx.Exec(ctx, "insert into fl_probe values ($1, $2), ($3, $4)", 1, "alpha", 2, "beta"); err != nil {
		fmt.Println("FAIL insert:", config.Scrub(err.Error(), url))
		return false
	}
	var n int
	var notes string
	if err := tx.QueryRow(ctx, "select count(*), string_agg(note, ',' order by id) from fl_probe").Scan(&n, &notes); err != nil {
		fmt.Println("FAIL select:", config.Scrub(err.Error(), url))
		return false
	}
	if n != 2 || notes != "alpha,beta" {
		fmt.Printf("FAIL: round trip returned n=%d notes=%q\n", n, notes)
		return false
	}
	fmt.Println("write/read round trip: ok (rolled back, nothing left behind)")
	return true
}
