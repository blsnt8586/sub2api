import { useI18n } from 'vue-i18n'
import type { Guardian } from '@/api/cyberShrine'
import { anthology } from './anthology'

interface ShrineVerse {
  text: string
  seal?: string
  source?: string
}

// Both the scroll and the ledger must resolve a receipt to the same original text.
export function useShrineVerse() {
  const { t, te } = useI18n()
  return (guardian: Guardian, fortune: number): ShrineVerse => {
    const verse = anthology[guardian]?.[fortune]
    if (verse) return verse

    // Older receipts contain localized sayings (0–3) or poems with seals (4–11).
    const key = `shrine.${guardian}.fortunes.f${fortune}`
    if (!te(key)) return { text: t('shrine.records.unknownFortune', { id: fortune }) }
    const title = `shrine.${guardian}.titles.f${fortune}`
    return { text: t(key), seal: te(title) ? t(title) : undefined }
  }
}
