package main

import (
	"slices"
	"time"
)

type networkJob struct {
	Session session
	Retry   bool
}
type watchdog struct {
	last, address, node, conflict time.Time
	prev                          state
}

func expired(since *time.Time, now time.Time, active bool, limit time.Duration) bool {
	if !active {
		*since = time.Time{}
		return false
	}
	if since.IsZero() {
		*since = now
	}
	return now.Sub(*since) > limit
}
func (g *watchdog) step(now time.Time, s state, ok bool) (state, string) {
	// A missed RPC result is not a departure. Retain the last snapshot for display only.
	if !ok {
		if now.Sub(g.last) > 18*time.Second {
			return state{}, "EasyTier не отвечает. Отключитесь и попробуйте ещё раз."
		}
		cached := g.prev
		cached.Stale = true
		if cached.Phase == "" {
			cached.Phase = "starting"
		}
		return cached, ""
	}
	g.last = now
	if expired(&g.address, now, s.IP == "", 48*time.Second) {
		return s, "Не получен виртуальный IP. Проверьте, разрешила ли Windows установку адаптера."
	}
	if expired(&g.conflict, now, s.Conflict, 8*time.Second) {
		return s, "Конфликт виртуального адреса. Повторите подключение."
	}
	if expired(&g.node, now, s.Phase == "waiting", 38*time.Second) {
		return s, "Поиск узла занял слишком много времени. Проверьте связь с узлом."
	}
	if s.Phase == "waiting" && now.Sub(g.node) > 18*time.Second {
		s.Problem = "IP получен, но EasyTier пока не видит узел. Откройте «Профиль и сеть» и нажмите «Проверить связь»."
	}
	prev := g.prev
	g.prev = s
	if prev.IP == s.IP && s.IP != "" && len(s.Peers) < len(prev.Peers) {
		s.Peers = slices.Clone(s.Peers)
		for _, p := range prev.Peers {
			if !slices.ContainsFunc(s.Peers, func(q peer) bool { return q.IP == p.IP }) {
				s.Peers = append(s.Peers, p)
				s.Stale = true
			}
		}
	}
	return s, ""
}
