import { Call, Events } from '/wails/runtime.js';

// Ikonice iz dizajn sistema RačunBox-a.
const ICONS = {
  'credit-card': '<rect x="2.5" y="5" width="15" height="10" rx="1.8"/><path d="M2.5 8.5h15"/><path d="M5.5 12h3"/>',
  'edit': '<path d="M13.4 3.4a1.9 1.9 0 0 1 2.7 2.7L7 15.2l-3.6.9.9-3.6 9.1-9.1Z"/>',
  'building': '<rect x="4" y="3" width="8" height="14" rx="1"/><path d="M7 6.5h2M7 9.5h2M7 12.5h2"/><path d="M12 8h4v9h-4"/>',
  'percent': '<circle cx="6" cy="6" r="2"/><circle cx="14" cy="14" r="2"/><path d="M15 5 5 15"/>',
  'hash': '<path d="M8 3.5 6 16.5M14 3.5l-2 13M3.5 8h13M3 12.5h13"/>',
  'info': '<circle cx="10" cy="10" r="7"/><path d="M10 9v4.2"/><circle cx="10" cy="6.3" r="0.6" fill="currentColor" stroke="none"/>',
  'menu': '<path d="M3 5.5h14M3 10h14M3 14.5h14"/>',
  'sun': '<circle cx="10" cy="10" r="3.4"/><path d="M10 2.5v2M10 15.5v2M17.5 10h-2M4.5 10h-2M15.3 4.7l-1.4 1.4M6.1 13.9l-1.4 1.4M15.3 15.3l-1.4-1.4M6.1 6.1 4.7 4.7"/>',
  'moon': '<path d="M16.5 12.3A6.8 6.8 0 0 1 7.7 3.5a7 7 0 1 0 8.8 8.8Z"/>',
  'copy': '<rect x="7" y="7" width="9.5" height="9.5" rx="1.6"/><path d="M13 7V4.6A1.6 1.6 0 0 0 11.4 3H4.6A1.6 1.6 0 0 0 3 4.6v6.8A1.6 1.6 0 0 0 4.6 13H7"/>',
  'print': '<path d="M5.5 7.5V3h9v4.5"/><rect x="3" y="7.5" width="14" height="6.5" rx="1.4"/><path d="M5.5 12.5h9V17h-9z"/>',
  'download': '<path d="M10 3v9.5"/><path d="M6 9l4 4 4-4"/><path d="M3.5 15.5h13"/>',
  'image': '<rect x="2.5" y="3.5" width="15" height="13" rx="1.8"/><circle cx="7" cy="8" r="1.6"/><path d="m4 15 4.5-4.5L11 13l3-3.5 2 2.5"/>',
  'paperclip': '<path d="M15.5 9.5 10 15a3.5 3.5 0 0 1-5-5l6-6a2.3 2.3 0 0 1 3.3 3.3l-6 6a1.2 1.2 0 0 1-1.7-1.7L12 6.2"/>',
  'globe': '<circle cx="10" cy="10" r="7"/><path d="M3 10h14M10 3c2.2 2 2.2 12 0 14M10 3c-2.2 2-2.2 12 0 14"/>',
  'home': '<path d="M3 10.5 10 4l7 6.5"/><path d="M5 9v7a1 1 0 0 0 1 1h3v-4.5h2V17h3a1 1 0 0 0 1-1V9"/>',
  'receipt': '<path d="M4.5 2.5h11v15l-2.2-1.4-2.1 1.4-2.2-1.4-2.2 1.4-2.3-1.4Z"/><path d="M7.5 7h5M7.5 10h5M10 12.5v-5"/>',
  'check-circle': '<circle cx="10" cy="10" r="7"/><path d="m6.8 10 2.2 2.2 4.2-4.4"/>',
};

const $ = id => document.getElementById(id);
const service = name => (method, ...args) => Call.ByName(`main.${name}.${method}`, ...args);
const call = service('CardService');
const token = service('TokenService');
const settings = service('SettingsService');
const errorText = err => err.message ?? String(err);

