package update

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

// Public signing key verified against the published v0.1.0.2 manifest.
// Local user and machine pins must also match.
const PublisherKey = "dd3857bf712b2b885d52e15781a3d69507bf2757d390ee86884d894d552bfaf6"
const Repository = "sfersky/SquadPort"
const Latest = "https://github.com/" + Repository + "/releases/latest/download/" + Manifest

var ErrNoRelease = errors.New("Описание выпуска пока недоступно.")
var errPublisher = errors.New("Не удалось подтвердить издателя. Обновление заблокировано.")

func Discover(ctx context.Context, dir, previous, key string, get Fetcher) (Plan, Source, error) {
	pin, err := Trusted(dir)
	if err != nil {
		return Plan{}, Source{}, errPublisher
	}
	if !digest.MatchString(key) {
		return Plan{}, Source{}, errPublisher
	}
	for _, link := range []string{pin, previous} {
		if link == "" {
			continue
		}
		saved, e := Parse(link)
		if e != nil || !strings.EqualFold(saved.Repo, Repository) || saved.Key != key {
			return Plan{}, Source{}, errPublisher
		}
	}
	raw, err := get(ctx, Latest, 65536)
	if err != nil {
		return Plan{}, Source{}, err
	}
	var env Envelope
	if len(raw) > 65536 || json.Unmarshal(raw, &env) != nil || env.PublicKey != key {
		return Plan{}, Source{}, errPublisher
	}
	source := Source{Repository, env.PublicKey}
	plan, err := Compare(dir, source, raw)
	if err != nil {
		return Plan{}, Source{}, err
	}
	if plan.Preview != "" {
		return Plan{}, Source{}, errMismatch
	}
	return plan, source, nil
}
