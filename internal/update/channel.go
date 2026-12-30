package update

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
)

const ReleaseList = "https://api.github.com/repos/" + Repository + "/releases?per_page=100"
const assetBase = "https://github.com/" + Repository + "/releases/download/"

var previewPattern = regexp.MustCompile("^(beta|rc)[.]([1-9][0-9]{0,3})$")
var errChannel = errors.New("Не удалось проверить тестовые версии. Повторите попытку позже.")
var errMismatch = errors.New("Метка выпуска не совпадает с подписанной версией. Установка отменена.")

func (p Plan) Info() Info {
	return Info{Version: p.Version, Notes: p.Notes, NotesEN: p.NotesEN, Preview: p.Preview}
}
func (i Info) Tag() string {
	if i.Preview == "" {
		return "v" + i.Version
	}
	return "v" + strings.TrimSuffix(i.Version, ".0") + "-" + i.Preview
}

// Compare validated versions numerically, stable after all previews of the same version.
func (i Info) rank() int {
	if i.Preview == "" {
		return 20000
	}
	stage, num, _ := strings.Cut(i.Preview, ".")
	n, _ := strconv.Atoi(num)
	if stage == "rc" {
		n += 10000
	}
	return n
}
func (i Info) NewerThan(j Info) bool {
	a, _ := Version(i.Version)
	b, _ := Version(j.Version)
	return a > b || a == b && i.rank() > j.rank()
}
func previewTag(tag string) (Info, bool) {
	v, label, ok := strings.Cut(strings.TrimPrefix(tag, "v"), "-")
	if !ok || !previewPattern.MatchString(label) {
		return Info{}, false
	}
	if strings.Count(v, ".") == 2 {
		v += ".0"
	}
	i := Info{Version: v, Preview: label}
	_, err := Version(v)
	return i, err == nil && tag == i.Tag()
}

type listing struct {
	Tag               string `json:"tag_name"`
	Prerelease, Draft bool
	Assets            []struct{ Name string }
}

// The public API only hints at canonical tags. No URLs, file names or release
// notes supplied by it are trusted. Both channels require the same publisher.
func DiscoverChannel(ctx context.Context, dir, previous, key string, get Fetcher, previews bool) (Plan, Source, error) {
	stable, src, err := Discover(ctx, dir, previous, key, get)
	if !previews || (err != nil && !errors.Is(err, ErrNoRelease)) {
		return stable, src, err
	}
	local, e := Installed(dir)
	if e != nil {
		return Plan{}, Source{}, e
	}
	best := local
	if stable.Newer {
		best = stable.Info()
	}
	b, e := get(ctx, ReleaseList, 4<<20)
	var releases []listing
	if e != nil || len(b) > 4<<20 || json.Unmarshal(b, &releases) != nil || releases == nil {
		if stable.Newer {
			return stable, src, nil
		}
		return Plan{}, Source{}, errChannel
	}
	for _, r := range releases {
		if !r.Prerelease || r.Draft {
			continue
		}
		i, ok := previewTag(r.Tag)
		if !ok || !i.NewerThan(best) {
			continue
		}
		for _, a := range r.Assets {
			if a.Name == Manifest {
				best = i
				break
			}
		}
	}
	if best.Preview == "" || !best.NewerThan(local) {
		return stable, src, err
	}
	raw, e := get(ctx, assetBase+best.Tag()+"/"+Manifest, 65536)
	if e != nil {
		if stable.Newer {
			return stable, src, nil
		}
		return Plan{}, Source{}, e
	}
	s := Source{Repository, key}
	p, e := Compare(dir, s, raw)
	if e != nil {
		return Plan{}, Source{}, e
	}
	if p.Version != best.Version || p.Preview != best.Preview {
		return Plan{}, Source{}, errMismatch
	}
	return p, s, nil
}
