package omnichannel

import (
	"sync"
	"time"
)

// groupNameCache guarda o nome oficial dos grupos do WhatsApp por (conta, provider,
// instância, grupo). Sem ele, cada mensagem de grupo chamava o findGroupInfos da
// Evolution dentro do webhook (~0,5 s cada, 1.643 chamadas em 3 dias), e o webhook
// passava de 2 s. O nome muda pouco: renovado a cada groupNameTTL; falha do provedor
// fica groupNameFailTTL sem nova tentativa. Memória de uma API (uma réplica); o nome
// persistido em conversations.contact_name continua sendo a fonte.
const (
	groupNameTTL     = 6 * time.Hour
	groupNameFailTTL = 10 * time.Minute
	groupNameMax     = 5000
)

type groupNameEntry struct {
	name    string
	expires time.Time
}

type groupNameCache struct {
	mu    sync.Mutex
	items map[string]groupNameEntry
}

func groupNameKey(accountID, provider, instance, groupJID string) string {
	return accountID + "|" + provider + "|" + instance + "|" + groupJID
}

// get devolve (nome, true) enquanto a entrada vale; nome vazio = o provedor falhou
// há pouco (não consultar de novo ainda).
func (c *groupNameCache) get(key string, now time.Time) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.items[key]
	if !ok || !now.Before(entry.expires) {
		return "", false
	}
	return entry.name, true
}

func (c *groupNameCache) put(key, name string, now time.Time) {
	ttl := groupNameTTL
	if name == "" {
		ttl = groupNameFailTTL
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.items == nil {
		c.items = map[string]groupNameEntry{}
	}
	if len(c.items) >= groupNameMax {
		for k, entry := range c.items {
			if !now.Before(entry.expires) {
				delete(c.items, k)
			}
		}
		if len(c.items) >= groupNameMax {
			c.items = map[string]groupNameEntry{}
		}
	}
	c.items[key] = groupNameEntry{name: name, expires: now.Add(ttl)}
}
