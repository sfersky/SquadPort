package update

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type lab struct {
	t         *testing.T
	old, next string
	key       ed25519.PrivateKey
	source    Source
	manifest  []byte
	hits      []string
}

func put(t *testing.T, d, n, s string) {
	t.Helper()
	if e := os.WriteFile(filepath.Join(d, n), []byte(s), 0600); e != nil {
		t.Fatal(e)
	}
}
func read(t *testing.T, d, n string) string {
	t.Helper()
	b, e := os.ReadFile(filepath.Join(d, n))
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
func initLab(t *testing.T) *lab {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	f := &lab{t: t, old: t.TempDir(), next: t.TempDir(), key: key, source: Source{"test/SquadPort", hex.EncodeToString(pub)}}
	for i, dir := range []string{f.old, f.next} {
		for _, n := range Names {
			put(t, dir, n, "same "+n)
		}
		b, _ := json.Marshal(Info{Version: []string{"0.1.0.1", "0.1.0.2"}[i], Notes: []string{"Описание"}})
		put(t, dir, Marker, string(b))
	}
	put(t, f.next, "ui.html", "a newer UI")
	f.sign()
	return f
}
func (f *lab) sign() {
	b, e := Sign(f.next, f.source.Repo, f.key)
	if e != nil {
		f.t.Fatal(e)
	}
	f.manifest = b
}
func (f *lab) get(_ context.Context, addr string, limit int64) ([]byte, error) {
	f.hits = append(f.hits, addr)
	if addr == "https://github.com/test/SquadPort/releases/latest/download/"+Manifest {
		return f.manifest, nil
	}
	prefix := "https://github.com/test/SquadPort/releases/download/v0.1.0.2/"
	if !strings.HasPrefix(addr, prefix) {
		f.t.Fatal("unexpected URL", addr)
	}
	return os.ReadFile(filepath.Join(f.next, strings.TrimPrefix(addr, prefix)))
}
func (f *lab) apply() error {
	return Apply(context.Background(), f.old, f.source, Hash(f.manifest), f.get, func(string) {})
}
func TestCompareFourNumbers(t *testing.T) {
	for _, s := range []string{"0.1.0", "v0.1.0.1", "00.1.2.3", "1.2.3.65536", "1.2..3", "0.1.0.1.exe"} {
		if _, e := Version(s); e == nil {
			t.Fatal("not a version", s)
		}
	}
	a, _ := Version("0.1.0.9")
	b, _ := Version("0.1.0.10")
	if b <= a {
		t.Fatal("must compare by component")
	}
	f := initLab(t)
	put(t, f.next, Marker, read(t, f.old, Marker))
	f.sign()
	if f.apply() == nil || len(f.hits) != 1 {
		t.Fatal("current release downloaded")
	}
	put(t, f.next, Marker, strings.ReplaceAll(read(t, f.old, Marker), "0.1.0.1", "0.1.0.0"))
	f.sign()
	if f.apply() == nil || len(f.hits) != 2 {
		t.Fatal("downgrade allowed")
	}
}
func TestOnlyOneChanged(t *testing.T) {
	f := initLab(t)
	if e := f.apply(); e != nil {
		t.Fatal(e)
	}
	if len(f.hits) != 2 || !strings.HasSuffix(f.hits[1], "/ui.html") {
		t.Fatal(f.hits)
	}
	if read(t, f.old, "ui.html") != "a newer UI" {
		t.Fatal("missing replacement")
	}
	if n, e := Installed(f.old); e != nil || n.Version != "0.1.0.2" {
		t.Fatal(n, e)
	}
	if pin, e := Trusted(f.old); e != nil || pin != f.source.Link() {
		t.Fatal("publisher not pinned")
	}
	if p, e := Check(context.Background(), f.old, f.source, f.get); e != nil || p.Newer || len(p.Files) > 0 {
		t.Fatal("repeated update", e)
	}
}
func TestCorruptOrDifferent(t *testing.T) {
	f := initLab(t)
	put(t, f.next, "README.txt", "other")
	f.sign()
	put(t, f.next, "README.txt", "wrong")
	if f.apply() == nil || read(t, f.old, "ui.html") != "same ui.html" {
		t.Fatal("partial changes")
	}
	if i, _ := Installed(f.old); i.Version != "0.1.0.1" {
		t.Fatal("changed version")
	}
	if e := Apply(context.Background(), f.old, f.source, "stale", f.get, func(string) {}); e == nil {
		t.Fatal("stale approval accepted")
	}
	put(t, f.old, Trust, "https://github.com/test/SquadPort#"+strings.Repeat("0", 64))
	if _, e := Compare(f.old, f.source, f.manifest); e == nil {
		t.Fatal("changed publisher")
	}
}
func TestRejectInvalid(t *testing.T) {
	f := initLab(t)
	for _, link := range []string{"example.org", "https://github.com/../repo#" + f.source.Key, "not/a/repository#" + f.source.Key, "https://site.invalid/a/b#" + f.source.Key} {
		if _, e := Parse(link); e == nil {
			t.Fatal(link)
		}
	}
	for _, raw := range []string{"http://github.com", "https://evilgithuB.com", "https://github.com.evil.example", "file:///tmp/file", "https://user@github.com", "https://github.com:9090"} {
		u, _ := url.Parse(raw)
		if allowed(u) {
			t.Fatal(raw)
		}
	}
	inv, e := Verify(f.manifest, f.source)
	if e != nil {
		t.Fatal(e)
	}
	inv.Files[0].Name = "../bad"
	b, _ := json.Marshal(inv)
	signed, _ := json.Marshal(Envelope{PublicKey: f.source.Key, Data: b, Signature: ed25519.Sign(f.key, b)})
	if _, e := Verify(signed, f.source); e == nil {
		t.Fatal("unexpected filename accepted")
	}
	var env Envelope
	json.Unmarshal(f.manifest, &env)
	env.Signature[0] ^= 1
	b, _ = json.Marshal(env)
	if _, e := Verify(b, f.source); e == nil {
		t.Fatal("bad signature accepted")
	}
}
func TestRollback(t *testing.T) {
	d, tmp := t.TempDir(), t.TempDir()
	names := []string{"ui.html", "README.txt", Marker}
	for _, n := range names {
		put(t, d, n, "old")
		put(t, tmp, n, "new")
	}
	e, keep := commit(d, tmp, names, func(from, to string) error {
		if from == filepath.Join(tmp, "README.txt") {
			return errors.New("locked")
		}
		return os.Rename(from, to)
	})
	if e == nil || keep {
		t.Fatal("expected a successful rollback")
	}
	for _, n := range names {
		if read(t, d, n) != "old" {
			t.Fatal(n)
		}
	}
}

func TestDiscoverOfficialAndPin(t *testing.T) {
	f := initLab(t)
	ctx := context.Background()
	fetch := func(_ context.Context, addr string, n int64) ([]byte, error) {
		if addr != "https://github.com/sfersky/SquadPort/releases/latest/download/SquadPort-update.json" || n != 65536 {
			t.Fatal(addr)
		}
		return f.manifest, nil
	}
	if _, _, e := Discover(ctx, f.old, "", f.source.Key, fetch); e == nil {
		t.Fatal("accepted foreign repository")
	}
	f.source.Repo = Repository
	f.sign()
	if _, _, e := Discover(ctx, f.old, "", PublisherKey, fetch); e == nil {
		t.Fatal("untrusted first release")
	}
	p, s, e := Discover(ctx, f.old, "", f.source.Key, fetch)
	if e != nil || s != f.source || len(p.Files) != 1 || p.Files[0].Name != "ui.html" {
		t.Fatal(e, s, p)
	}
	saved := s.Link()
	original := f.manifest
	_, bad, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	f.key = bad
	f.sign()
	if _, _, e = Discover(ctx, f.old, saved, f.source.Key, fetch); e == nil {
		t.Fatal("new key accepted after first check")
	}
	put(t, f.old, Trust, saved)
	if _, _, e = Discover(ctx, f.old, "", f.source.Key, fetch); e == nil {
		t.Fatal("machine pin ignored")
	}
	f.manifest = original
	f.source = s
	if _, _, e = Discover(ctx, f.old, saved, f.source.Key, fetch); e != nil {
		t.Fatal(e)
	}
	var tampered Envelope
	if e = json.Unmarshal(original, &tampered); e != nil {
		t.Fatal(e)
	}
	tampered.Signature[0] ^= 1
	f.manifest, _ = json.Marshal(tampered)
	if _, _, e = Discover(ctx, f.old, saved, f.source.Key, fetch); e == nil {
		t.Fatal("bad signature accepted")
	}
}

func TestTransferProgressAndCancel(t *testing.T) {
	f := initLab(t)
	put(t, f.next, "ui.html", strings.Repeat("x", 700))
	put(t, f.next, "README.txt", strings.Repeat("y", 300))
	f.sign()
	var steps []int
	get := func(ctx context.Context, url string, n int64) ([]byte, error) {
		b, e := f.get(ctx, url, n)
		if e != nil {
			return nil, e
		}
		r := countBody(ctx, strings.NewReader(string(b)))
		temp := make([]byte, 100)
		for {
			if _, e = r.Read(temp); e != nil {
				break
			}
		}
		return b, nil
	}
	apply := func(abort bool) error {
		return ApplyProgress(context.Background(), f.old, f.source, Hash(f.manifest), get, func(p Progress) error {
			if p.Total != 1000 {
				t.Fatal(p)
			}
			pct := p.Percent()
			if len(steps) > 0 && pct < steps[len(steps)-1] {
				t.Fatal("non-monotonic", steps, p)
			}
			steps = append(steps, pct)
			if p.Committing && abort {
				return context.Canceled
			}
			return nil
		})
	}
	if e := apply(true); !errors.Is(e, context.Canceled) || read(t, f.old, "ui.html") != "same ui.html" {
		t.Fatal("cancel", e)
	}
	steps = nil
	if e := apply(false); e != nil {
		t.Fatal(e)
	}
	if len(steps) < 11 || steps[0] != 0 || steps[5] != 50 || steps[len(steps)-1] != 100 {
		t.Fatal(steps)
	}
}
