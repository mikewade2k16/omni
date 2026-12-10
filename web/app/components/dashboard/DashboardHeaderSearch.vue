<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { CornerDownLeft, Search } from 'lucide-vue-next'
import { useDashboardNav } from '~/composables/useDashboardNav'
import { searchNavEntries } from '~/utils/nav-search'

const props = defineProps<{
  activeWorkspace?: string
  allowedWorkspaces?: readonly unknown[]
}>()

const route = useRoute()
const open = ref(false)
const query = ref('')
const activeIndex = ref(0)
const inputRef = ref<HTMLInputElement | null>(null)
const listRef = ref<HTMLElement | null>(null)
let returnFocusTo: HTMLElement | null = null

const { searchEntries, resolveIcon } = useDashboardNav(
  computed(() => props.activeWorkspace || ''),
  computed(() => props.allowedWorkspaces || []),
)

const results = computed(() => searchNavEntries(searchEntries.value, query.value, 12))
const isMac = ref(false)
const shortcutLabel = computed(() => (isMac.value ? '⌘K' : 'Ctrl K'))

watch(query, () => {
  activeIndex.value = 0
})

function openSearch() {
  returnFocusTo = document.activeElement instanceof HTMLElement ? document.activeElement : null
  query.value = ''
  activeIndex.value = 0
  open.value = true
  void nextTick(() => inputRef.value?.focus())
}

function closeSearch() {
  open.value = false
  returnFocusTo?.focus?.()
  returnFocusTo = null
}

async function go(path: string) {
  open.value = false
  returnFocusTo = null
  if (path !== route.path) await navigateTo(path)
}

function scrollActiveIntoView() {
  void nextTick(() => {
    listRef.value
      ?.querySelector<HTMLElement>('[data-active="true"]')
      ?.scrollIntoView({ block: 'nearest' })
  })
}

function onInputKeydown(event: KeyboardEvent) {
  const total = results.value.length
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    if (total) activeIndex.value = (activeIndex.value + 1) % total
    scrollActiveIntoView()
  } else if (event.key === 'ArrowUp') {
    event.preventDefault()
    if (total) activeIndex.value = (activeIndex.value - 1 + total) % total
    scrollActiveIntoView()
  } else if (event.key === 'Enter') {
    event.preventDefault()
    const target = results.value[activeIndex.value]
    if (target) void go(target.path)
  }
}

// Atalho global. Ctrl+K e Cmd+K funcionam em qualquer SO; preventDefault evita a barra de
// endereco do Firefox/Chrome. Funciona mesmo com foco em input (padrao de command palette).
function onGlobalKeydown(event: KeyboardEvent) {
  if ((event.ctrlKey || event.metaKey) && !event.altKey && event.key.toLowerCase() === 'k') {
    event.preventDefault()
    if (open.value) closeSearch()
    else openSearch()
  } else if (event.key === 'Escape' && open.value) {
    closeSearch()
  }
}

onMounted(() => {
  isMac.value = /mac|iphone|ipad/i.test(navigator.platform || navigator.userAgent)
  document.addEventListener('keydown', onGlobalKeydown)
})
onBeforeUnmount(() => document.removeEventListener('keydown', onGlobalKeydown))
watch(
  () => route.fullPath,
  () => {
    open.value = false
  },
)
</script>

