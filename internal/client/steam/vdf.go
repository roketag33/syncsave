// Package steam reads, and only reads, the non-Steam shortcuts of the Steam
// client (story 5.1, E05-REQ-10): the binary shortcuts.vdf of each user of
// the device, so that the Daemon can tell which emulator a shortcut
// launches. Nothing here ever writes a file of Steam.
package steam

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

// Types of a field of the binary VDF format.
const (
	typeMap    = 0x00
	typeString = 0x01
	typeInt32  = 0x02
	typeFloat  = 0x03
	typeUint64 = 0x07
	typeEnd    = 0x08
)

// maxDepth bounds the nesting of maps a file may hold.
const maxDepth = 16

// ErrInvalid means the bytes are not a binary VDF document.
var ErrInvalid = errors.New("steam: invalid binary vdf")

// Node is one map of a binary VDF document: its fields by key, in lower
// case (the keys of shortcuts.vdf change case between versions of Steam).
// A field is a string, a uint32, a uint64, a float32 or a *Node.
type Node struct {
	Keys   []string
	Fields map[string]any
}

// String returns the string field key, "" when absent or of another type.
func (n *Node) String(key string) string {
	s, _ := n.Fields[strings.ToLower(key)].(string)
	return s
}

// Uint32 returns the 32-bit field key and whether it is there.
func (n *Node) Uint32(key string) (uint32, bool) {
	v, ok := n.Fields[strings.ToLower(key)].(uint32)
	return v, ok
}

// Map returns the map field key, nil when absent or of another type.
func (n *Node) Map(key string) *Node {
	m, _ := n.Fields[strings.ToLower(key)].(*Node)
	return m
}

// Parse reads a binary VDF document: the fields of its root map, up to the
// end of the data or its end marker.
func Parse(data []byte) (*Node, error) {
	p := &parser{data: data}
	root, err := p.node(0, true)
	if err != nil {
		return nil, err
	}
	return root, nil
}

type parser struct {
	data []byte
	pos  int
}

func (p *parser) byte() (byte, error) {
	if p.pos >= len(p.data) {
		return 0, fmt.Errorf("%w: unexpected end at %d", ErrInvalid, p.pos)
	}
	b := p.data[p.pos]
	p.pos++
	return b, nil
}

func (p *parser) cstring() (string, error) {
	i := bytes.IndexByte(p.data[p.pos:], 0)
	if i < 0 {
		return "", fmt.Errorf("%w: unterminated string at %d", ErrInvalid, p.pos)
	}
	s := string(p.data[p.pos : p.pos+i])
	p.pos += i + 1
	return s, nil
}

func (p *parser) fixed(n int) ([]byte, error) {
	if len(p.data)-p.pos < n {
		return nil, fmt.Errorf("%w: unexpected end at %d", ErrInvalid, p.pos)
	}
	b := p.data[p.pos : p.pos+n]
	p.pos += n
	return b, nil
}

// node reads the fields of a map up to its end marker; the root may also
// end with the data.
func (p *parser) node(depth int, root bool) (*Node, error) {
	if depth > maxDepth {
		return nil, fmt.Errorf("%w: too deep", ErrInvalid)
	}
	n := &Node{Fields: map[string]any{}}
	for {
		if root && p.pos == len(p.data) {
			return n, nil
		}
		t, err := p.byte()
		if err != nil {
			return nil, err
		}
		if t == typeEnd {
			return n, nil
		}
		key, err := p.cstring()
		if err != nil {
			return nil, err
		}
		var v any
		switch t {
		case typeMap:
			v, err = p.node(depth+1, false)
		case typeString:
			v, err = p.cstring()
		case typeInt32:
			var b []byte
			if b, err = p.fixed(4); err == nil {
				v = binary.LittleEndian.Uint32(b)
			}
		case typeFloat:
			var b []byte
			if b, err = p.fixed(4); err == nil {
				v = binary.LittleEndian.Uint32(b)
			}
		case typeUint64:
			var b []byte
			if b, err = p.fixed(8); err == nil {
				v = binary.LittleEndian.Uint64(b)
			}
		default:
			return nil, fmt.Errorf("%w: unknown type 0x%02x at %d", ErrInvalid, t, p.pos)
		}
		if err != nil {
			return nil, err
		}
		k := strings.ToLower(key)
		if _, dup := n.Fields[k]; !dup {
			n.Keys = append(n.Keys, k)
		}
		n.Fields[k] = v
	}
}
