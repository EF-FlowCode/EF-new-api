// eflow 私改：语言文件体检 + 排序。不再用英文补缺：缺了就如实报告缺失数并以退出码 1 结束。
// 只在 Docker 里运行：scripts/docker-check.sh i18n-sync [--prune-baseline]
//
// 做的事：
//   1. 以 en.json 为 key 基准，逐语言统计缺失 / 多余 key、占位符不一致、空值或损坏值、重复 key、
//      与英文一字不差的“疑似没翻译”（以及 ja 与 zh 一字不差）及其中不在基线里的新增条目；
//   2. 把 6 个文件按 key 排序（不增删任何 key 和译文）；
//   3. 明细写到 src/i18n/locales/_reports/（已 gitignore，不提交），没有问题的语言删掉旧报告。
// --prune-baseline：把 untranslated-baseline.json 里已经翻译掉的条目删掉（只减不增）。
// --report-only：只出报告，不排序、不改语言文件。
// 基线文件不存在时可以用 --init-baseline 按当前状态生成一次。
import fs from 'node:fs'
import path from 'node:path'
import {
  BASE_LOCALE,
  LOCALE_CODES,
  compareKeys,
  computeBaseline,
  duplicateKeys,
  localesDir,
  readAllLocales,
  samePlaceholders,
  sortTranslation,
  valueProblem,
  writeLocales,
} from './i18n-locales.mjs'

const args = new Set(process.argv.slice(2))
const dir = localesDir()
const reportsDir = path.join(dir, '_reports')
const baselineFile = path.resolve('src/i18n/untranslated-baseline.json')

const loaded = readAllLocales(dir)
const all = Object.fromEntries(LOCALE_CODES.map((l) => [l, loaded[l].translation]))
const en = all[BASE_LOCALE]

let baseline = null
if (fs.existsSync(baselineFile)) {
  baseline = JSON.parse(fs.readFileSync(baselineFile, 'utf8'))
} else if (!args.has('--init-baseline')) {
  console.warn(`baseline not found: ${path.relative(process.cwd(), baselineFile)}`)
}
const current = computeBaseline(all)

const summary = { base: `${BASE_LOCALE}.json`, keys: Object.keys(en).length, locales: {} }
let failed = false
fs.mkdirSync(reportsDir, { recursive: true })

for (const l of LOCALE_CODES) {
  const tr = all[l]
  const missing = Object.keys(en).filter((k) => !(k in tr))
  const extras = Object.keys(tr).filter((k) => !(k in en))
  const placeholderMismatch = Object.keys(tr).filter((k) => k in en && !samePlaceholders(tr[k], en[k]))
  const badValues = Object.keys(tr).filter((k) => valueProblem(tr[k]))
  const duplicates = duplicateKeys(loaded[l].raw)
  const sameAsEn = l === BASE_LOCALE ? [] : current.sameAsEn[l]
  const allowed = new Set(baseline?.sameAsEn?.[l] ?? [])
  const newSameAsEn = sameAsEn.filter((k) => !allowed.has(k))
  const jaZh = l === 'ja' ? current.jaSameAsZh : []
  const allowedJaZh = new Set(baseline?.jaSameAsZh ?? [])
  const newJaZh = jaZh.filter((k) => !allowedJaZh.has(k))

  const hardFail = missing.length + extras.length + placeholderMismatch.length + badValues.length + duplicates.length
  if (hardFail) failed = true
  summary.locales[l] = {
    keys: Object.keys(tr).length,
    missingCount: missing.length,
    extrasCount: extras.length,
    placeholderMismatchCount: placeholderMismatch.length,
    badValueCount: badValues.length,
    duplicateCount: duplicates.length,
    sameAsEnCount: sameAsEn.length,
    sameAsEnNotInBaseline: newSameAsEn.length,
    ...(l === 'ja' ? { jaSameAsZhCount: jaZh.length, jaSameAsZhNotInBaseline: newJaZh.length } : {}),
  }

  const detailFile = path.join(reportsDir, `${l}.json`)
  const detail = {
    missing,
    extras: Object.fromEntries(extras.map((k) => [k, tr[k]])),
    placeholderMismatch: Object.fromEntries(placeholderMismatch.map((k) => [k, { en: en[k], [l]: tr[k] }])),
    badValues: Object.fromEntries(badValues.map((k) => [k, tr[k]])),
    duplicates,
    sameAsEnNotInBaseline: Object.fromEntries(newSameAsEn.map((k) => [k, tr[k]])),
    ...(l === 'ja' ? { jaSameAsZhNotInBaseline: Object.fromEntries(newJaZh.map((k) => [k, tr[k]])) } : {}),
  }
  const hasDetail = Object.values(detail).some((v) => (Array.isArray(v) ? v.length : Object.keys(v).length))
  if (hasDetail) fs.writeFileSync(detailFile, JSON.stringify(detail, null, 2) + '\n', 'utf8')
  else if (fs.existsSync(detailFile)) fs.rmSync(detailFile)
}

// 旧版脚本留下的报告文件名，清掉免得误读。
for (const name of fs.readdirSync(reportsDir)) {
  if (name.endsWith('.untranslated.json')) fs.rmSync(path.join(reportsDir, name))
}
fs.writeFileSync(path.join(reportsDir, '_sync-report.json'), JSON.stringify(summary, null, 2) + '\n', 'utf8')

// 排序写回（不补任何 key）；--report-only 时只出报告、不动语言文件。
if (!args.has('--report-only')) {
  writeLocales(Object.fromEntries(LOCALE_CODES.map((l) => [l, sortTranslation(all[l])])), dir)
}

const writeBaseline = (b) =>
  fs.writeFileSync(baselineFile, JSON.stringify(b, null, 2) + '\n', 'utf8')
if (args.has('--init-baseline') && !baseline) {
  writeBaseline(current)
  console.log(`baseline created: ${path.relative(process.cwd(), baselineFile)}`)
} else if (args.has('--prune-baseline') && baseline) {
  const pruned = { sameAsEn: {}, jaSameAsZh: [] }
  for (const [l, keys] of Object.entries(baseline.sameAsEn ?? {})) {
    const now = new Set(current.sameAsEn[l] ?? [])
    pruned.sameAsEn[l] = keys.filter((k) => now.has(k)).sort(compareKeys)
  }
  const nowJa = new Set(current.jaSameAsZh)
  pruned.jaSameAsZh = (baseline.jaSameAsZh ?? []).filter((k) => nowJa.has(k)).sort(compareKeys)
  writeBaseline(pruned)
  console.log('baseline pruned (only entries still untranslated are kept)')
}

console.table(summary.locales)
console.log(`report: ${path.relative(process.cwd(), reportsDir)}`)
if (failed) {
  console.error('i18n sync: locale files are incomplete or inconsistent (see report); nothing was filled in.')
  process.exitCode = 1
}
