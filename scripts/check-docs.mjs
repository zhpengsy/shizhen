// Run with Node.js, no packages to install. All checks are local.
import { readFileSync, readdirSync, statSync } from 'node:fs'
import { dirname, isAbsolute, join, relative, resolve, sep } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('../', import.meta.url))
const read = file => readFileSync(join(root, file), 'utf8')
const normalize = file => file.split(sep).join('/')
function list(dir, suffix) {
  return readdirSync(join(root, dir), { recursive: true, encoding: 'utf8' })
    .filter(file => file.endsWith(suffix))
    .map(file => normalize(join(dir, file)))
}

// The documentation uses ATX headings and inline Markdown links. Preserve
// line numbers when skipping PowerShell examples and Mermaid diagrams.
const pages = new Map()
const problems = []
const topics = list('docs', '.md')
for (const file of ['AGENTS.md', 'README.md', ...topics]) {
  let inBlock = false
  const anchors = new Set()
  const sections = new Set()
  const lines = read(file).split(/\r?\n/).map((line, i) => {
    if (/^\s*(?:```|~~~)/.test(line)) {
      inBlock = !inBlock
      return ''
    }
    if (inBlock) return ''
    const title = line.match(/^#{1,6}\s+(.+)/)?.[1]
    if (title) {
      if (/^##\s/.test(line)) {
        if (sections.has(title)) problems.push(file + ':' + (i + 1) + '  重复的二级标题 ' + title)
        sections.add(title)
      }
      const id = title.trim().toLowerCase().replace(/[^\p{L}\p{N}\s_-]/gu, '').replace(/\s/g, '-')
      let slug = id
      for (let n = 1; anchors.has(slug); n++) slug = id + '-' + n
      anchors.add(slug)
    }
    return line
  })
  if (inBlock) problems.push(file + '  代码块未闭合')
  pages.set(file, { lines, anchors })
}

const tests = new Set()
for (const file of list('internal', '_test.go')) {
  for (const [, name] of read(file).matchAll(/^func ((?:Test|Benchmark)\w+)\(/gm)) {
    tests.add(name)
  }
}

const indexed = new Set()
let links = 0
let references = 0
for (const [file, { lines }] of pages) {
  lines.forEach((line, i) => {
    const report = message => problems.push(file + ':' + (i + 1) + '  ' + message)
    for (const [, href] of line.matchAll(/\[[^\]]*\]\(([^)\s]+)\)/g)) {
      if (/^(?:https?:|mailto:)/i.test(href)) continue
      links++
      let path, fragment
      try {
        ;[path, fragment] = href.split('#', 2).map(decodeURIComponent)
      } catch {
        report('链接编码错误 ' + href)
        continue
      }
      const target = path ? normalize(relative(root, resolve(root, dirname(file), path))) : file
      if (target === '..' || target.startsWith('../') || isAbsolute(target) ||
          !statSync(join(root, target), { throwIfNoEntry: false })) {
        report('找不到仓库内路径 ' + href)
      } else if (fragment && pages.has(target) && !pages.get(target).anchors.has(fragment.toLowerCase())) {
        report('找不到章节 ' + href)
      } else if (file === 'AGENTS.md') {
        indexed.add(target)
      }
    }
    for (const [, name] of line.matchAll(/`((?:Test|Benchmark)[A-Z]\w*)`/g)) {
      references++
      if (!tests.has(name)) report('找不到测试 ' + name)
    }
  })
}
for (const file of topics) {
  if (!indexed.has(file)) problems.push('AGENTS.md 缺少专题入口 ' + file)
}

if (problems.length) {
  console.error(problems.join('\n'))
  process.exitCode = 1
} else {
  console.log('文档检查通过，共 ' + topics.length + ' 个专题、' + links + ' 个本地链接、' + references + ' 处测试引用')
}
