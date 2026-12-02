import { readonly, ref } from 'vue'
import english from './locales/en'

export type Locale = 'zh-CN' | 'en'

const preferenceKey = 'boltcode:locale'
const selected = ref<Locale>(readLocale())
export const locale = readonly(selected)

function readLocale(): Locale {
  try {
    return localStorage.getItem(preferenceKey) === 'en' ? 'en' : 'zh-CN'
  } catch {
    return 'zh-CN'
  }
}

export function setLocale(value: Locale) {
  selected.value = value
  document.documentElement.lang = value
  try {
    localStorage.setItem(preferenceKey, value)
  } catch {
    // The current window can still use the selected language.
  }
}

export function t(message: string, ...values: (string | number)[]): string {
  const text = selected.value === 'en' && Object.hasOwn(english, message) ? english[message]! : message
  return values.length ? text.replace(/\{(\d+)\}/g, (match, index) => String(values[Number(index)] ?? match)) : text
}

export function formatDate(value: string) {
  return new Date(value).toLocaleString(selected.value)
}

// Workbench events can carry a heading followed by a saved verdict or log.
export function translateNotice(message: string) {
  const translated = t(message)
  if (translated !== message || selected.value !== 'en') return translated

  const check = /^快照验证完成 · (\d+) 项通过(?: · (\d+) 项未通过)?$/.exec(message)
  if (check) return check[2]
    ? t('快照验证完成 · {0} 项通过 · {1} 项未通过', check[1]!, check[2])
    : t('快照验证完成 · {0} 项通过', check[1]!)

  const separator = message.indexOf(' · ')
  if (separator < 0) return message
  const heading = message.slice(0, separator)
  const localized = t(heading)
  return localized === heading ? message : localized + ' · ' + t(message.slice(separator + 3))
}