<template>
  <button
    class="nav-search__trigger"
    type="button"
    :aria-label="`Buscar páginas (${shortcutLabel})`"
    :title="`Buscar páginas (${shortcutLabel})`"
    aria-haspopup="dialog"
    :aria-expanded="open"
    @click="openSearch"
  >
    <Search :size="18" :stroke-width="2.15" aria-hidden="true" />
  </button>

  <Teleport to="body">
    <div v-if="open" class="nav-search__overlay" @pointerdown.self="closeSearch">
      <div class="nav-search__panel" role="dialog" aria-modal="true" aria-label="Buscar páginas">
        <div class="nav-search__field">
          <Search :size="18" aria-hidden="true" />
          <input
            ref="inputRef"
            v-model="query"
            type="text"
            class="nav-search__input"
            placeholder="Buscar página ou módulo…"
            autocomplete="off"
            spellcheck="false"
            role="combobox"
            aria-expanded="true"
            aria-controls="nav-search-results"
            :aria-activedescendant="results.length ? `nav-search-opt-${activeIndex}` : undefined"
            @keydown="onInputKeydown"
          />
          <kbd class="nav-search__kbd">Esc</kbd>
        </div>

        <ul
          v-if="results.length"
          id="nav-search-results"
          ref="listRef"
          class="nav-search__list"
          role="listbox"
        >
          <li
            v-for="(entry, index) in results"
            :id="`nav-search-opt-${index}`"
            :key="entry.path"
            class="nav-search__item"
            role="option"
            :aria-selected="index === activeIndex"
            :data-active="index === activeIndex"
            @pointermove="activeIndex = index"
            @click="go(entry.path)"
          >
            <component :is="resolveIcon(entry.icon)" :size="18" aria-hidden="true" />
            <span class="nav-search__text">
              <strong>{{ entry.label }}</strong>
              <small>{{ [entry.group, entry.section].filter(Boolean).join(' · ') }}</small>
            </span>
            <span v-if="entry.beta" class="nav-search__beta">beta</span>
            <CornerDownLeft
              v-if="index === activeIndex"
              class="nav-search__enter"
              :size="15"
              aria-hidden="true"
            />
          </li>
        </ul>
        <p v-else class="nav-search__empty" role="status">
          Nenhuma página encontrada para “{{ query }}”.
        </p>

        <footer class="nav-search__footer">
          <span>
            <kbd>↑</kbd>
            <kbd>↓</kbd>
            navegar
          </span>
          <span>
            <kbd>↵</kbd>
            abrir
          </span>
          <span>{{ shortcutLabel }} abre/fecha</span>
        </footer>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.nav-search__trigger {
  display: grid;
  place-items: center;
  width: 3rem;
  height: 3rem;
  padding: 0;
  border: 1px solid rgb(var(--border) / 0.9);
  border-radius: 999px;
  background: rgb(var(--surface) / 0.86);
  color: rgb(var(--text));
  cursor: pointer;
}
.nav-search__trigger:hover,
.nav-search__trigger[aria-expanded='true'] {
  border-color: rgb(var(--primary) / 0.42);
  background: rgb(var(--primary) / 0.1);
  color: rgb(var(--primary));
}
.nav-search__trigger:focus-visible,
.nav-search__input:focus-visible {
  outline: 2px solid rgb(var(--primary));
  outline-offset: 2px;
}

.nav-search__overlay {
  position: fixed;
  inset: 0;
  z-index: 10000;
  display: flex;
  justify-content: center;
  align-items: flex-start;
  padding: min(14vh, 7rem) 1rem 1rem;
  background: rgb(0 0 0 / 0.45);
}
.nav-search__panel {
  width: min(100%, 38rem);
  max-height: min(34rem, 80vh);
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border: 1px solid rgb(var(--border));
  border-radius: 1rem;
  background: rgb(var(--surface));
  color: rgb(var(--text));
  box-shadow: 0 24px 60px rgb(0 0 0 / 0.35);
}
.nav-search__field {
  display: flex;
  align-items: center;
  gap: 0.7rem;
  padding: 0.85rem 1rem;
  border-bottom: 1px solid rgb(var(--border));
  color: rgb(var(--text) / 0.6);
}
.nav-search__input {
  flex: 1;
  min-width: 0;
  border: 0;
  background: transparent;
  color: rgb(var(--text));
  font-size: 1rem;
}
.nav-search__input:focus {
  outline: none;
}
.nav-search__list {
  margin: 0;
  padding: 0.4rem;
  list-style: none;
  overflow-y: auto;
}
.nav-search__item {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  padding: 0.6rem 0.75rem;
  border-radius: 0.65rem;
  cursor: pointer;
}
.nav-search__item[data-active='true'] {
  background: rgb(var(--primary) / 0.12);
  color: rgb(var(--primary));
}
.nav-search__text {
  display: grid;
  min-width: 0;
  flex: 1;
}
.nav-search__text strong {
  font-size: 0.92rem;
  font-weight: 700;
}
.nav-search__text small {
  color: rgb(var(--text) / 0.55);
  font-size: 0.74rem;
}
.nav-search__beta {
  padding: 0.1rem 0.45rem;
  border-radius: 999px;
  background: rgb(var(--primary) / 0.14);
  color: rgb(var(--primary));
  font-size: 0.62rem;
  font-weight: 800;
  text-transform: uppercase;
}
.nav-search__empty {
  margin: 0;
  padding: 1.6rem 1rem;
  text-align: center;
  color: rgb(var(--text) / 0.6);
  font-size: 0.9rem;
}
.nav-search__footer {
  display: flex;
  gap: 1rem;
  padding: 0.55rem 1rem;
  border-top: 1px solid rgb(var(--border));
  color: rgb(var(--text) / 0.55);
  font-size: 0.72rem;
}
.nav-search__kbd,
.nav-search__footer kbd {
  padding: 0.05rem 0.4rem;
  margin-right: 0.2rem;
  border: 1px solid rgb(var(--border));
  border-radius: 0.35rem;
  background: rgb(var(--surface-2));
  font-family: inherit;
  font-size: 0.68rem;
}
@media (max-width: 900px) {
  .nav-search__trigger {
    width: 2.35rem;
    height: 2.35rem;
  }
  .nav-search__footer {
    display: none;
  }
}
</style>
