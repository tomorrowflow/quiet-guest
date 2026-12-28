// Command summarize creates the summary of a transcription that was saved as JSON (from
// GET /api/transcriptions/:id) and prints it as JSON. It uses the same settings as the
// server: OLLAMA_ENDPOINT, SUMMARY_MODEL, SUMMARY_MAX_CONTEXT and SUMMARY_LANGUAGE.
package main

import (
	"fmt"
	"os"

	"github.com/goccy/go-json"

	"codeberg.org/pluja/whishper/models"
	"codeberg.org/pluja/whishper/summarize"
)

func run() error {
	if len(os.Args) != 2 {
		return fmt.Errorf("usage: summarize <transcription.json>")
	}
	if !summarize.Enabled() {
		return fmt.Errorf("set OLLAMA_ENDPOINT and SUMMARY_MODEL")
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		return err
	}
	var t models.Transcription
	if err := json.Unmarshal(data, &t); err != nil {
		return err
	}
	summary, err := summarize.Summarize(&t)
	if err != nil {
		return err
	}
	out := json.NewEncoder(os.Stdout)
	out.SetEscapeHTML(false)
	out.SetIndent("", "  ")
	return out.Encode(summary)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(1)
	}
}
