package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"

	"github.com/danday-git/hris-platform/internal/infrastructure/database"
)

func main() {
	var (
		dbURL string
		dir   string
	)
	flag.StringVar(&dbURL, "database-url", os.Getenv("DATABASE_URL"), "PostgreSQL connection URL (defaults to DATABASE_URL)")
	flag.StringVar(&dir, "dir", envOrDefault("MIGRATIONS_DIR", "migrations"), "Path to SQL migration files")
	flag.Parse()

	args := flag.Args()
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: migrate [-database-url URL] [-dir PATH] <up|down|version|steps N|force V>")
		os.Exit(2)
	}

	mg, err := database.NewMigrator(dbURL, dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "migrate init error: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = mg.Close() }()

	switch args[0] {
	case "up":
		if err := mg.Up(); err != nil {
			fatalf("migrate up failed: %v", err)
		}
		fmt.Println("migrations applied successfully")
	case "down":
		if len(args) > 2 || (len(args) == 2 && args[1] != "1") {
			fatalf("down rolls back exactly one migration; use steps -N for a reviewed multi-step rollback")
		}
		if err := mg.Steps(-1); err != nil {
			fatalf("migrate down failed: %v", err)
		}
		fmt.Println("rolled back one migration")
	case "version":
		v, dirty, err := mg.Version()
		if err != nil {
			fatalf("migrate version failed: %v", err)
		}
		fmt.Printf("version=%d dirty=%v\n", v, dirty)
	case "steps":
		if len(args) < 2 {
			fatalf("steps requires an integer argument")
		}
		n, err := strconv.Atoi(args[1])
		if err != nil {
			fatalf("invalid steps value %q: %v", args[1], err)
		}
		if err := mg.Steps(n); err != nil {
			fatalf("migrate steps failed: %v", err)
		}
		fmt.Printf("applied %d migration step(s)\n", n)
	case "force":
		if len(args) < 2 {
			fatalf("force requires a version integer")
		}
		v, err := strconv.Atoi(args[1])
		if err != nil {
			fatalf("invalid force version %q: %v", args[1], err)
		}
		if err := mg.Force(v); err != nil {
			fatalf("migrate force failed: %v", err)
		}
		fmt.Printf("forced schema version to %d\n", v)
	default:
		fatalf("unknown command %q", args[0])
	}
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
