package main

import "flag"

// runRelease chains extract → sign → publish. Intended as the single command
// operators invoke for a normal bundle release. Each stage uses the same code
// paths as its standalone subcommand; failures bubble up with the same
// messages. Partial failure leaves `out` in a recoverable state — re-running
// is safe.
func runRelease(args []string) {
	fs := flag.NewFlagSet("release", flag.ExitOnError)
	out := fs.String("out", "data/muni", "bundle directory")
	dryRun := fs.Bool("dry-run", false, "build everything but skip the upload")
	if err := fs.Parse(args); err != nil {
		fail("flags: %v", err)
	}

	logf("release stage 1/3: extract\n")
	runExtract([]string{"-out", *out})

	logf("release stage 2/3: sign\n")
	runSign([]string{*out})

	logf("release stage 3/3: publish\n")
	pubArgs := []string{"-dir", *out}
	if *dryRun {
		pubArgs = append(pubArgs, "-dry-run")
	}
	runPublish(pubArgs)
}
