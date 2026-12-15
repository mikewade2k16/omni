<script setup lang="ts">
import type { CatalogStore } from '~/domain/omnichannel/playbook'

// Perfil da loja do catalogo. O atendente-vendedor e o mesmo para qualquer loja (fica no
// cerebro); estes campos dizem de QUE loja se trata. Campo vazio fica fora do prompt.
const store = defineModel<CatalogStore>({ required: true })
defineProps<{ disabled?: boolean }>()

const FIELDS: { key: keyof CatalogStore; label: string; placeholder: string; long?: boolean }[] = [
  { key: 'name', label: 'Nome da loja', placeholder: 'ex.: Moto Center' },
  {
    key: 'attendant',
    label: 'Nome do atendente',
    placeholder: 'ex.: Bia (como a IA se apresenta)',
  },
  { key: 'segment', label: 'O que vende', placeholder: 'ex.: motos Royal Enfield e de entrada' },
  { key: 'tone', label: 'Tom de voz', placeholder: 'ex.: próximo e animado, sem gírias' },
  { key: 'payment', label: 'Pagamento', placeholder: 'ex.: Pix, cartão em até 12x, financiamento' },
  {
    key: 'delivery',
    label: 'Entrega',
    placeholder: 'ex.: retirada na loja ou entrega em 3 dias úteis',
  },
  { key: 'warranty', label: 'Garantia e trocas', placeholder: 'ex.: 3 anos de fábrica' },
  { key: 'hours', label: 'Horário', placeholder: 'ex.: seg a sáb, 9h às 18h' },
  {
    key: 'differentials',
    label: 'Diferenciais',
    placeholder: 'ex.: revisão grátis, test ride',
    long: true,
  },
  {
    key: 'notes',
    label: 'Outras informações',
    placeholder: 'endereço, políticas, avisos',
    long: true,
  },
]
</script>

<template>
  <fieldset class="cfg-store">
    <legend class="calendar-config__field-label">Perfil da loja</legend>
    <p class="calendar-config__hint">
      O atendente-vendedor é o mesmo para toda loja; estes dados dizem de qual loja se trata.
      Escolher este catálogo no agente ou no simulador é escolher esta loja.
    </p>
    <div class="calendar-config__grid2">
      <label
        v-for="field in FIELDS"
        :key="field.key"
        class="calendar-config__field"
        :class="{ 'cfg-store__long': field.long }"
      >
        <span class="calendar-config__field-label">{{ field.label }}</span>
        <textarea
          v-if="field.long"
          v-model="store[field.key]"
          class="calendar-config__input calendar-config__textarea"
          :placeholder="field.placeholder"
          :disabled="disabled"
          maxlength="600"
        ></textarea>
        <input
          v-else
          v-model="store[field.key]"
          class="calendar-config__input"
          :placeholder="field.placeholder"
          :disabled="disabled"
          :maxlength="field.key === 'name' ? 80 : 600"
        />
      </label>
    </div>
  </fieldset>
</template>

<style scoped>
.cfg-store {
  display: grid;
  gap: 0.4rem;
  margin: 0;
  padding: 0.6rem 0.7rem;
  border: 1px solid rgb(var(--border) / 0.6);
  border-radius: var(--radius-sm);
}

.cfg-store__long {
  grid-column: 1 / -1;
}
</style>
