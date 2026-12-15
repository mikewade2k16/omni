<script setup lang="ts">
import {
  simulatorChatTitle,
  simulatorTime,
  stageLabel,
  type SimulatorChat,
} from '~/domain/omnichannel/simulator'

// Lista de atendimentos do simulador (um por cliente de teste) com "Novo atendimento" e
// "Limpar testes". A pagina decide o que abrir; aqui so mostra e avisa.
const props = defineProps<{ chats: SimulatorChat[]; openContact: string }>()
const emit = defineEmits<{ new: []; select: [chat: SimulatorChat]; clear: [] }>()
</script>

<template>
  <aside class="sim-chats">
    <button type="button" class="sim-chats__new" @click="emit('new')">
      <UIcon name="i-lucide-plus" />
      Novo atendimento
    </button>
    <button
      v-for="chat in chats"
      :key="chat.conversationId"
      type="button"
      class="sim-chats__item"
      :class="{ 'sim-chats__item--open': chat.contact === props.openContact }"
      @click="emit('select', chat)"
    >
      <span class="sim-chats__name">{{ simulatorChatTitle(chat) }}</span>
      <span class="sim-chats__meta">
        {{ stageLabel(chat.stageKey) }} · {{ simulatorTime(chat.lastAt) }}
      </span>
      <span class="sim-chats__last">{{ chat.lastText }}</span>
    </button>
    <p v-if="!chats.length" class="sim-chats__empty">Nenhum atendimento ainda.</p>
    <button v-if="chats.length" type="button" class="sim-chats__clear" @click="emit('clear')">
      <UIcon name="i-lucide-trash-2" />
      Limpar testes
    </button>
  </aside>
</template>

<style scoped>
.sim-chats {
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
  min-height: 0;
  overflow-y: auto;
}

.sim-chats__new,
.sim-chats__clear {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 0.4rem;
  padding: 0.5rem 0.8rem;
  border-radius: var(--radius-sm);
  font-size: 0.85rem;
  font-weight: 600;
}

.sim-chats__new {
  background: rgb(var(--primary));
  color: rgb(var(--primary-foreground));
}

.sim-chats__clear {
  margin-top: auto;
  border: 1px solid rgb(var(--danger) / 0.5);
  color: rgb(var(--danger));
}

.sim-chats__item {
  display: grid;
  gap: 0.1rem;
  padding: 0.55rem 0.7rem;
  border: 1px solid rgb(var(--border) / 0.5);
  border-radius: var(--radius-sm);
  text-align: left;
}

.sim-chats__item--open {
  border-color: rgb(var(--primary) / 0.7);
  background: rgb(var(--primary) / 0.08);
}

.sim-chats__name {
  color: rgb(var(--text));
  font-size: 0.88rem;
  font-weight: 600;
}

.sim-chats__meta,
.sim-chats__empty {
  color: rgb(var(--muted));
  font-size: 0.75rem;
}

.sim-chats__last {
  overflow: hidden;
  color: rgb(var(--muted));
  font-size: 0.8rem;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
