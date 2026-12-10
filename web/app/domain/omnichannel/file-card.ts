// Cartao de arquivo do inbox no formato do WhatsApp: sigla do tipo, tom do icone e a linha
// "PDF • 398 B". Puro e testavel; as cores saem dos tokens do painel no componente.

export type FileCardTone =
  'pdf' | 'doc' | 'text' | 'sheet' | 'slide' | 'archive' | 'media' | 'generic'

export interface FileCardInfo {
  extension: string // sigla em maiusculas ("PDF", "DOCX"); vazia quando desconhecida
  tone: FileCardTone
  sizeLabel: string // "398 B", "12 KB", "1,4 MB"; vazio sem tamanho
  detail: string // "PDF • 398 B"
}

const TONE_BY_EXTENSION: Record<string, FileCardTone> = {
  pdf: 'pdf',
  doc: 'doc',
  docx: 'doc',
  odt: 'doc',
  rtf: 'doc',
  txt: 'text',
  md: 'text',
  json: 'text',
  xml: 'text',
  xls: 'sheet',
  xlsx: 'sheet',
  ods: 'sheet',
  csv: 'sheet',
  ppt: 'slide',
  pptx: 'slide',
  odp: 'slide',
  key: 'slide',
  zip: 'archive',
  rar: 'archive',
  '7z': 'archive',
  gz: 'archive',
  tar: 'archive',
  mp4: 'media',
  mov: 'media',
  webm: 'media',
  mkv: 'media',
  avi: 'media',
  mp3: 'media',
  ogg: 'media',
  wav: 'media',
  m4a: 'media',
  opus: 'media',
  jpg: 'media',
  jpeg: 'media',
  png: 'media',
  webp: 'media',
  gif: 'media',
  heic: 'media',
}

const EXTENSION_BY_MIME: Record<string, string> = {
  'application/pdf': 'pdf',
  'application/msword': 'doc',
  'application/vnd.openxmlformats-officedocument.wordprocessingml.document': 'docx',
  'application/vnd.ms-excel': 'xls',
  'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet': 'xlsx',
  'application/vnd.ms-powerpoint': 'ppt',
  'application/vnd.openxmlformats-officedocument.presentationml.presentation': 'pptx',
  'application/zip': 'zip',
  'text/csv': 'csv',
  'text/plain': 'txt',
}

export function fileExtension(
  fileName: string | null | undefined,
  mimeType?: string | null,
): string {
  const name = String(fileName || '').trim()
  const dot = name.lastIndexOf('.')
  if (dot > 0 && dot < name.length - 1) {
    const ext = name.slice(dot + 1).toLowerCase()
    if (/^[a-z0-9]{1,5}$/.test(ext)) return ext
  }
  const mime = String(mimeType || '')
    .split(';')[0]!
    .trim()
    .toLowerCase()
  if (EXTENSION_BY_MIME[mime]) return EXTENSION_BY_MIME[mime]!
  const subtype = mime.split('/')[1] || ''
  return /^[a-z0-9]{1,5}$/.test(subtype) ? subtype : ''
}

// Tamanho como o WhatsApp mostra: B ate 1 KB, KB inteiro, MB/GB com uma casa (virgula pt-BR).
export function formatFileCardSize(bytes: number | null | undefined): string {
  if (typeof bytes !== 'number' || !Number.isFinite(bytes) || bytes <= 0) return ''
  if (bytes < 1000) return `${Math.round(bytes)} B`
  if (bytes < 1000 * 1000) return `${Math.round(bytes / 1000)} KB`
  const oneDecimal = (value: number) => value.toFixed(1).replace('.', ',').replace(/,0$/, '')
  if (bytes < 1000 * 1000 * 1000) return `${oneDecimal(bytes / (1000 * 1000))} MB`
  return `${oneDecimal(bytes / (1000 * 1000 * 1000))} GB`
}

export function describeFileCard(
  fileName: string | null | undefined,
  mimeType: string | null | undefined,
  sizeBytes: number | null | undefined,
): FileCardInfo {
  const ext = fileExtension(fileName, mimeType)
  const extension = ext.toUpperCase()
  const sizeLabel = formatFileCardSize(sizeBytes)
  return {
    extension,
    tone: TONE_BY_EXTENSION[ext] ?? 'generic',
    sizeLabel,
    detail: [extension, sizeLabel].filter(Boolean).join(' • '),
  }
}
