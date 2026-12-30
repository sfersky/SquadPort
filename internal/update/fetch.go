package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func allowed(u *url.URL) bool {
	h := strings.ToLower(u.Hostname())
	return u.Scheme == "https" && u.Port() == "" && u.User == nil && (h == "github.com" || strings.HasSuffix(h, ".githubusercontent.com"))
}

var client = &http.Client{Timeout: 90 * time.Second, CheckRedirect: func(r *http.Request, prev []*http.Request) error {
	if !allowed(r.URL) || len(prev) > 5 {
		return errors.New("Недопустимый адрес загрузки.")
	}
	return nil
}}

type Fetcher func(context.Context, string, int64) ([]byte, error)

func GitHub(ctx context.Context, address string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil || (address != ReleaseList && !allowed(req.URL)) {
		return nil, errors.New("Неверный адрес GitHub.")
	}
	req.Header.Set("User-Agent", "SquadPort-Update/1")
	if address == ReleaseList {
		req.Header.Set("Accept", "application/vnd.github+json")
	}
	req.Header.Set("Cache-Control", "no-cache")
	r, e := client.Do(req)
	if e != nil {
		return nil, errors.New("Сервер обновлений недоступен. Проверьте интернет и повторите попытку.")
	}
	defer r.Body.Close()
	if r.StatusCode == 404 {
		if address == Latest {
			return nil, ErrNoRelease
		}
		return nil, errors.New("Не найден файл обновления. Установка отменена.")
	}
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("Сервер обновлений вернул ошибку HTTP %d.", r.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(countBody(ctx, r.Body), limit+1))
	if e != nil || len(b) == 0 || int64(len(b)) > limit {
		return nil, errors.New("Файл выпуска не удалось загрузить полностью.")
	}
	return b, nil
}
func Check(ctx context.Context, dir string, s Source, get Fetcher) (Plan, error) {
	if _, e := Parse(s.Link()); e != nil {
		return Plan{}, e
	}
	b, e := get(ctx, "https://github.com/"+s.Repo+"/releases/latest/download/"+Manifest, 65536)
	if e != nil {
		return Plan{}, e
	}
	return Compare(dir, s, b)
}
