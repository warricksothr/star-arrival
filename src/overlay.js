// Pacing of the typed title, in milliseconds.
const TITLE_KEY_MS = 95
const CONTEXT_KEY_MS = 60
const LEVEL_PAUSE_MS = 700
const FADE_MS = 1300

const body = document.body
const container = document.querySelector('#titles')
const title = document.querySelector('#title')
const context = document.querySelector('#context')
let active, hiding
// Loaded once: asking again for every title can stall in a window with nothing to draw.
const fonts = Promise.all(['300 40px Jura','400 20px Jura'].map(font => document.fonts.load(font)))

const wait = ms => new Promise(resolve => setTimeout(resolve,ms))

// A dry relay click under a short terminal blip, synthesized for each key.
let audio, output, grit, volume = 0
// Never await this: a missing or busy audio device must not hold up a title.
function openAudio() {
  if (!audio) {
    audio = new AudioContext()
    const soften = new BiquadFilterNode(audio,{ type:'lowpass', frequency:5200 })
    output = new GainNode(audio)
    output.connect(soften).connect(audio.destination)
    grit = audio.createBuffer(1,Math.round(audio.sampleRate * .03),audio.sampleRate)
    const data = grit.getChannelData(0)
    for (let i = 0; i < data.length; i++) data[i] = (Math.random() * 2 - 1) * (1 - i / data.length) ** 6
  }
  output.gain.value = volume * 1.4
  audio.resume().catch(error => console.warn('Unable to play typing sound',error.name))
}

function key(character, quiet) {
  if (!volume || !audio || !character.trim()) return
  const start = audio.currentTime
  const length = quiet ? .022 : .038
  const pitch = 1 + (character.codePointAt(0) % 5 - 2) * .018
  const tone = new OscillatorNode(audio,{ type:'square', frequency:(quiet ? 1760 : 1320) * pitch })
  const envelope = new GainNode(audio,{ gain:0 })
  envelope.gain.setValueAtTime(0,start)
  envelope.gain.linearRampToValueAtTime(quiet ? .07 : .15,start + .002)
  envelope.gain.exponentialRampToValueAtTime(.0001,start + length)
  tone.connect(envelope).connect(output)
  tone.start(start)
  tone.stop(start + length + .01)
  const click = new AudioBufferSourceNode(audio,{ buffer:grit })
  click.connect(new GainNode(audio,{ gain:quiet ? .16 : .34 })).connect(output)
  click.start(start)
}

// The untyped remainder keeps its space, so wrapping never shifts mid-word.
function put(element, characters, count, caret) {
  const parts = [characters.slice(0,count).join(''),'',characters.slice(count).join('')]
  element.replaceChildren(...parts.map((text,i) => {
    const span = document.createElement('span')
    span.textContent = text
    if (i === 1 && caret) span.className = 'caret'
    if (i === 2) span.className = 'rest'
    return span
  }))
}

async function type(value) {
  const name = [...value.title]
  // Each level ends in its own pause.
  const levels = value.context.map((text,i) => [...text + (i < value.context.length - 1 ? ', ' : '')])
  const surroundings = levels.flat()
  const live = () => active === value
  put(title,name,0)
  put(context,surroundings,0)
  for (let i = 1; i <= name.length; i++) {
    put(title,name,i,true)
    key(name[i-1],false)
    await wait(TITLE_KEY_MS)
    if (!live()) return false
  }
  let typed = 0
  for (const level of levels) {
    await wait(LEVEL_PAUSE_MS)
    if (!live()) return false
    put(title,name,name.length)
    for (const character of level) {
      put(context,surroundings,++typed,true)
      key(character,true)
      await wait(CONTEXT_KEY_MS)
      if (!live()) return false
    }
  }
  put(title,name,name.length)
  put(context,surroundings,surroundings.length)
  return true
}

function hide() {
  body.className = ''
  container.hidden = true
}

window.titles.onVolume(value => {
  volume = value
  if (output) output.gain.value = value * 1.4
})
window.titles.onPreview(async () => {
  if (!volume) return
  openAudio()
  for (const character of 'New Babbage') {
    key(character,false)
    await wait(TITLE_KEY_MS)
  }
})
window.titles.onTitleSize(percent => container.style.setProperty('--size',percent / 100))
window.titles.onClear(fade => {
  active = null
  clearTimeout(hiding)
  if (!fade) return hide()
  body.className = 'shown fading'
  hiding = setTimeout(hide,FADE_MS)
})
window.titles.listen(async message => {
  const value = active = message
  clearTimeout(hiding)
  hide()
  await fonts
  if (active !== value) return
  if (value.still) {
    title.textContent = value.title
    context.textContent = value.context.join(', ')
  } else {
    if (volume) openAudio()
    title.textContent = context.textContent = ''
  }
  container.hidden = false
  body.className = 'shown'
  if (!value.still) {
    if (!await type(value)) return
    body.className = 'shown settled'
  }
  window.titles.ready(value.id)
})
