<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import AppPanelButton from '~/components/ui/AppPanelButton.vue'
import AppToggleSwitch from '~/components/ui/AppToggleSwitch.vue'
import ConfigCatalogStoreFields from '~/components/omnichannel/config/ConfigCatalogStoreFields.vue'
import { useAuthStore } from '~/stores/auth'
import { useUiStore } from '~/stores/ui'
import { createApiRequest, getApiErrorMessage } from '~/utils/api-client'
import {
  deleteCatalogSource,
  emptyStore,
  fetchCatalogSources,
  formatBRL,
  saveCatalogSource,
  searchCatalogSource,
  type CatalogItem,
  type CatalogSource,
  type CatalogSourceInput,
} from '~/domain/omnichannel/playbook'

// Catalogos que o cerebro hibrido consulta direto (preco/estoque exatos, nao RAG).
// static: lista colada ou importada em JSON. http: API do cliente com mapa de campos; o
// segredo e so de escrita (o painel ve os 4 ultimos caracteres).
const props = defineProps<{ canManage: boolean }>()

const auth = useAuthStore()
const ui = useUiStore()
const runtimeConfig = useRuntimeConfig()
const api = createApiRequest(runtimeConfig, () => auth.accessToken)

const FIELD_KEYS = ['id', 'name', 'price', 'stock', 'category', 'description', 'url'] as const
const FIELD_LABEL: Record<(typeof FIELD_KEYS)[number], string> = {
  id: 'Código',
  name: 'Nome',
  price: 'Preço',
  stock: 'Estoque',
  category: 'Categoria',
  description: 'Descrição',
  url: 'Link',
}

const sources = ref<CatalogSource[]>([])
const loading = ref(true)
const busy = ref(false)
const editingId = ref('')
const form = reactive({
  name: '',
  kind: 'static' as 'static' | 'http',
  itemsJson: '[]',
  searchUrl: '',
  authHeader: '',
  secret: '',
  itemsPath: '',
  fields: Object.fromEntries(FIELD_KEYS.map((key) => [key, ''])) as Record<string, string>,
  store: emptyStore(),
})
const testId = ref('')
const testQuery = ref('')
const testResult = ref<CatalogItem[] | null>(null)

const editing = computed(() => sources.value.find((source) => source.id === editingId.value))
const itemsProblem = computed(() => {
  if (form.kind !== 'static') return ''
  try {
    const parsed = JSON.parse(form.itemsJson)
    return Array.isArray(parsed) ? '' : 'O JSON precisa ser uma lista de itens.'
  } catch {
    return 'JSON inválido.'
  }
})

async function load(): Promise<void> {
  loading.value = true
  try {
    sources.value = await fetchCatalogSources(api)
  } catch (error) {
    ui.error(getApiErrorMessage(error, 'Não foi possível carregar os catálogos.'))
  } finally {
    loading.value = false
  }
}

function startNew(): void {
  editingId.value = 'new'
  Object.assign(form, { name: '', kind: 'static', itemsJson: '[]', searchUrl: '', authHeader: '' })
  Object.assign(form, { secret: '', itemsPath: '', store: emptyStore() })
  FIELD_KEYS.forEach((key) => (form.fields[key] = ''))
}

function startEdit(source: CatalogSource): void {
  editingId.value = source.id
  form.name = source.name
  form.kind = source.kind
  form.itemsJson = JSON.stringify(source.items, null, 2)
  form.searchUrl = source.config?.searchUrl || ''
  form.authHeader = source.config?.authHeader || ''
  form.itemsPath = source.config?.itemsPath || ''
  form.secret = ''
  form.store = { ...emptyStore(), ...source.store }
  FIELD_KEYS.forEach((key) => (form.fields[key] = source.config?.fields?.[key] || ''))
}

async function importFile(event: Event): Promise<void> {
  const file = (event.target as HTMLInputElement).files?.[0]
  if (!file) return
  const text = await file.text()
  try {
    const parsed = JSON.parse(text)
    const items = Array.isArray(parsed) ? parsed : parsed?.items
    form.itemsJson = JSON.stringify(Array.isArray(items) ? items : [], null, 2)
    if (!form.name && typeof parsed?.name === 'string') form.name = parsed.name
  } catch {
    ui.error('O arquivo não é um JSON válido.')
  }
}

