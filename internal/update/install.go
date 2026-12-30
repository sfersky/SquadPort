package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Apply rechecks the signed manifest inside the installed updater. All target
// names are fixed by Verify. No URL or local path comes from release metadata.
func Apply(ctx context.Context, dir string, s Source, approved string, get Fetcher, progress func(string)) error {
	return ApplyProgress(ctx, dir, s, approved, get, func(p Progress) error {
		if p.Committing {
			progress("Установка")
		} else if p.File != "" {
			progress(p.File)
		}
		return nil
	})
}

func ApplyProgress(ctx context.Context, dir string, s Source, approved string, get Fetcher, report func(Progress) error) error {
	p, e := Check(ctx, dir, s, get)
	if e != nil {
		return e
	}
	if !p.Newer || p.Digest != approved {
		return errors.New("Предложение изменилось. Снова проверьте обновления.")
	}
	tmp, e := os.MkdirTemp(dir, ".update-")
	if e != nil {
		return e
	}
	preserve := false
	defer func() {
		if !preserve {
			cleanupStaging(tmp)
		}
	}()
	var names []string
	stage := func(name string, b []byte) error {
		names = append(names, name)
		return os.WriteFile(filepath.Join(tmp, name), b, 0644)
	}
	if e = receiveAssets(ctx, s, p, get, report, stage); e != nil {
		return e
	}
	pin, e := Trusted(dir)
	if e != nil {
		return e
	}
	if pin == "" {
		if e = stage(Trust, []byte(s.Link())); e != nil {
			return e
		}
	} else if pin != s.Link() {
		return errors.New("Издатель изменился.")
	}
	b, _ := json.MarshalIndent(Info{p.Version, p.Notes}, "", "  ")
	if e = stage(Marker, b); e != nil {
		return e
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	if err := report(Progress{Received: p.Total, Total: p.Total, Committing: true}); err != nil {
		return err
	}
	e, preserve = commit(dir, tmp, names, os.Rename)
	return e
}

// Write version metadata last. Roll back earlier replacements on failure.
func commit(dir, tmp string, names []string, move func(string, string) error) (error, bool) {
	type change struct {
		target, backup string
		installed      bool
	}
	var done []change
	rollback := func(cause error) (error, bool) {
		failed := false
		for i := len(done) - 1; i >= 0; i-- {
			c := done[i]
			if c.installed && os.Remove(c.target) != nil {
				failed = true
			}
			if c.backup != "" && move(c.backup, c.target) != nil {
				failed = true
			}
		}
		if failed {
			return fmt.Errorf("Восстановление не завершено. Копии сохранены в %s. Повторите установку.", tmp), true
		}
		return fmt.Errorf("Обновление отменено, предыдущие файлы восстановлены. %w", cause), false
	}
	for _, n := range names {
		dst := filepath.Join(dir, n)
		c := change{target: dst}
		st, e := os.Lstat(dst)
		if e == nil {
			if !st.Mode().IsRegular() {
				return rollback(errors.New("Неверный тип файла."))
			}
			c.backup = filepath.Join(tmp, "old-"+n)
			if e = move(dst, c.backup); e != nil {
				return rollback(e)
			}
		} else if !os.IsNotExist(e) {
			return rollback(e)
		}
		done = append(done, c)
		if e = move(filepath.Join(tmp, n), dst); e != nil {
			return rollback(e)
		}
		done[len(done)-1].installed = true
	}
	return nil, false
}
