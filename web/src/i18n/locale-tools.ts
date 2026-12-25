// eflow: 语言文件的纯函数工具（不碰文件系统），供 locales.test.ts 与 web/scripts 下的
// i18n-add / i18n-sort / sync-i18n 共用。改排序或占位符规则时两边一起生效。

/** 前端支持的 6 种语言；en 是 key 基准，也是运行时 fallback。 */
export const LOCALE_CODES = ['en', 'zh', 'fr', 'ja', 'ru', 'vi'] as const
export type LocaleCode = (typeof LOCALE_CODES)[number]
export const BASE_LOCALE: LocaleCode = 'en'

export type Translation = Record<string, string>

const BOM = new RegExp('^' + String.fromCharCode(0xfeff))
const collator = new Intl.Collator('en')
const INDEX_KEY = /^(?:0|[1-9]\d*)$/

export function stripBom(raw: string): string {
  return raw.replace(BOM, '')
}

/**
 * 语言文件 key 的排序：与上游 e2321a5a9 一致，按 localeCompare 排；纯数字 key 按数值排在最前
 * （JS 对象本来就会把它们放最前）。localeCompare 认为相等的再按码点比，保证结果确定。
 */
export function compareKeys(a: string, b: string): number {
  const ai = INDEX_KEY.test(a)
  const bi = INDEX_KEY.test(b)
  if (ai || bi) {
    if (ai && bi) return Number(a) - Number(b)
    return ai ? -1 : 1
  }
  const c = collator.compare(a, b)
  if (c !== 0) return c
  if (a === b) return 0
  return a < b ? -1 : 1
}

/** 返回第一处逆序的位置（后一个 key 的下标），全部有序时返回 -1。 */
export function firstUnsorted(keys: readonly string[]): number {
  for (let i = 1; i < keys.length; i++) {
    if (compareKeys(keys[i - 1], keys[i]) > 0) return i
  }
  return -1
}

/**
 * 按原始文本扫出 "translation" 对象里的全部 key（含重复）。JSON.parse 会静默吞掉重复 key，
 * 所以查重必须看原文。语言文件结构固定为 { "translation": { "key": "value", ... } }。
 */
export function scanTranslationKeys(raw: string): string[] {
  const text = stripBom(raw)
  let i = 0
  const keys: string[] = []
  const ws = () => {
    while (i < text.length && /\s/.test(text[i])) i++
  }
  const expect = (ch: string) => {
    ws()
    if (text[i] !== ch) throw new Error(`expected ${ch} at offset ${i}`)
    i++
  }
  const readString = (): string => {
    ws()
    if (text[i] !== '"') throw new Error(`expected string at offset ${i}`)
    const start = i++
    while (i < text.length && text[i] !== '"') i += text[i] === '\\' ? 2 : 1
    i++
    return JSON.parse(text.slice(start, i)) as string
  }
  const readObject = (onMember: (key: string) => void) => {
    expect('{')
    ws()
    if (text[i] === '}') {
      i++
      return
    }
    for (;;) {
      const k = readString()
      expect(':')
      onMember(k)
      ws()
      if (text[i] !== ',') break
      i++
    }
    expect('}')
  }
  const skipValue = (): void => {
    ws()
    const ch = text[i]
    if (ch === '"') {
      readString()
      return
    }
    if (ch === '{') {
      readObject(() => skipValue())
      return
    }
    if (ch === '[') {
      i++
      ws()
      if (text[i] === ']') {
        i++
        return
      }
      for (;;) {
        skipValue()
        ws()
        if (text[i] !== ',') break
        i++
      }
      expect(']')
      return
    }
    const m = /^(?:-?\d[\d.eE+-]*|true|false|null)/.exec(text.slice(i, i + 64))
    if (!m) throw new Error(`unexpected token at offset ${i}`)
    i += m[0].length
  }
  readObject((top) => {
    ws()
    if (top === 'translation' && text[i] === '{') {
      readObject((k) => {
        keys.push(k)
        skipValue()
      })
    } else {
      skipValue()
    }
  })
  return keys
}

export function duplicateKeys(raw: string): string[] {
  const seen = new Set<string>()
  const dup = new Set<string>()
  for (const k of scanTranslationKeys(raw)) {
    if (seen.has(k)) dup.add(k)
    seen.add(k)
  }
  return [...dup]
}

