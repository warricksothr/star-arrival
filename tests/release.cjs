const { _electron: electron } = require('playwright-core')
const { serve, frame, pass } = require('./mock.cjs')
const path = require('node:path')
const fs = require('node:fs')
const assert = require('node:assert/strict')

async function check() {
  fs.mkdirSync('.agents',{recursive:true})
  const base = fs.mkdtempSync(path.resolve('.agents','release-test-'))
  const profile = path.join(base,'profile')
  const fonts = ['@fontsource-variable/google-sans','@fontsource/jura'].map(name => 'node_modules/'+name)
  for (const file of ['src','sdk',...fonts]) fs.cpSync(file,path.join(base,file),{recursive:true})
  const entry = path.join(base,'src/release.cjs')
  const stream = path.join(base,'src/stream.cjs')
  let count = 0, names = ['Stanton System','Crusader','Orison']
  let quantum = 2, game = { state:3 }
  const server = await serve(call => {
    const timer = setInterval(() => {
      const sample = frame(++count,names,quantum)
      sample.game = game
      call.write(sample)
    },50)
    call.on('cancelled',() => clearInterval(timer))
  })
  // Only the throwaway test copy can see the mock port and test tray handle.
  fs.writeFileSync(stream,fs.readFileSync(stream,'utf8').replace('127.0.0.1:2942',server.address))
  fs.writeFileSync(path.join(base,'src/game-window.cjs'),
    'exports.gameRect = () => global.foreground ? {x:40,y:40,width:1280,height:720} : null; ' +
    'exports.visibleGameRect = () => null')
  fs.writeFileSync(path.join(base,'src/replay-key.cjs'),
    'exports.watchReplayKey = fn => { global.replay = fn; return () => { global.replay = null } }')
  fs.writeFileSync(entry,fs.readFileSync(entry,'utf8')
    .replace('onFrame(sample, first) {','onFrame(sample, first) { global.frameNumber = Number(sample.sequence);')
    .replace('tray = new Tray(icon)','tray = global.testTray = new Tray(icon)')
    .replace('tray.setContextMenu(Menu.buildFromTemplate','tray.setContextMenu(global.testMenu = Menu.buildFromTemplate'))
  if (process.platform !== 'win32') {
    // Windows converts the game's pixel bounds itself.
    const file = path.join(base,'src/overlay.cjs')
    fs.writeFileSync(file,fs.readFileSync(file,'utf8').replace('screen.screenToDipRect(null,bounds)','bounds'))
    // Only Windows reads .ico files.
    const { Resvg } = require('@resvg/resvg-js')
    fs.writeFileSync(path.join(base,'src/settings/app.png'),
      new Resvg(fs.readFileSync('src/settings/mark.svg','utf8')).render().asPng())
    fs.writeFileSync(entry,fs.readFileSync(entry,'utf8').replace('app.ico','app.png'))
  }
  const cache = path.join(profile,'telemetry-passphrase.bin')
  const settings = path.join(profile,'settings.json')
  const errors = []
  let app, page, overlay, titles
  async function launch() {
    app = await electron.launch({args:[entry,'--mute-audio','--user-data-dir='+profile],timeout:15000})
    await app.firstWindow({timeout:10000})
    for (let n=0;n<80;n++) {
      page = app.windows().find(w=>w.url().endsWith('settings/index.html'))
      overlay = app.windows().find(w=>w.url().endsWith('overlay.html'))
      if (page && overlay) break
      await new Promise(resolve=>setTimeout(resolve,100))
    }
    page.setDefaultTimeout(5000)
    overlay.setDefaultTimeout(6000)
    overlay.on('pageerror',error=>errors.push(error.message))
    titles = overlay.locator('#titles')
    // Each key plays the click buffer once.
    await overlay.evaluate(()=>{
      window.keys = 0
      const start = AudioBufferSourceNode.prototype.start
      AudioBufferSourceNode.prototype.start = function(...args) { window.keys++; return start.apply(this,args) }
    })
    page.on('pageerror',error=>errors.push(error.message))
    await page.locator('main').waitFor()
    assert.deepEqual(await page.evaluate(()=>Object.keys(window.settings).sort()),
      ['adjustTitleSize','adjustVolume','change','connect','disconnect','forget','licenses','listen','previewSound','setObsPreview','state'])
  }
  const status = name=>page.locator('#status[data-phase="'+name+'"]').waitFor()
  const waitFrames = async n => {
    const target = count + n
    await app.evaluate(async (_,target) => {
      for (let i=0;i<100;i++) {
        if (global.frameNumber >= target) return
        await new Promise(resolve=>setTimeout(resolve,25))
      }
      throw Error('Timed out waiting for mock telemetry')
    },target)
  }
  const setting = (key,value) => page.waitForFunction(async ([k,v]) =>
    (await window.settings.state())[k] === v && document.getElementById(k).value === v,[key,value])
  const keys = () => overlay.evaluate(()=>window.keys)
  const fontSize = selector => overlay.locator(selector).evaluate(el=>parseFloat(getComputedStyle(el).fontSize))
  const lang = async (group,value) => {
    await page.locator('#'+group+' [data-value="'+value+'"]').click()
    await page.waitForFunction(async ([g,v])=>(await window.settings.state())[g]===v,[group,value])
  }
  try {
    await launch()
    await lang('ui','en')
    assert.equal(await page.textContent('#primary'),'New Babbage')
    assert.equal(await page.textContent('#secondary'),'microTech, Stanton System')
    assert.equal(await page.textContent('#titleSizeValue'),'100%')

    // The capture sample is complete, silent and follows the size slider.
    await page.click('#obsPreview')
    await titles.waitFor({state:'visible'})
    assert.equal(await overlay.title(),'StarArrival - Overlay')
    assert.equal(await overlay.textContent('#title'),'New Babbage')
    assert.equal(await overlay.textContent('#context'),'microTech, Stanton System')
    assert.ok(await overlay.evaluate(()=>document.fonts.check('20px Jura')))
    const box = await titles.evaluate(el=>{
      const { left, bottom } = el.getBoundingClientRect()
      return { left:left/innerWidth, bottom:1-bottom/innerHeight }
    })
    assert.ok(Math.abs(box.left - .055) < .005 && Math.abs(box.bottom - .1) < .005,JSON.stringify(box))
    const normal = await fontSize('#title')
    await page.locator('#titleSize input').press('End')
    await setting('titleSize',150)
    await overlay.waitForFunction(size=>parseFloat(getComputedStyle(document.querySelector('#title')).fontSize) > size * 1.49,normal)
    await page.click('#titleSizeReset')
    await setting('titleSize',100)
    await lang('mode','zh')
    await overlay.waitForFunction(()=>document.querySelector('#title').textContent === '新巴贝奇')
    await lang('mode','en')
    await page.click('#obsPreview')
    await titles.waitFor({state:'hidden'})
    assert.equal(await keys(),0)
    await page.mouse.move(5,5)
    await page.waitForTimeout(500)
    await page.screenshot({path:'.agents/settings-en.png',scale:'css'})
    assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth <= innerWidth),true)

    await page.click('#previewSound')
    await overlay.waitForFunction(()=>window.keys === 10)
    await page.click('#sound')
    assert.equal(await page.locator('#previewSound').evaluate(el=>el.disabled),true)
    await page.click('#sound')

    await page.click('#about')
    assert.match(await page.textContent('#info [data-text="credits"]'),/Star Big Title by GrakePCH.*SCCL/)
    await page.click('#licenses')
    await page.locator('#notice').waitFor()
    for (const text of ['Copyright (c) 2026 GrakePCH','Cloud Imperium','TheWanderingCitizen/SCCL','Jura']) {
      assert.ok((await page.textContent('#notice')).includes(text),text)
    }
    await page.keyboard.press('Escape')

    await page.locator('#secret input').fill('incorrect')
    await page.click('#action')
    await page.locator('#hint.warning').waitFor()
    assert.ok(!fs.existsSync(cache))
    await page.locator('#secret input').fill(pass)
    await page.locator('#secret input').press('Enter')
    await status('connected')
    if (process.platform === 'win32') {
      await page.locator('#forget').waitFor()
      assert.ok(!fs.readFileSync(cache).includes(pass))
    }
    await waitFrames(3)
    await app.evaluate(()=>{ global.foreground = true })

    // A facility on a moon types every level in order, with a pause at each one.
    await overlay.evaluate(()=>{
      window.keys = 0
      window.log = []
      const read = id => [...document.querySelectorAll(id+' > span')].slice(0,2).map(s=>s.textContent).join('')
      new MutationObserver(()=>{
        const text = read('#title')+'|'+read('#context')
        if (window.log.at(-1)?.text !== text) window.log.push({ text, at:performance.now() })
      }).observe(document.querySelector('#titles'),{ subtree:true, childList:true })
    })
    names = ['Stanton System','microTech','Calliope','Shubin Mining Facility']
    await overlay.waitForFunction(()=>document.body.className === 'shown' && window.log.at(-1)?.text.endsWith('Cal'),null,{polling:20})
    await overlay.screenshot({path:'.agents/typing.png',omitBackground:true})
    await overlay.waitForFunction(()=>document.body.className === 'shown settled',null,{timeout:12000})
    assert.equal(await overlay.textContent('#context'),'Calliope, microTech, Stanton System')
    await overlay.waitForTimeout(600)
    await overlay.screenshot({path:'.agents/title.png',omitBackground:true})
    const log = await overlay.evaluate(()=>window.log)
    for (const text of ['Shubin Mining Facility|','Shubin Mining Facility|Calliope, ','Shubin Mining Facility|Calliope, microTech, ']) {
      const i = log.findLastIndex(entry=>entry.text === text)
      assert.ok(i >= 0,text)
      assert.ok(log[i+1].at - log[i].at >= 690,text+' pause '+(log[i+1].at - log[i].at))
    }
    // One sound per printed character, and none for spaces.
    assert.equal(await keys(),'ShubinMiningFacilityCalliope,microTech,StantonSystem'.length)
    await overlay.waitForFunction(()=>document.body.className === 'shown fading',null,{timeout:8000})
    await titles.waitFor({state:'hidden'})
    assert.equal(await overlay.evaluate(()=>document.body.className),'')

    // A new arrival replaces a title that is still typing.
    names = ['Stanton System','Hurston']
    await overlay.waitForFunction(()=>document.querySelector('#title').textContent === 'Hurston')
    names = ['Stanton System','Hurston','Lorville']
    await overlay.waitForFunction(()=>document.querySelector('#title').textContent === 'Lorville')
    await overlay.waitForFunction(()=>document.body.className === 'shown settled',null,{timeout:12000})
    assert.equal(await overlay.textContent('#context'),'Hurston, Stanton System')

    // Leaving the game window clears it. Quantum travel holds the next arrival.
    await app.evaluate(()=>{ global.foreground = false })
    await titles.waitFor({state:'hidden'})
    await app.evaluate(()=>{ global.foreground = true })
    quantum = 4
    names = ['Stanton System','Crusader']
    await waitFrames(16)
    assert.equal(await titles.isVisible(),false)
    await app.evaluate(()=>global.replay())
    await overlay.waitForFunction(()=>document.querySelector('#title').textContent === 'Crusader')
    await waitFrames(5)
    assert.equal(await titles.isVisible(),true)
    await titles.waitFor({state:'hidden',timeout:12000})
    quantum = 5
    await titles.waitFor({state:'visible'})
    assert.equal(await overlay.textContent('#title'),'Crusader')

    // The pause menu hides a title at once.
    game = { state:3, menu_open:true }
    await titles.waitFor({state:'hidden',timeout:1000})

    await page.click('#action')
    await status('idle')
    const saved = JSON.parse(fs.readFileSync(settings))
    assert.deepEqual(saved,{mode:'en',ui:'en',sound:true,volume:35,titleSize:100,cooldownSeconds:60})
    assert.deepEqual(errors,[])
    const exit = app.waitForEvent('close',{timeout:6000})
    await app.evaluate(()=>{ setTimeout(()=>global.testMenu.items.at(-1).click(),50) })
    await exit
    app = null
    console.log('Settings, typed titles, pauses, key sounds, quantum hold and replay OK')
  } finally {
    if (app) await app.close()
    server.close()
  }
}
check().catch(error=>{console.error(error);process.exitCode=1})
