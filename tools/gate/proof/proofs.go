package proof

import (
	"errors"
	"fmt"
	"os"
	"path"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

type Exception struct {
	Rule       string `toml:"rule"`
	Path       string `toml:"path"`
	Reason     string `toml:"reason"`
	ApprovedBy string `toml:"approved_by"`
	Check      string `toml:"check"`
	Expires    string `toml:"expires"`
}

type Scope struct {
	Mode    string   `toml:"mode"`
	BaseRef string   `toml:"base_ref"`
	Paths   []string `toml:"paths"`
}

type File struct {
	Scope      Scope       `toml:"scope"`
	Exceptions []Exception `toml:"exception"`
	raw        map[string]toml.Primitive
	meta       toml.MetaData
	today      string
}

func Load(file string) (*File, error) {
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return &File{}, nil
	}
	if err != nil {
		return nil, err
	}
	var f File
	meta, err := toml.Decode(string(data), &f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	var raw map[string]toml.Primitive
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	f.raw, f.meta = raw, meta
	for i, e := range f.Exceptions {
		if _, err := time.Parse(time.DateOnly, e.Expires); err != nil || len(e.Expires) != len(time.DateOnly) {
			return nil, fmt.Errorf("%s: [[exception]] %d (%s %s) needs expires = \"YYYY-MM-DD\", got %q", file, i+1, e.Rule, e.Path, e.Expires)
		}
	}
	f.today = time.Now().UTC().Format(time.DateOnly)
	return &f, nil
}

func (f *File) Section(name string, v any) (bool, error) {
	p, ok := f.raw[name]
	if !ok {
		return false, nil
	}
	return true, f.meta.PrimitiveDecode(p, v)
}

func (f *File) Excepted(rule, file, check string) bool {
	for _, e := range f.Active(rule, check) {
		if !e.IsTestID() && matchFile(e.Path, file) {
			return true
		}
	}
	return false
}

func (f *File) ExceptedTest(rule, id, check string) bool {
	for _, e := range f.Active(rule, check) {
		if e.CoversTest(id) {
			return true
		}
	}
	return false
}

func (f *File) Active(rule, check string) []Exception {
	var out []Exception
	for _, e := range f.Exceptions {
		if e.Rule == rule && (e.Check == "" || e.Check == check) && !e.expired(f.today) {
			out = append(out, e)
		}
	}
	return out
}

func (e Exception) IsTestID() bool { return strings.Contains(e.Path, "::") }

func (e Exception) CoversTest(id string) bool {
	file, name, ok := strings.Cut(id, "::")
	if !ok {
		return false
	}
	pf, pn, isTest := strings.Cut(e.Path, "::")
	if !isTest {
		return matchFile(e.Path, file)
	}
	return pn == name && matchFile(pf, file)
}

func matchFile(pattern, file string) bool {
	ok, _ := path.Match(pattern, file)
	return ok || matchPrefix(pattern, file)
}

func (e Exception) expired(today string) bool {
	return e.Expires != "" && today != "" && e.Expires < today
}

func matchPrefix(pattern, file string) bool {
	if len(pattern) < 3 || pattern[len(pattern)-3:] != "/**" {
		return false
	}
	dir := pattern[:len(pattern)-3]
	return len(file) > len(dir) && file[:len(dir)+1] == dir+"/"
}
