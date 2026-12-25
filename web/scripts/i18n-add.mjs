// eflow: 语言文件唯一的写入入口。一次写入一个或多个 key 的 6 种语言，缺任何一种语言就整批拒绝。
// 只在 Docker 里运行：scripts/docker-check.sh i18n-add [--update|--remove] <patch.json>...
//
// 补丁格式：
//   新增（默认）：{ "英文 key": { "en": "...", "zh": "...", "fr": "...", "ja": "...", "ru": "...", "vi": "..." } }
//                 6 种语言必须齐全；key 已存在时整条覆盖（打印出来）。
//   --update     ：{ "英文 key": { "fr": "...", "ja": "..." } }  只改已有 key 的部分语言；key 必须在 6 个文件里都存在。
//   --remove     ：[ "英文 key", ... ]  从 6 个文件里删除；本来就没有的跳过。
//   --merge <base-dir> <their-dir>：把另一条分支相对共同祖先的语言文件改动（新增 / 删除 / 改值）合进来，
//                 两个目录里各放 6 个语言文件（见 docker-check.sh i18n-merge）。缺语言的新 key 不写入，
//                 列到 src/i18n/locales/_reports/i18n-merge-todo.json，补齐后再用新增模式写入。
// 通用选项：--dry-run 只校验不写文件。
// 写入规则：校验全部通过才落盘；新 key 插在第一个比它大的 key 前面，文件已排序时仍保持有序。
import fs from 'node:fs'
import path from 'node:path'
import {
  BASE_LOCALE,
  LOCALE_CODES,
  insertKeys,
  localesDir,
  placeholders,
  readAllLocales,
  samePlaceholders,
  stripBom,
  valueProblem,
  writeLocales,
} from './i18n-locales.mjs'

function usage(msg) {
  if (msg) console.error(`i18n-add: ${msg}`)
  console.error(
    'usage: bun scripts/i18n-add.mjs [--dry-run] [--update|--remove] <patch.json>...\n' +
      '       bun scripts/i18n-add.mjs [--dry-run] --merge <base-dir> <their-dir>'
  )
  process.exit(2)
}

const args = process.argv.slice(2)
let mode = 'add'
let dryRun = false
const files = []
for (let i = 0; i < args.length; i++) {
  const a = args[i]
  if (a === '--dry-run') dryRun = true
  else if (a === '--update') mode = 'update'
  else if (a === '--remove') mode = 'remove'
  else if (a === '--merge') mode = 'merge'
  else if (a.startsWith('--')) usage(`unknown option ${a}`)
  else files.push(a)
}
if (!files.length) usage('no input')
if (mode === 'merge' && files.length !== 2) usage('--merge needs <base-dir> <their-dir>')

const dir = localesDir()
const loaded = readAllLocales(dir)
const cur = Object.fromEntries(LOCALE_CODES.map((l) => [l, { ...loaded[l].translation }]))
const errors = []
const log = { added: [], updated: [], unchanged: [], removed: [], skipped: [] }
// 新 key 先攒着，最后按排序位置插入。
const pendingInsert = Object.fromEntries(LOCALE_CODES.map((l) => [l, []]))

function readJson(file) {
  try {
    return JSON.parse(stripBom(fs.readFileSync(file, 'utf8')))
  } catch (err) {
    errors.push(`${file}: ${err.message}`)
    return null
  }
}

function checkValue(key, locale, value, enValue) {
  const p = valueProblem(value)
  if (p) {
    errors.push(`${JSON.stringify(key)} [${locale}]: ${p}`)
    return
  }
  if (!samePlaceholders(value, enValue)) {
    errors.push(
      `${JSON.stringify(key)} [${locale}]: placeholders ${JSON.stringify(placeholders(value))} ≠ en ${JSON.stringify(placeholders(enValue))}`
    )
  }
}

function checkLocales(key, obj) {
  for (const l of Object.keys(obj)) {
    if (!LOCALE_CODES.includes(l)) errors.push(`${JSON.stringify(key)}: unknown locale "${l}"`)
  }
}

// 新增 / 覆盖：要求 6 种语言齐全。
function planAdd(patch, source) {
  const out = new Map()
  if (!patch || typeof patch !== 'object' || Array.isArray(patch)) {
    errors.push(`${source}: expected an object { key: { en, zh, fr, ja, ru, vi } }`)
    return out
  }
  for (const [key, vals] of Object.entries(patch)) {
    if (!vals || typeof vals !== 'object') {
      errors.push(`${JSON.stringify(key)}: value must be an object of 6 locales`)
      continue
    }
    checkLocales(key, vals)
    const missing = LOCALE_CODES.filter((l) => typeof vals[l] !== 'string' || vals[l].trim() === '')
    if (missing.length) {
      errors.push(`${JSON.stringify(key)}: missing ${missing.join(', ')} (all 6 locales are required)`)
      continue
    }
    for (const l of LOCALE_CODES) checkValue(key, l, vals[l], vals[BASE_LOCALE])
    out.set(key, vals)
  }
  return out
}

// 只改已有 key 的部分语言。
function planUpdate(patch, source) {
  const out = new Map()
  if (!patch || typeof patch !== 'object' || Array.isArray(patch)) {
    errors.push(`${source}: expected an object { key: { locale: value } }`)
    return out
  }
  for (const [key, vals] of Object.entries(patch)) {
    checkLocales(key, vals ?? {})
    const absent = LOCALE_CODES.filter((l) => !(key in cur[l]))
    if (absent.length) {
      errors.push(`${JSON.stringify(key)}: --update needs an existing key, absent in ${absent.join(', ')}`)
      continue
    }
    const enValue = vals[BASE_LOCALE] ?? cur[BASE_LOCALE][key]
    for (const [l, v] of Object.entries(vals)) checkValue(key, l, v, enValue)
    out.set(key, vals)
  }
  return out
}

