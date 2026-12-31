// transitreports publishes a trailing-year ZIP of two public summary CSVs.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"thundercitizen/internal/database"
	"thundercitizen/internal/spaces"
	"thundercitizen/internal/transit"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	dir := flag.String("dir", "", "new output directory")
	bucket := flag.String("bucket", "", "Spaces bucket; omit to export locally only")
	endpoint := flag.String("endpoint", spaces.DefaultEndpoint, "Spaces endpoint")
	basePrefix := flag.String("prefix", "transit/reports", "object directory prefix")
	flag.Parse()
	if *dir == "" {
		return fmt.Errorf("-dir is required")
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	conn, err := database.ConnectOne(ctx, dbURL)
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())
	if err := os.Mkdir(*dir, 0o755); err != nil {
		return err
	}
	name := transit.ReportBundleFilename()
	outPath := filepath.Join(*dir, name)
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	err = transit.WriteReportBundle(ctx, conn, f, time.Now())
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if *bucket == "" {
		fmt.Println("Reports exported to", *dir)
		return nil
	}
	store, err := spaces.NewFromEnv(*endpoint, *bucket)
	if err != nil {
		return err
	}
	prefix := strings.Trim(*basePrefix, "/") + "/archive/" + time.Now().UTC().Format("20060102T150405.000000000Z") + "/"
	if _, err := store.UploadVerified(ctx, prefix+name, outPath, true); err != nil {
		return err
	}
	fmt.Printf("Publish this configuration after the ZIP upload verifies:\nTRANSIT_REPORT_BASE_URL=%s/\n", store.PublicURL(prefix))
	return nil
}
