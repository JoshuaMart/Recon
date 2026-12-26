package api

import (
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/JoshuaMart/recon/internal/search"
)

// exporter writes rows in one format.
type exporter struct {
	contentType string
	// light is a format that needs neither technologies nor thumbnails.
	light bool
	write func(search.Row) error
	// close writes what is still buffered.
	close func() error
}

func newExporter(format string, w io.Writer) (exporter, error) {
	switch format {
	case "", "json":
		return jsonExporter(w), nil
	case "csv":
		return csvExporter(w), nil
	case "urls":
		return lineExporter(w, search.Row.URL), nil
	case "hosts":
		return lineExporter(w, func(r search.Row) string { return r.Host }), nil
	}
	return exporter{}, badField("format is json, csv, urls or hosts")
}

func nothingBuffered() error { return nil }

func jsonExporter(w io.Writer) exporter {
	enc := json.NewEncoder(w)
	return exporter{
		contentType: "application/x-ndjson",
		write:       func(r search.Row) error { return enc.Encode(r) },
		close:       nothingBuffered,
	}
}

func csvExporter(w io.Writer) exporter {
	cw := csv.NewWriter(w)
	// Buffered, as the rows are: an error writing it comes out at close.
	_ = cw.Write([]string{"kind", "key", "url", "program", "state", "status", "title", "technologies", "first_seen", "page_status", "page_title"})
	return exporter{
		contentType: "text/csv",
		write: func(r search.Row) error {
			return cw.Write([]string{
				r.Kind, cell(r.Key), cell(r.URL()), cell(r.Program), r.Lifecycle, code(r.StatusCode),
				cell(deref(r.Title)), cell(strings.Join(r.Technologies, " ")), r.FirstSeen.Format(time.RFC3339),
				code(r.PageStatus), cell(deref(r.PageTitle)),
			})
		},
		close: func() error {
			cw.Flush()
			return cw.Error()
		},
	}
}

// lineExporter writes one value per line, without the empty and repeated ones.
func lineExporter(w io.Writer, value func(search.Row) string) exporter {
	seen := map[string]bool{"": true}
	return exporter{
		contentType: "text/plain; charset=utf-8",
		light:       true,
		write: func(r search.Row) error {
			v := value(r)
			if seen[v] {
				return nil
			}
			seen[v] = true
			_, err := io.WriteString(w, v+"\n")
			return err
		},
		close: nothingBuffered,
	}
}

// code is a status as text, empty when there is none.
func code(status *int32) string {
	if status == nil {
		return ""
	}
	return strconv.Itoa(int(*status))
}

// cell keeps a spreadsheet from running a value as a formula: titles and
// technologies are written by the targets.
func cell(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}

func (s *server) searchExport(w http.ResponseWriter, r *http.Request) {
	req := s.searchRequest(r)
	// The query is compiled before anything is written, so an unknown field is
	// still a 400 and never an empty 200 that reads as an empty inventory.
	if err := search.Validate(r.Context(), s.Store.Pool, req); err != nil {
		s.searchError(w, r, err)
		return
	}
	noTwins, err := omitsTwins(r)
	if err != nil {
		s.searchError(w, r, err)
		return
	}
	out, err := newExporter(r.URL.Query().Get("format"), w)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", out.contentType)
	err = search.Export(r.Context(), s.Store.Pool, req, search.ExportOptions{Light: out.light, NoTwins: noTwins}, out.write)
	if cerr := out.close(); err == nil {
		err = cerr
	}
	if err != nil {
		// Headers are sent: the client sees a truncated body, the log says why.
		s.Log.ErrorContext(r.Context(), "export", "err", err)
	}
}

// omitsTwins reads what the export leaves out. An unknown name is refused, or
// it would leave nothing out in silence.
func omitsTwins(r *http.Request) (bool, error) {
	switch r.URL.Query().Get("omit") {
	case "":
		return false, nil
	case "twins":
		return true, nil
	}
	return false, badField("omit is twins or nothing")
}

// searchExportCount says how many lines an export of URLs has, and how many it
// would have without leaving anything out.
func (s *server) searchExportCount(w http.ResponseWriter, r *http.Request) {
	req := s.searchRequest(r)
	noTwins, err := omitsTwins(r)
	if err == nil {
		err = search.Validate(r.Context(), s.Store.Pool, req)
	}
	if err != nil {
		s.searchError(w, r, err)
		return
	}
	// The exporter itself counts, so that the number is the one of the file.
	count := func(noTwins bool) (lines, error) {
		var n lines
		out := lineExporter(&n, search.Row.URL)
		err := search.Export(r.Context(), s.Store.Pool, req, search.ExportOptions{Light: out.light, NoTwins: noTwins}, out.write)
		return n, err
	}
	all, err := count(false)
	kept := all
	if err == nil && noTwins {
		kept, err = count(true)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"urls": kept, "all": all})
}

// lines counts what is written to it, one line at a time.
type lines int

func (n *lines) Write(p []byte) (int, error) {
	*n++
	return len(p), nil
}
