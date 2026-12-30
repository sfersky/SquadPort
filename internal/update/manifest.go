// Package update verifies a signed release inventory and selects changed assets.
package update

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const Manifest = "SquadPort-update.json"
const Platform = "SquadPort/windows-x64/1"
const Marker = "release.json"
const Trust = "publisher.txt"

var Names = []string{"SquadPort.exe", "ui.html", "README.txt", "NOTICES.txt"}
var repoPattern = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9-]{0,38}/[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,99}$")
var digest = regexp.MustCompile("^[a-f0-9]{64}$")

type Info struct {
	Version string
	Notes   []string
	NotesEN []string `json:",omitempty"`
	Preview string   `json:",omitempty"`
}
type File struct {
	Name   string
	Size   int64
	SHA256 string
}
type Inventory struct {
	Product, Repository string
	Release             Info
	Files               []File
}
type Envelope struct {
	PublicKey string
	Data      []byte
	Signature []byte
}
type Plan struct {
	Version string
	Notes   []string
	NotesEN []string `json:",omitempty"`
	Preview string   `json:",omitempty"`
	Files   []File
	Total   int64
	Digest  string
	Newer   bool
}
type Source struct{ Repo, Key string }

func (s Source) Link() string { return "https://github.com/" + s.Repo + "#" + s.Key }
func ValidRepo(r string) bool {
	return repoPattern.MatchString(r) && !strings.Contains(r, "..") && !strings.HasSuffix(r, ".") && !strings.HasSuffix(r, ".git")
}
func Parse(s string) (Source, error) {
	s = strings.TrimSpace(s)
	parts := strings.Split(strings.TrimPrefix(s, "https://github.com/"), "#")
	if len(parts) != 2 || !ValidRepo(parts[0]) || !digest.MatchString(parts[1]) {
		return Source{}, errors.New("Некорректный ключ издателя.")
	}
	return Source{parts[0], parts[1]}, nil
}
func Hash(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func Version(v string) (uint64, error) {
	a := strings.Split(v, ".")
	bad := errors.New("Номер версии должен состоять из четырёх чисел.")
	if len(a) != 4 {
		return 0, bad
	}
	var n uint64
	for _, str := range a {
		x, e := strconv.ParseUint(str, 10, 16)
		if e != nil || strconv.FormatUint(x, 10) != str {
			return 0, bad
		}
		n = n<<16 | x
	}
	return n, nil
}
func (i Info) Valid() bool {
	_, e := Version(i.Version)
	if e != nil || len(i.Notes) == 0 || len(i.Notes) > 20 || len(i.NotesEN) > 20 || i.Preview != "" && !previewPattern.MatchString(i.Preview) {
		return false
	}
	for _, line := range append(append([]string{}, i.Notes...), i.NotesEN...) {
		if strings.TrimSpace(line) == "" || len(line) > 1200 {
			return false
		}
	}
	return true
}
func Installed(dir string) (Info, error) {
	var i Info
	b, e := os.ReadFile(filepath.Join(dir, Marker))
	if e != nil || json.Unmarshal(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf}), &i) != nil || !i.Valid() {
		return i, errors.New("Не удалось прочитать версию SquadPort. Повторите установку.")
	}
	return i, nil
}
func Inspect(dir string, name string) (File, error) {
	path := filepath.Join(dir, name)
	st, err := os.Lstat(path)
	if err != nil {
		return File{}, err
	}
	if !st.Mode().IsRegular() || st.Size() < 1 || st.Size() > 40<<20 {
		return File{}, fmt.Errorf("Неверный размер или тип файла %s.", name)
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return File{}, e
	}
	return File{name, int64(len(b)), Hash(b)}, nil
}
func Sign(dir, repo string, key ed25519.PrivateKey) ([]byte, error) {
	if !ValidRepo(repo) {
		return nil, errors.New("Укажите владельца и репозиторий через / для GitHub.")
	}
	i, e := Installed(dir)
	if e != nil {
		return nil, e
	}
	d := Inventory{Platform, repo, i, nil}
	for _, name := range Names {
		f, e := Inspect(dir, name)
		if e != nil {
			return nil, e
		}
		d.Files = append(d.Files, f)
	}
	data, e := json.Marshal(d)
	if e != nil {
		return nil, e
	}
	return json.MarshalIndent(Envelope{PublicKey: hex.EncodeToString(key.Public().(ed25519.PublicKey)), Data: data, Signature: ed25519.Sign(key, data)}, "", "  ")
}
func Verify(b []byte, s Source) (Inventory, error) {
	var env Envelope
	var m Inventory
	bad := errors.New("Описание обновления повреждено или не соответствует издателю.")
	pub, err := hex.DecodeString(s.Key)
	if err != nil || len(pub) != ed25519.PublicKeySize || !ValidRepo(s.Repo) || len(b) > 65536 || json.Unmarshal(b, &env) != nil || env.PublicKey != s.Key || !ed25519.Verify(pub, env.Data, env.Signature) {
		return m, bad
	}
	if json.Unmarshal(env.Data, &m) != nil || m.Repository != s.Repo || m.Product != Platform || !m.Release.Valid() || len(m.Files) != len(Names) {
		return Inventory{}, bad
	}
	for j, f := range m.Files {
		if f.Name != Names[j] || f.Size <= 0 || f.Size > 40<<20 || !digest.MatchString(f.SHA256) {
			return Inventory{}, bad
		}
	}
	return m, nil
}
func Trusted(dir string) (string, error) {
	b, e := os.ReadFile(filepath.Join(dir, Trust))
	if os.IsNotExist(e) {
		return "", nil
	}
	if e != nil {
		return "", e
	}
	s, e := Parse(string(b))
	if e != nil {
		return "", e
	}
	return s.Link(), nil
}
func Compare(dir string, s Source, b []byte) (Plan, error) {
	var p Plan
	pin, e := Trusted(dir)
	if e != nil {
		return p, e
	}
	if pin != "" && s.Link() != pin {
		return p, errors.New("Издатель отличается от закреплённого при установке обновлений.")
	}
	m, e := Verify(b, s)
	if e != nil {
		return p, e
	}
	local, e := Installed(dir)
	if e != nil {
		return p, e
	}
	p = Plan{Version: m.Release.Version, Notes: m.Release.Notes, NotesEN: m.Release.NotesEN, Preview: m.Release.Preview, Digest: Hash(b), Newer: m.Release.NewerThan(local)}
	if !p.Newer {
		return p, nil
	}
	for _, file := range m.Files {
		got, e := Inspect(dir, file.Name)
		if e != nil && !os.IsNotExist(e) {
			return Plan{}, e
		}
		if got != file {
			p.Files = append(p.Files, file)
			p.Total += file.Size
		}
	}
	return p, nil
}