async function submit(): Promise<void> {
  if (busy.value || itemsProblem.value) return
  const input: CatalogSourceInput = { name: form.name.trim(), store: { ...form.store } }
  if (editingId.value === 'new') input.kind = form.kind
  if (form.kind === 'static') {
    input.items = JSON.parse(form.itemsJson) as CatalogItem[]
  } else {
    const fields = Object.fromEntries(
      Object.entries(form.fields).filter(([, value]) => value.trim()),
    )
    input.config = {
      searchUrl: form.searchUrl.trim(),
      authHeader: form.authHeader.trim(),
      itemsPath: form.itemsPath.trim(),
      fields,
    }
    if (form.secret.trim()) input.secret = form.secret.trim()
  }
  busy.value = true
  try {
    await saveCatalogSource(api, editingId.value === 'new' ? '' : editingId.value, input)
    ui.success('Catálogo salvo.')
    editingId.value = ''
    await load()
  } catch (error) {
    ui.error(getApiErrorMessage(error, 'Não foi possível salvar o catálogo.'))
  } finally {
    busy.value = false
  }
}

async function toggle(source: CatalogSource, enabled: boolean): Promise<void> {
  try {
    await saveCatalogSource(api, source.id, { enabled })
    await load()
  } catch (error) {
    ui.error(getApiErrorMessage(error, 'Não foi possível alterar o catálogo.'))
  }
}

async function remove(source: CatalogSource): Promise<void> {
  const { confirmed } = (await ui.confirm({
    title: 'Apagar catálogo',
    message: `Apagar o catálogo "${source.name}"? Agentes que usam ficam sem catálogo.`,
    confirmLabel: 'Apagar',
  })) as { confirmed: boolean }
  if (!confirmed) return
  try {
    await deleteCatalogSource(api, source.id)
    await load()
  } catch (error) {
    ui.error(getApiErrorMessage(error, 'Não foi possível apagar o catálogo.'))
  }
}

async function runTest(source: CatalogSource): Promise<void> {
  if (!testQuery.value.trim()) return
  testId.value = source.id
  try {
    testResult.value = await searchCatalogSource(api, source.id, testQuery.value.trim())
  } catch (error) {
    testResult.value = null
    ui.error(getApiErrorMessage(error, 'A busca falhou.'))
  }
}

onMounted(() => void load())
</script>