function setIcon(element, name) {
  element.querySelector('.icon')?.remove();
  element.insertAdjacentHTML('afterbegin', `<svg class="icon" viewBox="0 0 20 20" aria-hidden="true">${ICONS[name]}</svg>`);
}
for (const element of document.querySelectorAll('[data-icon]')) setIcon(element, element.dataset.icon);

// --- Tema
const root = document.documentElement;
const showThemeIcon = () => setIcon($('theme'), root.dataset.theme === 'dark' ? 'sun' : 'moon');
$('theme').onclick = () => {
  root.dataset.theme = root.dataset.theme === 'dark' ? 'light' : 'dark';
  showThemeIcon();
  settings('SetTheme', root.dataset.theme).catch(err => toast(errorText(err)));
};
showThemeIcon();

// --- Strane
const onOpen = { start: showAccount, sign: showPreview, check: checkSignatures, euprava: loadBrowsers, eporezi: loadEporezi };
const visited = []; // prethodne strane, za dugme Nazad
function openPage(name, back = false) {
  const from = document.querySelector('.page:not([hidden])')?.id.slice(5);
  if (name === 'start') visited.length = 0;
  else if (!back && from && from !== name) visited.push(from);
  for (const page of document.querySelectorAll('.page')) page.hidden = page.id !== 'page-' + name;
  for (const item of document.querySelectorAll('[data-page]')) {
    if (item.dataset.page === name) item.setAttribute('aria-current', 'page');
    else item.removeAttribute('aria-current');
  }
  document.body.classList.remove('menu-open');
  if (name === 'start') root.dataset.start = '';
  else delete root.dataset.start;
  document.querySelector('main').scrollTop = 0;
  clearPins();
  $('sign-pin').value = '';
  onOpen[name]?.();
}
for (const item of document.querySelectorAll('[data-page]')) item.onclick = () => openPage(item.dataset.page);
$('back').onclick = () => openPage(visited.pop() ?? 'start', true);
async function showAccount() {
  const loggedIn = await settings('LoggedIn').catch(() => false);
  for (const element of document.querySelectorAll('.logged-in')) element.hidden = !loggedIn;
  for (const element of document.querySelectorAll('.logged-out')) element.hidden = loggedIn;
}
$('menu-toggle').onclick = () => document.body.classList.toggle('menu-open');

// --- Kartica
const MESSAGES = {
  'no-service': ['Servis za kartice ne radi', root.dataset.os !== 'linux' ? 'Ponovo pokrenite računar, pa pokušajte ponovo.' : 'Pokrenite ga u terminalu komandom:\nsudo systemctl enable --now pcscd.socket'],
  'no-reader': ['Priključite čitač kartica', 'Aplikacija će ga sama prepoznati.'],
  'no-card': ['Ubacite karticu', 'Ličnu kartu, saobraćajnu dozvolu ili zdravstvenu knjižicu. Čip ulazi prvi u čitač.'],
  'reading': ['Čitam karticu…', 'Ne vadite karticu, ovo traje nekoliko sekundi.'],
  'unsupported': ['Ova kartica nije podržana', 'Ubacite ličnu kartu, saobraćajnu dozvolu ili zdravstvenu knjižicu.'],
  'error': ['Kartica nije pročitana', ''],
};
const TYPES = { id: 'Lična karta', vehicle: 'Saobraćajna dozvola', medical: 'Zdravstvena knjižica' };
let current = null;

