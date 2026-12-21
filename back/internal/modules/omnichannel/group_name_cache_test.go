package omnichannel

import (
	"testing"
	"time"
)

func TestGroupNameCache(t *testing.T) {
	var c groupNameCache
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	key := groupNameKey("acc", "evolution", "inst", "123@g.us")
	if _, ok := c.get(key, now); ok {
		t.Fatal("vazio no começo")
	}
	c.put(key, "Família", now)
	if name, ok := c.get(key, now.Add(5*time.Hour)); !ok || name != "Família" {
		t.Fatalf("vale por 6 h: %q %v", name, ok)
	}
	if _, ok := c.get(key, now.Add(7*time.Hour)); ok {
		t.Fatal("expira e consulta de novo")
	}
	c.put(key, "", now)
	if name, ok := c.get(key, now.Add(5*time.Minute)); !ok || name != "" {
		t.Fatal("falha recente não consulta de novo")
	}
	if _, ok := c.get(key, now.Add(11*time.Minute)); ok {
		t.Fatal("falha expira em 10 min")
	}
	if _, ok := c.get(groupNameKey("outra", "evolution", "inst", "123@g.us"), now); ok {
		t.Fatal("a chave separa as contas")
	}
}
