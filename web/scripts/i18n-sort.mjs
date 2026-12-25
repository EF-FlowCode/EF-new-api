// eflow: 把 6 个语言文件按 key 排序（与上游 e2321a5a9 同一排序规则），不增删任何 key 和译文。
// 只在 Docker 里运行：scripts/docker-check.sh i18n-sort；--check 只检查、有逆序时退出码 1。
import {
  LOCALE_CODES,
  firstUnsorted,
  localesDir,
  readAllLocales,
  sortTranslation,
  writeLocales,
} from './i18n-locales.mjs'

const check = process.argv.includes('--check')
const dir = localesDir()
const loaded = readAllLocales(dir)
const unsorted = []
const next = {}
for (const l of LOCALE_CODES) {
  const keys = Object.keys(loaded[l].translation)
  const at = firstUnsorted(keys)
  if (at !== -1) unsorted.push(`${l}.json (first at ${JSON.stringify(keys[at])})`)
  next[l] = sortTranslation(loaded[l].translation)
}

if (check) {
  if (unsorted.length) {
    console.error(`i18n-sort: not sorted: ${unsorted.join(', ')}`)
    process.exit(1)
  }
  console.log('i18n-sort: all locale files sorted')
} else {
  writeLocales(next, dir)
  console.log(
    unsorted.length ? `i18n-sort: sorted ${unsorted.length} file(s)` : 'i18n-sort: already sorted'
  )
}
