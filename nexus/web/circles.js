/* NEXUS — Círculos (Trabajo, Familia, Tibia…).
   Lista cerrada: en cada contacto se eligen, no se escriben. Crear uno nuevo avisa si
   se parece a uno existente. Usa las funciones globales de app.js. */
'use strict';

const CIRCLE_COLORS = ['#00f0ff', '#ff2a6d', '#fcee0a', '#f99e1a', '#2bff88', '#b967ff', '#4d8bff', '#ff7ac6', '#8a9bb0'];

// Igual que circleKey() en circles.go: sin mayúsculas, acentos ni «s»/«es» final de cada palabra.
function circleKey(s) {
  return String(s).toLowerCase().normalize('NFD').replace(/[̀-ͯ]/g, '')
    .split(/[^\p{L}\p{N}]+/u).filter(Boolean)
    .map(w => w.length > 3 && w.endsWith('es') ? w.slice(0, -2) : w.length > 2 && w.endsWith('s') ? w.slice(0, -1) : w)
    .join(' ');
}

function editDistance(a, b) {
  const d = Array.from({ length: b.length + 1 }, (_, i) => i);
  for (let i = 1; i <= a.length; i++) {
    let prev = d[0]; d[0] = i;
    for (let j = 1; j <= b.length; j++) {
      const tmp = d[j];
      d[j] = Math.min(d[j] + 1, d[j - 1] + 1, prev + (a[i - 1] === b[j - 1] ? 0 : 1));
      prev = tmp;
    }
  }
  return d[b.length];
}

// circleClash: { same } si es el mismo nombre normalizado; { similar } si se parece.
function circleClash(name, exceptId = 0) {
  const k = circleKey(name);
  if (!k) return {};
  const others = S.circles.filter(c => c.id !== exceptId);
  const same = others.find(c => circleKey(c.name) === k);
  if (same) return { same };
  const similar = others.find(c => {
    const o = circleKey(c.name);
    if (Math.min(o.length, k.length) >= 4 && (o.includes(k) || k.includes(o))) return true;
    return Math.min(o.length, k.length) >= 4 && editDistance(o, k) <= (Math.max(o.length, k.length) >= 8 ? 2 : 1);
  });
  return similar ? { similar } : {};
}

const circlesOf = e => (e.circles || []).map(id => S.C.get(id)).filter(Boolean);
const circleBadge = (c, props = {}) => h('span', { class: 'circ', style: { '--c': c.color }, ...props }, c.name);

/* ---------- nuevo círculo ---------- */

// Devuelve el círculo creado o el existente que el usuario eligió usar; null si cancela.
function newCircleDlg(prefill = '') {
  return new Promise(res => {
    let result = null;
    let color = CIRCLE_COLORS[S.circles.length % CIRCLE_COLORS.length];
    const name = h('input', { type: 'text', value: prefill, maxlength: 40, placeholder: 'Ej. Trabajo, Tibia, Prepa…' });
    const warn = h('div', { class: 'circwarn' });
    const ok = h('button', { class: 'btn solid', type: 'submit' }, 'Crear círculo');
    const swatches = h('div', { class: 'swatches' });
    const drawSw = () => swatches.replaceChildren(...CIRCLE_COLORS.map(c => h('button', {
      type: 'button', class: 'sw' + (c === color ? ' on' : ''), style: { '--c': c }, title: c, onclick: () => { color = c; drawSw(); }
    })));
    drawSw();
    const use = c => { result = c; close(); };
    const check = () => {
      const { same, similar } = circleClash(name.value);
      ok.disabled = !!same || !name.value.trim();
      warn.replaceChildren();
      if (same) warn.append(h('span', null, `Ya existe «${same.name}».`), h('button', { class: 'btn sm solid', type: 'button', style: { '--c': same.color }, onclick: () => use(same) }, `Usar «${same.name}»`));
      else if (similar) warn.append(h('span', null, `¿Quisiste decir «${similar.name}»?`), h('button', { class: 'btn sm', type: 'button', style: { '--c': similar.color }, onclick: () => use(similar) }, `Sí, usar «${similar.name}»`));
      warn.classList.toggle('on', !!(same || similar));
    };
    name.addEventListener('input', check);
    check();
    const close = modal('Nuevo círculo', h('form', {
      class: 'form', onsubmit: async ev => {
        ev.preventDefault();
        if (ok.disabled) return;
        try {
          const r = await api('POST', '/api/circles', { name: name.value, color });
          await loadAll();
          use(S.C.get(r.id));
        } catch (er) { fail(er); }
      }
    },
      h('label', { class: 'f wide' }, h('span', null, 'Nombre'), name),
      h('div', { class: 'wide' }, warn),
      h('div', { class: 'f wide' }, h('span', null, 'Color'), swatches),
      h('div', { class: 'wide acts' }, ok)), { onclose: () => res(result) });
  });
}

