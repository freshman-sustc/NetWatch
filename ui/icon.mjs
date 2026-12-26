import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { Resvg } from '@resvg/resvg-js'

const svg = readFileSync(new URL('./src/mark.svg', import.meta.url))
const sizes = [16, 20, 24, 32, 40, 48, 64, 128, 256]
const head = Buffer.alloc(6 + 16 * sizes.length)
head.writeUInt16LE(1, 2)
head.writeUInt16LE(sizes.length, 4)
let offset = head.length
const pngs = sizes.map((size, i) => {
  const png = new Resvg(svg, { fitTo: { mode: 'width', value: size } }).render().asPng()
  const entry = 6 + 16 * i
  head[entry] = head[entry + 1] = size % 256
  head.writeUInt16LE(1, entry + 4)
  head.writeUInt16LE(32, entry + 6)
  head.writeUInt32LE(png.length, entry + 8)
  head.writeUInt32LE(offset, entry + 12)
  offset += png.length
  return png
})
writeFileSync(new URL('../winres/netwatch.ico', import.meta.url), Buffer.concat([head, ...pngs]))
mkdirSync(new URL('../assets/', import.meta.url), { recursive: true })
writeFileSync(new URL('../assets/netwatch.png', import.meta.url), pngs.at(-1))
writeFileSync(
  new URL('../assets/netwatch-1024.png', import.meta.url),
  new Resvg(svg, { fitTo: { mode: 'width', value: 1024 } }).render().asPng(),
)
