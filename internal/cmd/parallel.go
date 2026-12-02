package cmd

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/nao1215/gup/internal/diagnose"
	"github.com/nao1215/gup/internal/goutil"
	"github.com/nao1215/gup/internal/parallel"
	"github.com/nao1215/gup/internal/print"
)

// countFormat returns the "[%Nd/%Nd]" progress format string for total
// packages, where N is the digit width of total (e.g. "[%2d/%2d]" for 10).
func countFormat(total int) string {
	digit := strconv.Itoa(len(strconv.Itoa(total)))
	return "[%" + digit + "d/%" + digit + "d]"
}

// summarizeResults builds the one-line summary printed in --quiet mode from the
// per-package results. isCheck selects the check wording (update-available)
// over the update wording (updated). Failures are counted first because a
// failed result may still carry a non-error status.
//
// The status cases below cover every non-failed result that check and update
// produce: check sets statusUpToDate/statusUpdateAvailable (and, for pinned
// packages, statusPinned/statusPinMismatch), and update sets
// statusUpToDate/statusUpdated (and statusPinned when a pin is already
// satisfied). A satisfied pin counts as up-to-date and an out-of-sync pin counts
// as an available update, so the summary totals stay consistent with the
// per-package lines. statusError is reached only with v.err set (counted as
// failed above), and statusInstalled is list-only, so neither needs a status
// case here. statusSkipped (a local build) is counted on its own.
// summarizeResults is not used by other commands.
func summarizeResults(results []updateResult, isCheck bool) string {
	var updated, upToDate, available, failed, skipped int
	for _, v := range results {
		switch {
		case v.err != nil:
			failed++
		case v.status == statusUpdateAvailable, v.status == statusPinMismatch:
			available++
		case v.status == statusUpdated:
			updated++
		case v.status == statusUpToDate, v.status == statusPinned:
			upToDate++
		case v.status == statusSkipped:
			skipped++
		}
	}
	// The skipped count is appended only when there is one, so the summary of a
	// run without local builds keeps its old shape.
	var tail string
	if skipped > 0 {
		tail = fmt.Sprintf(", %d skipped", skipped)
	}
	if isCheck {
		return fmt.Sprintf("gup: %d update available, %d up-to-date, %d failed%s", available, upToDate, failed, tail)
	}
	return fmt.Sprintf("gup: %d updated, %d up-to-date, %d failed%s", updated, upToDate, failed, tail)
}

// resultLineRenderer builds the per-package progress callback shared by update
// and check. The two commands differ only in two ways, captured as parameters:
// which results are worth showing in --quiet mode (showInQuiet) and how a
// package's state is described (resultStr). In quiet mode only the lines passing
// showInQuiet are printed, without the "[i/n]" counter (which would be sparse);
// otherwise every line is printed with the counter. The returned callback is
// passed to executePackages as onResult.
func resultLineRenderer(p *print.Printer, quiet bool, showInQuiet func(updateResult) bool, resultStr func(goutil.Package) string) func(string, updateResult) {
	return func(prefix string, v updateResult) {
		if v.status == statusSkipped {
			// A skipped binary is counted in the --quiet summary, not listed.
			if !quiet {
				p.Info(fmt.Sprintf("%s skip %s: %s", prefix, v.pkg.Name, v.skipReason))
			}
			return
		}
		if quiet {
			if showInQuiet(v) {
				p.Info(fmt.Sprintf("%s (%s)", v.pkg.ImportPath, resultStr(v.pkg)))
			}
			return
		}
		p.Info(fmt.Sprintf("%s %s (%s)", prefix, v.pkg.ImportPath, resultStr(v.pkg)))
	}
}

// executePackages runs worker over each package with signal-based cancellation
// and a per-package timeout, returning the exit code (1 if any package failed)
// and the per-package results in the original input order. It is the thin
// command-side adapter over the generic internal/parallel engine: it owns the
// signal context and the command-specific output (the shared "[i/n] <error>"
// line on STDERR for failures, and the command's own success/skip line via
// onResult for everything else).
//
// Human-readable progress is streamed in completion order, while the returned
// slice is in input order, so machine-readable (--json) output is deterministic
// across runs regardless of worker scheduling (#365). onResult may be nil
// (used by --json callers that render from the returned results instead).
func executePackages(p *print.Printer, pkgs []goutil.Package, cpus int, timeout time.Duration,
	worker func(context.Context, goutil.Package) updateResult,
	onResult func(prefix string, v updateResult)) (int, []updateResult) {
	ctx, cancel, signals := newSignalCancelContext()
	defer stopSignalCancelContext(cancel, signals)

	countFmt := countFormat(len(pkgs))
	exitCode := 0
	results := parallel.Run(ctx, pkgs, cpus, timeout, worker,
		func(p goutil.Package, err error) updateResult {
			return updateResult{pkg: p, err: err}
		},
		func(done, total int, v updateResult) {
			prefix := fmt.Sprintf(countFmt, done, total)
			if v.err != nil {
				exitCode = 1
				p.Err(fmt.Errorf("%s %s", prefix, v.err.Error()))
				if hint := diagnose.Hint(v.err); hint != "" {
					p.Hint(hint)
				}
			} else if onResult != nil {
				onResult(prefix, v)
			}
		})
	if msg := failedSummary(results); msg != "" {
		p.Err(errors.New(msg))
	}
	return exitCode, results
}

// failedSummary names the packages that failed in a run over more than one, in
// input order, for one last line on STDERR: the per-package errors scroll by
// among the progress lines, and a caller should not have to search for them.
// It returns "" when nothing failed or the run had a single package, whose
// error is already the last thing printed.
func failedSummary(results []updateResult) string {
	if len(results) <= 1 {
		return ""
	}
	var names []string
	for _, v := range results {
		if v.err != nil {
			names = append(names, v.pkg.Name)
		}
	}
	if len(names) == 0 {
		return ""
	}
	return fmt.Sprintf("%d of %d failed: %s", len(names), len(results), strings.Join(names, ", "))
}