<template>
  <div class="cfg-cat">
    <p class="calendar-config__hint">
      Produtos e serviços que o livro de regras consulta na hora. Preço e estoque citados pela IA
      saem só daqui.
    </p>
    <p v-if="loading" class="calendar-config__hint">Carregando catálogos…</p>
    <p v-else-if="!sources.length" class="calendar-config__hint">Nenhum catálogo cadastrado.</p>

    <article v-for="source in sources" :key="source.id" class="cfg-cat__card">
      <div class="cfg-cat__row">
        <strong>{{ source.name }}</strong>
        <span class="calendar-config__hint">
          {{ source.kind === 'http' ? 'API do cliente' : `${source.itemCount} itens` }}
          <template v-if="source.hasSecret">· segredo ····{{ source.secretLast4 }}</template>
        </span>
        <AppToggleSwitch
          :model-value="source.enabled"
          :disabled="!props.canManage"
          :label="source.enabled ? 'Ativo' : 'Desligado'"
          compact
          @update:model-value="toggle(source, $event)"
        />
      </div>
      <div class="cfg-cat__row">
        <input
          v-model="testQuery"
          class="calendar-config__input"
          type="search"
          placeholder="Testar busca: ex. tênis de corrida"
          @keydown.enter.prevent="runTest(source)"
        />
        <AppPanelButton variant="ghost" @click="runTest(source)">Buscar</AppPanelButton>
        <AppPanelButton variant="ghost" :disabled="!canManage" @click="startEdit(source)">
          Editar
        </AppPanelButton>
        <AppPanelButton variant="ghost" :disabled="!canManage" @click="remove(source)">
          Apagar
        </AppPanelButton>
      </div>
      <ul v-if="testId === source.id && testResult" class="cfg-cat__results">
        <li v-if="!testResult.length" class="calendar-config__hint">Nada encontrado.</li>
        <li v-for="item in testResult" :key="item.id">
          {{ item.name }} · {{ formatBRL(item.price) }}
          <template v-if="item.stock !== undefined">· estoque {{ item.stock }}</template>
        </li>
      </ul>
    </article>

    <AppPanelButton v-if="!editingId" variant="secondary" :disabled="!canManage" @click="startNew">
      Novo catálogo
    </AppPanelButton>

    <section v-else class="cfg-cat__form">
      <strong>{{ editing ? `Editar ${editing.name}` : 'Novo catálogo' }}</strong>
      <div class="calendar-config__grid2">
        <label class="calendar-config__field">
          <span class="calendar-config__field-label">Nome</span>
          <input v-model="form.name" class="calendar-config__input" maxlength="80" />
        </label>
        <label class="calendar-config__field">
          <span class="calendar-config__field-label">Origem</span>
          <select
            v-model="form.kind"
            class="calendar-config__input"
            :disabled="editingId !== 'new'"
          >
            <option value="static">Lista no painel (JSON)</option>
            <option value="http">API do cliente</option>
          </select>
        </label>
      </div>

      <ConfigCatalogStoreFields v-model="form.store" :disabled="!canManage" />

      <template v-if="form.kind === 'static'">
        <label class="calendar-config__field">
          <span class="calendar-config__field-label">Importar arquivo .json</span>
          <input type="file" accept="application/json,.json" @change="importFile" />
        </label>
        <label class="calendar-config__field">
          <span class="calendar-config__field-label">
            Itens (id, name, price obrigatórios; stock, category, description, url opcionais)
          </span>
          <textarea
            v-model="form.itemsJson"
            class="calendar-config__input calendar-config__textarea calendar-config__textarea--tall"
          ></textarea>
          <small v-if="itemsProblem" class="cfg-cat__warn">{{ itemsProblem }}</small>
        </label>
      </template>

      <template v-else>
        <label class="calendar-config__field">
          <span class="calendar-config__field-label">
            URL de busca (use {query} e, se quiser, {limit})
          </span>
          <input
            v-model="form.searchUrl"
            class="calendar-config__input"
            placeholder="https://loja.com/api/produtos?busca={query}&limite={limit}"
          />
        </label>
        <div class="calendar-config__grid2">
          <label class="calendar-config__field">
            <span class="calendar-config__field-label">Cabeçalho de autenticação</span>
            <input
              v-model="form.authHeader"
              class="calendar-config__input"
              placeholder="Authorization"
            />
          </label>
          <label class="calendar-config__field">
            <span class="calendar-config__field-label">Valor do cabeçalho (segredo)</span>
            <input
              v-model="form.secret"
              class="calendar-config__input"
              type="password"
              autocomplete="off"
              :placeholder="editing?.hasSecret ? 'em branco mantém o atual' : 'Bearer ...'"
            />
          </label>
          <label class="calendar-config__field">
            <span class="calendar-config__field-label">Onde está a lista na resposta</span>
            <input
              v-model="form.itemsPath"
              class="calendar-config__input"
              placeholder="data.produtos (vazio = raiz)"
            />
          </label>
        </div>
        <span class="calendar-config__field-label">Campos da API (vazio = mesmo nome)</span>
        <div class="calendar-config__grid2">
          <label v-for="key in FIELD_KEYS" :key="key" class="calendar-config__field">
            <span class="calendar-config__hint">{{ FIELD_LABEL[key] }}</span>
            <input v-model="form.fields[key]" class="calendar-config__input" :placeholder="key" />
          </label>
        </div>
      </template>

      <div class="cfg-cat__row cfg-cat__row--end">
        <AppPanelButton variant="ghost" @click="editingId = ''">Cancelar</AppPanelButton>
        <AppPanelButton
          variant="primary"
          :disabled="busy || !form.name.trim() || !!itemsProblem"
          @click="submit"
        >
          Salvar catálogo
        </AppPanelButton>
      </div>
    </section>
  </div>
</template>

<style scoped>
.cfg-cat,
.cfg-cat__form,
.cfg-cat__card {
  display: grid;
  gap: 0.6rem;
}

.cfg-cat__card,
.cfg-cat__form {
  padding: 0.7rem;
  border-radius: var(--radius-sm);
  background: rgb(var(--surface-2) / 0.5);
}

.cfg-cat__row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
}

.cfg-cat__row--end {
  justify-content: flex-end;
}

.cfg-cat__results {
  display: grid;
  gap: 0.2rem;
  margin: 0;
  padding-left: 1rem;
  font-size: 0.8rem;
}

.cfg-cat__warn {
  color: rgb(var(--warning));
}
</style>
