package compose

import (
	"fmt"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"
)

// Parse builds a Document from raw YAML bytes using the goccy AST parser,
// which preserves key ordering (unlike yaml.Unmarshal into MapSlice, which
// loses ordering when nested maps are deserialized as map[string]interface{}).
func Parse(data []byte) (*Document, error) {
	file, err := parser.ParseBytes(data, 0)
	if err != nil {
		return nil, fmt.Errorf("parse docker-compose.yml: %w", err)
	}
	if len(file.Docs) == 0 || file.Docs[0].Body == nil {
		return &Document{root: yaml.MapSlice{}}, nil
	}
	mn, ok := file.Docs[0].Body.(*ast.MappingNode)
	if !ok {
		return nil, fmt.Errorf("parse docker-compose.yml: expected mapping at document root, got %T", file.Docs[0].Body)
	}
	root := mappingNodeToMapSlice(mn)
	return &Document{root: root}, nil
}

// mappingNodeToMapSlice converts an AST MappingNode to an ordered yaml.MapSlice.
func mappingNodeToMapSlice(n *ast.MappingNode) yaml.MapSlice {
	ms := make(yaml.MapSlice, 0, len(n.Values))
	for _, mv := range n.Values {
		ms = append(ms, yaml.MapItem{
			Key:   mapKeyString(mv.Key),
			Value: nodeToValue(mv.Value),
		})
	}
	return ms
}

// mapKeyString extracts the string key from an AST MapKeyNode.
func mapKeyString(n ast.MapKeyNode) string {
	if n == nil {
		return ""
	}
	switch t := n.(type) {
	case *ast.StringNode:
		return t.Value
	case *ast.MergeKeyNode:
		return "<<"
	default:
		return n.String()
	}
}

// nodeToValue converts an AST Node into a Go value suitable for yaml.MapItem.Value.
func nodeToValue(n ast.Node) interface{} {
	if n == nil {
		return nil
	}
	switch t := n.(type) {
	case *ast.MappingNode:
		return mappingNodeToMapSlice(t)
	case *ast.SequenceNode:
		out := make([]interface{}, 0, len(t.Values))
		for _, v := range t.Values {
			out = append(out, nodeToValue(v))
		}
		return out
	case *ast.StringNode:
		return t.Value
	case *ast.IntegerNode:
		if v, ok := t.Value.(int64); ok {
			return v
		}
		if v, ok := t.Value.(uint64); ok {
			return v
		}
		return t.Value
	case *ast.FloatNode:
		return t.Value
	case *ast.BoolNode:
		return t.Value
	case *ast.NullNode:
		return nil
	case *ast.LiteralNode:
		if t.Value != nil {
			return t.Value.Value
		}
		return ""
	case *ast.AnchorNode:
		return nodeToValue(t.Value)
	case *ast.AliasNode:
		return nodeToValue(t.Value)
	case *ast.TagNode:
		return nodeToValue(t.Value)
	case *ast.MappingValueNode:
		return yaml.MapSlice{{
			Key:   mapKeyString(t.Key),
			Value: nodeToValue(t.Value),
		}}
	default:
		return n.String()
	}
}
