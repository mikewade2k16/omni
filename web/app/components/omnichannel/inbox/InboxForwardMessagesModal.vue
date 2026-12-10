<script setup lang="ts">
import { UAvatar, UButton, UIcon, UInput, UModal } from "#components";
import { computed, ref, watch } from "vue";
import type { Conversation } from "~/types";
import { resolveAvatarSource } from "~/composables/omnichannel/useAvatarProxy";
import { useForwardTargets } from "~/composables/omnichannel/useForwardTargets";
import { useApi } from "~/composables/useApi";
import {
  FORWARD_MAX_TARGETS,
  buildForwardSections,
  forwardTargetName,
  forwardTargetPhone,
  isGroupConversation
} from "~/domain/omnichannel/forward-targets";

// Encaminhar como no WhatsApp: recentes, grupos e contatos; marca ate 5 destinos e envia.
const props = defineProps<{
  open: boolean;
  loading: boolean;
  selectedCount: number;
  conversations: Conversation[];
  activeConversationId: string | null;
  errorMessage?: string;
}>();

const emit = defineEmits<{
  (event: "update:open", value: boolean): void;
  (event: "select-conversation", conversationIds: string[]): void;
}>();

const search = ref("");
const selectedIds = ref<string[]>([]);

// A lista vem do servidor (recentes pelo ultimo envio proprio + todas + busca), nao do filtro
// da barra lateral; `conversations` (ja carregadas) so cobre o intervalo ate a resposta.
const { apiFetch } = useApi();
const { conversations: targets, loading: loadingTargets } = useForwardTargets({
  apiFetch,
  isOpen: () => props.open,
  search,
  localConversations: () => props.conversations
});

const sections = computed(() =>
  buildForwardSections(targets.value, props.activeConversationId, search.value)
);
const selectedTargets = computed(() =>
  selectedIds.value
    .map((id) => targets.value.find((entry) => entry.id === id))
    .filter((entry): entry is Conversation => Boolean(entry))
);
const limitReached = computed(() => selectedIds.value.length >= FORWARD_MAX_TARGETS);

function isSelected(id: string) {
  return selectedIds.value.includes(id);
}

function toggle(id: string) {
  if (isSelected(id)) {
    selectedIds.value = selectedIds.value.filter((entry) => entry !== id);
    return;
  }
  if (!limitReached.value) {
    selectedIds.value = [...selectedIds.value, id];
  }
}

function subtitle(entry: Conversation) {
  if (isGroupConversation(entry)) return "Grupo";
  return forwardTargetPhone(entry);
}

function send() {
  if (selectedIds.value.length > 0 && !props.loading) {
    emit("select-conversation", [...selectedIds.value]);
  }
}

watch(
  () => props.open,
  (value) => {
    if (!value) {
      search.value = "";
      selectedIds.value = [];
    }
  }
);
</script>

