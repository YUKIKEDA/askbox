// Server-side OCR with local dictionaries only. No on-demand network lookup.
const fs = require('node:fs')
const path = require('node:path')
const root = process.env.ASKBOX_MEDIA
const { createWorker } = require(path.join(root, 'node_modules/tesseract.js'))
async function main() {
  const worker = await createWorker(process.env.ASKBOX_OCR_LANGUAGE === 'eng' ? 'eng' : 'jpn', 1, {
    langPath: path.join(root, 'languages'), cacheMethod: 'none', errorHandler: () => {}
  })
  try {
    const {data} = await worker.recognize(fs.readFileSync(process.argv[2]))
    process.stdout.write(data.text.replace(/([\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}])[ \t]+(?=[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}])/gu,'$1'))
  } finally {
    await worker.terminate()
  }
}
main().catch(() => { process.exitCode=1 })
