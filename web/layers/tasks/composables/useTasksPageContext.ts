import type { InjectionKey } from 'vue'
import { useCoreLoading } from '../../core/composables/useCoreLoading'
import { useAuthStore } from '~/stores/auth'
import { useUsersStore } from '~/stores/users'
import { useCoreAccountStore } from '../../core/stores/account'
import { useTasksClientStore } from '../stores/tasks-client'
import { useCan } from './useCan'
import { useTaskPresence } from './useTaskPresence'
import { useTasksRealtime, type TasksRealtimeEvent } from './useTasksRealtime'
import { useTaskRelations } from './useTaskRelations'
import { useTaskComments } from './useTaskComments'
import { createApiRequest, getApiBase, getApiErrorMessage } from '~/utils/api-client'
import { orderMediaItemsByIds, reorderMediaItems } from '~/components/ui/media-grid/utils'
// Taxonomia de conteudo compartilhada com o Calendario (WAVE 6): mesmos TIPOS nos dois modulos.
import { CONTENT_TYPES } from '~/utils/content-taxonomy'
import { sanitizeTaskContentHtml } from '../utils/content'
import { compactUserLabel } from '../utils/user-label'
import { clampText as sharedClampText, normalizeText as sharedNormalizeText } from '../utils/text'
import {
  formatFileSize as sharedFormatFileSize,
  normalizeTaskVideoItem as sharedNormalizeTaskVideoItem,
  normalizeTaskVideoItems as sharedNormalizeTaskVideoItems,
  taskVideoSignature as sharedTaskVideoSignature,
} from '../utils/task-video'
import {
  decodeStructuredPresenceDraft,
  encodeStructuredPresenceDraft,
} from '../utils/presence-draft'
import {
  initialsFor as sharedInitialsFor,
  selectOptionColor as sharedSelectOptionColor,
} from '../utils/select-display'
import { normalizeTaskChecklist } from '../utils/task-checklist'
import { isTaskUpdatedEventAlreadyApplied } from '../utils/realtime-refresh'
import { taskClientVisibleInScope } from '../utils/client-scope'
import { legacyTaskClientLabel } from '../utils/legacy-client'
import { uploadTaskVideoFile, type TaskVideoUploadProgress } from '../utils/task-video-upload'
import { useTasksWorkspace } from './useTasksWorkspace'
import { useTimeTracking } from './useTimeTracking'
import type {
  OmniFocusCell,
  OmniSelectOption,
  OmniTableCellUpdate,
  OmniTableColumn,
} from '../types/omni/collection'
import type {
  OrchestratorView,
  TaskBoardColumn,
  TaskChecklistItem,
  TaskItem,
  TaskPriority,
  TaskProjectClientScopeMode,
  TaskProjectTaskSourceMode,
  TaskProjectItem,
  TaskVideoItem,
  TaskCalendarMediaItem,
} from '../types/tasks'

export const TASKS_PAGE_CONTEXT_KEY: InjectionKey<TasksPageContext> = Symbol('tasksPageContext')

