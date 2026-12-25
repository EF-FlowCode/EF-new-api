// eflow: 语言文件完整性检查，随 scripts/docker-check.sh web 的 bun test 自动运行。
// 失败项：6 种语言 key 集合不一致、重复 key、文件未按 key 排序、占位符不一致、空值或损坏值、代码里 t('字面量') 未登记、
// 新增“与英文一字不差”（或 ja 与 zh 一字不差）且不在基线里的条目。死 key 只出报告，不让检查失败。
// 语言文件只能经 scripts/docker-check.sh i18n-add 写入；基线只许减少（i18n-sync --prune-baseline）。
import assert from 'node:assert/strict'
import { mkdirSync, readFileSync, readdirSync, writeFileSync } from 'node:fs'
import path from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import {
  BASE_LOCALE,
  LOCALE_CODES,
  duplicateKeys,
  findJaSameAsZh,
  findSameAsEn,
  firstUnsorted,
  placeholders,
  samePlaceholders,
  scanTranslationKeys,
  stripBom,
  valueProblem,
  type LocaleCode,
  type Translation,
  type UntranslatedBaseline,
} from './locale-tools'
import { STATIC_I18N_KEYS } from './static-keys'
import baselineJson from './untranslated-baseline.json'

const SRC_DIR = fileURLToPath(new URL('..', import.meta.url))
const baseline = baselineJson as UntranslatedBaseline

const raw = {} as Record<LocaleCode, string>
const all = {} as Record<LocaleCode, Translation>
for (const l of LOCALE_CODES) {
  raw[l] = readFileSync(new URL(`./locales/${l}.json`, import.meta.url), 'utf8')
  all[l] = (
    JSON.parse(stripBom(raw[l])) as { translation: Translation }
  ).translation
}
const en = all[BASE_LOCALE]

test('usage timestamps and timing metrics have different headers', () => {
  for (const locale of LOCALE_CODES) {
    assert.notEqual(all[locale].Time, all[locale].Timing, locale)
  }
})

function preview(items: string[], max = 20): string {
  const head = items.slice(0, max).map((s) => `  - ${JSON.stringify(s)}`)
  if (items.length > max) head.push(`  ... and ${items.length - max} more`)
  return head.join('\n')
}

const FIX_HINT =
  '用 scripts/docker-check.sh i18n-add 一次写全 6 种语言（见 docs/development/translation-glossary.6lang.md）'

function sourceFiles(dir: string, out: string[] = []): string[] {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      if (entry.name === 'node_modules' || entry.name === 'locales') continue
      sourceFiles(full, out)
    } else if (
      /\.(ts|tsx)$/.test(entry.name) &&
      !/\.test\.tsx?$/.test(entry.name) &&
      entry.name !== 'routeTree.gen.ts'
    ) {
      out.push(full)
    }
  }
  return out
}

function unescapeJs(s: string): string {
  return s.replace(
    /\\(u\{[0-9a-fA-F]+\}|u[0-9a-fA-F]{4}|x[0-9a-fA-F]{2}|[\s\S])/g,
    (_m, e: string) => {
      if (e[0] === 'u' && e.length > 1) {
        return String.fromCodePoint(
          parseInt(e[1] === '{' ? e.slice(2, -1) : e.slice(1), 16)
        )
      }
      if (e[0] === 'x' && e.length > 1)
        return String.fromCharCode(parseInt(e.slice(1), 16))
      const map: Record<string, string> = { n: '\n', t: '\t', r: '\r' }
      return map[e] ?? e
    }
  )
}

// t('…') / i18n.t("…") / i18next.t(`…`)：第一个参数是单个字符串字面量的调用。
const T_CALL =
  /(?<![\w$.])(?:i18n(?:ext)?\.)?t\(\s*(['"`])((?:\\[\s\S]|(?!\1)[^\\])*?)\1\s*[,)]/g
// 源码里出现过的全部字符串字面量（用于死 key 报告）。
const STRING_LITERAL =
  /'((?:\\.|[^'\\\n])*)'|"((?:\\.|[^"\\\n])*)"|`((?:\\[\s\S]|[^`\\])*)`/g

const files = sourceFiles(SRC_DIR)
const usedKeys = new Map<string, string>()
const literals = new Set<string>()
for (const file of files) {
  const text = readFileSync(file, 'utf8')
  const rel = path.relative(SRC_DIR, file).replaceAll('\\', '/')
  for (const m of text.matchAll(T_CALL)) {
    if (m[1] === '`' && m[2].includes('${')) continue
    const key = unescapeJs(m[2])
    if (!usedKeys.has(key)) usedKeys.set(key, rel)
  }
  for (const m of text.matchAll(STRING_LITERAL)) {
    literals.add(unescapeJs(m[1] ?? m[2] ?? m[3] ?? ''))
  }
}

