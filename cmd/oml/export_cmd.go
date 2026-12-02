package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/brenoniehues/oh-my-logs/internal/config"
	"github.com/brenoniehues/oh-my-logs/internal/export"
	"github.com/brenoniehues/oh-my-logs/internal/parser"
	"github.com/brenoniehues/oh-my-logs/internal/record"
	"github.com/brenoniehues/oh-my-logs/internal/serial"
)

func runExportCommand(appCfg *config.AppConfig, args []string) int {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	flagHTML := fs.String("html", "", "output HTML Log Capsule path (e.g. session.html)")
	flagProfile := fs.String("profile", "", "parser profile name or .yaml path")
	flagTitle := fs.String("title", "", "custom title for the HTML page")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, `Usage:
  oml export --html <output.html> [--profile <name|path>] <input.log>

Options:
  --html <path>         Destination HTML Log Capsule file (default: <input>.html)
  --profile <name|path> Profile used to parse log fields (e.g. zephyr)
  --title <text>        Custom document title
`)
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "export: missing input log file path")
		fs.Usage()
		return 2
	}

	inPath := fs.Arg(0)
	outPath := strings.TrimSpace(*flagHTML)
	if outPath == "" {
		base := strings.TrimSuffix(inPath, filepath.Ext(inPath))
		outPath = base + ".html"
	}

	var p parser.Parser = parser.NewRawParser()
	profName := "Raw"
	if *flagProfile != "" {
		profPath := config.ResolveProfilePath(appCfg, *flagProfile)
		if profPath == "" {
			profPath = *flagProfile
		}
		prof, err := parser.LoadProfile(profPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "export: load profile %q: %v\n", *flagProfile, err)
			return 1
		}
		built, err := prof.BuildParser()
		if err != nil {
			fmt.Fprintf(os.Stderr, "export: build parser: %v\n", err)
			return 1
		}
		p = built
		profName = prof.Name
	}

	src, err := serial.NewFileSource(inPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "export: %v\n", err)
		return 1
	}
	defer src.Stop()

	var records []record.Record
	var id uint64
	for line := range src.Lines() {
		clean := serial.CleanTerminalLine(line)
		if strings.TrimSpace(clean) == "" {
			continue
		}
		id++
		rec, err := p.Parse(clean)
		if err != nil || rec.Fields == nil {
			rec = record.NewRecord(clean)
			rec.Fields["message"] = clean
		}
		rec.ID = id
		if rec.Raw == "" {
			rec.Raw = clean
		}
		records = append(records, rec)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "export: create dir: %v\n", err)
		return 1
	}
	f, err := os.Create(outPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "export: create %q: %v\n", outPath, err)
		return 1
	}
	defer f.Close()

	title := strings.TrimSpace(*flagTitle)
	if title == "" {
		title = fmt.Sprintf("oh-my-logs — %s", filepath.Base(inPath))
	}
	if err := export.WriteHTMLCapsule(f, records, export.HTMLOptions{
		Title:       title,
		ProfileName: profName,
		ExportedAt:  time.Now(),
	}); err != nil {
		fmt.Fprintf(os.Stderr, "export: %v\n", err)
		return 1
	}

	fmt.Printf("✓ Exported %d records to %s\n", len(records), outPath)
	return 0
}
