package update

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func TestPreviewOrder(t *testing.T) {
	var prev Info
	for _, stage := range []string{"beta.1", "beta.10", "beta.9999", "rc.1", "rc.2", "rc.10", ""} {
		i := Info{Version: "0.1.1.0", Notes: []string{"text"}, Preview: stage}
		if !i.Valid() || !i.NewerThan(prev) || prev.NewerThan(i) || i.NewerThan(i) {
			t.Fatal(prev, i)
		}
		if stage != "" {
			round, ok := previewTag(i.Tag())
			if !ok || round.Version != i.Version || round.Preview != stage {
				t.Fatal(i)
			}
		}
		prev = i
	}
	for _, tag := range []string{"v0.1.1-rc.0", "v0.1.1-rc.01", "v0.1.1-rc.10000", "v0.1.1-rc.1/../file", "v1.0.0-rc.2?x", "1.2.3-beta.1", "v1.2.3.0-beta.1", "v1.2.3", "v01.0.0-beta.1"} {
		if _, ok := previewTag(tag); ok {
			t.Fatal(tag)
		}
	}
}

func TestSignedPreviewFlow(t *testing.T) {
	f := initLab(t)
	f.source.Repo = Repository
	f.sign()
	stable := f.manifest
	rc := Info{Version: "0.1.1.0", Preview: "rc.10", Notes: []string{"Проверка"}, NotesEN: []string{"Testing"}}
	sign := func(i Info) []byte {
		b, _ := json.Marshal(i)
		put(t, f.next, Marker, string(b))
		f.sign()
		return f.manifest
	}
	signed := sign(rc)
	listing := []byte(`[
 {"prerelease":true,"tag_name":"v9.9.9-rc.1","draft":true,"assets":[{"name":"SquadPort-update.json"}]},
 {"prerelease":true,"tag_name":"v1.2.3-rc.1","assets":[]},
 {"tag_name":"v1.2.3-rc.2","assets":[{"name":"SquadPort-update.json"}]},
 {"prerelease":true,"tag_name":"v0.1.1-rc.2","assets":[{"name":"SquadPort-update.json"}]},
 {"prerelease":true,"tag_name":"v0.1.1-rc.10","assets":[{"name":"SquadPort-update.json","browser_download_url":"https://example.invalid/ignore"}]},
 {"prerelease":true,"tag_name":"v0.1.1-beta.77","assets":[{"name":"SquadPort-update.json"}]}
 ]`)
	calls := 0
	get := func(_ context.Context, addr string, n int64) ([]byte, error) {
		calls++
		switch addr {
		case Latest:
			if stable == nil {
				return nil, ErrNoRelease
			}
			return stable, nil
		case ReleaseList:
			if listing == nil {
				return nil, errors.New("offline")
			}
			return listing, nil
		case assetBase + "v0.1.1-rc.10/" + Manifest:
			return signed, nil
		case assetBase + "v0.1.1-rc.10/ui.html":
			return []byte("a newer UI"), nil
		}
		t.Fatal("unexpected URL", addr)
		return nil, nil
	}
	ctx := context.Background()
	check := func(enabled bool) (Plan, error) {
		p, _, e := DiscoverChannel(ctx, f.old, "", f.source.Key, get, enabled)
		return p, e
	}
	if p, e := check(false); e != nil || p.Preview != "" || calls != 1 || !p.Newer {
		t.Fatal(p, e, calls)
	}
	l := listing
	listing = nil
	if p, e := check(true); e != nil || p.Preview != "" || !p.Newer {
		t.Fatal(p, e)
	}
	listing = l
	orig := stable
	stable = signed
	if _, e := check(false); !errors.Is(e, errMismatch) {
		t.Fatal("preview via latest", e)
	}
	stable = nil
	if p, e := check(true); e != nil || p.Preview != rc.Preview {
		t.Fatal(p, e)
	}
	stable = orig
	valid := signed
	signed = orig
	if _, e := check(true); !errors.Is(e, errMismatch) {
		t.Fatal("tag mismatch", e)
	}
	signed = []byte("unsigned")
	if _, e := check(true); e == nil {
		t.Fatal("bad signature accepted")
	}
	signed = valid
	p, e := check(true)
	if e != nil || p.Preview != "rc.10" || len(p.Files) != 1 || !p.Newer || p.NotesEN[0] != "Testing" {
		t.Fatal(p, e)
	}
	b, e := DownloadPlan(ctx, f.old, f.source, p.Digest, p.Info(), get, func(Progress) error { return nil })
	if e != nil || string(b.Files["ui.html"]) != "a newer UI" {
		t.Fatal(e)
	}
	// Offline installer re-verifies the signed manifest supplied by the UI.
	local := func(ctx context.Context, url string, n int64) ([]byte, error) {
		if url == Latest {
			return b.Raw, nil
		}
		return get(ctx, url, n)
	}
	if e = Apply(ctx, f.old, f.source, p.Digest, local, func(string) {}); e != nil {
		t.Fatal(e)
	}
	if cur, e := Installed(f.old); e != nil || cur.Preview != rc.Preview || cur.NotesEN[0] != "Testing" {
		t.Fatal(cur, e)
	}
	if p, e := check(false); e != nil || p.Newer {
		t.Fatal("downgrade", e)
	}
	if p, e := check(true); e != nil || p.Newer {
		t.Fatal("duplicate preview", e)
	}
	rc.Preview = ""
	stable = sign(rc)
	if p, e := check(true); e != nil || !p.Newer || p.Preview != "" || len(p.Files) != 0 {
		t.Fatal("stable after RC", p, e)
	}
}