test('6 种语言的 key 集合与 en 完全一致', () => {
  const problems: string[] = []
  for (const l of LOCALE_CODES) {
    if (l === BASE_LOCALE) continue
    const missing = Object.keys(en).filter((k) => !(k in all[l]))
    const extra = Object.keys(all[l]).filter((k) => !(k in en))
    if (missing.length)
      problems.push(`${l}.json 缺 ${missing.length} 条：\n${preview(missing)}`)
    if (extra.length)
      problems.push(
        `${l}.json 比 en 多 ${extra.length} 条：\n${preview(extra)}`
      )
  }
  assert.equal(problems.length, 0, `${problems.join('\n')}\n${FIX_HINT}`)
})

test('语言文件里没有重复 key', () => {
  const problems = LOCALE_CODES.flatMap((l) =>
    duplicateKeys(raw[l]).map((k) => `${l}.json: ${JSON.stringify(k)}`)
  )
  assert.deepEqual(problems, [])
})

test('语言文件按 key 排序（不对就跑 scripts/docker-check.sh i18n-sort）', () => {
  const problems: string[] = []
  for (const l of LOCALE_CODES) {
    const keys = scanTranslationKeys(raw[l])
    const at = firstUnsorted(keys)
    if (at !== -1) {
      problems.push(
        `${l}.json: ${JSON.stringify(keys[at - 1])} 排在 ${JSON.stringify(keys[at])} 前面`
      )
    }
  }
  assert.deepEqual(problems, [])
})

test('每条译文的 {{占位符}} 与 en 一致，且不是空值或损坏值', () => {
  const problems: string[] = []
  for (const l of LOCALE_CODES) {
    for (const [k, v] of Object.entries(all[l])) {
      const bad = valueProblem(v)
      if (bad) problems.push(`${l}: ${JSON.stringify(k)} ${bad}`)
      else if (k in en && !samePlaceholders(v, en[k])) {
        problems.push(
          `${l}: ${JSON.stringify(k)} ${JSON.stringify(placeholders(v))} ≠ en ${JSON.stringify(placeholders(en[k]))}`
        )
      }
    }
  }
  assert.equal(problems.length, 0, preview(problems, 40))
})

test("代码里 t('…') 用到的 key 和 static-keys.ts 都登记在 en.json", () => {
  const missing = [...usedKeys]
    .filter(([k]) => !(k in en))
    .map(([k, file]) => `${k}  (${file})`)
  for (const k of STATIC_I18N_KEYS) {
    if (!(k in en)) missing.push(`${k}  (i18n/static-keys.ts)`)
  }
  assert.equal(
    missing.length,
    0,
    `未登记：\n${preview(missing, 40)}\n${FIX_HINT}`
  )
})

test('没有新增“与英文一字不差”的译文（基线只许减少）', () => {
  const problems: string[] = []
  let stale = 0
  for (const l of LOCALE_CODES) {
    if (l === BASE_LOCALE) continue
    const allowed = new Set(baseline.sameAsEn[l] ?? [])
    const found = findSameAsEn(en, all[l])
    const fresh = found.filter((k) => !allowed.has(k))
    if (fresh.length)
      problems.push(
        `${l}.json 新增 ${fresh.length} 条与英文相同：\n${preview(fresh)}`
      )
    const foundSet = new Set(found)
    stale += [...allowed].filter((k) => !foundSet.has(k)).length
  }
  const allowedJa = new Set(baseline.jaSameAsZh)
  const foundJa = findJaSameAsZh(all.ja, all.zh)
  const freshJa = foundJa.filter((k) => !allowedJa.has(k))
  if (freshJa.length)
    problems.push(
      `ja.json 新增 ${freshJa.length} 条与 zh 相同（像是贴了中文）：\n${preview(freshJa)}`
    )
  const foundJaSet = new Set(foundJa)
  stale += [...allowedJa].filter((k) => !foundJaSet.has(k)).length
  if (stale) {
    // eslint-disable-next-line no-console
    console.log(
      `[i18n] 基线里有 ${stale} 条已经翻译，可运行 scripts/docker-check.sh i18n-sync --prune-baseline 删掉`
    )
  }
  assert.equal(
    problems.length,
    0,
    `${problems.join('\n')}\n真要保留英文（品牌名、协议名等）时把 key 加进 web/src/i18n/untranslated-baseline.json 并说明理由`
  )
})

test('死 key 报告（只报告，不失败）', () => {
  const dead = Object.keys(en).filter((k) => !literals.has(k))
  const report = path.join(
    SRC_DIR,
    '..',
    'node_modules',
    '.cache',
    'i18n-report.json'
  )
  try {
    mkdirSync(path.dirname(report), { recursive: true })
    writeFileSync(
      report,
      JSON.stringify(
        { deadKeyCandidates: dead, usedKeys: Object.fromEntries(usedKeys) },
        null,
        2
      )
    )
  } catch {
    // 报告写不了不影响检查结果。
  }
  // eslint-disable-next-line no-console
  console.log(
    `[i18n] ${dead.length} 个 key 在 web/src 里找不到同文本字面量（可能是死 key，也可能来自后端或拼接），明细：node_modules/.cache/i18n-report.json`
  )
})
