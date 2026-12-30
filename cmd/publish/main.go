// The offline release authoring tool neither uploads files nor requests credentials.
package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"squadport/internal/update"
	"strings"
)

func signingKey(folder string) (ed25519.PrivateKey, error) {
	b, e := os.ReadFile(filepath.Join(folder, "publisher.seed"))
	if os.IsNotExist(e) {
		return nil, errors.New("Нет ключа издателя. Запустите Start.cmd в профиле Windows, где готовили предыдущий выпуск, или восстановите ключ из личной резервной копии. См. GUIDE.txt.")
	}
	if e != nil || len(b) != ed25519.SeedSize {
		return nil, errors.New("Не удалось открыть ключ. Восстановите личную резервную копию.")
	}
	return ed25519.NewKeyFromSeed(b), nil
}
func makeRelease(root, repo, expectedKey string) error {
	if repo != update.Repository {
		return errors.New("Выпуск можно подготовить только для " + update.Repository + ".")
	}
	in := filepath.Join(root, "input")
	info, e := update.Installed(in)
	if e != nil {
		return e
	}
	home, e := os.UserHomeDir()
	if e != nil {
		return e
	}
	secret := filepath.Join(home, ".squadport-signing")
	key, e := signingKey(secret)
	if e != nil {
		return e
	}
	source := update.Source{Repo: repo, Key: hex.EncodeToString(key.Public().(ed25519.PublicKey))}
	if source.Key != expectedKey {
		return errors.New("Этот ключ не соответствует издателю SquadPort. Проверьте профиль Windows и резервную копию. Выпуск не создан.")
	}
	out := filepath.Join(root, "release-"+info.Tag())
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		return errors.New("Папка выпуска уже существует. Проверьте её перед повторной подготовкой.")
	}
	tmp, e := os.MkdirTemp(root, "preparing-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	for _, n := range append([]string{update.Marker}, update.Names...) {
		b, e := os.ReadFile(filepath.Join(in, n))
		if e != nil {
			return e
		}
		if n == "ui.html" && (len(b) > 1<<20 || !bytes.Contains(b, []byte("__CAPABILITY__"))) {
			return errors.New("Проверьте ui.html. Нужен маркер __CAPABILITY__ и размер не более 1 МБ.")
		}
		if e = os.WriteFile(filepath.Join(tmp, n), b, 0644); e != nil {
			return e
		}
	}
	data, e := update.Sign(tmp, repo, key)
	if e != nil {
		return e
	}
	if _, e = update.Verify(data, source); e != nil {
		return e
	}
	if e = os.WriteFile(filepath.Join(tmp, update.Manifest), data, 0644); e != nil {
		return e
	}
	if e = os.Remove(filepath.Join(tmp, update.Marker)); e != nil {
		return e
	}
	// The optional full installer is for new players. It is never executed by the updater.
	setup := "SquadPort-Setup-" + info.Version + "-x64.exe"
	if b, err := os.ReadFile(filepath.Join(in, setup)); err == nil {
		if len(b) < 1024 || !bytes.HasPrefix(b, []byte("MZ")) {
			return errors.New("Проверьте установщик Windows.")
		}
		if e = os.WriteFile(filepath.Join(tmp, setup), b, 0644); e != nil {
			return e
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if e = os.Rename(tmp, out); e != nil {
		return e
	}
	notes := "- " + strings.Join(info.Notes, "\r\n- ")
	if len(info.NotesEN) > 0 {
		notes += "\r\n\r\n### English\r\n\r\n- " + strings.Join(info.NotesEN, "\r\n- ")
	}
	for n, body := range map[string]string{"notes.txt": notes, "tag.txt": info.Tag()} {
		if e = os.WriteFile(filepath.Join(root, n), []byte(body+"\r\n"), 0644); e != nil {
			return e
		}
	}
	fmt.Println("Готов выпуск " + info.Tag() + " для " + repo)
	fmt.Println("Файлы для GitHub находятся в", out)
	fmt.Println("Создайте выпуск на https://github.com/" + repo + "/releases/new")
	fmt.Println("Перетащите туда все файлы из папки выпуска. Подробности в GUIDE.txt.")
	if info.Preview != "" {
		fmt.Println("Метка выпуска — Pre-release.")
	} else {
		fmt.Println("Метка выпуска — Latest.")
	}
	fmt.Println("Личный ключ хранится в", secret)
	fmt.Println("Сохраните его резервную копию отдельно и никому не отправляйте.")
	return nil
}
func main() {
	exe, e := os.Executable()
	if e == nil {
		e = makeRelease(filepath.Dir(exe), update.Repository, update.PublisherKey)
	}
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