function render(state) {
  current = state.card;
  const ready = state.kind === 'ready';
  document.body.dataset.kind = state.kind;
  $('reader').textContent = state.demo ? 'Demo, izmišljeni podaci' : state.reader;
  $('waiting').hidden = ready;
  $('result').hidden = !ready;

  // Uvek obriši prethodnu osobu sa ekrana.
  $('sections').replaceChildren();
  $('photo').removeAttribute('src');
  $('name').textContent = '';

  const canPin = ready && state.card.canPin;
  $('pin-submit').disabled = !canPin;
  $('pin-state').textContent = canPin ? 'Lična karta je u čitaču.' : 'Ubacite ličnu kartu u čitač.';
  if (!canPin) clearPins();

  if (ready) return renderCard(state.card);

  const [title, text] = MESSAGES[state.kind];
  $('title').textContent = title;
  $('text').textContent = state.kind === 'error' ? state.message : text;
  $('retry').hidden = state.kind !== 'error';
  $('card-help').hidden = !state.help;
  $('turn').toggleAttribute('hidden', !state.help);
  $('waiting').firstElementChild.hidden = state.help;
}

function renderCard(card) {
  $('name').textContent = card.name;
  $('type').textContent = TYPES[card.type];
  $('photo-panel').hidden = !card.photo;
  if (card.photo) $('photo').src = card.photo;
  $('cyrillic-row').hidden = card.type !== 'id';
  setBadge($('validity'), !card.expiry ? '' : card.expired ? `Istekla ${card.expiry}` : `Važi do ${card.expiry}`, card.expired ? 'danger' : 'success');

  for (const section of card.sections) {
    const group = document.createElement('section');
    const heading = document.createElement('h2');
    group.className = 'panel list';
    heading.textContent = section.title;
    group.append(heading);
    for (const { label, value } of section.fields) {
      const row = document.createElement('button');
      const name = document.createElement('span');
      const data = document.createElement('b');
      name.textContent = label;
      data.textContent = value;
      row.append(name, data);
      setIcon(row, 'copy');
      row.onclick = () => copy(label, value);
      group.append(row);
    }
    $('sections').append(group);
  }
}

function setBadge(element, text, kind) {
  element.textContent = text;
  element.hidden = !text;
  element.className = `badge ${kind}`;
}

async function copy(label, value) {
  try {
    await navigator.clipboard.writeText(value);
    toast(`Kopirano: ${label}`);
  } catch {
    toast('Kopiranje nije uspelo.');
  }
}

async function save(button, method, ...args) {
  button.disabled = true;
  try {
    const path = await call(method, ...args);
    if (path) toast(`Sačuvano: ${path}`, true);
  } catch (err) {
    toast(`Čuvanje nije uspelo: ${errorText(err)}`);
  } finally {
    button.disabled = false;
  }
}

let timer;
function toast(text, canOpen = false) {
  const [message, open] = $('toast').children;
  message.textContent = text;
  open.hidden = !canOpen;
  $('toast').classList.add('show');
  clearTimeout(timer);
  timer = setTimeout(() => $('toast').classList.remove('show'), canOpen ? 8000 : 3500);
}

// --- Promena PIN-a. Svaki klik šalje PIN kartici najviše jednom.
function clearPins() {
  for (const id of ['pin-old', 'pin-new', 'pin-repeat']) $(id).value = '';
  $('pin-message').textContent = '';
}

$('pin-form').onsubmit = async event => {
  event.preventDefault();
  if ($('pin-submit').disabled) return;
  if ($('pin-new').value !== $('pin-repeat').value) {
    $('pin-message').textContent = 'Novi PIN nije isti u oba polja. Kartici ništa nije poslato.';
    return;
  }
  $('pin-submit').disabled = true;
  $('pin-message').textContent = 'Menjam PIN, ne vadite karticu…';
  try {
    const result = await call('ChangePIN', $('pin-old').value, $('pin-new').value);
    $('pin-old').value = '';
    if (result.ok) {
      clearPins();
      toast(result.message);
    } else {
      $('pin-message').textContent = result.message;
    }
  } catch (err) {
    $('pin-message').textContent = 'PIN nije promenjen: ' + errorText(err);
  } finally {
    $('pin-submit').disabled = !current?.canPin;
  }
};

// --- eUprava
let browsersOn = false;

