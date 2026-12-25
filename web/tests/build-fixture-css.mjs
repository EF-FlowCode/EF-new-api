// eflow: 编译全站样式供隔离验收页使用（只在 Docker 里运行）。
// 用法：bun tests/build-fixture-css.mjs <输出文件>
import fs from 'node:fs'
import path from 'node:path'
import postcss from 'postcss'
import tailwind from '@tailwindcss/postcss'

const out = process.argv[2]
if (!out) throw new Error('usage: build-fixture-css.mjs <out.css>')
const from = path.resolve('src/styles/index.css')
// 容器里没有 .git，Tailwind 自动探测不到源码；显式声明扫描 src/ 生成工具类。
const input = `${fs.readFileSync(from, 'utf8')}\n@source "../";\n`
const result = await postcss([tailwind({ base: process.cwd() })]).process(
  input,
  { from, to: out }
)
fs.mkdirSync(path.dirname(out), { recursive: true })
fs.writeFileSync(out, result.css)