export function useTasksPageContext() {
  const runtimeConfig = useRuntimeConfig()
  const auth = useAuthStore()
  const usersStore = useUsersStore()
  const accountStore = useCoreAccountStore()
  const tasksClient = useTasksClientStore()
  const tasksWorkspace = useTasksWorkspace()
  const taskVideoRequest = createApiRequest(runtimeConfig, () => auth.accessToken)
  const pageLoading = useCoreLoading()
  const canManageBoards = useCan('tasks.boards.manage')
  const canClientView = useCan('tasks.client_view')
  const {
    startTracking,
    pauseTracking,
    stopTracking,
    isTracking,
    isRunning,
    getElapsedMs,
    formatElapsed,
    refreshActiveTracking,
  } = useTimeTracking()

  const ORDER_STEP = 10
  const PRIORITY_OPTIONS: OmniSelectOption[] = [
    { label: 'Baixa', value: 'baixa', color: 'green' },
    { label: 'Media', value: 'media', color: 'yellow' },
    { label: 'Alta', value: 'alta', color: 'red' },
  ]
  const COLUMN_COLOR_OPTIONS: OmniSelectOption[] = [
    { label: 'Indigo', value: 'indigo' },
    { label: 'Slate', value: 'slate' },
    { label: 'Blue', value: 'blue' },
    { label: 'Amber', value: 'amber' },
    { label: 'Emerald', value: 'emerald' },
    { label: 'Violet', value: 'violet' },
    { label: 'Rose', value: 'rose' },
  ]
  const DEFAULT_FILTERS = {
    search: '',
    responsible: '',
    clientId: '',
    type: '',
    hideArchived: true,
  }
  const BOARD_GROUP_OPTIONS: OmniSelectOption[] = [
    { label: 'Status', value: 'status' },
    { label: 'Responsavel', value: 'responsible' },
    { label: 'Cliente', value: 'clientId' },
    { label: 'Tipo', value: 'type' },
    { label: 'Prioridade', value: 'priority' },
  ]
  const CLIENT_SCOPE_OPTIONS: OmniSelectOption[] = [
    { label: 'Somente clientes ativos', value: 'active' },
    { label: 'Todos os clientes', value: 'all' },
    { label: 'Selecionar clientes', value: 'selected' },
  ]
  const TASK_SOURCE_OPTIONS: OmniSelectOption[] = [
    { label: 'Somente tasks desta pagina', value: 'own' },
    { label: 'Tasks de todas as paginas', value: 'all' },
    { label: 'Selecionar paginas de origem', value: 'selected' },
  ]
  const FIELD_DEFS = [
    { key: 'title', label: 'Titulo' },
    { key: 'description', label: 'Descricao' },
    { key: 'status', label: 'Status' },
    { key: 'responsible', label: 'Responsavel' },
    { key: 'involved', label: 'Envolvidos' },
    { key: 'clientId', label: 'Cliente' },
    { key: 'type', label: 'Tipo' },
    { key: 'priority', label: 'Prioridade' },
    { key: 'dueDate', label: 'Entrega' },
    { key: 'createdAt', label: 'Criado em' },
    { key: 'archived', label: 'Arquivada' },
  ] as const

  const filterSwitchDefs = [
    { key: 'search', label: 'Busca' },
    { key: 'responsible', label: 'Responsavel' },
    { key: 'client', label: 'Cliente' },
    { key: 'type', label: 'Tipo' },
    { key: 'hideArchived', label: 'Ocultar arquivadas' },
  ] as const

  const cardFieldSwitchDefs = [
    { key: 'status', label: 'Status' },
    { key: 'responsible', label: 'Responsavel' },
    { key: 'involved', label: 'Envolvidos' },
    { key: 'client', label: 'Cliente' },
    { key: 'type', label: 'Tipo' },
    { key: 'dueDate', label: 'Entrega' },
    { key: 'priority', label: 'Prioridade' },
    { key: 'createdAt', label: 'Criado em' },
  ] as const

  const viewMode = ref<'board' | 'table'>('board')
  const pageBootstrapping = ref(true)
  const draggingTaskId = ref('')
  const draggingColumnId = ref('')
  const filters = reactive({ ...DEFAULT_FILTERS })
  const tableSelectedRows = ref<Array<string | number>>([])
  const tableFocusCell = ref<OmniFocusCell | null>(null)
  const activeInlineTaskId = ref('')
  const creatingCards = reactive<
    Record<
      string,
      {
        title: string
        status: string
        responsible: string
        involved: string[]
        clientId: string
        clientName: string
        type: string
        priority: TaskPriority
        dueDate: string
        dueEndDate: string
        firstEnterDone: boolean
      }
    >
  >({})
  const draftAddedFields = reactive<Record<string, string[]>>({})
  const draftMenuOpen = reactive<Record<string, boolean>>({})
  const draftFieldOpen = reactive<Record<string, Record<string, boolean>>>({})
  function setDraftFieldOpen(columnId: string, fieldKey: string, value: boolean) {
    if (!draftFieldOpen[columnId]) draftFieldOpen[columnId] = {}
    draftFieldOpen[columnId][fieldKey] = value
  }
  const dragKind = ref<'task' | 'column' | ''>('')
  const dropTarget = reactive({ columnId: '', index: -1 })

  const projectSettingsOpen = ref(false)
  const columnSettingsOpen = ref(false)
  const taskEditorOpen = ref(false)
  const taskEditorMode = ref<'side' | 'center' | 'fullscreen'>('side')
  const taskEditorWidth = ref(720)
  const settingsSaving = ref(false)
  const taskSaving = ref(false)

  const projectSettingsDraft = reactive<{
    name: string
    description: string
    icon: string
    statuses: string[]
    columns: TaskBoardColumn[]
    responsibles: string[]
    types: string[]
    boardGroupBy: string
    boardVisibleFieldKeys: string[]
    tableVisibleFieldKeys: string[]
    modalVisibleFieldKeys: string[]
    showAggregation: boolean
    defaults: TaskProjectItem['defaults']
    filters: TaskProjectItem['filters']
    cardFields: TaskProjectItem['cardFields']
    clientScopeMode: TaskProjectClientScopeMode
    clientScopeIds: string[]
    taskSourceMode: TaskProjectTaskSourceMode
    taskSourceBoardIds: string[]
  }>({
    name: '',
    description: '',
    icon: '',
    statuses: [],
    columns: [],
    responsibles: [],
    types: [],
    boardGroupBy: 'status',
    boardVisibleFieldKeys: [],
    tableVisibleFieldKeys: [],
    modalVisibleFieldKeys: [],
    showAggregation: true,
    defaults: { responsibleFromCreator: true, clientFromSession: true, showCreatedAt: false },
    filters: { search: true, responsible: true, client: true, type: true, hideArchived: true },
    cardFields: {
      status: true,
      responsible: true,
      involved: true,
      client: true,
      type: true,
      dueDate: true,
      priority: true,
      createdAt: false,
    },
    clientScopeMode: 'active',
    clientScopeIds: [],
    taskSourceMode: 'own',
    taskSourceBoardIds: [],
  })

  const columnDraft = reactive({ id: '', label: '', color: 'indigo' })

  const taskDraft = reactive({
    id: '',
    title: '',
    description: '',
    contentHtml: '',
    status: '',
    responsible: '',
    involved: [] as string[],
    checklist: [] as TaskChecklistItem[],
    clientId: '',
    clientName: '',
    type: '',
    priority: '' as TaskPriority,
    dueDate: '',
    dueEndDate: '',
    archived: false,
    createdBy: '',
    createdAt: '',
  })
  type TaskVideoDraft = TaskVideoItem & {
    sizeLabel: string
    persisted: boolean
  }
  const taskVideoDrafts = ref<TaskVideoDraft[]>([])
  const taskVideoSaving = ref(false)
  const taskVideoError = ref('')
  const taskImageMaxBytes = ref(10 * 1024 * 1024)
  const taskVideoMaxBytes = ref(100 * 1024 * 1024)
  const taskVideoUploads = ref<TaskVideoUploadProgress[]>([])
  const taskVideoItemDialogOpen = ref(false)
  const taskVideoPendingFiles = ref<File[]>([])
  const taskVideoPendingFileNames = computed(() =>
    taskVideoPendingFiles.value.map((file) => file.name),
  )
  const taskVideoChecklistItems = computed(() => normalizeTaskChecklist(taskDraft.checklist))
  const taskDraftHydrating = ref(false)
  const taskDraftSaveQueued = ref(false)
  const taskDraftAutosaveTimer = ref<ReturnType<typeof setTimeout> | null>(null)
  const taskCardTitleDrafts = reactive<Record<string, string>>({})
  const taskCardTitleAutosaveTimers = new Map<string, ReturnType<typeof setTimeout>>()
  const lastSavedTaskDraftSignature = ref('')
  const lastSavedTaskVideoSignature = ref(taskVideoSignature([]))
  const TASK_AUTOSAVE_DELAY_MS = 650
  const locallySavingTaskIds = new Set<string>()
  const deferredLocalTaskEvents = new Map<string, TasksRealtimeEvent>()
  let tasksRealtimeRefreshTimer: ReturnType<typeof setTimeout> | null = null
  let tasksRealtimeRefreshing = false
  let tasksRealtimeRefreshQueued = false

  // Re-export os helpers compartilhados em `utils/text.ts` para manter o contrato do contexto.
  // Sub-componentes consomem via `inject` e nao precisam saber se estamos importando ou definindo
  // localmente — implementacao canonica fica no util (testavel via Vitest).
  const normalizeText = sharedNormalizeText
  const clampText = sharedClampText
  function normalizeKey(value: unknown) {
    return normalizeText(value, 120)
      .normalize('NFD')
      .replace(/[̀-ͯ]/g, '')
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '_')
      .replace(/^_+|_+$/g, '')
  }
  function dateLabel(value: unknown) {
    const iso = normalizeText(value, 24)
    if (!iso) return '-'
    const d = new Date(iso)
    return Number.isNaN(d.getTime()) ? iso : d.toLocaleDateString('pt-BR')
  }
  function dateLabelLong(value: unknown) {
    const iso = normalizeText(value, 24)
    if (!iso) return ''
    const d = new Date(iso.length === 10 ? `${iso}T00:00:00` : iso)
    if (Number.isNaN(d.getTime())) return iso
    const dd = String(d.getDate()).padStart(2, '0')
    const mm = String(d.getMonth() + 1).padStart(2, '0')
    const dateStr = `${dd}/${mm}/${d.getFullYear()}`
    if (iso.length >= 16) {
      const hh = String(d.getHours()).padStart(2, '0')
      const min = String(d.getMinutes()).padStart(2, '0')
      return `${dateStr} ${hh}:${min}`
    }
    return dateStr
  }
  function priorityLabel(value: TaskPriority) {
    return value === 'alta' ? 'Alta' : value === 'baixa' ? 'Baixa' : 'Media'
  }
  function toPriority(value: unknown): TaskPriority {
    const key = normalizeKey(value)
    return key === 'alta' || key === 'baixa' || key === 'media' ? key : 'media'
  }
  function columnColorClass(color: string) {
    return `tasks-page__board-column--${normalizeKey(color) || 'indigo'}`
  }
  function clientLabel(clientId: string) {
    const id = String(clientId ?? '').trim()
    if (!id) return ''
    return (
      tasksClient.clientOptions.find((c) => c.value === id)?.label ||
      tasksWorkspace.tasks.value.find((task) => task.clientId === id && task.clientName)
        ?.clientName ||
      ''
    )
  }
  function taskSort(a: TaskItem, b: TaskItem) {
    const d = Number(a.order || 0) - Number(b.order || 0)
    return d !== 0 ? d : a.createdAt.localeCompare(b.createdAt)
  }
  function renumber(projectId: string, status: string) {
    tasksWorkspace.tasks.value
      .filter((t) => t.projectId === projectId && normalizeKey(t.status) === normalizeKey(status))
      .sort(taskSort)
      .forEach((t, i) => {
        t.order = (i + 1) * ORDER_STEP
        t.updatedAt = new Date().toISOString()
      })
  }
  async function moveTask(taskId: string, targetStatus: string, targetIndex?: number) {
    const project = activeProject.value
    if (!project) return
    await tasksWorkspace.moveTaskToStatus(taskId, targetStatus, targetIndex)
  }

  function patchForGroupColumn(column: { groupFieldKey?: string; value?: string; status: string }) {
    const fieldKey = column.groupFieldKey || 'status'
    const value = normalizeText(column.value ?? column.status, 140)
    if (fieldKey === 'responsible') return { responsible: value }
    if (fieldKey === 'type') return { type: value }
    if (fieldKey === 'clientId') {
      const clientId = normalizeText(value, 80)
      return clientId ? { clientId, clientName: clientLabel(clientId) } : {}
    }
    if (fieldKey === 'priority') return { priority: toPriority(value) }
    return { status: column.status }
  }

  async function moveTaskToGroupColumn(
    taskId: string,
    column: { groupFieldKey?: string; value?: string; status: string },
    targetIndex?: number,
  ) {
    if ((column.groupFieldKey || 'status') === 'status') {
      await moveTask(taskId, column.status, targetIndex)
      return
    }
    const patch = patchForGroupColumn(column)
    await tasksWorkspace.updateTask(taskId, patch)
  }

  const viewerUserType = computed<'admin' | 'client'>(() =>
    canClientView.value && !canManageBoards.value ? 'client' : 'admin',
  )
  const activeProject = computed(
    () =>
      tasksWorkspace.projects.value.find((p) => p.id === tasksWorkspace.activeProjectId.value) ??
      null,
  )
  // True enquanto as tasks do board ATIVO ainda nao chegaram: durante o boot da pagina
  // (pageBootstrapping) e tambem na TROCA de board (lazy-load por board — o id so entra
  // em loadedBoardIds depois do fetch). Serve para o board mostrar skeleton em vez do
  // estado "Sem tasks" antes de saber se ha dados (evita flash de vazio).
  const activeBoardLoading = computed(() => {
    if (pageBootstrapping.value) return true
    const id = activeProject.value?.id
    if (!id) return false
    return !tasksWorkspace.loadedBoardIds.value.has(id)
  })
  const projectOptions = computed(() =>
    tasksWorkspace.projects.value.map((p) => ({ label: p.name, value: p.id })),
  )
  const sourceProjectOptions = computed(() =>
    tasksWorkspace.projects.value
      .filter((project) => project.id !== activeProject.value?.id)
      .map((project) => ({ label: project.name, value: project.id })),
  )
  function tasksVisibleInProject(projectId: string) {
    const configuredIds = tasksWorkspace.visibleTaskIdsByBoard.value[projectId]
    if (!configuredIds) {
      return tasksWorkspace.tasks.value.filter((task) => task.projectId === projectId)
    }
    const visibleIds = new Set(configuredIds)
    return tasksWorkspace.tasks.value.filter((task) => visibleIds.has(task.id))
  }
  const isPlatformAdmin = computed(() => String(auth.role || '') === 'platform_admin')
  const canBrowseAgencyClientCatalog = computed(() => Boolean(accountStore.activeAccount?.isAgency))
  // Clientes reais de core.accounts (/v1/tenants/clients); sem marcador de mock (WAVE 6: mock removido).
  const allClientOptions = computed(() =>
    tasksClient.clientOptions.map((c) => ({
      label: c.label,
      value: c.value,
      active: c.active,
    })),
  )
  const clientOptions = computed(() => {
    const project = activeProject.value
    const mode = project?.clientScopeMode || 'active'
    const selectedClientIds = project?.clientScopeIds || []
    return allClientOptions.value.filter((client) =>
      taskClientVisibleInScope(client, mode, selectedClientIds),
    )
  })
  const clientOptionsForSettings = computed(() =>
    allClientOptions.value.map((client) => ({
      label: client.active ? client.label : `${client.label} (inativo)`,
      value: client.value,
    })),
  )
  const clientScopeSelectionInvalid = computed(
    () =>
      projectSettingsDraft.clientScopeMode === 'selected' &&
      projectSettingsDraft.clientScopeIds.length === 0,
  )
  const taskSourceSelectionInvalid = computed(
    () =>
      projectSettingsDraft.taskSourceMode === 'selected' &&
      projectSettingsDraft.taskSourceBoardIds.length === 0,
  )
  const currentUserName = computed(
    () =>
      compactUserLabel(
        {
          nick: auth.user?.nick || auth.principal?.nick,
          displayName: auth.user?.displayName || auth.principal?.displayName,
          name: auth.user?.name,
          fullName: auth.user?.fullName,
          email: auth.user?.email || auth.principal?.email,
        },
        120,
      ) || (viewerUserType.value === 'client' ? tasksClient.activeClientLabel : 'Usuario'),
  )
  const taskEditorCssVars = computed(() => ({
    '--tasks-editor-width': `${taskEditorWidth.value}px`,
  }))
  // Fonte de conta do realtime/presence DEVE espelhar a do REST (store de tasks: accountStore.
  // activeAccountId primeiro). Se divergir, o board carrega via REST na conta real mas o WS abre
  // na conta errada (ex.: seed aaaa... vinda de auth.activeTenantId pro platform_admin) e o
  // authorizeTasksBoard do back rejeita o canal de board -> 1006 em loop.
  const realtimeAccountId = computed(
    () => accountStore.activeAccountId || auth.activeTenantId || auth.tenantContext?.[0]?.id || '',
  )
  const taskPresence = useTaskPresence({
    enabled: computed(() => taskEditorOpen.value && !!taskDraft.id),
    scope: 'task',
    taskId: computed(() => taskDraft.id),
    boardId: computed(() => activeProject.value?.id || ''),
    accountId: realtimeAccountId,
  })
  const boardPresence = useTaskPresence({
    enabled: computed(() => !!activeProject.value),
    scope: 'board',
    boardId: computed(() => activeProject.value?.id || ''),
    accountId: realtimeAccountId,
  })
  const presenceParticipants = taskPresence.participants
  const presenceStatus = taskPresence.status
  const tasksRealtimeLastEvent = ref<TasksRealtimeEvent | null>(null)
  function handleTasksRealtimeEvent(event: TasksRealtimeEvent) {
    tasksRealtimeLastEvent.value = event
    scheduleTasksRealtimeRefresh(event)
  }
  const accountTasksRealtime = useTasksRealtime({
    enabled: computed(() => tasksWorkspace.initialized.value && auth.isAuthenticated),
    scope: 'account',
    accountId: realtimeAccountId,
    onEvent: handleTasksRealtimeEvent,
  })
  const boardTasksRealtime = useTasksRealtime({
    enabled: computed(
      () => tasksWorkspace.initialized.value && auth.isAuthenticated && !!activeProject.value?.id,
    ),
    scope: 'board',
    accountId: realtimeAccountId,
    boardId: computed(() => activeProject.value?.id || ''),
    onEvent: handleTasksRealtimeEvent,
  })
  const tasksRealtimeStatus = computed(() => {
    if (
      boardTasksRealtime.status.value === 'connected' ||
      accountTasksRealtime.status.value === 'connected'
    )
      return 'connected'
    if (boardTasksRealtime.status.value !== 'idle') return boardTasksRealtime.status.value
    return accountTasksRealtime.status.value
  })
  const taskRelations = useTaskRelations({
    enabled: computed(() => taskEditorOpen.value && !!taskDraft.id),
    taskId: computed(() => taskDraft.id),
    realtimeEvent: computed(() => tasksRealtimeLastEvent.value),
  })
  const taskComments = useTaskComments({
    enabled: computed(() => taskEditorOpen.value && !!taskDraft.id),
    taskId: computed(() => taskDraft.id),
    realtimeEvent: computed(() => tasksRealtimeLastEvent.value),
    remoteDraft: computed(() => {
      const value = presenceDraftValue('comments')
      return value == null ? '' : String(value)
    }),
    scheduleDraft: (value) => schedulePresenceDraft('comments', value),
  })

  watch(
    taskEditorWidth,
    (width) => {
      if (import.meta.client)
        document.documentElement.style.setProperty('--tasks-editor-width', `${width}px`)
    },
    { immediate: true },
  )

  function uniqueValues(list: string[]) {
    const seen = new Set<string>()
    return list.filter((v) => {
      const k = normalizeKey(v)
      if (!k || seen.has(k)) return false
      seen.add(k)
      return true
    })
  }

  // Re-bind dos helpers puros de video (impl. canonica em `utils/task-video.ts`). Mantidos como
  // `function` para preservar o hoisting — `taskVideoSignature` e' usado na inicializacao de
  // `lastSavedTaskVideoSignature` (ref acima), antes desta linha.
  function normalizeTaskVideoItem(value: unknown): TaskVideoItem | null {
    return sharedNormalizeTaskVideoItem(value)
  }

  function normalizeTaskVideoItems(value: unknown): TaskVideoItem[] {
    return sharedNormalizeTaskVideoItems(value)
  }

  function taskVideoSignature(value: unknown) {
    return sharedTaskVideoSignature(value)
  }

  // `selectOptionColor` depende do `normalizeKey` local; injetamos a funcao para manter o
  // comportamento identico (impl. canonica em `utils/select-display.ts`).
  function selectOptionColor(value: unknown, index = 0) {
    return sharedSelectOptionColor(normalizeKey, value, index)
  }

  function optionListFromLabels(labels: string[]): OmniSelectOption[] {
    return uniqueValues(labels).map((label) => ({ label, value: label }))
  }

  function sanitizeInvolved(values: unknown, responsible: unknown) {
    const responsibleKey = normalizeKey(responsible)
    const raw = Array.isArray(values) ? values : String(values ?? '').split(',')
    return uniqueValues(
      raw
        .map((person) => normalizeText(person, 120))
        .filter((person) => person && normalizeKey(person) !== responsibleKey),
    )
  }

  function defaultView(type: 'board' | 'table'): OrchestratorView {
    return {
      id: type === 'board' ? 'view-board' : 'view-table',
      name: type === 'board' ? 'Board' : 'Tabela',
      type,
      groupByFieldKey: 'status',
      visibleFieldKeys:
        type === 'board'
          ? ['responsible', 'involved', 'clientId', 'type', 'priority', 'dueDate']
          : [
              'title',
              'status',
              'responsible',
              'involved',
              'clientId',
              'type',
              'priority',
              'dueDate',
              'archived',
            ],
      modalVisibleFieldKeys: [
        'description',
        'status',
        'responsible',
        'involved',
        'clientId',
        'type',
        'priority',
        'dueDate',
        'archived',
      ],
      hiddenColumnIds: [],
      showAggregation: true,
      sortBy: 'order',
      sortDirection: 'asc',
    }
  }

  function projectView(project: TaskProjectItem | null, type: 'board' | 'table') {
    return project?.views.find((view) => view.type === type) || defaultView(type)
  }

  function updateProjectView(type: 'board' | 'table', patch: Partial<OrchestratorView>) {
    const project = activeProject.value
    if (!project) return
    const currentView = projectView(project, type)
    const views = [
      ...project.views.filter((view) => view.id !== currentView.id),
      { ...currentView, ...patch },
    ].sort((a, b) => (a.type === b.type ? 0 : a.type === 'board' ? -1 : 1))
    tasksWorkspace.saveProjectSettings(project.id, { views, activeViewId: currentView.id })
    hydrateProjectDraft(activeProject.value)
  }

  function fieldLabel(key: string) {
    return FIELD_DEFS.find((field) => field.key === key)?.label || key
  }

  function fieldSwitchValue(list: string[], key: string) {
    return list.includes(key)
  }

  function setFieldSwitch(list: string[], key: string, value: boolean) {
    const exists = list.includes(key)
    if (value && !exists) list.push(key)
    if (!value && exists) list.splice(list.indexOf(key), 1)
  }

  const boardSchemaColumns = computed(() => {
    const project = activeProject.value
    if (!project) return []
    const columns =
      Array.isArray(project.columns) && project.columns.length > 0
        ? project.columns
        : project.statuses.map((status, index) => ({
            id: `column-${normalizeKey(status) || index}`,
            label: status,
            color: 'indigo',
            order: (index + 1) * ORDER_STEP,
          }))
    return [...columns].sort((a, b) => Number(a.order || 0) - Number(b.order || 0))
  })
  const boardView = computed(() => projectView(activeProject.value, 'board'))
  const tableView = computed(() => projectView(activeProject.value, 'table'))
  const boardGroupBy = computed(
    () => normalizeText(boardView.value.groupByFieldKey, 80) || 'status',
  )
  const statuses = computed(() =>
    uniqueValues(
      boardSchemaColumns.value.map((column) => normalizeText(column.label, 120)).filter(Boolean),
    ),
  )
  const statusOptions = computed<OmniSelectOption[]>(() =>
    boardSchemaColumns.value.map((column, index) => ({
      label: column.label,
      value: column.label,
      color: selectOptionColor(column.color, index),
    })),
  )
  const directoryUserLabels = computed(() => {
    const users = Array.isArray(usersStore.users) ? usersStore.users : []
    return users.map((user: Record<string, unknown>) => compactUserLabel(user, 120)).filter(Boolean)
  })
  const responsibleOptions = computed<OmniSelectOption[]>(() => {
    const project = activeProject.value
    if (!project) return []
    return optionListFromLabels([
      currentUserName.value,
      ...directoryUserLabels.value,
      ...project.responsibles,
      ...tasksVisibleInProject(project.id).map((task) => task.responsible),
    ])
  })
  const involvedOptions = computed<OmniSelectOption[]>(() => {
    const project = activeProject.value
    if (!project) return []
    return optionListFromLabels([
      currentUserName.value,
      ...directoryUserLabels.value,
      ...project.responsibles,
      ...tasksVisibleInProject(project.id).flatMap((task) => [
        task.responsible,
        ...(Array.isArray(task.involved) ? task.involved : []),
      ]),
    ])
  })
  const typeOptions = computed<OmniSelectOption[]>(() => {
    // Lidera com a taxonomia COMPARTILHADA (mesmos tipos do calendario: post/story/reels/...).
    const shared: OmniSelectOption[] = CONTENT_TYPES.map((t, index) => ({
      label: t.label,
      value: t.value,
      color: selectOptionColor(t.value, index),
    }))
    const project = activeProject.value
    if (!project) return shared
    // Tipos LEGADOS (fora da taxonomia) ainda aparecem para nao sumir de tasks antigas.
    const sharedValues = new Set(CONTENT_TYPES.map((t) => t.value))
    const legacy = uniqueValues([
      ...project.types,
      ...tasksVisibleInProject(project.id).map((task) => task.type),
    ]).filter((v) => v && !sharedValues.has(v))
    return [
      ...shared,
      ...legacy.map((v, index) => ({
        label: v,
        value: v,
        color: selectOptionColor(v, index + 10),
      })),
    ]
  })
  // Re-bind do helper puro (impl. canonica em `utils/select-display.ts`).
  function initialsFor(value: unknown) {
    return sharedInitialsFor(value)
  }
  const responsibleOptionsAvatar = computed<OmniSelectOption[]>(() =>
    responsibleOptions.value.map((o: OmniSelectOption) => ({
      ...o,
      avatar: { text: initialsFor(o.label) },
    })),
  )
  const involvedOptionsAvatar = computed<OmniSelectOption[]>(() =>
    involvedOptions.value.map((o: OmniSelectOption) => ({
      ...o,
      avatar: { text: initialsFor(o.label) },
    })),
  )
  const assignedClientOptions = computed<OmniSelectOption[]>(() => {
    const catalogIds = new Set(clientOptions.value.map((option) => String(option.value)))
    const seen = new Set<string>()
    return tasksWorkspace.tasks.value.flatMap((task) => {
      const value = normalizeText(task.clientId, 80)
      const label = legacyTaskClientLabel(value, task.clientName)
      if (!value || !label || catalogIds.has(value) || seen.has(value)) return []
      seen.add(value)
      return [{ label, value, disabled: true }]
    })
  })
  const clientOptionsAvatar = computed<OmniSelectOption[]>(() =>
    [...clientOptions.value, ...assignedClientOptions.value].map((o: OmniSelectOption) => ({
      ...o,
      avatar: { text: initialsFor(o.label) },
    })),
  )
  function involvedOptionsForResponsible(responsible: unknown) {
    const responsibleKey = normalizeKey(responsible)
    return involvedOptionsAvatar.value.filter(
      (option) => normalizeKey(option.value) !== responsibleKey,
    )
  }
  const peopleMentionLabels = computed(() =>
    involvedOptions.value.map((option) => String(option.label || option.value)),
  )
  const clientMentionLabels = computed(() =>
    clientOptions.value.map((option) => String(option.label || option.value)),
  )
  const taskMentionLabels = computed(() => projectTasks.value.map((task) => task.title))

  const projectModel = computed({
    get: () => activeProject.value?.id ?? '',
    set: (value: string | number | null) => {
      const id = normalizeText(value, 120)
      if (id) tasksWorkspace.setActiveProject(id)
    },
  })

  const projectTasks = computed(() => {
    const project = activeProject.value
    if (!project) return []
    return tasksVisibleInProject(project.id)
  })

  const taskSearchActive = computed(() =>
    Boolean(activeProject.value?.filters.search && normalizeText(filters.search, 180)),
  )

  const filteredTasks = computed(() => {
    const project = activeProject.value
    if (!project) return []
    const search = normalizeText(filters.search, 180).toLowerCase()
    const fResponsible = normalizeText(filters.responsible, 120)
    const fType = normalizeText(filters.type, 120)
    const fClient = normalizeText(filters.clientId, 80)
    return projectTasks.value
      .filter((t) => {
        if (project.filters.hideArchived && filters.hideArchived && t.archived) return false
        if (project.filters.search && search) {
          const hay = [t.title, t.description, t.responsible, t.clientName, t.type, t.status]
            .join(' ')
            .toLowerCase()
          if (!hay.includes(search)) return false
        }
        if (
          project.filters.responsible &&
          fResponsible &&
          normalizeKey(t.responsible) !== normalizeKey(fResponsible)
        )
          return false
        if (project.filters.type && fType && normalizeKey(t.type) !== normalizeKey(fType))
          return false
        if (
          viewerUserType.value === 'admin' &&
          project.filters.client &&
          fClient &&
          t.clientId !== fClient
        )
          return false
        return true
      })
      .sort(taskSort)
  })

  function valueForGroup(task: TaskItem, fieldKey: string) {
    if (fieldKey === 'clientId') return String(task.clientId || '')
    if (fieldKey === 'priority') return task.priority
    // Duplo cast via unknown: TaskItem nao e' atribuivel a Record<string,unknown> diretamente
    // (o campo priority e' union literal), mas o acesso por chave generica e' safe em runtime.
    return normalizeText((task as unknown as Record<string, unknown>)[fieldKey], 140)
  }

  function labelForGroup(fieldKey: string, value: string) {
    if (!value) return `Sem ${fieldLabel(fieldKey).toLowerCase()}`
    if (fieldKey === 'clientId') return clientLabel(value)
    if (fieldKey === 'priority') return priorityLabel(toPriority(value))
    return value
  }

  function groupOptionsFor(fieldKey: string) {
    if (fieldKey === 'status') {
      return boardSchemaColumns.value.map((column) => ({
        id: column.id,
        label: column.label,
        value: column.label,
        color: column.color,
        order: column.order,
        editable: true,
      }))
    }
    if (fieldKey === 'responsible') {
      return responsibleOptions.value.map((option, index) => ({
        id: `responsible-${normalizeKey(option.value) || index}`,
        label: option.label,
        value: String(option.value),
        color: 'blue',
        order: (index + 1) * ORDER_STEP,
        editable: false,
      }))
    }
    if (fieldKey === 'clientId') {
      return clientOptions.value.map((option, index) => ({
        id: `client-${option.value}`,
        label: option.label,
        value: String(option.value),
        color: 'emerald',
        order: (index + 1) * ORDER_STEP,
        editable: false,
      }))
    }
    if (fieldKey === 'type') {
      return typeOptions.value.map((option, index) => ({
        id: `type-${normalizeKey(option.value) || index}`,
        label: option.label,
        value: String(option.value),
        color: 'violet',
        order: (index + 1) * ORDER_STEP,
        editable: false,
      }))
    }
    if (fieldKey === 'priority') {
      return PRIORITY_OPTIONS.map((option, index) => ({
        id: `priority-${option.value}`,
        label: option.label,
        value: String(option.value),
        color: option.value === 'alta' ? 'rose' : option.value === 'media' ? 'amber' : 'slate',
        order: (index + 1) * ORDER_STEP,
        editable: false,
      }))
    }
    return []
  }

  const boardColumns = computed(() => {
    const fieldKey = boardGroupBy.value
    const hidden = new Set(boardView.value.hiddenColumnIds || [])
    const configured = groupOptionsFor(fieldKey)
    const fromTasks = filteredTasks.value.map((task) => valueForGroup(task, fieldKey))
    const allValues = uniqueValues([...configured.map((group) => group.value), ...fromTasks])
    const configMap = new Map(
      configured.map((group) => [normalizeKey(group.value), group] as const),
    )
    const groups = allValues.length > 0 ? allValues : ['']
    return groups
      .map((value, index) => {
        const config = configMap.get(normalizeKey(value))
        const id = config?.id || `${fieldKey}-${normalizeKey(value) || 'empty'}`
        return {
          id,
          label: config?.label || labelForGroup(fieldKey, value),
          status: config?.label || labelForGroup(fieldKey, value),
          value,
          color:
            config?.color ||
            (COLUMN_COLOR_OPTIONS[index % COLUMN_COLOR_OPTIONS.length]?.value as string) ||
            'indigo',
          order: config?.order || (index + 1) * ORDER_STEP,
          editable: Boolean(config?.editable),
          groupFieldKey: fieldKey,
          tasks: filteredTasks.value
            .filter((t) => normalizeKey(valueForGroup(t, fieldKey)) === normalizeKey(value))
            .sort(taskSort),
        }
      })
      .filter((column) => !hidden.has(column.id))
      .filter((column) => !taskSearchActive.value || column.tasks.length > 0)
      .sort((a, b) => Number(a.order || 0) - Number(b.order || 0))
  })
  const tableRows = computed(() => filteredTasks.value.map((t) => ({ ...t, clientId: t.clientId })))
  const projectCount = computed(() => tasksWorkspace.projects.value.length)

  const tableColumns = computed<OmniTableColumn[]>(() => {
    const columns: OmniTableColumn[] = [
      {
        key: 'title',
        label: 'Titulo',
        type: 'text',
        editable: true,
        minWidth: 220,
        focusOnCreate: true,
      },
      { key: 'description', label: 'Descricao', type: 'text', editable: true, minWidth: 260 },
      {
        key: 'status',
        label: 'Status',
        type: 'select',
        editable: true,
        minWidth: 180,
        options: statusOptions.value,
      },
      {
        key: 'responsible',
        label: 'Responsavel',
        type: 'select',
        editable: true,
        minWidth: 170,
        options: responsibleOptions.value,
      },
      {
        key: 'involved',
        label: 'Envolvidos',
        type: 'text',
        editable: true,
        minWidth: 220,
        formatter: (v) => (Array.isArray(v) ? v.join(', ') : normalizeText(v, 300)),
      },
      {
        key: 'clientId',
        label: 'Cliente',
        type: 'select',
        editable: true,
        minWidth: 170,
        adminOnly: true,
        options: clientOptions.value,
      },
      {
        key: 'type',
        label: 'Tipo',
        type: 'select',
        editable: true,
        minWidth: 150,
        options: typeOptions.value,
        creatable: true,
      },
      {
        key: 'priority',
        label: 'Prioridade',
        type: 'select',
        editable: true,
        minWidth: 130,
        options: PRIORITY_OPTIONS,
      },
      {
        key: 'dueDate',
        label: 'Entrega',
        type: 'text',
        editable: true,
        minWidth: 130,
        formatter: (v) => dateLabel(v),
      },
      {
        key: 'archived',
        label: 'Arquivada',
        type: 'switch',
        editable: true,
        minWidth: 120,
        align: 'center',
        switchOnValue: true,
        switchOffValue: false,
      },
    ]
    const visible = new Set(
      tableView.value.visibleFieldKeys.length > 0
        ? tableView.value.visibleFieldKeys
        : defaultView('table').visibleFieldKeys,
    )
    return [
      ...columns.filter((column) => visible.has(column.key)),
      {
        key: 'actions',
        label: 'Acoes',
        minWidth: 120,
        align: 'right',
        actions: [
          {
            id: 'edit',
            icon: 'i-lucide-pencil',
            label: 'Editar',
            color: 'neutral',
            variant: 'ghost',
          },
          {
            id: 'archive',
            icon: 'i-lucide-archive',
            label: 'Arquivar',
            color: 'warning',
            variant: 'ghost',
          },
          {
            id: 'delete',
            icon: 'i-lucide-trash-2',
            label: 'Excluir',
            color: 'error',
            variant: 'ghost',
          },
        ],
      },
    ]
  })

  function hydrateProjectDraft(project: TaskProjectItem | null) {
    if (!project) {
      projectSettingsDraft.name = ''
      projectSettingsDraft.description = ''
      projectSettingsDraft.icon = ''
      projectSettingsDraft.statuses = []
      projectSettingsDraft.columns = []
      projectSettingsDraft.responsibles = []
      projectSettingsDraft.types = []
      projectSettingsDraft.boardGroupBy = 'status'
      projectSettingsDraft.boardVisibleFieldKeys = []
      projectSettingsDraft.tableVisibleFieldKeys = []
      projectSettingsDraft.modalVisibleFieldKeys = []
      projectSettingsDraft.showAggregation = true
      projectSettingsDraft.defaults = {
        responsibleFromCreator: true,
        clientFromSession: true,
        showCreatedAt: false,
      }
      projectSettingsDraft.clientScopeMode = 'active'
      projectSettingsDraft.clientScopeIds = []
      projectSettingsDraft.taskSourceMode = 'own'
      projectSettingsDraft.taskSourceBoardIds = []
      return
    }
    const board = projectView(project, 'board')
    const table = projectView(project, 'table')
    projectSettingsDraft.name = project.name
    projectSettingsDraft.description = project.description
    projectSettingsDraft.icon = project.icon
    projectSettingsDraft.statuses = [...project.statuses]
    projectSettingsDraft.columns = [...boardSchemaColumns.value]
    projectSettingsDraft.responsibles = [...project.responsibles]
    projectSettingsDraft.types = [...project.types]
    projectSettingsDraft.boardGroupBy = board.groupByFieldKey || 'status'
    projectSettingsDraft.boardVisibleFieldKeys = [
      ...(board.visibleFieldKeys.length > 0
        ? board.visibleFieldKeys
        : defaultView('board').visibleFieldKeys),
    ]
    projectSettingsDraft.tableVisibleFieldKeys = [
      ...(table.visibleFieldKeys.length > 0
        ? table.visibleFieldKeys
        : defaultView('table').visibleFieldKeys),
    ]
    projectSettingsDraft.modalVisibleFieldKeys = [
      ...((board.modalVisibleFieldKeys || []).length > 0
        ? board.modalVisibleFieldKeys
        : defaultView('board').modalVisibleFieldKeys),
    ]
    projectSettingsDraft.showAggregation = board.showAggregation !== false
    projectSettingsDraft.filters = { ...project.filters }
    projectSettingsDraft.cardFields = { ...project.cardFields }
    projectSettingsDraft.defaults = { ...project.defaults }
    projectSettingsDraft.clientScopeMode = project.clientScopeMode
    projectSettingsDraft.clientScopeIds = [...project.clientScopeIds]
    projectSettingsDraft.taskSourceMode = project.taskSourceMode
    projectSettingsDraft.taskSourceBoardIds = [...project.taskSourceBoardIds]
  }

  function clearTaskVideoDrafts() {
    if (import.meta.client) {
      taskVideoDrafts.value.forEach((file) => {
        if (file.url && file.url.startsWith('blob:')) URL.revokeObjectURL(file.url)
      })
    }
    taskVideoDrafts.value = []
  }

  function syncTaskVideoDrafts(videos: unknown) {
    clearTaskVideoDrafts()
    taskVideoDrafts.value = normalizeTaskVideoItems(videos).map((video) => ({
      ...video,
      sizeLabel: formatFileSize(video.size),
      persisted: true,
    }))
    taskVideoError.value = ''
  }

  function currentTaskVideoItems() {
    return normalizeTaskVideoItems(taskVideoDrafts.value)
  }

  function activeTaskAccountId() {
    return normalizeText(
      accountStore.activeAccountId || auth.activeTenantId || auth.tenantContext?.[0]?.id,
      80,
    )
  }

  async function ensureTaskVideoTarget() {
    const currentTaskId = normalizeText(taskDraft.id, 80)
    if (currentTaskId) return currentTaskId
    if (!normalizeText(taskDraft.title, 220)) {
      taskVideoError.value = 'Adicione um título na task antes de enviar mídias.'
      return ''
    }
    await saveTask()
    return normalizeText(taskDraft.id, 80)
  }

  function normalizedTaskMediaOrder(
    nextVideos: TaskVideoItem[],
    requestedOrder?: readonly string[],
  ): string[] {
    const currentTask = tasksWorkspace.tasks.value.find((task) => task.id === taskDraft.id)
    const available = [
      ...nextVideos.map((item) => ({ id: item.id })),
      ...(currentTask?.calendarMedia || []).map((item) => ({ id: `calendar:${item.id}` })),
    ]
    return orderMediaItemsByIds(available, requestedOrder || currentTask?.mediaOrder || []).map(
      (item) => item.id,
    )
  }

  async function persistTaskVideos(nextVideos: TaskVideoItem[]) {
    const taskId = normalizeText(taskDraft.id, 80)
    if (!taskId) return null
    return tasksWorkspace.updateTask(taskId, {
      videos: nextVideos,
      mediaOrder: normalizedTaskMediaOrder(nextVideos),
    })
  }

  // Re-bind do helper puro (impl. canonica em `utils/task-video.ts`).
  function formatFileSize(size: number) {
    return sharedFormatFileSize(size)
  }

  function taskMediaKind(file: File): 'image' | 'video' | '' {
    if (file.type.startsWith('image/') || /\.(jpe?g|png|webp|gif|avif)$/i.test(file.name)) {
      return 'image'
    }
    if (file.type.startsWith('video/') || /\.(mp4|mov|webm|ogg|ogv|avi|m4v)$/i.test(file.name)) {
      return 'video'
    }
    return ''
  }

  async function prepareTaskVideoFiles(files: FileList | File[] | null | undefined) {
    if (!files) return
    const nextFiles = Array.from(files).filter((file) => taskMediaKind(file) !== '')
    if (nextFiles.length === 0) {
      taskVideoError.value = 'Selecione uma imagem ou um vídeo válido.'
      return
    }

    const accountId = activeTaskAccountId()
    if (!accountId) return

    try {
      const limitResponse = (await taskVideoRequest('/v1/tasks/media-limits', {
        headers: { 'X-Account-Id': accountId },
        skipLoadingIndicator: true,
      })) as { imageMaxBytes?: number; videoMaxBytes?: number }
      const imageLimit = Number(limitResponse?.imageMaxBytes || 0)
      const videoLimit = Number(limitResponse?.videoMaxBytes || 0)
      if (Number.isFinite(imageLimit) && imageLimit > 0) {
        taskImageMaxBytes.value = imageLimit
      }
      if (Number.isFinite(videoLimit) && videoLimit > 0) {
        taskVideoMaxBytes.value = videoLimit
      }
    } catch (error) {
      taskVideoError.value = getApiErrorMessage(
        error,
        'Não foi possível consultar os limites de mídia.',
      )
      return
    }

    const oversized = nextFiles.find((file) => {
      const limit =
        taskMediaKind(file) === 'image' ? taskImageMaxBytes.value : taskVideoMaxBytes.value
      return file.size > limit
    })
    if (oversized) {
      const limit =
        taskMediaKind(oversized) === 'image' ? taskImageMaxBytes.value : taskVideoMaxBytes.value
      taskVideoError.value = `${oversized.name} tem ${formatFileSize(oversized.size)} e supera o limite ativo de ${formatFileSize(limit)}.`
      return
    }

    if (taskVideoChecklistItems.value.length > 0) {
      taskVideoPendingFiles.value = nextFiles
      taskVideoItemDialogOpen.value = true
      return
    }

    await uploadTaskVideoFiles(nextFiles, '')
  }

  function cancelTaskVideoUpload(): void {
    taskVideoItemDialogOpen.value = false
    taskVideoPendingFiles.value = []
  }

  function confirmTaskVideoUpload(checklistItemId: string): void {
    const files = [...taskVideoPendingFiles.value]
    taskVideoItemDialogOpen.value = false
    taskVideoPendingFiles.value = []
    void uploadTaskVideoFiles(files, normalizeText(checklistItemId, 120))
  }

  function updateTaskVideoUpload(
    key: string,
    update: Partial<Pick<TaskVideoUploadProgress, 'percent' | 'phase'>>,
  ): void {
    taskVideoUploads.value = taskVideoUploads.value.map((item) =>
      item.key === key ? { ...item, ...update } : item,
    )
  }

  async function uploadTaskVideoFiles(nextFiles: File[], checklistItemId: string) {
    const accountId = activeTaskAccountId()
    if (!accountId || nextFiles.length === 0) return

    const taskId = await ensureTaskVideoTarget()
    if (!taskId) return

    const jobs = nextFiles.map((file) => {
      const key = crypto.randomUUID()
      return {
        key,
        file,
        progress: {
          key,
          name: file.name,
          type: taskMediaKind(file) || 'video',
          percent: 0,
          phase: 'uploading' as const,
          previewUrl: URL.createObjectURL(file),
        },
      }
    })
    taskVideoUploads.value = [...taskVideoUploads.value, ...jobs.map((job) => job.progress)]
    taskVideoSaving.value = true
    taskVideoError.value = ''
    try {
      let nextVideos = currentTaskVideoItems()
      for (const job of jobs) {
        const response = await uploadTaskVideoFile({
          endpoint: `${getApiBase(runtimeConfig).replace(/\/$/, '')}/v1/tasks/${encodeURIComponent(taskId)}/media`,
          token: auth.accessToken || '',
          accountId,
          file: job.file,
          checklistItemId,
          onProgress: (percent) => updateTaskVideoUpload(job.key, { percent }),
          onPhase: (phase) => updateTaskVideoUpload(job.key, { phase }),
        })
        updateTaskVideoUpload(job.key, { percent: 100, phase: 'linking' })
        const uploadedVideo = normalizeTaskVideoItem(response)
        if (!uploadedVideo) {
          throw new Error('O upload retornou metadados de mídia inválidos.')
        }
        nextVideos = [...nextVideos.filter((item) => item.id !== uploadedVideo.id), uploadedVideo]
      }
      const updatedTask = await persistTaskVideos(nextVideos)
      syncTaskVideoDrafts(
        (updatedTask as (TaskItem & { videos?: TaskVideoItem[] }) | null)?.videos || nextVideos,
      )
    } catch (error) {
      taskVideoError.value =
        error instanceof Error
          ? error.message
          : getApiErrorMessage(error, 'Não foi possível enviar a mídia.')
    } finally {
      for (const job of jobs) URL.revokeObjectURL(job.progress.previewUrl)
      const completedKeys = new Set<string>(jobs.map((job) => job.key))
      taskVideoUploads.value = taskVideoUploads.value.filter((item) => !completedKeys.has(item.key))
      taskVideoSaving.value = false
    }
  }

  function onTaskVideoFiles(files: File[]) {
    void prepareTaskVideoFiles(files)
  }

  async function updateTaskVideoChecklistItem(fileId: string, checklistItemId: string) {
    const previousDrafts = [...taskVideoDrafts.value]
    const nextDrafts = previousDrafts.map((item) =>
      item.id === fileId
        ? { ...item, checklistItemId: normalizeText(checklistItemId, 120) || undefined }
        : item,
    )
    taskVideoDrafts.value = nextDrafts
    taskVideoSaving.value = true
    taskVideoError.value = ''
    try {
      const updatedTask = await persistTaskVideos(normalizeTaskVideoItems(nextDrafts))
      syncTaskVideoDrafts(
        (updatedTask as (TaskItem & { videos?: TaskVideoItem[] }) | null)?.videos || nextDrafts,
      )
    } catch (error) {
      taskVideoDrafts.value = previousDrafts
      taskVideoError.value = getApiErrorMessage(error, 'Não foi possível vincular a mídia ao item.')
    } finally {
      taskVideoSaving.value = false
    }
  }

  async function removeTaskVideoDraft(fileId: string) {
    const previousDrafts = [...taskVideoDrafts.value]
    const nextDrafts = previousDrafts.filter((item) => item.id !== fileId)
    taskVideoDrafts.value = nextDrafts
    const taskId = normalizeText(taskDraft.id, 80)
    if (!taskId) return

    taskVideoSaving.value = true
    taskVideoError.value = ''
    try {
      const updatedTask = await persistTaskVideos(normalizeTaskVideoItems(nextDrafts))
      syncTaskVideoDrafts(
        (updatedTask as (TaskItem & { videos?: TaskVideoItem[] }) | null)?.videos || nextDrafts,
      )
    } catch (error) {
      taskVideoDrafts.value = previousDrafts
      taskVideoError.value = getApiErrorMessage(error, 'Não foi possível remover a mídia.')
    } finally {
      taskVideoSaving.value = false
    }
  }

  async function reorderTaskVideoDrafts(payload: {
    from: number
    to: number
    orderedIds?: string[]
  }) {
    if (taskVideoSaving.value) return
    const taskId = normalizeText(taskDraft.id, 80)
    if (!taskId) return
    if (payload.orderedIds) {
      taskVideoSaving.value = true
      taskVideoError.value = ''
      try {
        await tasksWorkspace.updateTask(taskId, {
          mediaOrder: normalizedTaskMediaOrder(currentTaskVideoItems(), payload.orderedIds),
        })
      } catch (error) {
        taskVideoError.value = getApiErrorMessage(error, 'Não foi possível reordenar as mídias.')
      } finally {
        taskVideoSaving.value = false
      }
      return
    }
    const previousDrafts = [...taskVideoDrafts.value]
    const nextDrafts = reorderMediaItems(previousDrafts, payload.from, payload.to)
    taskVideoDrafts.value = nextDrafts

    taskVideoSaving.value = true
    taskVideoError.value = ''
    try {
      const updatedTask = await persistTaskVideos(normalizeTaskVideoItems(nextDrafts))
      syncTaskVideoDrafts(
        (updatedTask as (TaskItem & { videos?: TaskVideoItem[] }) | null)?.videos || nextDrafts,
      )
    } catch (error) {
      taskVideoDrafts.value = previousDrafts
      taskVideoError.value = getApiErrorMessage(error, 'Não foi possível reordenar as mídias.')
    } finally {
      taskVideoSaving.value = false
    }
  }

  function taskSignatureFromTask(
    task: TaskItem | null | undefined,
    options: { includeChecklist?: boolean } = {},
  ) {
    if (!task) return ''
    const prioritySet = Boolean((task as TaskItem & { prioritySet?: boolean }).prioritySet)
    const signature = {
      id: normalizeText(task.id, 80),
      title: normalizeText(task.title, 220),
      description: normalizeText(task.description, 5000),
      contentHtml: sanitizeTaskContentHtml(task.contentHtml),
      status: normalizeText(task.status, 120),
      responsible: normalizeText(task.responsible, 120),
      involved: [...(task.involved || [])]
        .map((person) => normalizeText(person, 120))
        .filter(Boolean),
      clientId: normalizeText(task.clientId, 80),
      clientName: normalizeText(task.clientName, 140),
      type: normalizeText(task.type, 120),
      priority: prioritySet ? normalizeText(task.priority, 30) : '',
      prioritySet,
      dueDate: normalizeText(task.dueDate, 30),
      dueEndDate: normalizeText(task.dueEndDate, 30),
      archived: Boolean(task.archived),
      createdBy: normalizeText(task.createdBy, 120),
    }
    return JSON.stringify(
      options.includeChecklist === false
        ? signature
        : { ...signature, checklist: normalizeTaskChecklist(task.checklist) },
    )
  }

  function taskDraftSignature(options: { includeChecklist?: boolean } = {}) {
    // Cast para o tipo estendido: prioritySet e' um campo extra (nao esta em TaskItem) que
    // taskSignatureFromTask consome via cast interno. Aqui tornamos o contrato explicito.
    const draftTask = {
      id: taskDraft.id,
      projectId: activeProject.value?.id || '',
      title: taskDraft.title,
      description: taskDraft.description,
      contentHtml: taskDraft.contentHtml,
      status: taskDraft.status,
      responsible: taskDraft.responsible,
      involved: taskDraft.involved,
      clientId: taskDraft.clientId,
      clientName: taskDraft.clientName,
      type: taskDraft.type,
      priority: taskDraft.priority || undefined,
      prioritySet: Boolean(taskDraft.priority),
      dueDate: taskDraft.dueDate,
      dueEndDate: taskDraft.dueEndDate,
      archived: taskDraft.archived,
      order: 0,
      createdBy: taskDraft.createdBy,
      createdAt: taskDraft.createdAt,
      updatedAt: '',
    } as TaskItem & { prioritySet?: boolean }
    return taskSignatureFromTask(
      options.includeChecklist === false
        ? draftTask
        : { ...draftTask, checklist: taskDraft.checklist },
      options,
    )
  }

  function syncTaskDraftFromTask(
    task: TaskItem,
    options: { markSaved?: boolean; clearVideos?: boolean } = {},
  ) {
    taskDraftHydrating.value = true
    taskDraft.id = task.id
    taskDraft.title = task.title
    taskDraft.description = task.description
    taskDraft.contentHtml = sanitizeTaskContentHtml(task.contentHtml)
    taskDraft.status = task.status
    taskDraft.responsible = task.responsible
    taskDraft.involved = sanitizeInvolved(task.involved, task.responsible)
    taskDraft.checklist = normalizeTaskChecklist(task.checklist)
    taskDraft.clientId = task.clientId
    taskDraft.clientName = task.clientName
    taskDraft.type = task.type
    taskDraft.priority = (task as TaskItem & { prioritySet?: boolean }).prioritySet
      ? task.priority
      : ('' as TaskPriority)
    taskDraft.dueDate = task.dueDate
    taskDraft.dueEndDate = task.dueEndDate
    taskDraft.archived = task.archived
    taskDraft.createdBy = task.createdBy
    taskDraft.createdAt = task.createdAt
    if (options.clearVideos) clearTaskVideoDrafts()
    syncTaskVideoDrafts((task as TaskItem & { videos?: TaskVideoItem[] }).videos || [])
    if (options.markSaved !== false) {
      lastSavedTaskDraftSignature.value = taskDraftSignature()
      lastSavedTaskVideoSignature.value = taskVideoSignature(taskVideoDrafts.value)
    }
    nextTick(() => {
      taskDraftHydrating.value = false
    })
  }

  // mergeExternalTaskChanges (WAVE 6 — fix espelho modal<->card): quando o draft esta SUJO (o
  // usuario editou algo e o autosave ainda nao rodou), em vez de bloquear TODO o sync do store,
  // adota as mudancas EXTERNAS (ex.: o sync do calendario setou o cliente, ou outro usuario
  // editou) SO nos campos que o usuario NAO tocou — preservando os que ele esta editando. Assim
  // o modal reflete o card na hora, sem perder o rascunho. Os campos adotados vem do servidor,
  // entao o autosave que ja ia rodar so os re-grava idempotente.
  function mergeExternalTaskChanges(task: TaskItem): void {
    let saved: Record<string, unknown>
    try {
      saved = JSON.parse(lastSavedTaskDraftSignature.value || '{}') as Record<string, unknown>
    } catch {
      return
    }
    const draftRecord = taskDraft as unknown as Record<string, unknown>
    const taskRecord = task as unknown as Record<string, unknown>
    // TODOS os campos comuns tem que espelhar (nao so titulo/cliente): status, prioridade,
    // responsavel, tipo, prazo tambem. Campos escalares aqui; `involved` (array) logo abaixo.
    const fields = [
      'title',
      'status',
      'responsible',
      'clientId',
      'clientName',
      'type',
      'priority',
      'dueDate',
      'dueEndDate',
    ] as const
    for (const field of fields) {
      const current = String(draftRecord[field] ?? '')
      const savedValue = String(saved[field] ?? '')
      const incoming = taskRecord[field]
      // So adota quando o usuario NAO tocou o campo (draft == ultimo salvo) e o servidor mudou.
      if (current === savedValue && String(incoming ?? '') !== current) {
        draftRecord[field] = incoming
      }
    }
    // Envolvidos (array): adota se o usuario nao mexeu na lista.
    const draftInvolved = JSON.stringify(taskDraft.involved || [])
    const savedInvolved = JSON.stringify(Array.isArray(saved.involved) ? saved.involved : [])
    const incomingInvolved = JSON.stringify(task.involved || [])
    if (draftInvolved === savedInvolved && incomingInvolved !== draftInvolved) {
      taskDraft.involved = [...(task.involved || [])]
    }
    const draftChecklist = JSON.stringify(normalizeTaskChecklist(taskDraft.checklist))
    const savedChecklist = JSON.stringify(normalizeTaskChecklist(saved.checklist))
    const incomingChecklist = JSON.stringify(normalizeTaskChecklist(task.checklist))
    if (draftChecklist === savedChecklist && incomingChecklist !== draftChecklist) {
      taskDraft.checklist = normalizeTaskChecklist(task.checklist)
    }
  }

  function resetTaskDraft() {
    taskDraftHydrating.value = true
    const project = activeProject.value
    const responsible = project?.defaults.responsibleFromCreator ? currentUserName.value : ''
    const clientId =
      viewerUserType.value === 'client'
        ? tasksClient.clientId
        : project?.defaults.clientFromSession
          ? tasksClient.clientId
          : normalizeText(filters.clientId, 80) || tasksClient.clientId
    taskDraft.id = ''
    taskDraft.title = ''
    taskDraft.description = ''
    taskDraft.contentHtml = ''
    taskDraft.status = statuses.value[0] || ''
    taskDraft.responsible = responsible
    taskDraft.involved = []
    taskDraft.checklist = []
    taskDraft.clientId = clientId
    taskDraft.clientName = clientLabel(taskDraft.clientId)
    taskDraft.type = ''
    taskDraft.priority = '' as TaskPriority
    taskDraft.dueDate = ''
    taskDraft.dueEndDate = ''
    taskDraft.archived = false
    taskDraft.createdBy = currentUserName.value
    taskDraft.createdAt = ''
    clearTaskVideoDrafts()
    lastSavedTaskDraftSignature.value = taskDraftSignature()
    lastSavedTaskVideoSignature.value = taskVideoSignature(taskVideoDrafts.value)
    nextTick(() => {
      taskDraftHydrating.value = false
    })
  }

  function openTaskEditor(task?: TaskItem | null) {
    if (!task) {
      resetTaskDraft()
      taskEditorOpen.value = true
      return
    }
    syncTaskDraftFromTask(task, { clearVideos: true })
    taskEditorOpen.value = true
  }

  // Usados pelo roadmap (RoadmapModulesBoard): abrir uma task a partir de outro modulo
  // precisa do workspace de tasks carregado antes.
  async function ensureTasksWorkspaceReady() {
    if (tasksWorkspace.initialized.value) return true
    if (!tasksWorkspace.initializing.value) {
      await tasksWorkspace.initialize()
      return tasksWorkspace.initialized.value
    }
    for (let attempt = 0; attempt < 60 && tasksWorkspace.initializing.value; attempt += 1) {
      await new Promise((resolve) => setTimeout(resolve, 100))
    }
    return tasksWorkspace.initialized.value
  }

  async function openTaskEditorById(taskId: string) {
    const id = normalizeText(taskId, 80)
    if (!id) return false
    await ensureTasksWorkspaceReady()
    let task = tasksWorkspace.tasks.value.find((item) => item.id === id)
    if (!task) {
      await tasksWorkspace.refresh().catch(() => undefined)
      task = tasksWorkspace.tasks.value.find((item) => item.id === id)
    }
    if (!task) return false
    if (task.projectId && tasksWorkspace.activeProjectId.value !== task.projectId) {
      tasksWorkspace.setActiveProject(task.projectId)
      hydrateProjectDraft(activeProject.value)
    }
    openTaskEditor(task)
    return true
  }

  // O rascunho de task nao carrega mais o vinculo com modulo do roadmap (removido em
  // 5894ef1); aqui so abre uma task nova. O vinculo continua suportado no Go.
  function openTaskEditorForRoadmapModule(_moduleId: string, title = '') {
    resetTaskDraft()
    const seedTitle = clampText(title, 220)
    if (seedTitle) taskDraft.title = seedTitle
    taskEditorOpen.value = true
  }

  function clearTaskDraftAutosaveTimer() {
    if (!taskDraftAutosaveTimer.value) return
    clearTimeout(taskDraftAutosaveTimer.value)
    taskDraftAutosaveTimer.value = null
  }

  function clearTaskCardTitleAutosaveTimer(taskId?: string) {
    if (taskId) {
      const key = normalizeText(taskId, 80)
      const timer = taskCardTitleAutosaveTimers.get(key)
      if (timer) clearTimeout(timer)
      taskCardTitleAutosaveTimers.delete(key)
      return
    }
    for (const timer of taskCardTitleAutosaveTimers.values()) clearTimeout(timer)
    taskCardTitleAutosaveTimers.clear()
  }

  function clearTaskCardTitleDraft(taskId: string) {
    const key = normalizeText(taskId, 80)
    if (!key || !Object.prototype.hasOwnProperty.call(taskCardTitleDrafts, key)) return
    delete taskCardTitleDrafts[key]
  }

  function localTaskCardTitleDraftValue(taskId: string) {
    const key = normalizeText(taskId, 80)
    if (!key || !Object.prototype.hasOwnProperty.call(taskCardTitleDrafts, key)) return null
    return clampText(taskCardTitleDrafts[key], 220) || null
  }

  function flushTaskCardTitleAutosave(taskId: string) {
    const key = normalizeText(taskId, 80)
    if (!key) return
    clearTaskCardTitleAutosaveTimer(key)
    const nextTitle = localTaskCardTitleDraftValue(key)
    clearTaskCardTitleDraft(key)
    if (!nextTitle) return
    const task = tasksWorkspace.tasks.value.find((item) => item.id === key)
    if (!task || nextTitle === task.title) return
    updateTaskInline(task, { title: nextTitle })
  }

  function flushPendingTaskCardTitleAutosaves() {
    for (const taskId of [...taskCardTitleAutosaveTimers.keys()]) flushTaskCardTitleAutosave(taskId)
  }

  function scheduleTaskCardTitleAutosave(taskId: string) {
    const key = normalizeText(taskId, 80)
    if (!key) return
    clearTaskCardTitleAutosaveTimer(key)
    taskCardTitleAutosaveTimers.set(
      key,
      setTimeout(() => {
        flushTaskCardTitleAutosave(key)
      }, TASK_AUTOSAVE_DELAY_MS),
    )
  }

  function buildTaskDraftPayload(project: TaskProjectItem) {
    const title = normalizeText(taskDraft.title, 220)
    if (!title) return null
    const clientId =
      viewerUserType.value === 'client'
        ? tasksClient.clientId
        : normalizeText(taskDraft.clientId, 80) || tasksClient.clientId
    return {
      title,
      description: normalizeText(taskDraft.description, 5000),
      contentHtml: sanitizeTaskContentHtml(taskDraft.contentHtml),
      status: normalizeText(taskDraft.status, 120) || project.statuses[0] || 'Raw',
      responsible: normalizeText(taskDraft.responsible, 120),
      involved: sanitizeInvolved(taskDraft.involved, taskDraft.responsible),
      checklist: normalizeTaskChecklist(taskDraft.checklist),
      clientId,
      clientName: clientLabel(clientId),
      type: normalizeText(taskDraft.type, 120),
      priority: taskDraft.priority,
      dueDate: normalizeText(taskDraft.dueDate, 30),
      dueEndDate: normalizeText(taskDraft.dueEndDate, 30),
      archived: Boolean(taskDraft.archived),
      createdBy: normalizeText(taskDraft.createdBy, 120) || currentUserName.value,
    }
  }

  function applyTaskDraftToLocalTask() {
    const taskId = normalizeText(taskDraft.id, 80)
    if (!taskId) return
    const task = tasksWorkspace.tasks.value.find((item) => item.id === taskId)
    if (!task) return
    const clientId =
      viewerUserType.value === 'client'
        ? tasksClient.clientId
        : normalizeText(taskDraft.clientId, 80) || task.clientId || tasksClient.clientId
    task.title = normalizeText(taskDraft.title, 220)
    task.description = normalizeText(taskDraft.description, 5000)
    task.contentHtml = taskDraft.contentHtml
    task.status = normalizeText(taskDraft.status, 120) || task.status
    task.responsible = normalizeText(taskDraft.responsible, 120)
    task.involved = sanitizeInvolved(taskDraft.involved, taskDraft.responsible)
    task.checklist = normalizeTaskChecklist(taskDraft.checklist)
    task.clientId = clientId
    task.clientName = clientLabel(clientId)
    task.type = normalizeText(taskDraft.type, 120)
    task.priority = taskDraft.priority ? taskDraft.priority : 'media'
    ;(task as TaskItem & { prioritySet?: boolean }).prioritySet = Boolean(taskDraft.priority)
    task.dueDate = normalizeText(taskDraft.dueDate, 30)
    task.dueEndDate = normalizeText(taskDraft.dueEndDate, 30)
    task.archived = Boolean(taskDraft.archived)
    task.createdBy = normalizeText(taskDraft.createdBy, 120) || task.createdBy
    task.updatedAt = new Date().toISOString()
  }

  function scheduleTaskDraftAutosave() {
    if (!taskEditorOpen.value || taskDraftHydrating.value) return
    if (taskDraftSignature() === lastSavedTaskDraftSignature.value) return
    clearTaskDraftAutosaveTimer()
    taskDraftAutosaveTimer.value = setTimeout(() => {
      void flushTaskDraftAutosave()
    }, TASK_AUTOSAVE_DELAY_MS)
  }

  async function flushTaskDraftAutosave() {
    clearTaskDraftAutosaveTimer()
    if (!taskEditorOpen.value || taskDraftHydrating.value) return
    if (taskDraftSignature() === lastSavedTaskDraftSignature.value) return
    await saveTask()
  }

  async function closeTaskEditor() {
    await flushTaskDraftAutosave()
    releaseTaskEditorPresence()
    taskEditorOpen.value = false
    resetTaskDraft()
  }

  async function upsertProjectListsFromTask() {
    const project = activeProject.value
    if (!project) return
    const type = normalizeText(taskDraft.type, 120)
    const nextTypes = [...project.types]
    let changed = false
    if (type && !nextTypes.some((v) => normalizeKey(v) === normalizeKey(type))) {
      nextTypes.push(type)
      changed = true
    }
    if (!changed) return
    await tasksWorkspace.saveProjectSettings(project.id, { types: nextTypes })
  }

  async function saveTask() {
    const project = activeProject.value
    if (!project || taskDraftHydrating.value) return
    const payload = buildTaskDraftPayload(project)
    if (!payload) return
    const savingSignature = taskDraftSignature()
    if (savingSignature === lastSavedTaskDraftSignature.value) return
    if (taskSaving.value) {
      taskDraftSaveQueued.value = true
      return
    }
    clearTaskDraftAutosaveTimer()
    taskSaving.value = true
    try {
      let savedTaskId = normalizeText(taskDraft.id, 80)
      if (!taskDraft.id) {
        const created = await tasksWorkspace.createTask({ projectId: project.id, ...payload })
        if (!created) return
        if (!taskDraft.id) taskDraft.id = created.id
        savedTaskId = created.id
      } else {
        const updatingTaskId = taskDraft.id
        locallySavingTaskIds.add(updatingTaskId)
        try {
          const updated = await tasksWorkspace.updateTask(updatingTaskId, payload)
          if (!updated) return
          savedTaskId = updated.id
        } finally {
          locallySavingTaskIds.delete(updatingTaskId)
          const deferredEvent = deferredLocalTaskEvents.get(updatingTaskId)
          deferredLocalTaskEvents.delete(updatingTaskId)
          if (deferredEvent) scheduleTasksRealtimeRefresh(deferredEvent)
        }
      }
      await upsertProjectListsFromTask()
      if (savedTaskId) taskDraft.id = savedTaskId
      if (taskDraftSignature() === savingSignature) {
        lastSavedTaskDraftSignature.value = taskDraftSignature()
      }
    } catch (error) {
      console.error('Nao foi possivel salvar a task automaticamente.', error)
    } finally {
      taskSaving.value = false
      if (taskDraftSaveQueued.value || taskDraftSignature() !== lastSavedTaskDraftSignature.value) {
        taskDraftSaveQueued.value = false
        applyTaskDraftToLocalTask()
        scheduleTaskDraftAutosave()
      }
    }
  }

  async function onCreateProject(option: OmniSelectOption) {
    const name = normalizeText(option.label || option.value, 140)
    if (!name) return null
    const created = await tasksWorkspace.createProject(name)
    if (created) hydrateProjectDraft(created)
    Object.assign(filters, DEFAULT_FILTERS)
    return created
  }

  function columnsFromStatusDraft() {
    const currentColumns = new Map(
      projectSettingsDraft.columns.map((column) => [normalizeKey(column.label), column] as const),
    )
    return uniqueValues(projectSettingsDraft.statuses).map((label, index) => {
      const existing = currentColumns.get(normalizeKey(label))
      return existing
        ? { ...existing, label, order: (index + 1) * ORDER_STEP }
        : {
            id: `column-${normalizeKey(label) || index}`,
            label,
            color:
              (COLUMN_COLOR_OPTIONS[index % COLUMN_COLOR_OPTIONS.length]?.value as string) ||
              'indigo',
            order: (index + 1) * ORDER_STEP,
          }
    })
  }

  async function saveProjectSettings() {
    const project = activeProject.value
    if (!project || clientScopeSelectionInvalid.value || taskSourceSelectionInvalid.value) return
    settingsSaving.value = true
    const currentBoardView = projectView(project, 'board')
    const currentTableView = projectView(project, 'table')
    const views = [
      {
        ...currentBoardView,
        groupByFieldKey: normalizeText(projectSettingsDraft.boardGroupBy, 80) || 'status',
        visibleFieldKeys: [...projectSettingsDraft.boardVisibleFieldKeys],
        modalVisibleFieldKeys: [...projectSettingsDraft.modalVisibleFieldKeys],
        showAggregation: Boolean(projectSettingsDraft.showAggregation),
      },
      {
        ...currentTableView,
        visibleFieldKeys: [
          'title',
          ...projectSettingsDraft.tableVisibleFieldKeys.filter((key) => key !== 'title'),
        ],
      },
    ]
    lastSavedTaskVideoSignature.value = taskVideoSignature(taskVideoDrafts.value)
    try {
      const updated = await tasksWorkspace.saveProjectSettings(project.id, {
        name: normalizeText(projectSettingsDraft.name, 140) || project.name,
        description: normalizeText(projectSettingsDraft.description, 300),
        icon: normalizeText(projectSettingsDraft.icon, 40) || project.icon,
        columns: columnsFromStatusDraft(),
        responsibles: [...projectSettingsDraft.responsibles],
        types: [...projectSettingsDraft.types],
        views,
        filters: { ...projectSettingsDraft.filters },
        cardFields: { ...projectSettingsDraft.cardFields },
        defaults: { ...projectSettingsDraft.defaults },
        clientScopeMode: projectSettingsDraft.clientScopeMode,
        clientScopeIds: [...projectSettingsDraft.clientScopeIds],
        taskSourceMode: projectSettingsDraft.taskSourceMode,
        taskSourceBoardIds: [...projectSettingsDraft.taskSourceBoardIds],
      })
      if (updated) {
        hydrateProjectDraft(updated)
        if (!updated.filters.search) filters.search = ''
        if (!updated.filters.responsible) filters.responsible = ''
        if (!updated.filters.type) filters.type = ''
        if (!updated.filters.client) filters.clientId = ''
        if (
          filters.clientId &&
          !clientOptions.value.some((client) => client.value === filters.clientId)
        ) {
          filters.clientId = ''
        }
      }
      projectSettingsOpen.value = false
    } finally {
      settingsSaving.value = false
    }
  }

  async function deleteProject() {
    const project = activeProject.value
    if (!project || tasksWorkspace.projects.value.length <= 1) return
    if (import.meta.client && !window.confirm(`Excluir o projeto "${project.name}"?`)) return
    if (await tasksWorkspace.deleteProject(project.id)) {
      projectSettingsOpen.value = false
      tableSelectedRows.value = []
      closeTaskEditor()
    }
  }

  function prepareColumnDraft(column: TaskBoardColumn) {
    columnDraft.id = column.id
    columnDraft.label = column.label
    columnDraft.color = column.color || 'indigo'
  }

  function openColumnSettings(column: TaskBoardColumn) {
    prepareColumnDraft(column)
    columnSettingsOpen.value = true
  }

  function closeColumnSettings() {
    columnSettingsOpen.value = false
    columnDraft.id = ''
    columnDraft.label = ''
    columnDraft.color = 'indigo'
  }

  async function saveColumnSettings() {
    const project = activeProject.value
    if (!project || !columnDraft.id) return
    await tasksWorkspace.updateColumn(project.id, columnDraft.id, {
      label: normalizeText(columnDraft.label, 120),
      color: normalizeText(columnDraft.color, 40),
    })
    hydrateProjectDraft(activeProject.value)
    closeColumnSettings()
  }

  async function deleteColumn() {
    const project = activeProject.value
    if (!project || !columnDraft.id || boardSchemaColumns.value.length <= 1) return
    if (
      import.meta.client &&
      !window.confirm(
        `Excluir a coluna "${columnDraft.label}"? Os itens vao para a primeira coluna disponivel.`,
      )
    )
      return
    await tasksWorkspace.deleteColumn(project.id, columnDraft.id)
    hydrateProjectDraft(activeProject.value)
    closeColumnSettings()
  }

  async function createColumn() {
    const project = activeProject.value
    if (!project || boardGroupBy.value !== 'status') return
    const created = await tasksWorkspace.createColumn(
      project.id,
      `Nova coluna ${boardSchemaColumns.value.length + 1}`,
    )
    if (created) hydrateProjectDraft(activeProject.value)
  }

  function focusDraftCard(columnId: string) {
    if (!import.meta.client) return
    nextTick(() => {
      const input = document.querySelector(
        `[data-draft-card="${columnId}"] input, input[data-draft-card="${columnId}"]`,
      ) as HTMLInputElement | null
      input?.focus()
      input?.select()
    })
  }

  function focusBoardTitle(taskId: string) {
    if (!import.meta.client) return
    nextTick(() => {
      const input = document.querySelector(
        `[data-task-title-input="${taskId}"] input, input[data-task-title-input="${taskId}"]`,
      ) as HTMLInputElement | null
      input?.focus()
      input?.select()
    })
  }

  function defaultsForColumn(column: {
    id: string
    status: string
    groupFieldKey?: string
    value?: string
  }) {
    const project = activeProject.value
    const clientId =
      viewerUserType.value === 'client'
        ? tasksClient.clientId
        : project?.defaults.clientFromSession
          ? tasksClient.clientId
          : normalizeText(filters.clientId, 80) || tasksClient.clientId
    const responsible = project?.defaults.responsibleFromCreator ? currentUserName.value : ''
    const base = {
      status: boardGroupBy.value === 'status' ? column.status : statuses.value[0] || 'Raw',
      responsible,
      involved: [],
      clientId,
      clientName: clientLabel(clientId),
      type: '',
      priority: '' as unknown as TaskPriority,
      dueDate: '',
      dueEndDate: '',
    }
    return { ...base, ...patchForGroupColumn(column) }
  }

  function beginCreateTaskInColumn(column: {
    id: string
    status: string
    groupFieldKey?: string
    value?: string
  }) {
    const project = activeProject.value
    if (!project) return
    creatingCards[column.id] = { title: '', firstEnterDone: false, ...defaultsForColumn(column) }
    focusDraftCard(column.id)
  }

  function beginCreateTaskInFirstColumn() {
    const first = boardColumns.value[0]
    if (first) beginCreateTaskInColumn(first)
  }

  function cancelDraftCard(columnId: string) {
    delete creatingCards[columnId]
    delete draftAddedFields[columnId]
    delete draftMenuOpen[columnId]
    delete draftFieldOpen[columnId]
  }

  function onDraftCardFocusOut(
    event: FocusEvent,
    column: { id: string; status: string; groupFieldKey?: string; value?: string },
  ) {
    const current = event.currentTarget as HTMLElement | null
    const next = event.relatedTarget as Node | null
    if (current && next && current.contains(next)) return
    if (draftMenuOpen[column.id]) return
    setTimeout(() => {
      if (!creatingCards[column.id]) return
      const fieldStates = draftFieldOpen[column.id]
      if (fieldStates && Object.values(fieldStates).some(Boolean)) return
      if (current && document.activeElement && current.contains(document.activeElement)) return
      commitDraftCard(column, true)
    }, 200)
  }

  async function commitDraftCard(
    column: { id: string; status: string; groupFieldKey?: string; value?: string },
    useDefaultTitle = true,
    focusAfter = false,
  ) {
    const project = activeProject.value
    if (!project) return
    const draft = creatingCards[column.id]
    if (!draft) return
    const title = normalizeText(draft.title, 220) || (useDefaultTitle ? 'Nova task' : '')
    if (!title) return
    const created = await tasksWorkspace.createTask({
      projectId: project.id,
      status: draft.status,
      title,
      responsible: draft.responsible,
      involved: sanitizeInvolved(draft.involved, draft.responsible),
      clientId: draft.clientId,
      clientName: draft.clientName,
      type: draft.type,
      priority: draft.priority ? toPriority(draft.priority) : undefined,
      prioritySet: Boolean(draft.priority),
      dueDate: draft.dueDate,
      dueEndDate: draft.dueEndDate,
      createdBy: currentUserName.value,
      ...patchForGroupColumn(column),
    })
    delete creatingCards[column.id]
    delete draftAddedFields[column.id]
    delete draftMenuOpen[column.id]
    delete draftFieldOpen[column.id]
    if (created) {
      activeInlineTaskId.value = focusAfter ? created.id : ''
      if (focusAfter) focusBoardTitle(created.id)
    }
  }

  function isDraftFieldVisible(columnId: string, fieldKey: string): boolean {
    const draft = creatingCards[columnId]
    if (!draft) return false
    const project = activeProject.value
    if (!project) return false
    const cf = project.cardFields
    const vf = boardView.value.visibleFieldKeys
    const enabled: Record<string, boolean> = {
      responsible: !!cf.responsible && vf.includes('responsible'),
      involved: !!cf.involved && vf.includes('involved'),
      clientId: viewerUserType.value === 'admin' && !!cf.client && vf.includes('clientId'),
      type: !!cf.type && vf.includes('type'),
      priority: !!cf.priority && vf.includes('priority'),
      dueDate: !!cf.dueDate && vf.includes('dueDate'),
    }
    if (!enabled[fieldKey]) return false
    if (draftAddedFields[columnId]?.includes(fieldKey)) return true
    if (fieldKey === 'responsible') return !!draft.responsible
    if (fieldKey === 'involved') return draft.involved.length > 0
    if (fieldKey === 'clientId') return !!draft.clientId
    if (fieldKey === 'type') return !!draft.type
    if (fieldKey === 'dueDate') return !!draft.dueDate
    return false
  }

  function draftAvailableFields(
    columnId: string,
  ): Array<{ key: string; label: string; icon: string }> {
    const project = activeProject.value
    if (!project) return []
    const cf = project.cardFields
    const vf = boardView.value.visibleFieldKeys
    const all: Array<{ key: string; label: string; icon: string; enabled: boolean }> = [
      {
        key: 'type',
        label: 'Tipo',
        icon: 'i-lucide-hash',
        enabled: !!cf.type && vf.includes('type'),
      },
      {
        key: 'clientId',
        label: 'Cliente',
        icon: 'i-lucide-circle-dot',
        enabled: viewerUserType.value === 'admin' && !!cf.client && vf.includes('clientId'),
      },
      {
        key: 'dueDate',
        label: 'Prazo',
        icon: 'i-lucide-calendar-days',
        enabled: !!cf.dueDate && vf.includes('dueDate'),
      },
      {
        key: 'priority',
        label: 'Prioridade',
        icon: 'i-lucide-flag',
        enabled: !!cf.priority && vf.includes('priority'),
      },
      {
        key: 'responsible',
        label: 'Responsável',
        icon: 'i-lucide-user',
        enabled: !!cf.responsible && vf.includes('responsible'),
      },
      {
        key: 'involved',
        label: 'Envolvidos',
        icon: 'i-lucide-users',
        enabled: !!cf.involved && vf.includes('involved'),
      },
    ]
    return all
      .filter((f) => f.enabled && !isDraftFieldVisible(columnId, f.key))
      .map(({ key, label, icon }) => ({ key, label, icon }))
  }

  function addDraftField(columnId: string, fieldKey: string) {
    if (!draftAddedFields[columnId]) draftAddedFields[columnId] = []
    if (!draftAddedFields[columnId].includes(fieldKey)) draftAddedFields[columnId].push(fieldKey)
    if (fieldKey === 'dueDate') {
      setDraftFieldOpen(columnId, 'dueDate', false)
      nextTick(() => setDraftFieldOpen(columnId, 'dueDate', true))
    } else {
      setDraftFieldOpen(columnId, fieldKey, false)
      nextTick(() => setDraftFieldOpen(columnId, fieldKey, true))
    }
  }

  const responsibleOpen = ref(false)
  const clientOpen = ref(false)
  const typeOpen = ref(false)
  const responsibleInnerOpen = ref(false)
  const clientInnerOpen = ref(false)
  const typeInnerOpen = ref(false)
  watch(responsibleOpen, (open: boolean) => {
    if (open)
      nextTick(() => {
        responsibleInnerOpen.value = true
      })
    else responsibleInnerOpen.value = false
  })
  watch(clientOpen, (open: boolean) => {
    if (open)
      nextTick(() => {
        clientInnerOpen.value = true
      })
    else clientInnerOpen.value = false
  })
  watch(typeOpen, (open: boolean) => {
    if (open)
      nextTick(() => {
        typeInnerOpen.value = true
      })
    else typeInnerOpen.value = false
  })
  function clearFilters() {
    Object.assign(filters, DEFAULT_FILTERS)
  }
  function labelFor(options: { label?: string; value: string | number }[], value: string | number) {
    const found = options.find((o) => String(o.value) === String(value))
    return String(found?.label ?? value)
  }
  const activeFilterChips = computed(() => {
    const chips: Array<{ key: string; label: string; value: string; onRemove: () => void }> = []
    if (filters.search)
      chips.push({
        key: 'search',
        label: 'Busca',
        value: filters.search,
        onRemove: () => {
          filters.search = ''
        },
      })
    if (filters.responsible)
      chips.push({
        key: 'responsible',
        label: 'Responsavel',
        value: labelFor(responsibleOptions.value, filters.responsible),
        onRemove: () => {
          filters.responsible = ''
        },
      })
    if (filters.clientId)
      chips.push({
        key: 'client',
        label: 'Cliente',
        value: labelFor(clientOptions.value, filters.clientId as any),
        onRemove: () => {
          filters.clientId = ''
        },
      })
    if (filters.type)
      chips.push({
        key: 'type',
        label: 'Tipo',
        value: labelFor(typeOptions.value, filters.type),
        onRemove: () => {
          filters.type = ''
        },
      })
    return chips
  })
  const hasAnyActiveFilter = computed(
    () => activeFilterChips.value.length > 0 || !filters.hideArchived,
  )
  function toggleArchive(task: TaskItem) {
    tasksWorkspace.toggleArchiveTask(task.id)
  }
  function deleteTask(task: TaskItem) {
    if (import.meta.client && !window.confirm(`Excluir task "${task.title}"?`)) return
    tasksWorkspace.removeTask(task.id)
    if (taskEditorOpen.value && taskDraft.id === task.id) closeTaskEditor()
  }
  function deleteCurrentDraftTask() {
    const task = tasksWorkspace.tasks.value.find((t) => t.id === taskDraft.id)
    if (task) deleteTask(task)
  }

  function onDragStart(task: TaskItem, event: DragEvent) {
    dragKind.value = 'task'
    draggingTaskId.value = task.id
    draggingColumnId.value = ''
    event.dataTransfer?.setData('text/plain', task.id)
    if (event.dataTransfer) event.dataTransfer.effectAllowed = 'move'
  }
  function onDragEnd() {
    draggingTaskId.value = ''
    dragKind.value = ''
    dropTarget.columnId = ''
    dropTarget.index = -1
  }
  async function onDropColumn(column: {
    id?: string
    groupFieldKey?: string
    value?: string
    status: string
  }) {
    try {
      if (dragKind.value === 'task' && draggingTaskId.value)
        await moveTaskToGroupColumn(draggingTaskId.value, column, 0)
    } catch (error) {
      console.error('Nao foi possivel mover a task.', error)
    } finally {
      draggingTaskId.value = ''
      dragKind.value = ''
      dropTarget.columnId = ''
      dropTarget.index = -1
    }
  }
  async function onDropCard(
    column: { id?: string; groupFieldKey?: string; value?: string; status: string },
    index: number,
  ) {
    try {
      if (dragKind.value === 'task' && draggingTaskId.value)
        await moveTaskToGroupColumn(draggingTaskId.value, column, index)
    } catch (error) {
      console.error('Nao foi possivel mover a task.', error)
    } finally {
      draggingTaskId.value = ''
      dragKind.value = ''
      dropTarget.columnId = ''
      dropTarget.index = -1
    }
  }
  function markDropTarget(columnId: string, index = -1) {
    if (dragKind.value !== 'task') return
    dropTarget.columnId = columnId
    dropTarget.index = index
  }

  function onColumnDragStart(column: TaskBoardColumn, event: DragEvent) {
    dragKind.value = 'column'
    draggingColumnId.value = column.id
    draggingTaskId.value = ''
    event.dataTransfer?.setData('text/plain', column.id)
    if (event.dataTransfer) event.dataTransfer.effectAllowed = 'move'
  }
  function onColumnDragEnd() {
    draggingColumnId.value = ''
    dragKind.value = ''
  }
  function onDropColumnHeader(targetColumn: TaskBoardColumn, targetIndex: number) {
    const project = activeProject.value
    if (
      dragKind.value !== 'column' ||
      !project ||
      !draggingColumnId.value ||
      draggingColumnId.value === targetColumn.id
    )
      return
    tasksWorkspace.moveColumn(project.id, draggingColumnId.value, targetIndex)
    hydrateProjectDraft(activeProject.value)
    draggingColumnId.value = ''
    dragKind.value = ''
  }

  function updateTaskInline(task: TaskItem, patch: Partial<TaskItem>) {
    const normalizedPatch: Partial<TaskItem> = { ...patch }
    if (Object.prototype.hasOwnProperty.call(normalizedPatch, 'responsible')) {
      const responsible = normalizeText(normalizedPatch.responsible, 120)
      normalizedPatch.responsible = responsible
      normalizedPatch.involved = sanitizeInvolved(
        normalizedPatch.involved ?? task.involved,
        responsible,
      )
    } else if (Object.prototype.hasOwnProperty.call(normalizedPatch, 'involved')) {
      normalizedPatch.involved = sanitizeInvolved(normalizedPatch.involved, task.responsible)
    }
    tasksWorkspace.updateTask(task.id, normalizedPatch).catch((error) => {
      console.error('Nao foi possivel atualizar a task.', error)
    })
    const project = activeProject.value
    if (!project) return
    const type = Object.prototype.hasOwnProperty.call(normalizedPatch, 'type')
      ? normalizeText(normalizedPatch.type, 120)
      : ''
    if (type && !project.types.some((v) => normalizeKey(v) === normalizeKey(type))) {
      tasksWorkspace.saveProjectSettings(project.id, { types: [...project.types, type] })
    }
  }

  function onCardFocusOut(event: FocusEvent, task: TaskItem) {
    const current = event.currentTarget as HTMLElement | null
    const next = event.relatedTarget as Node | null
    if (current && next && current.contains(next)) return
    flushTaskCardTitleAutosave(task.id)
    if (activeInlineTaskId.value === task.id) activeInlineTaskId.value = ''
  }

  function isCardFieldVisible(task: TaskItem, key: keyof TaskProjectItem['cardFields']) {
    const project = activeProject.value
    if (!project) return false
    if (key !== 'createdAt' && !project.cardFields[key]) return false
    if (key === 'createdAt' && !project.cardFields.createdAt && !project.defaults.showCreatedAt)
      return false
    const fieldKey = key === 'client' ? 'clientId' : key
    if (key !== 'createdAt' && !boardView.value.visibleFieldKeys.includes(fieldKey)) return false
    if (key === 'status') return boardGroupBy.value !== 'status' && !!task.status
    if (key === 'responsible') return !!task.responsible
    if (key === 'involved') return Array.isArray(task.involved) && task.involved.length > 0
    if (key === 'client') return viewerUserType.value === 'admin' && !!task.clientId
    if (key === 'type') return !!task.type
    if (key === 'dueDate') return !!task.dueDate
    if (key === 'priority')
      return !!task.priority && Boolean((task as TaskItem & { prioritySet?: boolean }).prioritySet)
    if (key === 'createdAt')
      return (
        activeProject.value?.defaults.showCreatedAt ||
        boardView.value.visibleFieldKeys.includes('createdAt')
      )
    return true
  }

  function isModalFieldVisible(key: string) {
    const visible =
      boardView.value.modalVisibleFieldKeys || defaultView('board').modalVisibleFieldKeys
    return visible.includes(key)
  }

  function hideColumn(columnId: string) {
    const hidden = new Set(boardView.value.hiddenColumnIds || [])
    hidden.add(columnId)
    updateProjectView('board', { hiddenColumnIds: [...hidden] })
  }
  function showAllColumns() {
    updateProjectView('board', { hiddenColumnIds: [] })
  }
  function toggleAggregation() {
    updateProjectView('board', { showAggregation: boardView.value.showAggregation === false })
  }

  function deleteTasksInColumn(column: {
    status: string
    groupFieldKey?: string
    value?: string
    tasks?: TaskItem[]
  }) {
    if (import.meta.client && !window.confirm(`Excluir todos os cards em "${column.status}"?`))
      return
    column.tasks?.forEach((task: TaskItem) => tasksWorkspace.removeTask(task.id))
  }

  async function createTableTask() {
    const firstStatus = statuses.value[0] || 'Raw'
    const created = await tasksWorkspace.createTask({
      projectId: activeProject.value?.id,
      status: firstStatus,
      title: 'Nova task',
      responsible: activeProject.value?.defaults.responsibleFromCreator
        ? currentUserName.value
        : '',
      involved: [],
      clientId:
        viewerUserType.value === 'client'
          ? tasksClient.clientId
          : normalizeText(filters.clientId, 80) || tasksClient.clientId,
      clientName: clientLabel(
        viewerUserType.value === 'client'
          ? tasksClient.clientId
          : normalizeText(filters.clientId, 80) || tasksClient.clientId,
      ),
      createdBy: currentUserName.value,
    })
    if (created) {
      viewMode.value = 'table'
      tableFocusCell.value = { rowId: created.id, columnKey: 'title', token: Date.now() }
    }
  }

  function onTableCellUpdate(payload: OmniTableCellUpdate) {
    const id = normalizeText(payload.rowId, 120)
    const key = normalizeText(payload.key, 120)
    if (!id || !key) return
    if (key === 'clientId') {
      const clientId = normalizeText(payload.value, 80)
      tasksWorkspace.updateTask(id, { clientId, clientName: clientLabel(clientId) })
      return
    }
    if (key === 'priority') {
      const p = normalizeKey(payload.value)
      const priority: TaskPriority = p === 'alta' || p === 'media' || p === 'baixa' ? p : 'media'
      tasksWorkspace.updateTask(id, { priority })
      return
    }
    if (key === 'archived') {
      tasksWorkspace.updateTask(id, { archived: Boolean(payload.value) })
      return
    }
    if (key === 'status') {
      const status = normalizeText(payload.value, 120)
      if (status) tasksWorkspace.updateTask(id, { status })
      return
    }
    if (key === 'responsible') {
      const responsible = normalizeText(payload.value, 120)
      const task = tasksWorkspace.tasks.value.find((item) => item.id === id)
      tasksWorkspace.updateTask(id, {
        responsible,
        involved: sanitizeInvolved(task?.involved || [], responsible),
      })
      const project = activeProject.value
      if (
        project &&
        responsible &&
        !project.responsibles.some((v) => normalizeKey(v) === normalizeKey(responsible))
      ) {
        tasksWorkspace.saveProjectSettings(project.id, {
          responsibles: [...project.responsibles, responsible],
        })
      }
      return
    }
    if (key === 'involved') {
      const task = tasksWorkspace.tasks.value.find((item) => item.id === id)
      tasksWorkspace.updateTask(id, {
        involved: sanitizeInvolved(payload.value, task?.responsible || ''),
      })
      return
    }
    if (key === 'type') {
      const type = normalizeText(payload.value, 120)
      tasksWorkspace.updateTask(id, { type })
      const project = activeProject.value
      if (project && type && !project.types.some((v) => normalizeKey(v) === normalizeKey(type))) {
        tasksWorkspace.saveProjectSettings(project.id, { types: [...project.types, type] })
      }
      return
    }
    if (key === 'title') {
      const title = normalizeText(payload.value, 220)
      if (title) tasksWorkspace.updateTask(id, { title })
      return
    }
    if (key === 'description') {
      tasksWorkspace.updateTask(id, { description: normalizeText(payload.value, 5000) })
      return
    }
    if (key === 'dueDate') {
      tasksWorkspace.updateTask(id, { dueDate: normalizeText(payload.value, 24) })
    }
  }

  function onTableRowAction(payload: { action: string; row: Record<string, unknown> }) {
    const id = normalizeText(payload.row.id, 120)
    const task = tasksWorkspace.tasks.value.find((t) => t.id === id)
    if (!task) return
    if (payload.action === 'edit') {
      openTaskEditor(task)
      return
    }
    if (payload.action === 'archive') {
      toggleArchive(task)
      return
    }
    if (payload.action === 'delete') deleteTask(task)
  }

  // WAVE 5 (E6): deep-link para um card especifico (o calendario linka ?task=&board=). Como as
  // tasks carregam async — e trocar de board recarrega a lista — guardamos o id pendente e
  // abrimos o editor assim que a task aparece na lista. Best-effort: id inexistente / sem
  // permissao = no-op silencioso.
  const pendingDeepLinkTaskId = ref('')
  function tryOpenPendingDeepLinkTask() {
    const id = pendingDeepLinkTaskId.value
    if (!id) return
    const task = tasksWorkspace.tasks.value.find((t) => t.id === id)
    if (task) {
      pendingDeepLinkTaskId.value = ''
      openTaskEditor(task)
    }
  }
  function openTaskById(boardId?: string | null, taskId?: string | null) {
    const id = normalizeText(taskId, 120)
    if (!id) return
    pendingDeepLinkTaskId.value = id
    const board = normalizeText(boardId, 120)
    if (
      board &&
      tasksWorkspace.activeProjectId.value !== board &&
      tasksWorkspace.projects.value.some((p) => p.id === board)
    ) {
      tasksWorkspace.setActiveProject(board) // recarrega as tasks do board alvo
    }
    tryOpenPendingDeepLinkTask()
  }
  watch(
    () => tasksWorkspace.tasks.value,
    () => tryOpenPendingDeepLinkTask(),
  )

  // setTaskEditorMode segue exposto: o RoadmapModulesBoard abre a task em modo
  // 'center'. O resize e o toggle de fullscreen do modal vivem no OmniEntityDrawer
  // (template-core); o modo/largura sao espelhados aqui via v-model.
  function setTaskEditorMode(mode: 'side' | 'center' | 'fullscreen') {
    taskEditorMode.value = mode
  }

  function syncClientFilter() {
    const project = activeProject.value
    if (!project) return
    if (viewerUserType.value === 'client' || !project.filters.client) filters.clientId = ''
  }

  function clearTasksRealtimeRefreshTimer() {
    if (!tasksRealtimeRefreshTimer) return
    clearTimeout(tasksRealtimeRefreshTimer)
    tasksRealtimeRefreshTimer = null
  }

  // Estrategia de realtime adotada (2026-05-15, refeita): espelho do `useOperationsRealtime`.
  // QUALQUER evento de tasks (task.*, board.*, field.*) agenda um refresh full do workspace com
  // debounce de 200ms. Sem patch local, sem hidratacao individual — simples e robusto.
  //
  // Tentativa anterior (descartada): aplicar `hydrateTask(taskId)` so para `task.updated`/`moved`
  // a fim de evitar flicker do board inteiro. O patch local NAO funcionava quando a task
  // editada por outro user nao existia no store local (cenario comum: criar em aba B, esperar
  // ver em aba A). Resultado: silencio total entre abas. Operations nao otimiza — refresh full
  // sempre, e a UX e' aceitavel.
  //
  // Logs `[tasks-ws]` no console facilitam diagnostico sem precisar abrir DevTools > Network >
  // WS. Em produccao, sao info-level e podem ser filtrados.
  function scheduleTasksRealtimeRefresh(event: TasksRealtimeEvent) {
    const type = normalizeText(event.type, 80)
    if (!type || type === 'realtime.connected') return
    const isTasksEvent =
      type.startsWith('task.') || type.startsWith('board.') || type.startsWith('field.')
    if (!isTasksEvent) {
      if (import.meta.client) console.debug('[tasks-ws] ignorando evento nao-tasks:', type)
      return
    }
    const eventAccountId = normalizeText(event.accountId, 80)
    // Mesma fonte de conta da conexao WS e do REST (realtimeAccountId =
    // accountStore.activeAccountId primeiro). Usar auth.activeTenantId aqui descartava
    // eventos REAIS quando as fontes divergem (platform_admin: seed aaaa... != conta
    // selecionada): create/update nao apareciam para o outro usuario, so a presenca
    // (que ja usa realtimeAccountId). Mantem o isolamento por conta, com a fonte certa.
    const currentAccountId = normalizeText(realtimeAccountId.value, 80)
    if (eventAccountId && currentAccountId && eventAccountId !== currentAccountId) {
      if (import.meta.client)
        console.debug('[tasks-ws] evento de outra account, ignorado:', {
          eventAccountId,
          currentAccountId,
        })
      return
    }

    if (type === 'task.updated') {
      const taskId = normalizeText(event.taskId, 80)
      if (taskId && locallySavingTaskIds.has(taskId)) {
        const deferredEvent = deferredLocalTaskEvents.get(taskId)
        if (Number(event.version || 0) >= Number(deferredEvent?.version || 0)) {
          deferredLocalTaskEvents.set(taskId, event)
        }
        return
      }

      const localTask = tasksWorkspace.tasks.value.find((task) => task.id === taskId) as
        (TaskItem & { version?: number }) | undefined
      if (isTaskUpdatedEventAlreadyApplied(event, localTask?.version)) return
    }

    if (import.meta.client) {
      console.info('[tasks-ws] evento recebido — refresh agendado:', {
        type,
        taskId: normalizeText(event.taskId, 80) || undefined,
        boardId: normalizeText(event.boardId, 80) || undefined,
        version: event.version,
      })
    }

    if (type.startsWith('task.time_')) {
      refreshActiveTracking(true).catch(() => undefined)
    }

    clearTasksRealtimeRefreshTimer()
    tasksRealtimeRefreshTimer = setTimeout(() => {
      void flushTasksRealtimeRefresh()
    }, 200)
  }

  async function flushTasksRealtimeRefresh() {
    clearTasksRealtimeRefreshTimer()
    if (pageBootstrapping.value || !auth.isAuthenticated) return
    if (tasksRealtimeRefreshing) {
      tasksRealtimeRefreshQueued = true
      return
    }

    tasksRealtimeRefreshing = true
    try {
      if (import.meta.client) console.info('[tasks-ws] executando refresh full do workspace')
      await tasksWorkspace.refresh()
      if (
        taskEditorOpen.value &&
        taskDraft.id &&
        !tasksWorkspace.tasks.value.some((task) => task.id === taskDraft.id)
      ) {
        clearTaskDraftAutosaveTimer()
        taskEditorOpen.value = false
        resetTaskDraft()
      }
      if (import.meta.client)
        console.info('[tasks-ws] refresh concluido — tasks:', tasksWorkspace.tasks.value.length)
    } catch (error) {
      console.error('[tasks-ws] erro no refresh:', error)
    } finally {
      tasksRealtimeRefreshing = false
      if (tasksRealtimeRefreshQueued) {
        tasksRealtimeRefreshQueued = false
        tasksRealtimeRefreshTimer = setTimeout(() => {
          void flushTasksRealtimeRefresh()
        }, 150)
      }
    }
  }

  function boardPresenceKey(taskId: string, fieldKey: string) {
    const id = normalizeText(taskId, 80)
    const key = normalizeText(fieldKey, 40)
    return id && key ? `${id}:${key}` : ''
  }

  function presenceFieldName(fieldKey: string) {
    const key = normalizeText(fieldKey, 80)
    return FIELD_DEFS.find((field) => field.key === key)?.label || key
  }

  function taskUsersForPresenceField(taskId: string, fieldKey: string) {
    const key = boardPresenceKey(taskId, fieldKey)
    return key ? boardPresence.usersForField(key) : []
  }

  function boardPresenceUsersForTask(taskId: string) {
    const prefix = `${normalizeText(taskId, 80)}:`
    if (!prefix.trim()) return []
    return boardPresence.participants.value.filter((user) => user.fieldKey.startsWith(prefix))
  }

  function boardPresenceSummary(taskId: string) {
    const users = boardPresenceUsersForTask(taskId)
    if (!users.length) return ''
    const first = users[0]!
    const fieldKey = first.fieldKey.split(':').slice(1).join(':')
    const fieldName = presenceFieldName(fieldKey)
    if (users.length === 1) return `${first.displayName} editando ${fieldName}`
    return `${first.displayName} +${users.length - 1} editando`
  }

  function focusTaskCardPresence(taskId: string, fieldKey: string) {
    const key = boardPresenceKey(taskId, fieldKey)
    if (key) boardPresence.focusField(key)
  }

  function blurTaskCardPresence(taskId: string, fieldKey: string, event?: FocusEvent) {
    const current = event?.currentTarget as HTMLElement | null
    const next = event?.relatedTarget as Node | null
    if (current && next && current.contains(next)) return
    const key = boardPresenceKey(taskId, fieldKey)
    if (key) boardPresence.blurField(key)
  }

  function boardPresenceFieldLabel(taskId: string, fieldKey: string) {
    const users = taskUsersForPresenceField(taskId, fieldKey)
    if (!users.length) return ''
    if (users.length === 1) return `${users[0]!.displayName} editando`
    return `${users[0]!.displayName} +${users.length - 1} editando`
  }

  function isBoardPresenceFieldLocked(taskId: string, fieldKey: string) {
    return taskUsersForPresenceField(taskId, fieldKey).length > 0
  }

  function releaseTaskEditorPresence() {
    const taskFieldKey = normalizeText(taskPresence.activeFieldKey.value, 80)
    if (taskFieldKey) taskPresence.blurField(taskFieldKey)

    const taskId = normalizeText(taskDraft.id, 80)
    const boardFieldKey = normalizeText(boardPresence.activeFieldKey.value, 120)
    if (taskId && boardFieldKey.startsWith(`${taskId}:`)) {
      boardPresence.blurField(boardFieldKey)
    }
  }

  function focusPresenceField(fieldKey: string) {
    taskPresence.focusField(fieldKey)
    if (taskDraft.id) focusTaskCardPresence(taskDraft.id, fieldKey)
  }

  // `encodeStructuredPresenceDraft`/`decodeStructuredPresenceDraft` sao puros e vivem em
  // `utils/presence-draft.ts` (importados acima). A serializacao por campo abaixo continua aqui
  // porque depende de `sanitizeInvolved`/`taskDraftResponsibleValue` (estado reativo).
  function serializePresenceDraftValue(fieldKey: string, value: unknown) {
    const key = normalizeText(fieldKey, 80)
    if (key === 'involved') {
      const nextInvolved = Array.isArray(value)
        ? value.map((item) => normalizeText(item, 120)).filter(Boolean)
        : []
      return encodeStructuredPresenceDraft(nextInvolved)
    }
    if (key === 'checklist') {
      return encodeStructuredPresenceDraft(normalizeTaskChecklist(value))
    }
    if (key === 'clientId') {
      return encodeStructuredPresenceDraft(normalizeText(value, 80))
    }
    if (key === 'dueDate') {
      const payload =
        value && typeof value === 'object'
          ? {
              dueDate: normalizeText((value as { dueDate?: unknown }).dueDate, 30),
              dueEndDate: normalizeText((value as { dueEndDate?: unknown }).dueEndDate, 30),
            }
          : {
              dueDate: normalizeText(value, 30),
              dueEndDate: '',
            }
      return encodeStructuredPresenceDraft(payload)
    }
    return String(value ?? '')
  }

  function parsePresenceDraftValue(fieldKey: string, value: unknown) {
    const key = normalizeText(fieldKey, 80)
    if (value == null) return null
    if (key === 'involved') {
      const decoded = decodeStructuredPresenceDraft<unknown[]>(value)
      if (Array.isArray(decoded)) {
        return sanitizeInvolved(
          decoded.map((item) => normalizeText(item, 120)).filter(Boolean),
          taskDraftResponsibleValue(),
        )
      }
      if (typeof value === 'string' && value.trim()) {
        return sanitizeInvolved(
          value
            .split(',')
            .map((item) => normalizeText(item, 120))
            .filter(Boolean),
          taskDraftResponsibleValue(),
        )
      }
      return []
    }
    if (key === 'checklist') {
      const decoded = decodeStructuredPresenceDraft<unknown[]>(value)
      return normalizeTaskChecklist(decoded)
    }
    if (key === 'clientId') {
      const decoded = decodeStructuredPresenceDraft<number | string>(value)
      return normalizeText(decoded ?? value, 80)
    }
    if (key === 'dueDate') {
      const decoded = decodeStructuredPresenceDraft<{ dueDate?: unknown; dueEndDate?: unknown }>(
        value,
      )
      if (decoded && typeof decoded === 'object') {
        return {
          dueDate: normalizeText(decoded.dueDate, 30),
          dueEndDate: normalizeText(decoded.dueEndDate, 30),
        }
      }
      return {
        dueDate: normalizeText(value, 30),
        dueEndDate: '',
      }
    }
    return String(value ?? '')
  }

  function schedulePresenceDraft(fieldKey: string, value: unknown) {
    const key = normalizeText(fieldKey, 80)
    if (!key) return
    const serializedValue = serializePresenceDraftValue(key, value)
    taskPresence.scheduleFieldDraft(key, serializedValue)
    const boardKey = boardPresenceKey(taskDraft.id, key)
    if (boardKey) boardPresence.scheduleFieldDraft(boardKey, serializedValue)
  }

  function blurPresenceField(fieldKey: string, event?: FocusEvent) {
    const current = event?.currentTarget as HTMLElement | null
    const next = event?.relatedTarget as Node | null
    if (current && next && current.contains(next)) return
    taskPresence.blurField(fieldKey)
    if (taskDraft.id) blurTaskCardPresence(taskDraft.id, fieldKey)
  }

  function presenceUsersForField(fieldKey: string) {
    const users = taskPresence.usersForField(fieldKey)
    if (users.length || !taskDraft.id) return users
    return taskUsersForPresenceField(taskDraft.id, fieldKey)
  }

  function presenceFieldLabel(fieldKey: string) {
    const label = taskPresence.fieldLabel(fieldKey)
    if (label || !taskDraft.id) return label
    return boardPresenceFieldLabel(taskDraft.id, fieldKey)
  }

  function presenceDraftValue(fieldKey: string) {
    const taskDraftValue = taskPresence.draftValueForField(fieldKey)
    if (taskDraftValue != null || !taskDraft.id)
      return parsePresenceDraftValue(fieldKey, taskDraftValue)
    const boardKey = boardPresenceKey(taskDraft.id, fieldKey)
    return boardKey
      ? parsePresenceDraftValue(fieldKey, boardPresence.draftValueForField(boardKey))
      : null
  }

  function boardPresenceDraftValue(taskId: string, fieldKey: string) {
    const key = boardPresenceKey(taskId, fieldKey)
    return key ? parsePresenceDraftValue(fieldKey, boardPresence.draftValueForField(key)) : null
  }

  function isPresenceFieldLocked(fieldKey: string) {
    return presenceUsersForField(fieldKey).length > 0
  }

  function taskDraftTitleValue() {
    const remoteDraft = presenceDraftValue('title')
    return remoteDraft == null ? taskDraft.title : remoteDraft
  }

  function updateTaskDraftTitle(value: unknown) {
    if (isPresenceFieldLocked('title')) return
    const nextTitle = clampText(value, 220)
    taskDraft.title = nextTitle
    schedulePresenceDraft('title', nextTitle)
  }

  function taskDraftContentValue() {
    const remoteDraft = presenceDraftValue('description')
    return remoteDraft == null ? taskDraft.contentHtml : remoteDraft
  }

  function updateTaskDraftContent(value: unknown) {
    if (isPresenceFieldLocked('description')) return
    const nextContent = String(value ?? '')
    taskDraft.contentHtml = nextContent
    schedulePresenceDraft('description', nextContent)
  }

  function taskDraftStatusValue() {
    const remoteDraft = presenceDraftValue('status')
    return typeof remoteDraft === 'string' ? remoteDraft : taskDraft.status
  }

  function updateTaskDraftStatus(value: unknown) {
    if (isPresenceFieldLocked('status')) return
    const nextStatus = normalizeText(value, 120)
    if (!nextStatus) return
    taskDraft.status = nextStatus
    schedulePresenceDraft('status', nextStatus)
  }

  function taskDraftResponsibleValue() {
    const remoteDraft = presenceDraftValue('responsible')
    return typeof remoteDraft === 'string' ? remoteDraft : taskDraft.responsible
  }

  function updateTaskDraftResponsible(value: unknown) {
    if (isPresenceFieldLocked('responsible')) return
    const nextResponsible = normalizeText(value, 120)
    taskDraft.responsible = nextResponsible
    taskDraft.involved = sanitizeInvolved(taskDraft.involved, nextResponsible)
    schedulePresenceDraft('responsible', nextResponsible)
    schedulePresenceDraft('involved', taskDraft.involved)
  }

  function taskDraftInvolvedValue() {
    const remoteDraft = presenceDraftValue('involved')
    return Array.isArray(remoteDraft) ? remoteDraft : taskDraft.involved
  }

  function updateTaskDraftInvolved(value: unknown) {
    if (isPresenceFieldLocked('involved')) return
    const nextInvolved = Array.isArray(value)
      ? value.map((item) => normalizeText(item, 120)).filter(Boolean)
      : []
    taskDraft.involved = sanitizeInvolved(nextInvolved, taskDraftResponsibleValue())
    schedulePresenceDraft('involved', taskDraft.involved)
  }

  function taskDraftChecklistValue() {
    const remoteDraft = presenceDraftValue('checklist')
    return Array.isArray(remoteDraft) ? normalizeTaskChecklist(remoteDraft) : taskDraft.checklist
  }

  function updateTaskDraftChecklist(value: unknown) {
    if (isPresenceFieldLocked('checklist')) return
    taskDraft.checklist = normalizeTaskChecklist(value)
    schedulePresenceDraft('checklist', taskDraft.checklist)
  }

  function taskDraftClientIdValue() {
    const remoteDraft = presenceDraftValue('clientId')
    return typeof remoteDraft === 'string' && remoteDraft ? remoteDraft : taskDraft.clientId
  }

  function updateTaskDraftClientId(value: unknown) {
    if (isPresenceFieldLocked('clientId')) return
    const nextClientId = normalizeText(value, 80)
    taskDraft.clientId = nextClientId
    taskDraft.clientName = clientLabel(nextClientId)
    schedulePresenceDraft('clientId', nextClientId)
  }

  function taskDraftDueDateValue() {
    const remoteDraft = presenceDraftValue('dueDate')
    return remoteDraft && typeof remoteDraft === 'object' && 'dueDate' in remoteDraft
      ? normalizeText((remoteDraft as { dueDate?: unknown }).dueDate, 30)
      : taskDraft.dueDate
  }

  function taskDraftDueEndDateValue() {
    const remoteDraft = presenceDraftValue('dueDate')
    return remoteDraft && typeof remoteDraft === 'object' && 'dueEndDate' in remoteDraft
      ? normalizeText((remoteDraft as { dueEndDate?: unknown }).dueEndDate, 30)
      : taskDraft.dueEndDate
  }

  function updateTaskDraftDueDate(value: unknown) {
    if (isPresenceFieldLocked('dueDate')) return
    taskDraft.dueDate = normalizeText(value, 30)
    schedulePresenceDraft('dueDate', {
      dueDate: taskDraft.dueDate,
      dueEndDate: taskDraft.dueEndDate,
    })
  }

  function updateTaskDraftDueEndDate(value: unknown) {
    if (isPresenceFieldLocked('dueDate')) return
    taskDraft.dueEndDate = normalizeText(value, 30)
    schedulePresenceDraft('dueDate', {
      dueDate: taskDraft.dueDate,
      dueEndDate: taskDraft.dueEndDate,
    })
  }

  function taskDraftPriorityValue() {
    const remoteDraft = presenceDraftValue('priority')
    return typeof remoteDraft === 'string' ? (remoteDraft as TaskPriority | '') : taskDraft.priority
  }

  function updateTaskDraftPriority(value: unknown) {
    if (isPresenceFieldLocked('priority')) return
    const nextPriority = normalizeText(value, 30) as TaskPriority | ''
    taskDraft.priority = nextPriority as TaskPriority
    schedulePresenceDraft('priority', nextPriority)
  }

  function taskDraftTypeValue() {
    const remoteDraft = presenceDraftValue('type')
    return typeof remoteDraft === 'string' ? remoteDraft : taskDraft.type
  }

  function updateTaskDraftType(value: unknown) {
    if (isPresenceFieldLocked('type')) return
    const nextType = normalizeText(value, 120)
    taskDraft.type = nextType
    schedulePresenceDraft('type', nextType)
  }

  function taskCardTitleValue(task: TaskItem) {
    const remoteDraft = boardPresenceDraftValue(task.id, 'title')
    if (remoteDraft != null) return remoteDraft
    return localTaskCardTitleDraftValue(task.id) ?? task.title
  }

  function updateTaskCardTitle(task: TaskItem, value: unknown) {
    if (isBoardPresenceFieldLocked(task.id, 'title')) return
    const nextTitle = clampText(value, 220)
    taskCardTitleDrafts[task.id] = nextTitle
    const key = boardPresenceKey(task.id, 'title')
    if (key) boardPresence.scheduleFieldDraft(key, nextTitle)
    if (!nextTitle || nextTitle === task.title) {
      clearTaskCardTitleAutosaveTimer(task.id)
      clearTaskCardTitleDraft(task.id)
      return
    }
    scheduleTaskCardTitleAutosave(task.id)
  }

  function onTaskEditorDocumentPointerDown(event: PointerEvent) {
    if (!taskEditorOpen.value) return
    const target = event.target as HTMLElement | null
    if (!target) return
    // Painel do modal-template (OmniEntityDrawer) — clique dentro nao fecha.
    if (target.closest('.omni-entity-drawer')) return
    if (target.closest('.tasks-page__board-wrap')) return
    if (
      target.closest(
        '[role="dialog"], [role="listbox"], [role="menu"], [data-reka-popper-content-wrapper], [data-radix-popper-content-wrapper], [data-headlessui-portal]',
      )
    )
      return
    void closeTaskEditor()
  }

  // O checklist pertence ao draft do modal e precisa responder no mesmo frame. Espelha-lo na
  // task do board a cada clique invalidava agrupamento/filtros e centenas de cards. Os demais
  // campos continuam espelhados imediatamente; o checklist chega ao card pelo autosave autoritativo.
  watch(
    () => taskDraftSignature({ includeChecklist: false }),
    () => {
      if (!taskEditorOpen.value || taskDraftHydrating.value) return
      applyTaskDraftToLocalTask()
      scheduleTaskDraftAutosave()
    },
    { flush: 'post' },
  )

  watch(
    () => JSON.stringify(normalizeTaskChecklist(taskDraft.checklist)),
    () => {
      if (!taskEditorOpen.value || taskDraftHydrating.value) return
      scheduleTaskDraftAutosave()
    },
    { flush: 'post' },
  )

  watch(
    () => [taskDraft.responsible, taskDraft.involved.join('|')],
    () => {
      if (taskDraftHydrating.value) return
      const sanitized = sanitizeInvolved(taskDraft.involved, taskDraft.responsible)
      if (sanitized.join('|') !== taskDraft.involved.join('|')) taskDraft.involved = sanitized
    },
    { flush: 'sync' },
  )

  // WAVE 6 (cruzamento A): midia do evento vinculado, espelhada read-only na task. Fonte unica no
  // store (calendarMedia da TaskItem, populada pelo sync do backend). Nao entra no draft (nao editavel).
  const taskCalendarMedia = computed<TaskCalendarMediaItem[]>(
    () => tasksWorkspace.tasks.value.find((task) => task.id === taskDraft.id)?.calendarMedia || [],
  )
  const taskMediaOrder = computed<string[]>(
    () => tasksWorkspace.tasks.value.find((task) => task.id === taskDraft.id)?.mediaOrder || [],
  )

  watch(
    () => tasksWorkspace.tasks.value.find((task) => task.id === taskDraft.id),
    (task) => {
      if (
        !taskEditorOpen.value ||
        !task ||
        taskDraftHydrating.value ||
        taskSaving.value ||
        taskVideoSaving.value
      )
        return
      if (
        taskDraftSignature() !== lastSavedTaskDraftSignature.value ||
        taskVideoSignature(taskVideoDrafts.value) !== lastSavedTaskVideoSignature.value
      ) {
        // Draft SUJO: NAO bloqueia todo o sync (WAVE 6 — espelho modal<->card). Faz o MERGE
        // dos campos que o usuario NAO tocou (ex.: o cliente setado pelo sync do calendario),
        // preservando os que ele esta editando. Sem isso, o card atualizava e o modal nao.
        mergeExternalTaskChanges(task)
        return
      }
      if (
        taskSignatureFromTask(task) === taskDraftSignature() &&
        taskVideoSignature((task as TaskItem & { videos?: TaskVideoItem[] }).videos || []) ===
          taskVideoSignature(taskVideoDrafts.value)
      )
        return
      syncTaskDraftFromTask(task)
    },
    { deep: true },
  )

  watch(
    () => tasksWorkspace.activeProjectId.value,
    () => {
      hydrateProjectDraft(activeProject.value)
      syncClientFilter()
      tableSelectedRows.value = []
      if (
        taskEditorOpen.value &&
        taskDraft.id &&
        !tasksWorkspace.tasks.value.some((t) => t.id === taskDraft.id)
      )
        closeTaskEditor()
    },
    { immediate: true },
  )

  watch(
    () => viewerUserType.value,
    () => {
      syncClientFilter()
    },
    { immediate: true },
  )

  watch(
    canBrowseAgencyClientCatalog,
    (allowed) => {
      void tasksClient.initialize(allowed)
    },
    { flush: 'sync' },
  )

  // Lazy-load das arquivadas: por padrao o board carrega so nao-arquivadas (performance §6).
  // Quando o usuario desativa "ocultar arquivadas", busca as arquivadas do board ativo sob
  // demanda, sem recarregar os outros boards.
  watch(
    () => [tasksWorkspace.activeProjectId.value, filters.hideArchived] as const,
    ([projectId, hideArchived]) => {
      if (pageBootstrapping.value || hideArchived) return
      const id = normalizeText(projectId, 80)
      if (!id) return
      void tasksWorkspace.ensureArchivedTasksLoaded(id).catch(() => undefined)
    },
  )

  // Refetch de SEGURANCA ao voltar pra aba/pagina do board (espelho do calendario). O WS so
  // entrega enquanto o board esta aberto; se um EVENTO do calendario foi editado e o
  // evento-espelho sincronizou a task no back enquanto o board estava fora de foco, voltar
  // ao board refaz o fetch e mostra o estado fresco SEM recarregar.
  function refetchTasksOnReturn() {
    if (typeof document !== 'undefined' && document.visibilityState !== 'visible') return
    if (pageBootstrapping.value || !auth.isAuthenticated) return
    void tasksWorkspace.refresh().catch(() => undefined)
  }

  onMounted(async () => {
    if (import.meta.client) {
      document.addEventListener('pointerdown', onTaskEditorDocumentPointerDown, true)
      document.addEventListener('visibilitychange', refetchTasksOnReturn)
      window.addEventListener('focus', refetchTasksOnReturn)
    }
    try {
      await pageLoading.withLoading('Carregando tasks...', async () => {
        if (!accountStore.accountsLoaded && auth.isAuthenticated) {
          await accountStore.fetchAccounts()
        }
        await tasksClient.initialize(canBrowseAgencyClientCatalog.value)
        await tasksWorkspace.initialize()
        await Promise.all([
          usersStore.ensureLoaded().catch(() => false),
          refreshActiveTracking(true).catch(() => undefined),
        ])
        if (!activeProject.value && tasksWorkspace.projects.value.length > 0)
          tasksWorkspace.setActiveProject(tasksWorkspace.projects.value[0]!.id)
        hydrateProjectDraft(activeProject.value)
        await nextTick()
        if (import.meta.client) {
          await new Promise<void>((resolve) => {
            requestAnimationFrame(() => resolve())
          })
        }
      })
    } finally {
      pageBootstrapping.value = false
    }
  })

  onUnmounted(() => {
    releaseTaskEditorPresence()
    flushPendingTaskCardTitleAutosaves()
    clearTaskDraftAutosaveTimer()
    clearTaskCardTitleAutosaveTimer()
    clearTasksRealtimeRefreshTimer()
    clearTaskVideoDrafts()
    if (import.meta.client) {
      document.removeEventListener('pointerdown', onTaskEditorDocumentPointerDown, true)
      document.removeEventListener('visibilitychange', refetchTasksOnReturn)
      window.removeEventListener('focus', refetchTasksOnReturn)
    }
  })

  return {
    // constants
    ORDER_STEP,
    PRIORITY_OPTIONS,
    COLUMN_COLOR_OPTIONS,
    DEFAULT_FILTERS,
    BOARD_GROUP_OPTIONS,
    CLIENT_SCOPE_OPTIONS,
    TASK_SOURCE_OPTIONS,
    FIELD_DEFS,
    filterSwitchDefs,
    cardFieldSwitchDefs,
    // state
    viewMode,
    pageBootstrapping,
    activeBoardLoading,
    draggingTaskId,
    draggingColumnId,
    filters,
    tableSelectedRows,
    tableFocusCell,
    activeInlineTaskId,
    creatingCards,
    draftAddedFields,
    draftMenuOpen,
    draftFieldOpen,
    dragKind,
    dropTarget,
    projectSettingsOpen,
    columnSettingsOpen,
    taskEditorOpen,
    taskEditorMode,
    taskEditorWidth,
    settingsSaving,
    taskSaving,
    taskVideoDrafts,
    taskVideoSaving,
    taskVideoError,
    taskImageMaxBytes,
    taskVideoMaxBytes,
    taskVideoUploads,
    taskVideoItemDialogOpen,
    taskVideoPendingFileNames,
    taskVideoChecklistItems,
    legacyMigrationNotice: tasksWorkspace.legacyMigrationNotice,
    tasksErrorMessage: tasksWorkspace.errorMessage,
    projectSettingsDraft,
    columnDraft,
    taskDraft,
    // computed
    viewerUserType,
    canManageBoards,
    isPlatformAdmin,
    activeProject,
    projectOptions,
    clientOptions,
    clientOptionsForSettings,
    clientScopeSelectionInvalid,
    sourceProjectOptions,
    taskSourceSelectionInvalid,
    currentUserName,
    taskEditorCssVars,
    boardSchemaColumns,
    boardView,
    tableView,
    boardGroupBy,
    statuses,
    statusOptions,
    responsibleOptions,
    involvedOptions,
    typeOptions,
    involvedOptionsForResponsible,
    responsibleOptionsAvatar,
    involvedOptionsAvatar,
    clientOptionsAvatar,
    peopleMentionLabels,
    clientMentionLabels,
    taskMentionLabels,
    projectModel,
    projectTasks,
    filteredTasks,
    taskSearchActive,
    boardColumns,
    tableRows,
    projectCount,
    tableColumns,
    responsibleOpen,
    clientOpen,
    typeOpen,
    responsibleInnerOpen,
    clientInnerOpen,
    typeInnerOpen,
    activeFilterChips,
    hasAnyActiveFilter,
    // tracking
    startTracking,
    pauseTracking,
    stopTracking,
    isTracking,
    isRunning,
    getElapsedMs,
    formatElapsed,
    // presence
    presenceParticipants,
    presenceStatus,
    tasksRealtimeStatus,
    taskRelations,
    taskComments,
    focusPresenceField,
    blurPresenceField,
    presenceUsersForField,
    presenceFieldLabel,
    presenceDraftValue,
    isPresenceFieldLocked,
    focusTaskCardPresence,
    blurTaskCardPresence,
    boardPresenceUsersForTask,
    boardPresenceSummary,
    boardPresenceFieldLabel,
    boardPresenceDraftValue,
    isBoardPresenceFieldLocked,
    // functions
    setDraftFieldOpen,
    normalizeText,
    clampText,
    normalizeKey,
    dateLabel,
    dateLabelLong,
    priorityLabel,
    toPriority,
    columnColorClass,
    clientLabel,
    taskSort,
    fieldLabel,
    fieldSwitchValue,
    setFieldSwitch,
    hydrateProjectDraft,
    resetTaskDraft,
    openTaskEditor,
    ensureTasksWorkspaceReady,
    openTaskEditorById,
    openTaskEditorForRoadmapModule,
    openTaskById,
    closeTaskEditor,
    taskDraftTitleValue,
    updateTaskDraftTitle,
    taskDraftContentValue,
    updateTaskDraftContent,
    taskDraftStatusValue,
    updateTaskDraftStatus,
    taskDraftResponsibleValue,
    updateTaskDraftResponsible,
    taskDraftInvolvedValue,
    updateTaskDraftInvolved,
    taskDraftChecklistValue,
    updateTaskDraftChecklist,
    taskDraftClientIdValue,
    updateTaskDraftClientId,
    taskDraftDueDateValue,
    taskDraftDueEndDateValue,
    updateTaskDraftDueDate,
    updateTaskDraftDueEndDate,
    taskDraftPriorityValue,
    updateTaskDraftPriority,
    taskDraftTypeValue,
    updateTaskDraftType,
    saveTask,
    flushTaskDraftAutosave,
    onTaskVideoFiles,
    cancelTaskVideoUpload,
    confirmTaskVideoUpload,
    updateTaskVideoChecklistItem,
    removeTaskVideoDraft,
    reorderTaskVideoDrafts,
    taskCalendarMedia,
    taskMediaOrder,
    onCreateProject,
    saveProjectSettings,
    deleteProject,
    prepareColumnDraft,
    openColumnSettings,
    closeColumnSettings,
    saveColumnSettings,
    deleteColumn,
    createColumn,
    beginCreateTaskInColumn,
    beginCreateTaskInFirstColumn,
    cancelDraftCard,
    onDraftCardFocusOut,
    commitDraftCard,
    isDraftFieldVisible,
    draftAvailableFields,
    addDraftField,
    clearFilters,
    labelFor,
    toggleArchive,
    deleteTask,
    deleteCurrentDraftTask,
    onDragStart,
    onDragEnd,
    onDropColumn,
    onDropCard,
    markDropTarget,
    onColumnDragStart,
    onColumnDragEnd,
    onDropColumnHeader,
    updateTaskInline,
    taskCardTitleValue,
    updateTaskCardTitle,
    onCardFocusOut,
    isCardFieldVisible,
    isModalFieldVisible,
    hideColumn,
    showAllColumns,
    toggleAggregation,
    deleteTasksInColumn,
    createTableTask,
    onTableCellUpdate,
    onTableRowAction,
    setTaskEditorMode,
    syncClientFilter,
    groupOptionsFor,
    updateProjectView,
  }
}

export type TasksPageContext = ReturnType<typeof useTasksPageContext>