function renderBrowsers(status) {
  browsersOn = status.browsers.length > 0 && status.browsers.every(b => b.enabled);
  $('browsers').replaceChildren(...status.browsers.map(b => {
    const item = document.createElement('li');
    const badge = document.createElement('span');
    item.textContent = b.name;
    setBadge(badge, b.enabled ? 'Podešen' : 'Nije podešen', b.enabled ? 'success' : '');
    item.append(badge);
    return item;
  }));
  $('browsers-toggle').hidden = !status.supported || !status.browsers.length;
  $('browsers-toggle').textContent = browsersOn ? 'Ukloni podešavanje' : 'Podesi browsere';
  $('portal-message').textContent = !status.supported ? 'Automatsko podešavanje na ovom sistemu još ne radi.'
    : !status.browsers.length ? root.dataset.os === 'windows' ? '' : (root.dataset.os !== 'linux' ? 'Instalirajte Firefox i otvorite ga jednom, pa se vratite ovde.' : 'Nijedan browser nije pronađen. Otvorite ga jednom, pa se vratite ovde.') : '';
}

async function loadBrowsers() {
  try { renderBrowsers(await call('Browsers')); } catch (err) { $('portal-message').textContent = errorText(err); }
}
$('browsers-toggle').onclick = async event => {
  const button = event.currentTarget;
  button.disabled = true;
  try {
    renderBrowsers(await call('SetBrowsers', !browsersOn));
    $('portal-message').textContent = 'Sačuvano. Zatvorite sve prozore browsera i otvorite ga ponovo.';
  } catch (err) {
    $('portal-message').textContent = 'Podešavanje nije uspelo: ' + errorText(err);
  } finally {
    button.disabled = false;
  }
};
async function openEuprava(register) {
  const buttons = [$('open-euprava'), $('register-eid')];
  buttons.forEach(b => { b.disabled = true; });
  $('portal-message').textContent = 'Otvaram…';
  try {
    const result = await token('OpenEuprava', register);
    if (result.eporeziOff) renderEporezi(false);
    if (result.configured) await loadBrowsers();
    $('portal-message').textContent = [
      result.eporeziOff && 'Prijava na ePoreze je isključena, da ne smeta.',
      result.clean ? 'Otvoren je nov prozor. Izaberite „Auth“ i unesite PIN.'
        : result.configured ? 'Browser je podešen. Zatvorite sve njegove prozore, pa kliknite ponovo.'
          : 'Ako browser ne ponudi sertifikat, zatvorite sve njegove prozore, pa kliknite ponovo.',
    ].filter(Boolean).join(' ');
  } catch (err) {
    $('portal-message').textContent = errorText(err);
  } finally {
    buttons.forEach(b => { b.disabled = false; });
  }
}
$('open-euprava').onclick = () => openEuprava(false);
$('register-eid').onclick = () => openEuprava(true);

// --- Izabrani PDF, zajednički za potpis i proveru
const STAMP = { width: 210, height: 72, margin: 28 }; // u tačkama, isto kao u sign.go
let files = [];       // izabrani dokumenti: ime i mesto oznake (strana i donji levi ugao u koordinatama PDF-a)
let selected = 0;     // dokument u pregledu
let file = 0;         // menja se sa svakim izborom dokumenata
let checked = 0;      // koji izbor je proveren
let previewed = null; // koji dokument je u pregledu
let pdf = null, view = null, drawing = null;
let signing = false;
const currentPage = () => document.querySelector('[data-page][aria-current]')?.dataset.page;

