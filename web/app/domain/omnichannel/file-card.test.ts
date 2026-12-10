import { describe, expect, it } from 'vitest'
import { describeFileCard, fileExtension, formatFileCardSize } from './file-card'

describe('file-card', () => {
  it('monta a linha como o WhatsApp', () => {
    expect(describeFileCard('documento.pdf', 'application/pdf', 398)).toEqual({
      extension: 'PDF',
      tone: 'pdf',
      sizeLabel: '398 B',
      detail: 'PDF • 398 B',
    })
    expect(describeFileCard('planilha.csv', 'text/csv', 12_400).detail).toBe('CSV • 12 KB')
    expect(describeFileCard('planilha.csv', null, null).tone).toBe('sheet')
    expect(describeFileCard('texto.txt', 'text/plain', 44).tone).toBe('text')
  })

  it('cai para o mime quando o nome nao tem extensao', () => {
    expect(
      fileExtension(
        'arquivo',
        'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
      ),
    ).toBe('docx')
    expect(fileExtension('', 'text/plain; charset=utf-8')).toBe('txt')
    expect(describeFileCard('sem-tipo', null, null)).toMatchObject({
      extension: '',
      tone: 'generic',
      detail: '',
    })
  })

  it('formata tamanhos', () => {
    expect(formatFileCardSize(0)).toBe('')
    expect(formatFileCardSize(999)).toBe('999 B')
    expect(formatFileCardSize(1_460_000)).toBe('1,5 MB')
    expect(formatFileCardSize(2_000_000)).toBe('2 MB')
  })
})
