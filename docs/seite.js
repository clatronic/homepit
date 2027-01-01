const menu = document.querySelector('#menu')
const navigation = document.querySelector('#navigation')
function showMenu(open) {
  navigation.classList.toggle('open', open)
  menu.setAttribute('aria-expanded', String(open))
}
menu.addEventListener('click', () => {
  const open = !navigation.classList.contains('open')
  showMenu(open)
  if (open) navigation.querySelector('a').focus()
})
document.addEventListener('click', event => {
  if (!menu.contains(event.target)) showMenu(false)
})
document.addEventListener('keydown', event => {
  if (event.key === 'Escape' && navigation.classList.contains('open')) {
    showMenu(false)
    menu.focus()
  }
})
document.addEventListener('focusin', event => {
  if (!event.target.closest('header')) showMenu(false)
})
const tabs = document.querySelector('.tabs')
tabs.setAttribute('role','tablist')
const buttons = [...tabs.querySelectorAll('button')]
const panels = [...document.querySelectorAll('.panel')]
function select(index) {
  buttons.forEach((button, i) => {
    button.setAttribute('aria-selected', String(i === index))
    button.tabIndex = i === index ? 0 : -1
    panels[i].hidden = i !== index
  })
}
buttons.forEach((button, i) => {
  button.setAttribute('role','tab')
  panels[i].setAttribute('role','tabpanel')
  button.addEventListener('click', () => select(i))
  button.addEventListener('keydown', event => {
    const next = { ArrowRight: (i+1)%buttons.length, ArrowLeft: (i+buttons.length-1)%buttons.length, Home: 0, End: buttons.length-1 }[event.key]
    if (next === undefined) return
    event.preventDefault()
    select(next)
    buttons[next].focus()
  })
})
select(0)

const dialog = document.querySelector('dialog')
const toggle = dialog.querySelector('.toggle')
const screenBox = dialog.querySelector('.screen')
const note = dialog.querySelector('small')
let current, playing
function play(active) {
  playing = active
  const image = new Image()
  image.alt = current.description
  const size = { film:[820,570], umschalten:[820,292], regen:[720,393], kopfblick:[660,461] }[current.demo] || [820,628]
  image.width = size[0]
  image.height = size[1]
  image.src = 'bilder/' + current.demo + '-' + document.documentElement.lang + (active ? '.gif' : '.webp')
  screenBox.replaceChildren(image)
  toggle.firstElementChild.hidden = !active
  toggle.lastElementChild.hidden = active
}
document.querySelectorAll('[data-demo]').forEach(button => {
  button.setAttribute('aria-haspopup','dialog')
  button.addEventListener('click', () => {
    current = button.dataset
    dialog.querySelector('h2').textContent = current.title
    dialog.querySelector('#demo-text').textContent = current.description
    note.hidden = ['umschalten','regen','kopfblick','headtracking','echtefluege','verbinden'].includes(current.demo)
    play(true)
    dialog.showModal()
  })
})
toggle.addEventListener('click', () => play(!playing))
function closeDemo() {
  screenBox.replaceChildren()
  dialog.close()
}
dialog.addEventListener('cancel', event => {
  event.preventDefault()
  closeDemo()
})
dialog.querySelector('.close').addEventListener('click', closeDemo)
dialog.addEventListener('click', event => {
  if (event.target === dialog) {
    const box = dialog.getBoundingClientRect()
    if (event.clientX < box.left || event.clientX > box.right || event.clientY < box.top || event.clientY > box.bottom) closeDemo()
  }
})

const language = document.querySelector('.langs a:not([aria-current])')
language.addEventListener('click', () => {
  const section = [...document.querySelectorAll('main section')].reverse().find(item => item.getBoundingClientRect().top < innerHeight / 3)
  language.hash = section ? section.id : ''
})

// Helle oder dunkle Ansicht: ohne Auswahl entscheidet das Gerät
const thema = document.querySelector('.thema')
const geraetHell = matchMedia('(prefers-color-scheme: light)')
const istHell = () => (document.documentElement.dataset.theme || (geraetHell.matches ? 'light' : 'dark')) === 'light'
function themaText() {
  const text = istHell() ? thema.dataset.dunkel : thema.dataset.hell
  thema.setAttribute('aria-label', text)
  thema.title = text
}
thema.addEventListener('click', () => {
  const neu = istHell() ? 'dark' : 'light'
  document.documentElement.dataset.theme = neu
  try { localStorage.setItem('ansicht', neu) } catch {}
  themaText()
})
geraetHell.addEventListener('change', themaText)
themaText()