const plural = new Intl.PluralRules('sr');
const countText = n => `${n} ${{ one: 'dokument', few: 'dokumenta' }[plural.select(n)] ?? 'dokumenata'}`;
function setFiles(names) {
  files = names.map(name => ({ name, place: null }));
  selected = 0;
  $('sign-message').textContent = '';
  filesChanged();
  if (currentPage() === 'check') checkSignatures();
  else if (currentPage() === 'sign') showPreview();
  else openPage('sign');
}
function filesChanged() {
  file++;
  const text = files.length > 1 ? countText(files.length) : files[0]?.name ?? 'ili ga prevucite u prozor';
  for (const label of document.querySelectorAll('.file-name')) label.textContent = text;
  $('sign-submit').disabled = !files.length;
  $('sign-submit').textContent = files.length > 1 ? 'Potpiši sve' : 'Potpiši';
  $('stamp-options').hidden = !files.length;
  renderFiles();
}
function renderFiles() {
  $('files').hidden = files.length < 2;
  $('files').replaceChildren(...files.map(({ name }, index) => {
    const row = document.createElement('li'), show = document.createElement('button'), remove = document.createElement('button');
    show.type = remove.type = 'button';
    show.textContent = show.title = name;
    if (index === selected) show.setAttribute('aria-current', 'true');
    show.onclick = () => { selected = index; renderFiles(); showPreview(); };
    remove.className = 'icon-button';
    remove.textContent = '×';
    remove.setAttribute('aria-label', `Izbaci ${name}`);
    remove.onclick = () => removeFile(index);
    row.append(show, remove);
    return row;
  }));
}
async function removeFile(index) {
  if (signing) return;
  await token('RemovePDF', index);
  files.splice(index, 1);
  if (selected > index || selected === files.length) selected--;
  filesChanged();
  showPreview();
}
for (const button of document.querySelectorAll('.pick-pdf')) button.onclick = async () => {
  if (signing) return;
  try {
    const names = await token('PickPDF');
    if (names.length) setFiles(names);
  } catch (err) { toast('PDF nije otvoren: ' + errorText(err)); }
};
Events.On('dropped', ({ data }) => data.error ? toast(data.error) : setFiles(data.names));

async function showPreview() {
  const doc = files[selected];
  if (!doc || previewed === doc) return;
  previewed = doc;
  const index = selected;
  $('preview').hidden = $('page-number').parentElement.hidden = true;
  $('preview-message').textContent = 'Otvaram pregled…';
  try {
    const lib = await import('/pdfjs/pdf.min.mjs');
    lib.GlobalWorkerOptions.workerSrc = '/pdfjs/pdf.worker.min.mjs';
    const data = await (await fetch(`/izabrani.pdf?i=${index}&v=${file}`)).arrayBuffer();
    const opened = await lib.getDocument({ data, standardFontDataUrl: '/pdfjs/fonts/', wasmUrl: '/pdfjs/wasm/' }).promise;
    if (previewed !== doc) return opened.loadingTask.destroy();
    pdf?.loadingTask.destroy();
    pdf = opened;
    $('preview').hidden = $('page-number').parentElement.hidden = false;
    $('preview-message').textContent = '';
    await showPage(doc.place?.page ?? pdf.numPages);
  } catch (err) {
    if (previewed !== doc) return;
    doc.place = null;
    console.error(err);
    $('preview').hidden = true;
    $('preview-message').textContent = 'Pregled nije uspeo. Oznaka će biti dole desno na poslednjoj strani.';
  }
}

