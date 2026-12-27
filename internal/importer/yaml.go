package importer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	yaml "go.yaml.in/yaml/v3"
)

type YAMLSource struct {
	filePath string
}

func NewYAML(filePath string) (*YAMLSource, error) {
	if _, err := os.Stat(filePath); err != nil {
		return nil, fmt.Errorf("yaml file: %w", err)
	}
	return &YAMLSource{filePath: filePath}, nil
}

func (s *YAMLSource) Name() string {
	base := filepath.Base(s.filePath)
	lower := strings.ToLower(base)
	switch {
	case strings.HasSuffix(lower, ".yaml"):
		return base[:len(base)-len(".yaml")]
	case strings.HasSuffix(lower, ".yml"):
		return base[:len(base)-len(".yml")]
	default:
		return base
	}
}

func (s *YAMLSource) Stream(ctx context.Context) (<-chan Record, <-chan error) {
	records := make(chan Record, 64)
	errs := make(chan error, 1)

	go func() {
		defer close(records)
		defer close(errs)

		data, err := os.ReadFile(s.filePath)
		if err != nil {
			errs <- fmt.Errorf("read yaml: %w", err)
			return
		}

		objects, err := parseYAMLObjects(data)
		if err != nil {
			errs <- fmt.Errorf("parse yaml: %w", err)
			return
		}

		name := s.Name()
		for i, obj := range objects {
			if ctx.Err() != nil {
				return
			}

			rec := Record{
				SourceID:   fmt.Sprintf("yaml:%s:%d", name, i),
				SourceDSN:  s.filePath,
				Table:      name,
				Fields:     obj,
				PrimaryKey: yamlPrimaryKey(obj, i),
			}
			select {
			case records <- rec:
			case <-ctx.Done():
				return
			}
		}
	}()
	return records, errs
}

func (s *YAMLSource) Close() error { return nil }

func yamlPrimaryKey(obj map[string]any, index int) string {
	for _, key := range []string{"id", "_id"} {
		if v, ok := obj[key]; ok && v != nil {
			if s := strings.TrimSpace(fmt.Sprintf("%v", v)); s != "" {
				return s
			}
		}
	}
	return fmt.Sprintf("%d", index)
}

func resolveYAMLAlias(n *yaml.Node) *yaml.Node {
	for depth := 0; n != nil && n.Kind == yaml.AliasNode && n.Alias != nil && depth < 32; depth++ {
		n = n.Alias
	}
	return n
}

func isYAMLNull(n *yaml.Node) bool {
	return n == nil || n.Kind == 0 || (n.Kind == yaml.ScalarNode && n.ShortTag() == "!!null")
}

func parseYAMLObjects(data []byte) ([]map[string]any, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	dec := yaml.NewDecoder(bytes.NewReader(data))

	var all []map[string]any
	for {
		var doc yaml.Node
		if err := dec.Decode(&doc); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, fmt.Errorf("unmarshal yaml: %w", err)
		}
		objs, err := decodeYAMLDocument(&doc)
		if err != nil {
			return nil, err
		}
		all = append(all, objs...)
	}
	return all, nil
}

func decodeYAMLDocument(doc *yaml.Node) ([]map[string]any, error) {
	if doc == nil || doc.Kind == 0 || len(doc.Content) == 0 {
		return nil, nil
	}
	root := resolveYAMLAlias(doc.Content[0])
	if isYAMLNull(root) {
		return nil, nil
	}

	switch root.Kind {
	case yaml.SequenceNode:
		if len(root.Content) == 0 {
			return nil, nil
		}
		result := make([]map[string]any, 0, len(root.Content))
		for idx, item := range root.Content {
			elem := resolveYAMLAlias(item)
			if elem == nil || elem.Kind != yaml.MappingNode {
				return nil, fmt.Errorf("yaml sequence element %d: expected mapping", idx)
			}
			var m map[string]any
			if err := item.Decode(&m); err != nil {
				return nil, fmt.Errorf("decode yaml sequence element %d: %w", idx, err)
			}
			if m == nil {
				m = map[string]any{}
			}
			result = append(result, m)
		}
		return result, nil

	case yaml.MappingNode:
		// Check wrapper keys in document order for a list of objects (e.g. {students: [{...}, ...]}).
		for i := 0; i+1 < len(root.Content); i += 2 {
			valNode := resolveYAMLAlias(root.Content[i+1])
			if valNode == nil || valNode.Kind != yaml.SequenceNode {
				continue
			}
			var result []map[string]any
			for _, item := range valNode.Content {
				elem := resolveYAMLAlias(item)
				if elem == nil || elem.Kind != yaml.MappingNode {
					continue
				}
				var m map[string]any
				if err := item.Decode(&m); err != nil {
					return nil, fmt.Errorf("decode yaml nested item: %w", err)
				}
				if m == nil {
					m = map[string]any{}
				}
				result = append(result, m)
			}
			if len(result) > 0 {
				return result, nil
			}
		}

		// Single object — return it as a one-element list.
		var obj map[string]any
		if err := doc.Content[0].Decode(&obj); err != nil {
			return nil, fmt.Errorf("unmarshal yaml: %w", err)
		}
		if obj == nil {
			obj = map[string]any{}
		}
		return []map[string]any{obj}, nil

	default:
		return nil, fmt.Errorf("unmarshal yaml: expected mapping or sequence")
	}
}
