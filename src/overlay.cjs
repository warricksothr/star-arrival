const path = require('node:path')
const { BrowserWindow, screen, ipcMain } = require('electron')
const { gameRect, visibleGameRect } = require('./game-window.cjs')
const { titleText } = require('./titles.cjs')
const HOLD_MS = 4500
// Outermost first, like the telemetry hierarchy.
const samplePath = ['StantonSolarSystem','Stanton4','Stanton4_NewBabbage'].map(id => ({ id }))
const idleSize = { width:64, height:64 }
const defaultPreviewSize = { width:1280, height:720 }

function fallbackPreviewBounds(referenceBounds) {
  const workArea = screen.getDisplayMatching(referenceBounds).workArea
  const scale = Math.min(1, workArea.width / defaultPreviewSize.width, workArea.height / defaultPreviewSize.height)
  const width = Math.max(1,Math.round(defaultPreviewSize.width * scale))
  const height = Math.max(1,Math.round(defaultPreviewSize.height * scale))
  return { width, height,
    x:workArea.x + Math.round((workArea.width - width) / 2),
    y:workArea.y + Math.round((workArea.height - height) / 2) }
}

function createOverlay() {
  const window = new BrowserWindow({
    show:false, ...idleSize, title:'StarArrival - Overlay',
    transparent:true, frame:false, backgroundColor:'#00000000',
    focusable:false, skipTaskbar:true, hasShadow:false, resizable:false, movable:false,
    fullscreenable:false, minimizable:false, maximizable:false,
    webPreferences: { preload:path.join(__dirname,'overlay-preload.cjs'), partition:'overlay',
      contextIsolation:true, sandbox:true, nodeIntegration:false, backgroundThrottling:false,
      autoplayPolicy:'no-user-gesture-required' },
  })
  window.setIgnoreMouseEvents(true)
  window.setAlwaysOnTop(true, 'screen-saver')
  window.webContents.setWindowOpenHandler(() => ({ action:'deny' }))
  window.webContents.on('will-navigate', event => event.preventDefault())
  let id = 0, checking, timeout, live = false, replaying = false
  let previewMode, pending, lastGameBounds
  // Keep the capture surface mapped at game size between titles. Resizing it
  // on every trigger can leave Windows Graphics Capture on the idle frame.
  const loaded = window.loadFile(path.join(__dirname, 'overlay.html')).then(() => {
    if (window.isDestroyed()) return
    syncIdleBounds()
    window.showInactive()
  })
  const idleChecking = setInterval(syncIdleBounds, 500)

  function clear(fade = false) {
    if (!live && !timeout && !pending && !previewMode) return
    ++id
    clearInterval(checking)
    clearTimeout(timeout)
    live = false
    replaying = false
    timeout = pending = null
    if (!window.isDestroyed()) window.webContents.send('clear-title',fade)
  }

  function resize(target) {
    const current = window.getBounds()
    if (Object.keys(target).some(k => current[k] !== target[k])) window.setBounds(target)
  }

  function fitGame(bounds) {
    if (!bounds) return false
    lastGameBounds = screen.screenToDipRect(null,bounds)
    resize(lastGameBounds)
    return true
  }

  function syncIdleBounds() {
    if (!live && !previewMode && !window.isDestroyed()) fitGame(visibleGameRect())
  }

  function follow() {
    if (fitGame(gameRect())) return true
    clear()
    return false
  }

  function ready(event, token) {
    if (window.isDestroyed() || event.sender !== window.webContents || !pending || pending !== token) return
    pending = null
    if (previewMode || !follow()) return
    clearTimeout(timeout)
    timeout = setTimeout(() => clear(true), HOLD_MS)
  }
  ipcMain.on('title-ready', ready)

  function show(path, mode) {
    if (previewMode) return false
    clear()
    live = true
    if (!follow()) return false
    checking = setInterval(follow, 100)
    sendTitle(titleText(path, mode))
    return true
  }

  function sendTitle(text) {
    const token = pending = ++id
    loaded.then(() => {
      if (token === id && !window.isDestroyed()) {
        window.webContents.send('title', { ...text, id:token })
      }
    })
  }

  function setPreview(enabled, mode, referenceBounds) {
    if (!enabled) {
      if (!previewMode) return
      clear()
      previewMode = null
      if (!fitGame(visibleGameRect())) resize(lastGameBounds ?? { ...window.getBounds(), ...idleSize })
      return
    }
    if (previewMode === mode) return
    // Keep this same native window and its bounds stable while OBS selects it.
    if (!previewMode) {
      clear()
      if (!fitGame(visibleGameRect())) resize(fallbackPreviewBounds(referenceBounds))
    }
    previewMode = mode
    sendTitle({ ...titleText(samplePath,mode), still:true })
  }

  function hide() {
    if (!previewMode) clear()
  }

  function destroy() {
    clearInterval(idleChecking)
    clear()
    ipcMain.removeListener('title-ready', ready)
    if (!window.isDestroyed()) window.destroy()
  }
  function send(channel, value) {
    loaded.then(() => {
      if (!window.isDestroyed()) window.webContents.send(channel,value)
    })
  }
  return { show, hide, destroy, setPreview,
    get previewing() { return !!previewMode },
    replay(path, mode) { replaying = show(path, mode) },
    hideAutomatic() { if (!replaying) hide() },
    setTitleSize: percent => send('title-size',percent),
    setVolume: volume => send('sound-volume',volume),
    previewSound: () => send('preview-sound'),
  }
}
module.exports = { createOverlay }