async function showPage(number) {
  const doc = previewed;
  const page = await pdf.getPage(number);
  if (previewed !== doc) return;
  drawing?.cancel();
  const base = page.getViewport({ scale: 1 });
  const width = $('preview').parentElement.clientWidth;
  const scale = Math.min(width / base.width, 620 / base.height);
  const sharp = window.devicePixelRatio || 1;
  const canvas = $('preview').firstElementChild;
  const large = page.getViewport({ scale: scale * sharp });
  view = page.getViewport({ scale });
  canvas.width = large.width;
  canvas.height = large.height;
  $('preview').style.width = view.width + 'px';
  $('preview').style.height = view.height + 'px';
  $('page-number').textContent = `Strana ${number} od ${pdf.numPages}`;
  $('page-prev').disabled = number === 1;
  $('page-next').disabled = number === pdf.numPages;
  // Na novoj strani oznaka kreće dole desno.
  if (doc.place?.page !== number) {
    doc.place = { page: number };
    moveStamp(view.width - (STAMP.width + STAMP.margin) * scale, view.height - (STAMP.height + STAMP.margin) * scale);
  } else {
    // Na rotiranoj strani širina i visina oznake su zamenjene.
    const [w, h] = view.rotation % 180 ? [STAMP.height, STAMP.width] : [STAMP.width, STAMP.height];
    const [x0, y0] = view.convertToViewportPoint(doc.place.x, doc.place.y);
    const [x1, y1] = view.convertToViewportPoint(doc.place.x + w, doc.place.y + h);
    moveStamp(Math.min(x0, x1), Math.min(y0, y1));
  }
  drawing = page.render({ canvas, viewport: large });
  await drawing.promise.catch(err => { if (err.name !== 'RenderingCancelledException') throw err; });
}

// moveStamp prima gornji levi ugao oznake na ekranu i pamti mesto u PDF-u.
function moveStamp(left, top) {
  const width = STAMP.width * view.scale, height = STAMP.height * view.scale;
  left = Math.max(0, Math.min(left, view.width - width));
  top = Math.max(0, Math.min(top, view.height - height));
  Object.assign($('stamp').style, { left: left + 'px', top: top + 'px', width: width + 'px', height: height + 'px', fontSize: 8 * view.scale + 'px' });
  const [x0, y0] = view.convertToPdfPoint(left, top);
  const [x1, y1] = view.convertToPdfPoint(left + width, top + height);
  Object.assign(previewed.place, { x: Math.min(x0, x1), y: Math.min(y0, y1) });
}

const turnPage = step => showPage(previewed.place.page + step).catch(err => { $('preview-message').textContent = errorText(err); });
$('page-prev').onclick = () => turnPage(-1);
$('page-next').onclick = () => turnPage(1);
$('stamp-visible').onchange = () => {
  $('stamp').hidden = !$('stamp-visible').checked;
  $('stamp-jmbg').disabled = !$('stamp-visible').checked;
};
$('stamp-jmbg').onchange = () => { document.querySelector('#stamp .jmbg').hidden = !$('stamp-jmbg').checked; };
$('preview').onpointerdown = event => {
  if (!view || $('stamp').hidden) return;
  const area = $('preview').getBoundingClientRect(), box = $('stamp').getBoundingClientRect();
  const onStamp = event.target.closest('#stamp');
  const dx = onStamp ? event.clientX - box.left : box.width / 2, dy = onStamp ? event.clientY - box.top : box.height / 2;
  const move = e => moveStamp(e.clientX - area.left - dx, e.clientY - area.top - dy);
  move(event);
  $('preview').setPointerCapture(event.pointerId);
  $('preview').onpointermove = move;
  $('preview').onpointerup = $('preview').onpointercancel = () => { $('preview').onpointermove = null; };
};
$('stamp').onkeydown = event => {
  const step = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }[event.key];
  if (!step) return;
  event.preventDefault();
  const by = event.shiftKey ? 1 : 8;
  moveStamp($('stamp').offsetLeft + step[0] * by, $('stamp').offsetTop + step[1] * by);
};