/** 与历史文件一致的格式：2 空格缩进、不转义非 ASCII、末尾换行。 */
export function serializeLocale(translation: Translation): string {
  return JSON.stringify({ translation }, null, 2) + '\n'
}

export function sortTranslation(translation: Translation): Translation {
  const out: Translation = {}
  for (const k of Object.keys(translation).sort(compareKeys)) out[k] = translation[k]
  return out
}

/**
 * 插入新 key 且不打乱原有顺序：每个新 key 放在第一个比它大的 key 前面。
 * 文件已排序时结果仍然有序；未排序时只影响新 key 自己的位置。
 */
export function insertKeys(
  translation: Translation,
  entries: ReadonlyArray<readonly [string, string]>
): Translation {
  const pending = [...entries].sort((a, b) => compareKeys(a[0], b[0]))
  const out: Translation = {}
  let p = 0
  for (const k of Object.keys(translation)) {
    while (p < pending.length && compareKeys(pending[p][0], k) < 0) {
      out[pending[p][0]] = pending[p][1]
      p++
    }
    out[k] = translation[k]
  }
  for (; p < pending.length; p++) out[pending[p][0]] = pending[p][1]
  return out
}

const PLACEHOLDER = /\{\{\s*([^{}]+?)\s*\}\}/g

/** {{x}} / {{ x, format }} 占位符，去空白后排序，用于各语言之间比对。 */
export function placeholders(value: unknown): string[] {
  if (typeof value !== 'string') return []
  return [...value.matchAll(PLACEHOLDER)]
    .map((m) => m[1].replace(/\s+/g, ''))
    .sort()
}

export function samePlaceholders(a: unknown, b: unknown): boolean {
  const x = placeholders(a)
  const y = placeholders(b)
  return x.length === y.length && x.every((v, i) => v === y[i])
}

/** 值和英文一字不差、去掉占位符后还含有英文单词：疑似没翻译（品牌名等靠基线放行）。 */
export function looksUntranslated(enValue: unknown, value: unknown): boolean {
  if (typeof value !== 'string' || value !== enValue) return false
  return /[A-Za-z]{3,}/.test(value.replace(PLACEHOLDER, ' '))
}

const KANA = /[\p{Script=Hiragana}\p{Script=Katakana}]/u
const HAN = /\p{Script=Han}/u

/** ja 译文与 zh 一字不差且不含假名：多半是把简体中文贴进了日文。 */
export function jaSameAsZh(ja: unknown, zh: unknown): boolean {
  return (
    typeof ja === 'string' && ja === zh && HAN.test(ja) && !KANA.test(ja)
  )
}

/** 翻译里不该出现的残留：机翻弄坏的占位符、空串。返回问题描述，没有问题返回 null。 */
export function valueProblem(value: unknown): string | null {
  if (typeof value !== 'string') return 'not a string'
  if (value.trim() === '') return 'empty'
  if (/__\s*PH_/.test(value)) return 'broken placeholder (__PH_)'
  return null
}

/**
 * “没翻译”基线（web/src/i18n/untranslated-baseline.json）：只许减少。
 * sameAsEn：各语言里允许与英文一字不差的 key（品牌名、协议名、模型名等本该原样的）；
 * jaSameAsZh：ja 里允许与 zh 一字不差且不含假名的 key（如「停止」这类日中同形词）。
 */
export interface UntranslatedBaseline {
  sameAsEn: Partial<Record<LocaleCode, string[]>>
  jaSameAsZh: string[]
}

export function findSameAsEn(en: Translation, tr: Translation): string[] {
  return Object.keys(tr).filter((k) => looksUntranslated(en[k], tr[k]))
}

export function findJaSameAsZh(ja: Translation, zh: Translation): string[] {
  return Object.keys(ja).filter((k) => jaSameAsZh(ja[k], zh[k]))
}

/** 按当前语言文件算出的基线（与旧基线取交集即“只减不增”）。 */
export function computeBaseline(
  all: Record<LocaleCode, Translation>
): UntranslatedBaseline {
  const sameAsEn: Partial<Record<LocaleCode, string[]>> = {}
  for (const l of LOCALE_CODES) {
    if (l === BASE_LOCALE) continue
    sameAsEn[l] = findSameAsEn(all[BASE_LOCALE], all[l]).sort(compareKeys)
  }
  return {
    sameAsEn,
    jaSameAsZh: findJaSameAsZh(all.ja, all.zh).sort(compareKeys),
  }
}