<template>
  <UModal
    :open="open"
    title="Encaminhar mensagem"
    :description="`${selectedCount} mensagem(ns) para encaminhar`"
    @update:open="emit('update:open', $event)"
  >
    <template #body>
      <div class="forward-modal">
        <UInput
          v-model="search"
          size="md"
          color="neutral"
          variant="outline"
          icon="i-lucide-search"
          placeholder="Pesquisar nome ou número"
          autofocus
        />

        <div class="forward-modal__list">
          <section v-for="section in sections" :key="section.key" class="forward-modal__section">
            <p class="forward-modal__section-title">{{ section.title }}</p>
            <button
              v-for="entry in section.items"
              :key="entry.id"
              type="button"
              class="forward-modal__item"
              :class="{ 'forward-modal__item--selected': isSelected(entry.id) }"
              :disabled="loading || (limitReached && !isSelected(entry.id))"
              :aria-pressed="isSelected(entry.id)"
              @click="toggle(entry.id)"
            >
              <span class="forward-modal__check" aria-hidden="true">
                <UIcon v-if="isSelected(entry.id)" name="i-lucide-check" />
              </span>
              <UAvatar
                :src="resolveAvatarSource(entry.contactAvatarUrl)"
                :alt="forwardTargetName(entry)"
                :icon="isGroupConversation(entry) ? 'i-lucide-users' : undefined"
                size="md"
              />
              <span class="forward-modal__item-text">
                <span class="forward-modal__item-name">{{ forwardTargetName(entry) }}</span>
                <span v-if="subtitle(entry)" class="forward-modal__item-meta">{{ subtitle(entry) }}</span>
              </span>
            </button>
          </section>

          <p v-if="!sections.length" class="forward-modal__empty">
            {{
              loadingTargets
                ? "Carregando conversas..."
                : search
                  ? "Nenhuma conversa encontrada."
                  : "Nenhuma conversa disponível."
            }}
          </p>
        </div>

        <p v-if="errorMessage" class="forward-modal__error" role="alert">{{ errorMessage }}</p>

        <footer class="forward-modal__footer">
          <span class="forward-modal__targets">
            <template v-if="selectedTargets.length">
              {{ selectedTargets.map((entry) => forwardTargetName(entry)).join(", ") }}
            </template>
            <template v-else>Selecione até {{ FORWARD_MAX_TARGETS }} conversas</template>
          </span>
          <UButton
            color="primary"
            icon="i-lucide-send-horizontal"
            :loading="loading"
            :disabled="!selectedTargets.length"
            :aria-label="`Encaminhar para ${selectedTargets.length} conversa(s)`"
            @click="send"
          >
            Encaminhar
          </UButton>
        </footer>
      </div>
    </template>
  </UModal>
</template>

<style scoped>
.forward-modal {
  display: grid;
  gap: 0.75rem;
}

.forward-modal__list {
  display: grid;
  gap: 0.75rem;
  max-height: min(26rem, 60vh);
  overflow-y: auto;
}

.forward-modal__section {
  display: grid;
  gap: 0.15rem;
}

.forward-modal__section-title {
  margin: 0 0 0.25rem;
  font-size: 0.75rem;
  font-weight: 600;
  letter-spacing: 0.02em;
  color: rgb(var(--primary));
}

.forward-modal__item {
  display: flex;
  align-items: center;
  gap: 0.7rem;
  width: 100%;
  padding: 0.5rem 0.55rem;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: rgb(var(--text));
  text-align: left;
  cursor: pointer;
}

.forward-modal__item:hover:not(:disabled) {
  background: rgb(var(--surface-2));
}

.forward-modal__item:focus-visible {
  outline: 2px solid rgb(var(--primary));
  outline-offset: -2px;
}

.forward-modal__item:disabled {
  cursor: not-allowed;
  opacity: 0.5;
}

.forward-modal__check {
  display: inline-grid;
  place-items: center;
  flex-shrink: 0;
  width: 1.15rem;
  height: 1.15rem;
  border: 2px solid rgb(var(--muted) / 0.6);
  border-radius: 0.3rem;
  color: rgb(var(--surface));
  font-size: 0.8rem;
}

.forward-modal__item--selected .forward-modal__check {
  border-color: rgb(var(--primary));
  background: rgb(var(--primary));
}

.forward-modal__item-text {
  display: grid;
  min-width: 0;
}

.forward-modal__item-name {
  overflow: hidden;
  font-size: 0.9rem;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.forward-modal__item-meta {
  font-size: 0.75rem;
  color: rgb(var(--muted));
}

.forward-modal__empty,
.forward-modal__error {
  margin: 0;
  font-size: 0.8rem;
  color: rgb(var(--muted));
}

.forward-modal__error {
  color: rgb(var(--danger));
}

.forward-modal__footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  padding-top: 0.6rem;
  border-top: 1px solid rgb(var(--border));
}

.forward-modal__targets {
  overflow: hidden;
  font-size: 0.8rem;
  color: rgb(var(--muted));
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