function applySet(key, vals) {
  const isNew = LOCALE_CODES.some((l) => !(key in cur[l]))
  let changed = false
  for (const [l, v] of Object.entries(vals)) {
    if (cur[l][key] !== v) changed = true
  }
  if (isNew) log.added.push(key)
  else if (changed) log.updated.push(key)
  else log.unchanged.push(key)
  for (const [l, v] of Object.entries(vals)) {
    if (key in cur[l]) cur[l][key] = v
    else pendingInsert[l].push([key, v])
  }
}

function applyRemove(key) {
  let hit = false
  for (const l of LOCALE_CODES) {
    if (key in cur[l]) {
      delete cur[l][key]
      hit = true
    }
  }
  ;(hit ? log.removed : log.skipped).push(key)
}

if (mode === 'add' || mode === 'update') {
  const plans = []
  for (const f of files) {
    const patch = readJson(f)
    if (patch) plans.push(mode === 'add' ? planAdd(patch, f) : planUpdate(patch, f))
  }
  if (!errors.length) for (const plan of plans) for (const [k, v] of plan) applySet(k, v)
} else if (mode === 'remove') {
  for (const f of files) {
    const patch = readJson(f)
    if (!patch) continue
    const keys = Array.isArray(patch) ? patch : Object.keys(patch)
    if (!keys.every((k) => typeof k === 'string')) errors.push(`${f}: expected an array of keys`)
    else if (!errors.length) keys.forEach(applyRemove)
  }
} else {
  // --merge：三方合并另一条分支对语言文件的改动。
  const [baseDir, theirDir] = files.map((d) => path.resolve(d))
  const base = readAllLocales(baseDir)
  const their = readAllLocales(theirDir)
  const b = (l) => base[l].translation
  const t = (l) => their[l].translation
  const todo = {}
  const conflicts = []
  const allKeys = new Set(LOCALE_CODES.flatMap((l) => [...Object.keys(b(l)), ...Object.keys(t(l))]))
  for (const key of allKeys) {
    const inBase = LOCALE_CODES.some((l) => key in b(l))
    const inTheirs = LOCALE_CODES.some((l) => key in t(l))
    if (inBase && !inTheirs) {
      applyRemove(key)
      continue
    }
    if (!inTheirs) continue
    const existsHere = LOCALE_CODES.some((l) => key in cur[l])
    if (!inBase && !existsHere) {
      const vals = Object.fromEntries(LOCALE_CODES.filter((l) => key in t(l)).map((l) => [l, t(l)[key]]))
      const missing = LOCALE_CODES.filter((l) => !(l in vals))
      if (missing.length) {
        todo[key] = { ...vals, _missing: missing }
        continue
      }
      for (const l of LOCALE_CODES) checkValue(key, l, vals[l], vals[BASE_LOCALE])
      applySet(key, vals)
      continue
    }
    // 两边都有：只搬对方改过（相对 base）的语言值；我们这边也改过同一语言就记冲突、保留我们的。
    const vals = {}
    for (const l of LOCALE_CODES) {
      if (!(key in t(l)) || t(l)[key] === b(l)[key]) continue
      if (!(key in cur[l])) {
        todo[key] = { ...(todo[key] ?? {}), [l]: t(l)[key] }
        continue
      }
      if (key in b(l) && cur[l][key] !== b(l)[key] && cur[l][key] !== t(l)[key]) {
        conflicts.push({ key, locale: l, base: b(l)[key], ours: cur[l][key], theirs: t(l)[key] })
        continue
      }
      vals[l] = t(l)[key]
    }
    if (Object.keys(vals).length) {
      const enValue = vals[BASE_LOCALE] ?? cur[BASE_LOCALE][key]
      for (const [l, v] of Object.entries(vals)) checkValue(key, l, v, enValue)
      applySet(key, vals)
    }
  }
  const reportDir = path.join(dir, '_reports')
  fs.mkdirSync(reportDir, { recursive: true })
  const todoFile = path.join(reportDir, 'i18n-merge-todo.json')
  if (Object.keys(todo).length || conflicts.length) {
    fs.writeFileSync(todoFile, JSON.stringify({ todo, conflicts }, null, 2) + '\n', 'utf8')
    console.log(
      `merge: ${Object.keys(todo).length} key(s) lack some locales, ${conflicts.length} conflict(s) kept ours -> ${path.relative(process.cwd(), todoFile)}`
    )
  } else if (fs.existsSync(todoFile)) {
    fs.rmSync(todoFile)
  }
}

if (errors.length) {
  console.error(`i18n-add: rejected, nothing written (${errors.length} problem(s)):`)
  for (const e of errors.slice(0, 200)) console.error(`  - ${e}`)
  if (errors.length > 200) console.error(`  ... and ${errors.length - 200} more`)
  process.exit(1)
}

const next = {}
for (const l of LOCALE_CODES) next[l] = insertKeys(cur[l], pendingInsert[l])
const summary = Object.entries(log)
  .map(([k, v]) => `${k} ${v.length}`)
  .join(', ')
if (dryRun) {
  console.log(`i18n-add (dry run, ${mode}): ${summary}`)
} else {
  writeLocales(next, dir)
  console.log(`i18n-add (${mode}): ${summary}`)
}
for (const k of log.updated.slice(0, 50)) console.log(`  updated: ${JSON.stringify(k)}`)
if (log.updated.length > 50) console.log(`  ... ${log.updated.length - 50} more updated`)
