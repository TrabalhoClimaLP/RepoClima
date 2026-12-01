package main

import (
	"testing"
	"time"
)

func TestNormalizeDFAddress(t *testing.T) {
	cases := map[string]string{
		"sqn 110 bl a":      "SQN 110 Bloco A, Brasília, DF",
		"SQS 07":            "SQS 7, Brasília, DF",
		"cls 107 Brasília":  "CLS 107 Brasília",
		"Parque da Cidade":  "Parque da Cidade",
		"  qi   23  lago  ": "QI 23 lago, Brasília, DF",
	}
	for in, want := range cases {
		if got := normalizeDFAddress(in); got != want {
			t.Errorf("normalizeDFAddress(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStatusUsesArrivalTime(t *testing.T) {
	tuesday := func(h, m int) time.Time { return time.Date(2026, 12, 1, h, m, 0, 0, brt) }
	saturday := time.Date(2026, 12, 5, 10, 0, 0, 0, brt)
	cases := []struct {
		name   string
		hours  string
		now    time.Time
		travel time.Duration
		want   string
	}{
		{"sempre aberto", "24/7", tuesday(3, 0), 0, StatusAberto24h},
		{"aberto com folga", "Mo-Su 08:00-22:00", tuesday(10, 0), 0, StatusViavel},
		{"fecha em menos de uma hora", "Mo-Su 08:00-22:00", tuesday(21, 30), 0, StatusFechandoEmBreve},
		{"fechado agora", "Mo-Su 08:00-22:00", tuesday(23, 0), 0, StatusFechado},
		{"fecha antes de a pessoa chegar", "Mo-Su 08:00-22:00", tuesday(21, 0), 90 * time.Minute, StatusFechado},
		{"fechado no sábado", "Mo-Fr 08:00-18:00; Sa off", saturday, 0, StatusFechado},
		{"sem horário", "", tuesday(10, 0), 0, StatusDesconhecido},
	}
	for _, c := range cases {
		if got := statusFuncionamento(c.hours, c.now, c.travel); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}