// --- Provera potpisa
const KINDS = { ok: 'success', warn: 'warn', bad: 'danger' };
async function checkSignatures() {
  if (checked === file) return;
  const mine = checked = file;
  const message = text => {
    const panel = document.createElement('div');
    panel.className = 'panel';
    panel.textContent = text;
    $('signatures').replaceChildren(panel);
    return panel;
  };
  if (!files.length) return $('signatures').replaceChildren();
  message('Proveravam…');
  const results = [];
  for (const [index, { name }] of files.entries()) {
    let panels;
    try {
      const list = await token('CheckPDF', index);
      panels = list.length ? list.map(signaturePanel) : [message('U ovom dokumentu nema elektronskih potpisa.')];
    } catch (err) {
      panels = [message('Provera nije uspela: ' + errorText(err))];
    }
    if (mine !== file) return;
    if (files.length > 1) {
      const heading = document.createElement('h2');
      heading.className = 'document';
      heading.textContent = name;
      results.push(heading);
    }
    results.push(...panels);
  }
  $('signatures').replaceChildren(...results);
}
function signaturePanel(signature) {
  const panel = document.createElement('div');
  const heading = document.createElement('h2');
  const badge = document.createElement('span');
  const list = document.createElement('dl');
  panel.className = 'panel';
  heading.textContent = signature.name || 'Nepoznat potpisnik';
  setBadge(badge, signature.label, KINDS[signature.status]);
  heading.append(badge);
  panel.append(heading, list);
  for (const [label, value] of [['Vreme', signature.time], ['Sertifikat izdao', signature.issuer]]) {
    if (!value) continue;
    const term = document.createElement('dt'), data = document.createElement('dd');
    term.textContent = label;
    data.textContent = value;
    list.append(term, data);
  }
  for (const note of signature.notes ?? []) {
    const text = document.createElement('p');
    text.className = 'help';
    text.textContent = note;
    panel.append(text);
  }
  return panel;
}

// --- Vremenski žig
function showTimestamp() {
  const other = $('tsa-provider').value === 'other';
  $('tsa-options').hidden = !$('tsa-on').checked;
  $('tsa-other').hidden = !other;
  $('tsa-free').hidden = other;
  $('tsa-url').required = $('tsa-on').checked && other;
}
let defaultTSA = '';
async function loadTimestamp() {
  const saved = await settings('Timestamp');
  defaultTSA = saved.default;
  $('tsa-on').checked = saved.on;
  $('tsa-provider').value = saved.url ? 'other' : '';
  $('tsa-url').value = saved.url;
  $('tsa-user').value = saved.user;
  showTimestamp();
}
for (const id of ['tsa-on', 'tsa-provider', 'tsa-url', 'tsa-user']) $(id).onchange = () => {
  showTimestamp();
  const other = $('tsa-provider').value === 'other';
  settings('SetTimestamp', $('tsa-on').checked, other ? $('tsa-url').value.trim() : '', other ? $('tsa-user').value.trim() : '')
    .catch(err => toast(errorText(err)));
};
function timestampServer() {
  if (!$('tsa-on').checked) return { url: '', user: '', password: '' };
  if ($('tsa-provider').value !== 'other') return { url: defaultTSA, user: '', password: '' };
  return { url: $('tsa-url').value.trim(), user: $('tsa-user').value.trim(), password: $('tsa-password').value };
}
loadTimestamp().catch(err => toast(errorText(err)));

// --- Potpisivanje. Jedan klik je jedan unos PIN-a, i za više dokumenata.
Events.On('signing', ({ data }) => { $('sign-message').textContent = `Potpisujem ${data.number}. od ${data.total}, ne vadite karticu…`; });
$('sign-form').onsubmit = async event => {
  event.preventDefault();
  if (!files.length || signing) return;
  signing = true;
  $('sign-submit').disabled = true;
  $('sign-message').textContent = files.length > 1 ? 'Izaberite folder za potpisane kopije…' : 'Potpisujem, ne vadite karticu…';
  const pin = $('sign-pin').value;
  $('sign-pin').value = '';
  const visible = $('stamp-visible').checked, total = files.length;
  try {
    const stamps = files.map(({ place }) => ({ page: 0, x: 0, y: 0, ...place, visible, jmbg: $('stamp-jmbg').checked }));
    const { path, done, failed } = await token('SignPDF', pin, stamps, timestampServer());
    $('sign-message').textContent = failed.length ? `Potpisano ${done} od ${total}. Nije uspelo:\n` + failed.map(f => `${f.name}: ${f.error}`).join('\n')
      : done ? '' : 'Ništa nije sačuvano.';
    if (done) toast(total > 1 ? `Potpisano ${done} od ${total}: ${path}` : `Potpisano: ${path}`, true);
  } catch (err) {
    $('sign-message').textContent = errorText(err);
  } finally {
    signing = false;
    $('sign-submit').disabled = !files.length;
  }
};