/* ---------- elegir círculos ---------- */

// circlePicker: chips para marcar/desmarcar; sel es un Set de ids que se modifica en el lugar.
function circlePicker(sel, onChange = () => { }) {
  const box = h('div', { class: 'circpick' });
  const draw = () => box.replaceChildren(
    ...S.circles.map(c => h('button', {
      type: 'button', class: 'chip' + (sel.has(c.id) ? ' on' : ''), style: { '--c': c.color },
      onclick: () => { sel.has(c.id) ? sel.delete(c.id) : sel.add(c.id); draw(); onChange(); }
    }, sel.has(c.id) ? ic('check') : null, c.name)),
    h('button', {
      type: 'button', class: 'chip add', onclick: async () => {
        const c = await newCircleDlg();
        if (c) { sel.add(c.id); onChange(); }
        draw();
      }
    }, ic('plus'), 'Nuevo círculo'));
  draw();
  box.redraw = draw;
  return box;
}

// Diálogo rápido desde el expediente: guarda al cerrar.
function entityCirclesDlg(e) {
  const sel = new Set(e.circles || []);
  const before = [...sel].sort().join();
  const close = modal('Círculos de ' + e.name, h('div', null,
    h('p', { class: 'muted', style: { 'margin-top': 0 } }, 'Toca para agregar o quitar. Puede estar en varios.'),
    circlePicker(sel),
    h('div', { class: 'acts' }, h('button', { class: 'btn solid', onclick: () => close() }, 'Listo'))),
    {
      onclose: async () => {
        if ([...sel].sort().join() === before) return;
        try {
          await api('PUT', '/api/entities/' + e.id, { type_id: e.type_id, name: e.name, tags: e.tags, data: e.data, circles: [...sel] });
          toast('Círculos guardados');
          await loadAll(); route();
        } catch (er) { fail(er); }
      }
    });
}

/* ---------- filtro por círculo ---------- */

// Valor del filtro: 0 = todos, -1 = sin círculo, id = ese círculo.
function circleFilterOK(e, f) {
  if (!f) return true;
  if (f === -1) return !(e.circles || []).length;
  return (e.circles || []).includes(f);
}

function circleFilterChips(cur, onPick) {
  const none = S.entities.filter(e => !(e.circles || []).length).length;
  return h('div', { class: 'filters circfl' },
    h('span', { class: 'kick' }, 'Círculos'),
    h('button', { class: 'chip' + (!cur ? ' on' : ''), onclick: () => onPick(0) }, 'Todos'),
    S.circles.map(c => h('button', { class: 'chip' + (cur === c.id ? ' on' : ''), style: { '--c': c.color }, onclick: () => onPick(cur === c.id ? 0 : c.id) },
      h('span', { class: 'dot' }), c.name, h('span', { class: 'n' }, c.count))),
    h('button', { class: 'chip' + (cur === -1 ? ' on' : ''), style: { '--c': '#8a9bb0' }, onclick: () => onPick(cur === -1 ? 0 : -1) }, 'Sin círculo', h('span', { class: 'n' }, none)),
    h('button', { class: 'chip add', title: 'Crear círculo', onclick: async () => { const c = await newCircleDlg(); if (c) onPick(c.id); } }, ic('plus')));
}

// Selector compacto para el diagrama.
function circleSelect(cur, onPick) {
  const c = S.C.get(cur);
  const sel = h('select', { class: 'circsel', style: { '--c': cur === -1 ? '#8a9bb0' : c ? c.color : 'var(--line2)' }, onchange: () => onPick(+sel.value) },
    h('option', { value: '0' }, 'Todos los círculos'),
    S.circles.map(x => h('option', { value: String(x.id) }, `${x.name} (${x.count})`)),
    h('option', { value: '-1' }, 'Sin círculo'));
  sel.value = String(S.C.has(cur) || cur === -1 ? cur : 0);
  return sel;
}

/* ---------- acciones en grupo (Lista) ---------- */

