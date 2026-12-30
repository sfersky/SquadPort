package update

import (
	"context"
	"errors"
	"fmt"
)

// Bundle is held in the UI process until the privileged installer has
// independently checked the signed inventory and each requested asset.
type Bundle struct {
	Raw   []byte
	Plan  Plan
	Files map[string][]byte
}

func Download(ctx context.Context, dir string, s Source, approved string, get Fetcher, report func(Progress) error) (Bundle, error) {
	return DownloadPlan(ctx, dir, s, approved, Info{}, get, report)
}
func DownloadPlan(ctx context.Context, dir string, s Source, approved string, target Info, get Fetcher, report func(Progress) error) (Bundle, error) {
	if _, err := Parse(s.Link()); err != nil || s.Repo != Repository {
		return Bundle{}, errors.New("Неверный источник обновлений.")
	}
	address := Latest
	if target.Preview != "" {
		if !target.Valid() {
			return Bundle{}, errMismatch
		}
		address = assetBase + target.Tag() + "/" + Manifest
	}
	raw, err := get(ctx, address, 65536)
	if err != nil {
		return Bundle{}, err
	}
	p, err := Compare(dir, s, raw)
	if err != nil {
		return Bundle{}, err
	}
	if !p.Newer || p.Digest != approved || p.Preview != target.Preview || (target.Version != "" && target.Version != p.Version) {
		return Bundle{}, errors.New("Выпуск изменился. Проверьте обновления ещё раз.")
	}
	b := Bundle{Raw: raw, Plan: p, Files: make(map[string][]byte)}
	err = receiveAssets(ctx, s, p, get, report, func(name string, data []byte) error { b.Files[name] = data; return nil })
	if err != nil {
		return Bundle{}, err
	}
	if err = ctx.Err(); err != nil {
		return Bundle{}, err
	}
	return b, nil
}

// The UI and installer use the same size, hash and progress checks.
func receiveAssets(ctx context.Context, s Source, p Plan, get Fetcher, report func(Progress) error, stage func(string, []byte) error) error {
	var done int64
	for _, f := range p.Files {
		msg := Progress{File: f.Name, Received: done, Total: p.Total}
		if e := report(msg); e != nil {
			return e
		}
		last := msg.Percent()
		var progressErr error
		track := context.WithValue(ctx, readHook{}, func(n int) {
			msg.Received += int64(n)
			if pct := msg.Percent(); pct > last && progressErr == nil {
				last = pct
				progressErr = report(msg)
			}
		})
		b, e := get(track, "https://github.com/"+s.Repo+"/releases/download/"+p.Info().Tag()+"/"+f.Name, f.Size)
		if e != nil {
			return e
		}
		if progressErr != nil {
			return progressErr
		}
		if int64(len(b)) != f.Size || Hash(b) != f.SHA256 {
			return fmt.Errorf("Проверка %s не пройдена. Текущие файлы сохранены.", f.Name)
		}
		done += f.Size
		if e = stage(f.Name, b); e != nil {
			return e
		}
	}
	return nil
}
