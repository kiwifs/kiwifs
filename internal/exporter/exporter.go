package exporter

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/kiwifs/kiwifs/internal/links"
	"github.com/kiwifs/kiwifs/internal/markdown"
	"github.com/kiwifs/kiwifs/internal/search"
	"github.com/kiwifs/kiwifs/internal/storage"
	"github.com/kiwifs/kiwifs/internal/vectorstore"
)

var errLimitReached = errors.New("export limit reached")

// Options controls the export behaviour.
type Options struct {
	Format            string   // "jsonl" | "csv" | "parquet"
	PathPrefix        string   // scope to a subdirectory
	Columns           []string // frontmatter fields (CSV mode)
	IncludeContent    bool
	IncludeLinks      bool
	IncludeGitMeta    bool
	IncludeEmbeddings bool
	Output            io.Writer
	SchemaWriter      io.Writer // if set, writes a schema.json sidecar for ML compatibility
	EmbeddingModel    string    // model name for schema metadata
	EmbeddingDims     int       // vector dimensions for schema metadata
	Limit             int
}

// Record is one exported file.
type Record struct {
	Path        string         `json:"path"`
	Content     string         `json:"content,omitempty"`
	Frontmatter map[string]any `json:"frontmatter"`
	LinksOut    []string       `json:"links_out,omitempty"`
	LinksIn     []string       `json:"links_in,omitempty"`
	WordCount   int            `json:"word_count"`
	CreatedAt   string         `json:"created_at,omitempty"`
	UpdatedAt   string         `json:"updated_at,omitempty"`
	Embeddings  []EmbChunk     `json:"embeddings,omitempty"`
}

// EmbChunk is a single embedding chunk for ML export.
type EmbChunk struct {
	ChunkIdx int       `json:"chunk_idx"`
	Text     string    `json:"text"`
	Vector   []float32 `json:"vector"`
}

// EmbeddingProvider retrieves stored embedding vectors for a file path.
type EmbeddingProvider interface {
	GetVectors(ctx context.Context, path string) ([]vectorstore.Chunk, error)
}

// backlinkQuerier is satisfied by search.SQLite.
type backlinkQuerier interface {
	Backlinks(ctx context.Context, target string) ([]links.Entry, error)
}

// Export walks the store, builds Records, and writes them in the requested format.
func Export(ctx context.Context, store storage.Storage, searcher search.Searcher, vecs EmbeddingProvider, opts Options) (int, error) {
	if opts.Output == nil {
		return 0, fmt.Errorf("output writer is required")
	}

	switch opts.Format {
	case "parquet":
		return ExportParquet(ctx, store, searcher, opts.Output, opts)
	case "jsonl", "csv":
	default:
		return 0, fmt.Errorf("unsupported export format %q (expected jsonl, csv, or parquet)", opts.Format)
	}

	var bq backlinkQuerier
	if opts.IncludeLinks {
		bq, _ = searcher.(backlinkQuerier)
	}

	count := 0
	var csvWriter *csv.Writer
	var csvHeaders []string
	autoCSV := opts.Format == "csv" && len(opts.Columns) == 0
	var autoRows []csvRow

	if opts.Format == "csv" {
		csvWriter = csv.NewWriter(opts.Output)
		if len(opts.Columns) > 0 {
			csvHeaders = append([]string{"path"}, opts.Columns...)
			if err := csvWriter.Write(csvHeaders); err != nil {
				return 0, err
			}
		}
	}

	err := storage.Walk(ctx, store, "/", func(e storage.Entry) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		seen := count
		if autoCSV {
			seen = len(autoRows)
		}
		if opts.Limit > 0 && seen >= opts.Limit {
			return errLimitReached
		}
		if opts.PathPrefix != "" && !pathUnderPrefix(e.Path, opts.PathPrefix) {
			return nil
		}

		content, err := store.Read(ctx, e.Path)
		if err != nil {
			return nil
		}

		parsed, _ := markdown.Parse(content)
		fm := parsed.Frontmatter
		if fm == nil {
			fm = map[string]any{}
		}

		if autoCSV {
			autoRows = append(autoRows, csvRow{path: e.Path, fm: fm})
			if opts.Limit > 0 && len(autoRows) >= opts.Limit {
				return errLimitReached
			}
			return nil
		}

		switch opts.Format {
		case "jsonl":
			body := markdown.BodyAfterFrontmatter(content)
			wordCount := len(strings.Fields(body))

			rec := Record{
				Path:        e.Path,
				Frontmatter: fm,
				WordCount:   wordCount,
			}

			if opts.IncludeContent {
				rec.Content = string(content)
			}

			if opts.IncludeLinks {
				rec.LinksOut = links.Extract(content)
				if bq != nil {
					entries, err := bq.Backlinks(ctx, e.Path)
					if err == nil {
						for _, en := range entries {
							rec.LinksIn = append(rec.LinksIn, en.Path)
						}
					}
				}
			}

			if opts.IncludeEmbeddings && vecs != nil {
				chunks, err := vecs.GetVectors(ctx, e.Path)
				if err == nil && len(chunks) > 0 {
					for _, c := range chunks {
						rec.Embeddings = append(rec.Embeddings, EmbChunk{
							ChunkIdx: c.ChunkIdx,
							Text:     c.Text,
							Vector:   c.Vector,
						})
					}
				}
			}

			data, err := json.Marshal(rec)
			if err != nil {
				return nil
			}
			if _, err := opts.Output.Write(data); err != nil {
				return err
			}
			if _, err := opts.Output.Write([]byte("\n")); err != nil {
				return err
			}

		case "csv":
			if err := writeCSVRow(csvWriter, e.Path, fm, csvHeaders[1:], false); err != nil {
				return err
			}
		}

		count++
		if opts.Limit > 0 && count >= opts.Limit {
			return errLimitReached
		}
		return nil
	})
	if errors.Is(err, errLimitReached) {
		err = nil
	}

	if err == nil && autoCSV && len(autoRows) > 0 {
		// Compute the union of frontmatter keys across all exported files so
		// columns absent from the first file are not silently dropped.
		csvHeaders = autoDetectColumns(autoRows)
		if werr := csvWriter.Write(csvHeaders); werr != nil {
			err = werr
		}
		for _, r := range autoRows {
			if err != nil {
				break
			}
			if err = writeCSVRow(csvWriter, r.path, r.fm, csvHeaders[1:], true); err != nil {
				break
			}
			count++
		}
	}

	if csvWriter != nil {
		csvWriter.Flush()
		if flushErr := csvWriter.Error(); flushErr != nil && err == nil {
			err = flushErr
		}
	}

	if err == nil && opts.IncludeEmbeddings && opts.SchemaWriter != nil {
		if serr := writeSchema(opts, count); serr != nil {
			return count, serr
		}
	}

	return count, err
}