async function bulkCircleDlg(ids, remove) {
  const pool = remove
    ? S.circles.filter(c => ids.some(id => (S.E.get(id)?.circles || []).includes(c.id)))
    : S.circles;
  if (remove && !pool.length) { toast('Ninguno de los seleccionados está en un círculo'); return; }
  const apply = async c => {
    try {
      const r = await api('POST', `/api/circles/${c.id}/members`, { ids, remove });
      close();
      toast(remove ? `${r.changed} quitados de «${c.name}»` : `${r.changed} agregados a «${c.name}»`);
      await loadAll(); route();
    } catch (er) { fail(er); }
  };
  const close = modal(remove ? `Quitar ${ids.length} de un círculo` : `Agregar ${ids.length} a un círculo`, h('div', null,
    h('div', { class: 'circpick' },
      pool.map(c => h('button', { class: 'chip on', style: { '--c': c.color }, onclick: () => apply(c) }, c.name, h('span', { class: 'n' }, c.count))),
      remove ? null : h('button', { class: 'chip add', onclick: async () => { const c = await newCircleDlg(); if (c) apply(c); } }, ic('plus'), 'Nuevo círculo'))));
}

/* ---------- Sistema: administrar círculos ---------- */

function circlesPanel() {
  const box = h('div', { class: 'catlist' });
  const save = async (c, name, color) => {
    try { await api('PUT', '/api/circles/' + c.id, { name, color }); toast('Círculo guardado'); await loadAll(); route(); } catch (er) { fail(er); }
  };
  const mergeDlg = c => {
    const close = modal(`Fusionar «${c.name}»`, h('div', null,
      h('p', { class: 'muted', style: { 'margin-top': 0 } }, `Sus ${c.count} contactos pasarán al círculo que elijas y «${c.name}» desaparecerá. Ningún contacto se borra.`),
      h('div', { class: 'circpick' }, S.circles.filter(x => x.id !== c.id).map(x => h('button', {
        class: 'chip on', style: { '--c': x.color }, onclick: async () => {
          try { await api('POST', `/api/circles/${c.id}/merge`, { into: x.id }); close(); toast(`Fusionado en «${x.name}»`); await loadAll(); route(); } catch (er) { fail(er); }
        }
      }, x.name, h('span', { class: 'n' }, x.count))))));
  };
  const del = async c => {
    if (!await confirmDlg('Borrar círculo', c.count
      ? `${c.count} contacto${c.count === 1 ? '' : 's'} dejará${c.count === 1 ? '' : 'n'} de estar en «${c.name}». Los contactos no se borran.`
      : `¿Borrar el círculo «${c.name}»?`)) return;
    try { await api('DELETE', '/api/circles/' + c.id); toast('Círculo borrado'); await loadAll(); route(); } catch (er) { fail(er); }
  };
  box.replaceChildren(...S.circles.map(c => {
    const name = h('input', { type: 'text', value: c.name, maxlength: 40 });
    const color = h('input', { type: 'color', value: c.color });
    const warn = h('div', { class: 'circwarn' });
    const btn = h('button', { class: 'btn sm solid', hidden: true, onclick: () => save(c, name.value, color.value) }, 'Guardar');
    const dirty = () => {
      const { same } = circleClash(name.value, c.id);
      warn.replaceChildren(same ? `Ya existe «${same.name}»: usa Fusionar si son lo mismo.` : '');
      warn.classList.toggle('on', !!same);
      btn.hidden = !!same || !name.value.trim() || (name.value.trim() === c.name && color.value === c.color);
    };
    name.addEventListener('input', dirty); color.addEventListener('input', dirty);
    return h('div', null,
      h('div', { class: 'catrow circrow' }, color, name,
        h('a', { class: 'muted', href: '#/lista', onclick: () => setListCircle(c.id) }, `${c.count} contacto${c.count === 1 ? '' : 's'}`),
        btn,
        h('button', { class: 'ibtn', title: 'Fusionar con otro círculo', onclick: () => mergeDlg(c) }, ic('merge')),
        h('button', { class: 'ibtn danger', title: 'Borrar círculo', onclick: () => del(c) }, ic('trash'))),
      warn);
  }), h('button', { class: 'btn sm', onclick: async () => { if (await newCircleDlg()) route(); } }, ic('plus'), 'Círculo'));
  return h('section', { class: 'panel cut' }, h('span', { class: 'corner tl' }), h('span', { class: 'corner br' }),
    h('div', { class: 'ph' }, h('h2', null, 'Círculos')),
    h('p', { class: 'muted', style: { 'margin-top': 0 } }, 'Grupos de gente que no se mezcla: trabajo, familia, juegos… Si dos círculos son lo mismo, usa Fusionar.'),
    box);
}

function setListCircle(id) {
  const flt = JSON.parse(sessionStorage.getItem('nx.flt') || '{}');
  flt.c = id; flt.tag = '';
  sessionStorage.setItem('nx.flt', JSON.stringify(flt));
}
