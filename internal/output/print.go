package output

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
)

// Printer writes human or JSON output to stdout, with color applied only when
// stdout is a TTY and NO_COLOR is unset.
type Printer struct {
	w     io.Writer
	json  bool
	color bool
}

// NewPrinter builds a Printer for stdout. jsonMode forces raw JSON output.
func NewPrinter(jsonMode bool) *Printer {
	return &Printer{w: os.Stdout, json: jsonMode, color: colorEnabled(os.Stdout)}
}

// JSONMode reports whether the printer emits JSON.
func (p *Printer) JSONMode() bool { return p.json }

// JSON marshals v as indented JSON and writes it.
func (p *Printer) JSON(v any) error {
	enc := json.NewEncoder(p.w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// Raw writes a string verbatim.
func (p *Printer) Raw(s string) { fmt.Fprint(p.w, s) }

// Line writes a string followed by a newline.
func (p *Printer) Line(s string) { fmt.Fprintln(p.w, s) }

// Linef writes a formatted line.
func (p *Printer) Linef(format string, a ...any) { fmt.Fprintf(p.w, format+"\n", a...) }

// ANSI helpers — no-ops when color is disabled.
const (
	ansiReset  = "\033[0m"
	ansiBold   = "\033[1m"
	ansiDim    = "\033[2m"
	ansiCyan   = "\033[36m"
	ansiGreen  = "\033[32m"
	ansiYellow = "\033[33m"
)

func (p *Printer) wrap(code, s string) string {
	if !p.color {
		return s
	}
	return code + s + ansiReset
}

func (p *Printer) Bold(s string) string   { return p.wrap(ansiBold, s) }
func (p *Printer) Dim(s string) string    { return p.wrap(ansiDim, s) }
func (p *Printer) Cyan(s string) string   { return p.wrap(ansiCyan, s) }
func (p *Printer) Green(s string) string  { return p.wrap(ansiGreen, s) }
func (p *Printer) Yellow(s string) string { return p.wrap(ansiYellow, s) }