func writeSchema(opts Options, recordCount int) error {
	model := opts.EmbeddingModel
	if model == "" {
		model = "all-MiniLM-L6-v2"
	}
	dims := opts.EmbeddingDims
	if dims <= 0 {
		dims = 384
	}
	schema := map[string]any{
		"format": opts.Format,
		"fields": map[string]any{
			"path":        map[string]any{"type": "string", "description": "File path in knowledge base"},
			"frontmatter": map[string]any{"type": "object", "description": "Structured metadata"},
			"content":     map[string]any{"type": "string", "description": "Full markdown content"},
			"word_count":  map[string]any{"type": "integer"},
			"embeddings": map[string]any{
				"type": "array",
				"items": map[string]any{
					"chunk_idx": map[string]any{"type": "integer"},
					"text":      map[string]any{"type": "string"},
					"vector":    map[string]any{"type": "array", "items": map[string]any{"type": "float32"}, "dimensions": dims},
				},
			},
		},
		"embedding_model":      model,
		"embedding_dimensions": dims,
		"exported_at":          time.Now().UTC().Format(time.RFC3339),
		"record_count":         recordCount,
	}
	data, err := json.MarshalIndent(schema, "", "  ")
	if err != nil {
		return err
	}
	if _, err := opts.SchemaWriter.Write(data); err != nil {
		return err
	}
	_, err = opts.SchemaWriter.Write([]byte("\n"))
	return err
}

type csvRow struct {
	path string
	fm   map[string]any
}

func autoDetectColumns(rows []csvRow) []string {
	seen := make(map[string]struct{})
	for _, r := range rows {
		for k := range r.fm {
			if !strings.HasPrefix(k, "_") {
				seen[k] = struct{}{}
			}
		}
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return append([]string{"path"}, keys...)
}

func getNestedField(fm map[string]any, key string) any {
	parts := strings.Split(key, ".")
	var current any = fm
	for _, part := range parts {
		switch m := current.(type) {
		case map[string]any:
			current = m[part]
		case map[any]any:
			current = m[part]
		default:
			return nil
		}
	}
	return current
}

func writeCSVRow(w *csv.Writer, path string, fm map[string]any, columns []string, auto bool) error {
	row := make([]string, len(columns)+1)
	row[0] = path
	for i, col := range columns {
		// Detected headers are literal top-level keys, even when they contain dots.
		v := fm[col]
		if !auto {
			v = getNestedField(fm, col)
		}
		cell, err := flattenValue(v)
		if err != nil {
			return fmt.Errorf("export %s column %q: %w", path, col, err)
		}
		row[i+1] = cell
	}
	return w.Write(row)
}

func flattenValue(v any) (string, error) {
	if v == nil {
		return "", nil
	}
	switch val := v.(type) {
	case string:
		return val, nil
	case float64:
		if val == float64(int64(val)) {
			return fmt.Sprintf("%d", int64(val)), nil
		}
		return fmt.Sprintf("%g", val), nil
	case int:
		return fmt.Sprintf("%d", val), nil
	case int64:
		return fmt.Sprintf("%d", val), nil
	case bool:
		if val {
			return "true", nil
		}
		return "false", nil
	case []any:
		parts := make([]string, len(val))
		for i, item := range val {
			part, err := flattenValue(item)
			if err != nil {
				return "", err
			}
			parts[i] = part
		}
		return strings.Join(parts, ", "), nil
	case map[string]any, map[any]any:
		data, err := json.Marshal(val)
		return string(data), err
	default:
		return fmt.Sprintf("%v", val), nil
	}
}
