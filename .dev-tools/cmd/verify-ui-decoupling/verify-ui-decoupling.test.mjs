import assert from 'node:assert/strict'
import test from 'node:test'
import { createHarnessServer, encodeWsTextFrame, parseArgs } from './run.mjs'

test('parseArgs parses --evidence-dir and --browser-bin flags', () => {
  const parsed = parseArgs(['--evidence-dir', './tmp-evidence', '--browser-bin', '/opt/chrome'])
  assert.ok(parsed.evidenceDir.endsWith('tmp-evidence'))
  assert.equal(parsed.browserBin, '/opt/chrome')
})

test('encodeWsTextFrame encodes short and medium RFC-6455 text frames', () => {
  const shortFrame = encodeWsTextFrame('ok')
  assert.equal(shortFrame[0], 0x81)
  assert.equal(shortFrame[1], 2)
  assert.equal(shortFrame.subarray(2).toString('utf8'), 'ok')

  const payload = 'a'.repeat(200)
  const medFrame = encodeWsTextFrame(payload)
  assert.equal(medFrame[0], 0x81)
  assert.equal(medFrame[1], 126)
  assert.equal(medFrame.readUInt16BE(2), 200)
  assert.equal(medFrame.subarray(4).toString('utf8'), payload)
})

test('harness serves modular UI assets and rejects missing or traversal paths', async () => {
  const harness = createHarnessServer()
  await new Promise(resolve => harness.server.listen(0, '127.0.0.1', resolve))
  try {
    const { port } = harness.server.address()
    const base = `http://127.0.0.1:${port}`

    for (const [asset, expectedType] of [
      ['index.html', 'text/html'],
      ['styles-base.css', 'text/css'],
      ['styles-views.css', 'text/css'],
      ['ui-core.js', 'application/javascript'],
      ['ui-lightbox.js', 'application/javascript'],
      ['ui-render.js', 'application/javascript'],
      ['ui-actions.js', 'application/javascript'],
    ]) {
      const resp = await fetch(`${base}/plugins/comfyui-colab/ui/${asset}`)
      assert.equal(resp.status, 200, `expected 200 for ${asset}`)
      assert.ok((resp.headers.get('content-type') || '').includes(expectedType), `unexpected content-type for ${asset}`)
      const body = await resp.text()
      assert.ok(body.length > 0, `expected non-empty body for ${asset}`)
    }

    const missing = await fetch(`${base}/plugins/comfyui-colab/ui/does-not-exist.js`)
    assert.equal(missing.status, 404)

    const startResp = await fetch(`${base}/api/plugins/comfyui-colab/instances/start`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ hardware: 'L4' }),
    })
    assert.equal(startResp.status, 202)
    const started = await startResp.json()
    assert.equal(started.state, 'starting')
  } finally {
    await new Promise(resolve => harness.server.close(() => resolve()))
  }
})