// --- ePorezi
let eporeziOn = false;
function renderEporezi(on) {
  eporeziOn = on;
  setBadge($('eporezi-status'), on ? 'Uključeno' : 'Isključeno', on ? 'success' : '');
  $('eporezi-badge').hidden = !on;
  $('eporezi-toggle').textContent = on ? 'Isključi prijavu' : 'Uključi prijavu';
  $('eporezi-message').textContent = '';
}
async function loadEporezi() {
  renderEporezi(await token('Eporezi'));
}
$('eporezi-toggle').onclick = async event => {
  const button = event.currentTarget;
  button.disabled = true;
  try { renderEporezi(await token('SetEporezi', !eporeziOn)); }
  catch (err) { $('eporezi-message').textContent = 'Prijava nije uključena. ' + errorText(err); }
  finally { button.disabled = false; }
};
const openEporezi = () => token('OpenEporezi').catch(err => { $('eporezi-message').textContent = errorText(err); });
$('open-eporezi-site').onclick = () => {
  if (eporeziOn) return openEporezi();
  $('eporezi-dialog-message').textContent = '';
  $('eporezi-dialog').showModal();
};
$('eporezi-dialog-cancel').onclick = () => $('eporezi-dialog').close();
$('eporezi-dialog-enable').onclick = async event => {
  const button = event.currentTarget;
  button.disabled = true;
  try {
    renderEporezi(await token('SetEporezi', true));
    $('eporezi-dialog').close();
    openEporezi();
  } catch (err) {
    $('eporezi-dialog-message').textContent = 'Prijava nije uključena. ' + errorText(err);
  } finally {
    button.disabled = false;
  }
};

// --- Ostala dugmad
$('retry').onclick = () => call('Retry');
$('print').onclick = () => window.print();
$('save-pdf').onclick = e => save(e.currentTarget, 'SavePDF', $('cyrillic').checked);
$('save-photo').onclick = e => save(e.currentTarget, 'SavePhoto');
$('copy-all').onclick = () => copy('svi podaci', current.sections
  .map(s => [s.title, ...s.fields.map(f => `${f.label}: ${f.value}`)].join('\n')).join('\n\n'));
$('toast').lastElementChild.onclick = () => call('OpenSaved').catch(err => toast(errorText(err)));

// --- Početni ekran
$('logo').onclick = () => openPage('start');
$('start-card').onclick = () => openPage('card');
for (const button of document.querySelectorAll('[data-sajti]')) button.onclick = () => settings('OpenSajti').catch(err => toast(errorText(err)));
for (const button of document.querySelectorAll('[data-fakture]')) button.onclick = async () => {
  try {
    await settings('OpenFakture', button.dataset.fakture, root.dataset.theme);
  } catch (err) {
    toast('RačunBox nije otvoren: ' + errorText(err));
  }
};
Events.On('home', () => { $('site').hidden = true; openPage('start'); });

// Windows: aplikacija javlja šta da stoji u traci iznad racunbox.rs.
Events.On('site', ({ data }) => {
  const loader = $('site-loader');
  if (data.loading && !loader.firstChild) {
    const logo = document.querySelector('#logo svg').cloneNode(true);
    logo.querySelectorAll('.a-letter').forEach(letter => letter.remove());
    logo.setAttribute('viewBox', '0 0 270 270');
    loader.append(logo, 'Učitavanje…');
  } else if (!data.loading) loader.replaceChildren();
  $('site-place').textContent = data.place;
  $('site').hidden = false;
});
for (const button of document.querySelectorAll('[data-site]')) button.onclick = () => settings('SiteAction', button.dataset.site);

openPage('start');
Events.On('state', event => render(event.data));
render(await call('State'));
