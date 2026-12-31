// Drives a real eqlytics-desktop: opens it on the sample log, visits every
// page, closes it to the tray, starts a second copy, updates it from a fake
// release and quits. CI runs it on Windows and Linux.
//
//   node scripts/desktop-test.mjs DIR
//
// DIR/old and DIR/new hold both programs, stamped v1.0.0 and v99.0.0, and
// playwright-core is installed in DIR. Windows shows the pages through
// WebView2, which Playwright can control; WebKitGTK cannot be controlled that
// way, so on Linux the page steps are skipped and the rest uses the API.
import { spawn, execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { appendFileSync, copyFileSync, cpSync, existsSync, mkdtempSync, readFileSync, readdirSync } from 'node:fs'
import { createServer } from 'node:http'
import { createRequire } from 'node:module'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'

const dir = resolve(process.argv[2])
const win = process.platform === 'win32'
const exe = (name) => name + (win ? '.exe' : '')
const base = 'http://127.0.0.1:7070'
const tmp = mkdtempSync(join(tmpdir(), 'eqlytics-'))
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
const check = (ok, what) => {
  if (!ok) throw new Error('FAILED: ' + what)
  console.log('ok  ', what)
}
async function until(what, f, seconds = 40) {
  let last
  for (const end = Date.now() + seconds * 1000; Date.now() < end; await sleep(250)) {
    try {
      const v = await f()
      if (v) {
        console.log('ok  ', what)
        return v
      }
    } catch (e) {
      last = e // not yet
    }
  }
  throw new Error(`FAILED: ${what} ${last?.message ?? ''}`)
}
const version = async () => (await (await fetch(base + '/api/version')).json()).version
const post = (path, headers = {}) => fetch(base + path, { method: 'POST', headers })

// A fake GitHub release with the new programs.
const tag = 'v99.0.0'
const archive = `eqlytics-${tag}-${win ? 'windows' : 'linux'}-amd64.${win ? 'zip' : 'tar.gz'}`
execFileSync(win ? 'C:\\Windows\\System32\\tar.exe' : 'tar', ['-caf', join(tmp, archive), '-C', dir, 'new'])
const bytes = readFileSync(join(tmp, archive))
const sums = createHash('sha256').update(bytes).digest('hex') + '  ' + archive + '\n'
const gh = createServer((req, res) => {
  const at = (p) => `http://127.0.0.1:${gh.address().port}${p}`
  if (req.url === '/a') return res.end(bytes)
  if (req.url === '/s') return res.end(sums)
  res.end(JSON.stringify({ tag_name: tag, html_url: at('/'), assets: [{ name: archive, url: at('/a') }, { name: 'SHA256SUMS.txt', url: at('/s') }] }))
})
await new Promise((r) => gh.listen(0, '127.0.0.1', r))

const app = join(tmp, 'app')
cpSync(join(dir, 'old'), app, { recursive: true })
const log = join(tmp, 'eqlog_Anamorf_aradune.txt')
copyFileSync('testdata/sample-excerpt.txt', log)
const args = ['-config', join(tmp, 'config.json'), '-log', log, '-data', join(tmp, 'data')]
const env = {
  ...process.env,
  EQLYTICS_UPDATE_API: `http://127.0.0.1:${gh.address().port}/latest`,
  EQLYTICS_DEBUG_PORT: '9222',
}
const start = () => {
  const p = spawn(join(app, exe('eqlytics-desktop')), args, { env, stdio: 'inherit' })
  p.done = new Promise((r) => p.on('exit', (code) => r((p.code = code))))
  return p
}

// screenshot saves the whole Windows desktop.
function screenshot(name) {
  const ps = `Add-Type -AssemblyName System.Windows.Forms,System.Drawing
    $b = [Windows.Forms.Screen]::PrimaryScreen.Bounds
    $i = New-Object Drawing.Bitmap $b.Width, $b.Height
    [Drawing.Graphics]::FromImage($i).CopyFromScreen($b.Location, [Drawing.Point]::Empty, $b.Size)
    $i.Save('${join(dir, name)}')`
  execFileSync('powershell', ['-Command', ps])
}

let failed = true
let page
try {
  const first = start()
  await until('the server answers', async () => (await version()).startsWith('v1.0.0'))
  await until('the whole log is read', async () => (await (await fetch(base + '/api/status')).json()).caught_up)
  await until('the window can be shown', async () => (await post('/api/desktop/show')).ok)
  check((await start().done) === 0, 'a second copy shows the first and exits')

  // Overlays: the example timers and splash, drawn by the real program.
  const overlays = async () => (await fetch(base + '/api/overlays')).json()
  await until('a monitor is found for the overlays', async () => (await overlays()).monitors.length > 0)
  const test = (body) => fetch(base + '/api/overlays/test', { method: 'POST', body: JSON.stringify(body) })
  check((await test({ what: 'overlays' })).ok, 'example overlays are accepted')
  await sleep(1000)
  if (win) {
    screenshot('overlays.png')
    check((await overlays()).speech.engine === 'windows', 'Windows can speak')
  }
  check(!(await overlays()).overlay_error, 'the overlays are drawn without an error')

  if (win) {
    const { chromium } = createRequire(join(dir, 'x.js'))('playwright-core')
    // Only one connection: a second one would dismiss the page's dialogs.
    const browser = await until('WebView2 can be controlled', () => chromium.connectOverCDP('http://127.0.0.1:9222'))
    page = await until('WebView2 shows the page', () => browser.contexts()[0].pages()[0])
    const errors = []
    page.on('pageerror', (e) => errors.push(e.message))
    const pages = {
      Live: 'Recent encounters',
      Triggers: 'Alerts from your log',
      Analytics: 'Tick encounters to compare',
      Loot: 'Looted items',
      Search: 'Search the log',
      SQL: 'Top damage dealers',
      Settings: 'Trigger sound and speech',
    }
    for (const [name, text] of Object.entries(pages)) {
      await page.click(`nav >> text="${name}"`)
      await page.getByText(text).first().waitFor({ timeout: 15000 }).catch(() => {}) // placeholder texts do not count
      const body = await page.evaluate(() => document.body.innerText)
      check(body.toLowerCase().includes(text.toLowerCase()), `page ${name}`)
      await page.screenshot({ path: join(dir, `${name}.png`) })
    }
    // Make a trigger, put it in a folder by dragging, and let a line fire it.
    await page.click('nav >> text="Triggers"')
    await page.getByRole('button', { name: 'New trigger' }).click()
    await page.getByLabel('Name', { exact: true }).fill('Ping')
    await page.getByLabel('When a line of the log has', { exact: true }).fill('^(?<who>\\w+) says ping')
    await page.getByLabel('On a match: text to show').fill('${who} pings')
    await page.getByLabel('On a match: text to say').fill('ping')
    await page.getByRole('button', { name: 'Create trigger', exact: true }).click()
    await page.getByText('“Ping” saved').waitFor()
    await page.getByRole('button', { name: 'New folder' }).click()
    await page.getByText('Folder created').waitFor()
    const row = (name) => page.locator('[data-row]', { hasText: name }).boundingBox()
    const from = await row('Ping')
    await page.mouse.move(from.x + 120, from.y + 12)
    await page.mouse.down()
    await page.mouse.move(from.x + 130, from.y + 20, { steps: 4 })
    const to = await row('New folder')
    await page.mouse.move(to.x + 100, to.y + 10, { steps: 5 })
    await page.mouse.up()
    const triggers = async () => (await fetch(base + '/api/triggers')).json()
    await until('a trigger is dragged into a folder', async () => (await triggers()).root.folders[0].triggers?.[0].name === 'Ping')
    await sleep(500)
    appendFileSync(log, '[Sun Aug 27 20:22:00 2023] Bob says ping\r\n')
    await page.getByText('Bob pings').first().waitFor()
    console.log('ok   a new line fires the trigger')
    screenshot('trigger.png')
    const now = await overlays()
    check(!now.overlay_error && !now.speech_error?.includes('speech'), 'it shows ' + (now.speech_error ?? ''))
    await page.screenshot({ path: join(dir, 'Triggers.png') })
    const saved = await (await fetch(base + '/api/triggers/export', { method: 'POST', body: '{"id":""}' })).json()
    check(existsSync(saved.path ?? ''), 'a pack is saved to ' + (saved.path ?? saved.error))
    await page.click('nav >> text="Settings"')

    // Archiving moves the log while the app follows it.
    const archiveNow = page.getByRole('button', { name: 'Archive now' })
    page.on('dialog', (d) => d.accept())
    await archiveNow.click()
    await until('the log is archived', () => !existsSync(log))
    await page.click('nav >> text="Search"')
    // By its type: the settings page, with inputs of its own, may still show.
    const box = page.locator('input[type=search]')
    await box.fill('Cazic')
    await box.press('Enter')
    await until('Search finds lines in the archive', async () => (await page.evaluate(() => document.body.innerText)).includes('Cazic-Thule'))
    check(errors.length === 0, 'no script errors ' + errors.join('; '))

    // While the trigger's text shows, Windows takes the overlay for the main window.
    const main = "Get-Process eqlytics-desktop | Where-Object { $_.MainWindowHandle -ne 0 -and $_.MainWindowTitle -eq 'Eqlytics' }"
    const visible = () => execFileSync('powershell', ['-Command', `@(${main}).Count`]).toString().trim()
    await until('the text of the trigger is gone', () => visible() === '1')
    execFileSync('powershell', ['-Command', `(${main}).CloseMainWindow()`])
    await sleep(1500)
    check((await version()) && visible() === '0', 'closing the window keeps the app in the tray')
    await post('/api/desktop/show')
    await until('showing it brings the window back', () => visible() === '1')
  }

  await until('the update is found', async () => (await (await fetch(base + '/api/update')).json()).can_install)
  if (page) await page.getByRole('button', { name: 'Update to ' + tag }).click()
  else check((await post('/api/update/install', { 'X-Eqlytics-Update': '1' })).ok, 'the update installs')
  await until('the new version runs', async () => (await version()).startsWith(tag), 60)
  if (win) check((await first.done) === 0, 'the old process has ended')
  for (const name of ['eqlytics', 'eqlytics-desktop']) {
    const out = execFileSync(join(app, exe(name)), ['version']).toString()
    check(out.includes(tag), `${name} is ${tag}`)
  }
  await until('the new window can be shown', async () => (await post('/api/desktop/show')).ok)
  await until('no old programs are left', () => !readdirSync(app).some((f) => f.includes('.old')), 20)

  check((await post('/api/shutdown', { 'X-Eqlytics-Quit': '1' })).ok, 'quit is accepted')
  await until('nothing answers any more', () => version().then(() => false, () => true))
  if (!win) check((await first.done) === 0, 'the program ended without an error')
  else await until('the process has ended', () => !execFileSync('tasklist').toString().includes('eqlytics-desktop'))
  failed = false
} catch (e) {
  console.error(e.message)
  if (page) console.error(page.url(), await page.evaluate(() => document.body.innerText).catch((e) => e.message))
  if (win) {
    const ps = `Get-CimInstance Win32_Process -Filter "name like '%webview2%' or name like 'eqlytics%'" | ForEach-Object { $_.ProcessId; $_.CommandLine }`
    try {
      console.log(execFileSync('powershell', ['-Command', ps]).toString())
      screenshot('failed.png')
    } catch (e) {
      console.log(e.message)
    }
  }
} finally {
  gh.close()
  if (failed) await post('/api/shutdown', { 'X-Eqlytics-Quit': '1' }).catch(() => {})
}
process.exit(failed ? 1 : 0)
