// import-ai admits caller-selected static AI data against the supplied original
// CTP2 schemas. It does not modify games or certify vanilla asset authenticity.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/justinfarrelldev/open-ctp-server/internal/gameplay/rules"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("import-ai", flag.ContinueOnError)
	flags.SetOutput(stderr)
	gameDir := flags.String("game-data-dir", "", "explicit game catalog directory (reference names only)")
	aiDir := flags.String("ai-data-dir", "", "explicit original AI catalog directory")
	format := flags.String("format", "identity", "output format: identity or catalog; schema compatibility is not proof of retail authenticity")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 || *gameDir == "" || *aiDir == "" || *format != "identity" && *format != "catalog" {
		fmt.Fprintln(stderr, "--game-data-dir and --ai-data-dir are required; --format must be identity or catalog; positional arguments are not supported")
		return 2
	}
	refs, err := rules.LoadOriginalAIReferences(*gameDir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	catalog, err := rules.LoadOriginalAI(*aiDir, refs)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	definitions, hash, err := rules.CanonicalOriginalAI(catalog)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if *format == "catalog" {
		if _, err := stdout.Write(append(definitions, '\n')); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	records := 0
	for _, file := range catalog.Files {
		records += len(file.Records)
	}
	identity := struct {
		SchemaVersion string `json:"schema_version"`
		SchemaSHA256  string `json:"schema_sha256"`
		ContentHash   string `json:"content_hash"`
		Files         int    `json:"files"`
		Records       int    `json:"records"`
	}{catalog.SchemaVersion, catalog.SchemaSHA256, hash, len(catalog.Files), records}
	if err := json.NewEncoder(stdout).Encode(identity); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
