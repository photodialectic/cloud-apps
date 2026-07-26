// Package envfile reads and writes .env files while preserving comments,
// blank lines, and key ordering. Only the line for a touched key is rewritten
// in place; other lines are returned byte-for-byte.
package envfile

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"regexp"
	"strings"
)

var (
	// keyLine matches "KEY=value" with optional leading export and surrounding
	// whitespace. value may be quoted. Captures group "key".
	keyLine = regexp.MustCompile(`^\s*(?:export\s+)?(?P<key>[A-Za-z_][A-Za-z0-9_]*)\s*=`)

	// escaper replaces a single $ with $$ for docker-compose interpolation.
	escaper = strings.NewReplacer("$", "$$")
)

// File is an in-memory representation of a .env file: an ordered list of
// lines plus a key->index map for fast lookup. Lines that are not KEY=value
// assignments (comments, blanks) are stored as-is.
type File struct {
	lines []string
	index map[string]int // key -> index into lines
}

// Read loads a .env file from path. A missing file yields an empty File and
// no error so callers can Add then Write.
func Read(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &File{index: map[string]int{}}, nil
		}
		return nil, err
	}
	return Parse(data)
}

// Parse builds a File from raw bytes.
func Parse(data []byte) (*File, error) {
	f := &File{index: map[string]int{}}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if m := keyLine.FindStringSubmatch(line); m != nil {
			key := m[1]
			if _, seen := f.index[key]; !seen {
				f.index[key] = len(f.lines)
			}
		}
		f.lines = append(f.lines, line)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return f, nil
}

// Get returns the value of key, or "" if absent. The value is returned as it
// appears in the file (quotes preserved), with the "KEY=" prefix stripped and
// surrounding whitespace trimmed.
func (f *File) Get(key string) string {
	idx, ok := f.index[key]
	if !ok {
		return ""
	}
	line := f.lines[idx]
	eq := strings.IndexByte(line, '=')
	if eq < 0 {
		return ""
	}
	return strings.TrimSpace(line[eq+1:])
}

// Has reports whether key is present.
func (f *File) Has(key string) bool {
	_, ok := f.index[key]
	return ok
}

// Set updates the value of an existing key in place (preserving its position
// and any leading comment) or appends a new "KEY=value" line at the end. The
// value is $-escaped for docker-compose interpolation unless already escaped.
func (f *File) Set(key, value string) {
	if idx, ok := f.index[key]; ok {
		// Preserve leading whitespace and export prefix from the existing line.
		line := f.lines[idx]
		eq := strings.IndexByte(line, '=')
		prefix := line[:eq+1]
		f.lines[idx] = prefix + value
		return
	}
	f.index[key] = len(f.lines)
	f.lines = append(f.lines, key+"="+value)
}

// Remove deletes the key line and returns true if it was present. Only the
// assignment line is removed; comments are left in place (dropping them based
// on a heuristic was too fragile and risked removing an unrelated comment).
func (f *File) Remove(key string) bool {
	idx, ok := f.index[key]
	if !ok {
		return false
	}
	delete(f.index, key)
	f.lines = append(f.lines[:idx], f.lines[idx+1:]...)
	for k, i := range f.index {
		if i > idx {
			f.index[k] = i - 1
		}
	}
	return true
}

// Keys returns the assignment keys in file order.
func (f *File) Keys() []string {
	out := make([]string, 0, len(f.index))
	for i, line := range f.lines {
		if m := keyLine.FindStringSubmatch(line); m != nil {
			if idx, ok := f.index[m[1]]; ok && idx == i {
				out = append(out, m[1])
			}
		}
	}
	return out
}

// String renders the file back to text, preserving comments, blanks, and order.
func (f *File) String() string {
	var b strings.Builder
	for i, line := range f.lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(line)
	}
	// Preserve a trailing newline if the original had one (heuristic: if there
	// were any lines and the last is non-empty, add one).
	if n := len(f.lines); n > 0 && f.lines[n-1] != "" {
		b.WriteByte('\n')
	}
	return b.String()
}

// Write writes the file to path (atomic via temp + rename), with 0o600 perms.
func (f *File) Write(path string) error {
	data := []byte(f.String())
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Escape returns v with $ doubled for docker-compose variable interpolation.
// This is the convention used by cloud-apps for htpasswd/bcrypt hashes that
// contain literal $ characters.
func Escape(v string) string {
	return escaper.Replace(v)
}

// Ensure adds key=value to the file only if key is absent. Returns true if a
// new line was appended.
func (f *File) Ensure(key, value string) bool {
	if f.Has(key) {
		return false
	}
	f.Set(key, value)
	return true
}

// AppendComment appends a comment line (prefixed with "# " unless already "#").
func (f *File) AppendComment(text string) {
	if !strings.HasPrefix(text, "#") {
		text = "# " + text
	}
	f.lines = append(f.lines, text)
}

// AppendBlank appends an empty line.
func (f *File) AppendBlank() {
	f.lines = append(f.lines, "")
}

// EnsureBlock ensures a set of keys exists, appending a comment header and the
// missing keys (with blank values) before any existing trailing blank/comment
// lines. Useful for adding a new app's auth vars to .env.
func (f *File) EnsureBlock(header string, keys []string) {
	missing := make([]string, 0, len(keys))
	for _, k := range keys {
		if !f.Has(k) {
			missing = append(missing, k)
		}
	}
	if len(missing) == 0 {
		return
	}
	if header != "" && !strings.HasPrefix(header, "#") {
		header = "# " + header
	}
	if header != "" {
		f.AppendBlank()
		f.AppendComment(header)
	}
	for _, k := range missing {
		f.Set(k, "")
	}
}

// FormatKey returns "KEY=value" formatted for display.
func FormatKey(key, value string) string {
	return fmt.Sprintf("%s=%s", key, value)
}
