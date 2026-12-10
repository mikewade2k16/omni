import { computed, ref, type Ref } from 'vue'
import type {
  OmniFunnelConfig,
  OmniFunnelField,
  OmniFunnelStage,
  OmniFunnelStageKind,
} from '~/domain/omnichannel/config-types'
import {
  FUNNEL_LIMITS,
  allFunnelFieldKeys,
  funnelConfigFromVersion,
  funnelConfigProblem,
  funnelKeyFromLabel,
  newFunnelField,
  newFunnelStage,
} from '~/domain/omnichannel/funnel'

// Rascunho do funil no editor. Etapas ficam em ordem "em andamento" e depois encerramentos.
// Chaves ja publicadas (savedKeys) nao mudam ao renomear: cards existentes apontam para elas.
export function useFunnelDraft(savedKeys: Ref<string[]>) {
  const draft = ref<OmniFunnelConfig>(funnelConfigFromVersion({}))
  const dirty = ref(false)
  const saved = computed(() => new Set(savedKeys.value))
  const problem = computed(() => funnelConfigProblem(draft.value))
  const openStages = computed(() => indexed().filter((item) => item.stage.kind === 'open'))
  const closedStages = computed(() => indexed().filter((item) => item.stage.kind !== 'open'))
  const lostStages = computed(() => draft.value.stages.filter((stage) => stage.kind === 'lost'))

  function indexed() {
    return draft.value.stages.map((stage, index) => ({ stage, index }))
  }

  function reset(cfg: unknown): void {
    draft.value = funnelConfigFromVersion(cfg)
    dirty.value = false
  }

  function update(mutate: (cfg: OmniFunnelConfig) => void): void {
    const next = JSON.parse(JSON.stringify(draft.value)) as OmniFunnelConfig
    mutate(next)
    const open = next.stages.filter((stage) => stage.kind === 'open')
    next.stages = [...open, ...next.stages.filter((stage) => stage.kind !== 'open')]
    draft.value = next
    dirty.value = true
  }

  function replace(cfg: OmniFunnelConfig): void {
    update((current) => Object.assign(current, JSON.parse(JSON.stringify(cfg))))
  }

  function addStage(kind: OmniFunnelStageKind): void {
    if (draft.value.stages.length >= FUNNEL_LIMITS.stages) return
    update((cfg) => {
      const stage = newFunnelStage(cfg, kind === 'open' ? 'Nova etapa' : 'Perdido por outro motivo')
      stage.kind = kind
      cfg.stages.push(stage)
    })
  }

  function removeStage(index: number): void {
    update((cfg) => {
      const [removed] = cfg.stages.splice(index, 1)
      if (removed && cfg.inactivityStageKey === removed.key) cfg.inactivityStageKey = ''
    })
  }

  // Reordena so entre etapas em andamento (encerramentos ficam sempre no fim).
  function moveStage(from: number, to: number): void {
    if (from === to) return
    update((cfg) => {
      const [stage] = cfg.stages.splice(from, 1)
      if (stage) cfg.stages.splice(to, 0, stage)
    })
  }

  function patchStage(index: number, patch: Partial<OmniFunnelStage>): void {
    update((cfg) => {
      const stage = cfg.stages[index]
      if (!stage) return
      Object.assign(stage, patch)
      if (patch.name !== undefined && !saved.value.has(stage.key)) {
        const others = cfg.stages.filter((_, i) => i !== index).map((s) => s.key)
        stage.key = funnelKeyFromLabel(patch.name, others)
      }
    })
  }

  function addField(stageIndex: number): void {
    update((cfg) => {
      cfg.stages[stageIndex]?.extract.push(newFunnelField(cfg))
    })
  }

  function patchField(stageIndex: number, fieldIndex: number, patch: Partial<OmniFunnelField>): void {
    update((cfg) => {
      const field = cfg.stages[stageIndex]?.extract[fieldIndex]
      if (!field) return
      Object.assign(field, patch)
      if (patch.label !== undefined && !saved.value.has(field.key)) {
        const others = allFunnelFieldKeys(cfg).filter((key) => key !== field.key)
        field.key = funnelKeyFromLabel(patch.label, others)
      }
    })
  }

  function removeField(stageIndex: number, fieldIndex: number): void {
    update((cfg) => {
      cfg.stages[stageIndex]?.extract.splice(fieldIndex, 1)
    })
  }

  function setObjection(index: number, patch: { objection?: string; response?: string }): void {
    update((cfg) => {
      if (index >= cfg.objections.length) cfg.objections.push({ objection: '', response: '' })
      Object.assign(cfg.objections[index]!, patch)
    })
  }

  function removeObjection(index: number): void {
    update((cfg) => {
      cfg.objections.splice(index, 1)
    })
  }

  function setInactivity(hours: number, stageKey?: string): void {
    update((cfg) => {
      cfg.inactivityHours = Math.max(0, Math.min(FUNNEL_LIMITS.inactivityHours, Math.round(hours || 0)))
      if (stageKey !== undefined) cfg.inactivityStageKey = stageKey
      if (cfg.inactivityHours > 0 && !cfg.inactivityStageKey) {
        cfg.inactivityStageKey = cfg.stages.find((s) => s.kind === 'lost')?.key || ''
      }
    })
  }

  function setEnabled(enabled: boolean): void {
    update((cfg) => {
      cfg.enabled = enabled
    })
  }

  return {
    draft,
    dirty,
    problem,
    openStages,
    closedStages,
    lostStages,
    reset,
    replace,
    addStage,
    removeStage,
    moveStage,
    patchStage,
    addField,
    patchField,
    removeField,
    setObjection,
    removeObjection,
    setInactivity,
    setEnabled,
  }
}
