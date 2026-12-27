// Import Wails bindings
import {
  GetEntities, GetAssociations, GetLinks, GetDictionary,
  AddEntity, DeleteEntity, AddAttribute, DeleteAttribute,
  AddAssociation, DeleteAssociation,
  AddAssociationAttribute, DeleteAssociationAttribute,
  AddLink, DeleteLink,
  AddDictionaryEntry,
  DeleteDictionaryEntry,
  RenameEntity, RenameAssociation, RenameAttribute, RenameAssociationAttribute,
  UpdateAttribute,
  GenerateSQL,
  GetSchemaData, ClearModel,
  ImportFile, ExportASIFile, GetVersion,
  SetEntityPosition, SetAssociationPosition
} from '../wailsjs/go/main/App';

import './style.css';

// ============================================================
// POLYFILL roundRect for older WebKit
// ============================================================
if (!CanvasRenderingContext2D.prototype.roundRect) {
  CanvasRenderingContext2D.prototype.roundRect = function(x, y, w, h, radii) {
    const r = typeof radii === 'number' ? radii : (radii?.upperLeft ?? 4);
    this.moveTo(x + r, y);
    this.arcTo(x + w, y, x + w, y + h, r);
    this.arcTo(x + w, y + h, x, y + h, r);
    this.arcTo(x, y + h, x, y, r);
    this.arcTo(x, y, x + w, y, r);
    return this;
  };
}

// ============================================================
// STATE
// ============================================================
let state = {
  entities: [],
  associations: [],
  links: [],
  filter: '',
  dicoFilter: '',
  dictionary: [], // cache du dictionnaire pour l'autocomplétion
  highlightedEntity: null, // name of entity to highlight on canvas
};

// ============================================================
// CANVAS RENDERER
// ============================================================
const canvas = document.getElementById('schemaCanvas');
const ctx = canvas.getContext('2d');
let zoom = 1;
let offsetX = 0, offsetY = 0;
let isPanning = false;
let panStart = { x: 0, y: 0 };

function resizeCanvas() {
  const rect = canvas.parentElement.getBoundingClientRect();
  canvas.width = rect.width * window.devicePixelRatio;
  canvas.height = rect.height * window.devicePixelRatio;
  canvas.style.width = rect.width + 'px';
  canvas.style.height = rect.height + 'px';
  ctx.scale(window.devicePixelRatio, window.devicePixelRatio);
  renderSchema();
}

window.addEventListener('resize', resizeCanvas);

// Auto-layout: grid placement for new entities, keep custom positions
function computeLayout() {
  const entities = state.entities;
  const assocs = state.associations;
  const cw = canvas.width / window.devicePixelRatio || 800;
  const ch = canvas.height / window.devicePixelRatio || 600;
  const startX = 80;
  const startY = 60;
  const spacingX = 250;
  const spacingY = 200;
  const maxPerRow = Math.max(2, Math.floor((cw - 100) / spacingX));

  // Compute dimensions for ALL entities
  entities.forEach(e => {
    const maxAttrLen = Math.max(
      (e.name || '').length,
      ...(e.attributes || []).map(a => (a.code || '').length + (a.type || '').length + 5)
    );
    e._w = Math.max(160, maxAttrLen * 7 + 40);
    e._h = 48 + (e.attributes || []).length * 20 + 8;
  });

  // Auto-place only entities without custom position
  let autoIndex = 0;
  entities.forEach(e => {
    if (!e._customPos || !e._x || !e._y) {
      // First time: initialize with auto position
      const row = Math.floor(autoIndex / maxPerRow);
      const col = autoIndex % maxPerRow;
      e._x = startX + col * spacingX;
      e._y = startY + row * spacingY;
      e._customPos = false;
      autoIndex++;
    }
  });

  // Place associations: keep custom positions (from .asi), otherwise
  // place them at the midpoint of their linked entities
  assocs.forEach(a => {
    if (!(a._customPos && a._x && a._y)) {
      const linkedEntities = (state.links || []).filter(l => l.associationName === a.name);
      let sumX = 0, sumY = 0, count = 0;
      linkedEntities.forEach(l => {
        const e = entities.find(en => en.name === l.entityName);
        if (e && e._x) { sumX += e._x + e._w/2; sumY += e._y + e._h/2; count++; }
      });
      if (count > 0) {
        a._x = sumX / count - 55;
        a._y = sumY / count - 25;
      } else {
        a._x = startX + 150;
        a._y = 60;
      }
      a._customPos = false;
    }
    // Association dimensions: wide/tall enough to fit the attributes inside the ellipse
    const attrCount = (a.attributes || []).length;
    const maxAttrLabel = (a.attributes || []).reduce(
      (m, at) => Math.max(m, ((at.code || '') + ' : ' + (at.type || '')).length), 0);
    a._w = Math.max(140, 50 + maxAttrLabel * 6);
    a._h = Math.max(56, 56 + attrCount * 16);
  });
}

// Palette du canvas lue depuis les variables CSS (suit le thème clair/sombre)
function canvasPalette() {
  const s = getComputedStyle(document.documentElement);
  const v = (name, fallback) => s.getPropertyValue(name).trim() || fallback;
  return {
    bg: v('--canvas-bg', '#fafaff'),
    grid: v('--canvas-grid', '#e8e8f0'),
    empty: v('--canvas-empty', '#999999'),
    link: v('--canvas-link', '#6ba87e'),
    card: v('--canvas-card', '#445566'),
    shadow: v('--canvas-shadow', 'rgba(0,0,0,0.08)'),
    entityBg: v('--canvas-entity-bg', '#ffffff'),
    entityText: v('--canvas-entity-text', '#333333'),
    entityIdText: v('--canvas-entity-id-text', '#1a5a3a'),
    typeText: v('--canvas-type-text', '#7788aa'),
    assocBg: v('--canvas-assoc-bg', '#fff8e0'),
    assocBorder: v('--canvas-assoc-border', '#d4a830'),
    assocText: v('--canvas-assoc-text', '#8a6a10'),
    assocAttr: v('--canvas-assoc-attr', '#887744'),
    primary: v('--primary', '#2d9f5e'),
  };
}

function renderSchema() {
  const w = canvas.width / window.devicePixelRatio;
  const h = canvas.height / window.devicePixelRatio;
  const pal = canvasPalette();

  ctx.save();
  ctx.clearRect(0, 0, w, h);

  // Apply pan & zoom transform
  ctx.translate(offsetX, offsetY);
  ctx.scale(zoom, zoom);

  try {
    // Grid background (extends far enough for zoomed/paned view)
    const gridW = w / zoom + 500;
    const gridH = h / zoom + 500;
    ctx.fillStyle = pal.bg;
    ctx.fillRect(-offsetX/zoom - 250, -offsetY/zoom - 250, gridW, gridH);
    ctx.strokeStyle = pal.grid;
    ctx.lineWidth = 0.5 / zoom;
    const gs = 30; // grid spacing
    const gStartX = Math.floor((-offsetX/zoom - 250) / gs) * gs;
    const gStartY = Math.floor((-offsetY/zoom - 250) / gs) * gs;
    for (let x = gStartX; x < gStartX + gridW; x += gs) {
      ctx.beginPath(); ctx.moveTo(x, gStartY); ctx.lineTo(x, gStartY + gridH); ctx.stroke();
    }
    for (let y = gStartY; y < gStartY + gridH; y += gs) {
      ctx.beginPath(); ctx.moveTo(gStartX, y); ctx.lineTo(gStartX + gridW, y); ctx.stroke();
    }
    ctx.lineWidth = 1;

    if (!state.entities.length && !state.associations.length) {
      ctx.fillStyle = pal.empty;
      ctx.font = '16px sans-serif';
      ctx.textAlign = 'center';
      ctx.fillText('Ajoutez des entités et associations dans le panneau de gauche', 300, 200);
      ctx.restore();
      return;
    }

    computeLayout();

    // Draw links first
    (state.links || []).forEach(l => {
      try {
        const entity = state.entities.find(e => e.name === l.entityName);
        const assoc = state.associations.find(a => a.name === l.associationName);
        if (!entity || !assoc) return;

        const ex = entity._x + entity._w/2;
        const ey = entity._y + entity._h/2;
        const ax = assoc._x + assoc._w/2;
        const ay = assoc._y + assoc._h/2;

        ctx.beginPath();
        ctx.moveTo(ex, ey);
        ctx.lineTo(ax, ay);
        ctx.strokeStyle = pal.link;
        ctx.lineWidth = 1.5;
        ctx.stroke();

        const mx = (ex + ax) / 2;
        const my = (ey + ay) / 2;
        ctx.fillStyle = pal.card;
        ctx.font = 'bold 11px sans-serif';
        ctx.textAlign = 'center';
        ctx.textBaseline = 'bottom';
        ctx.fillText(`(${l.cardMin},${l.cardMax})`, mx, my - 6);

        ctx.beginPath();
        ctx.arc(ex, ey, 4, 0, Math.PI * 2);
        ctx.fillStyle = pal.primary;
        ctx.fill();
      } catch(e) { /* skip broken link */ }
    });

    // Draw associations (ellipse with attributes inside, Merise convention)
    state.associations.forEach(a => {
      try {
        const x = a._x, y = a._y, w = a._w, h = a._h;
        const attrCount = (a.attributes || []).length;

        // Ellipse shape
        ctx.beginPath();
        ctx.ellipse(x + w/2, y + h/2, w/2, h/2, 0, 0, Math.PI * 2);
        ctx.fillStyle = pal.assocBg;
        ctx.fill();
        ctx.strokeStyle = pal.assocBorder;
        ctx.lineWidth = 2;
        ctx.stroke();

        // Association name (shifted up when attributes are present)
        const nameY = y + h/2 - (attrCount > 0 ? 12 : 0);
        ctx.fillStyle = pal.assocText;
        ctx.font = 'bold 12px sans-serif';
        ctx.textAlign = 'center';
        ctx.textBaseline = 'middle';
        ctx.fillText(a.name, x + w/2, nameY);

        // Separator line spanning the full width of the ellipse
        if (attrCount > 0) {
          const cx = x + w/2, cy = y + h/2;
          const dy = (nameY + 10) - cy;
          const halfW = Math.sqrt(Math.max(0, 1 - (dy / (h/2)) ** 2)) * (w/2);
          ctx.beginPath();
          ctx.moveTo(cx - halfW, nameY + 10);
          ctx.lineTo(cx + halfW, nameY + 10);
          ctx.strokeStyle = pal.assocBorder;
          ctx.lineWidth = 1;
          ctx.stroke();
        }

        // Association attributes inside the ellipse
        if (attrCount > 0) {
          ctx.font = '10px sans-serif';
          ctx.textAlign = 'center';
          ctx.textBaseline = 'middle';
          (a.attributes || []).forEach((attr, i) => {
            ctx.fillStyle = pal.assocAttr;
            const ay = nameY + 20 + i * 14;
            const label = `${attr.code} : ${attr.type || ''}`;
            ctx.fillText(label, x + w/2, ay);
          });
        }
      } catch(e) { /* skip broken assoc */ }
    });

    // Draw entities with attributes
    state.entities.forEach(e => {
      try {
        if (!e._x || !e._y || !e._w || !e._h) return;
        const x = e._x, y = e._y, w = e._w, h = e._h;

	// Highlighted entity glow
	const isHighlighted = e.name === state.highlightedEntity;
	if (isHighlighted) {
	  ctx.shadowColor = pal.primary;
	  ctx.shadowBlur = 20;
	}

        // Shadow
        ctx.fillStyle = pal.shadow;
        ctx.beginPath();
        ctx.roundRect(x + 3, y + 3, w, h, 8);
        ctx.fill();

        // White body
        ctx.beginPath();
        ctx.roundRect(x, y, w, h, 8);
        ctx.fillStyle = pal.entityBg;
        ctx.fill();
        ctx.strokeStyle = pal.primary;
        ctx.lineWidth = 2;
        ctx.stroke();

        // Blue header (orange if highlighted)
        ctx.beginPath();
        ctx.roundRect(x, y, w, 30, { upperLeft: 8, upperRight: 8 });
        ctx.fillStyle = isHighlighted ? '#e8a838' : pal.primary;
        ctx.fill();
        ctx.shadowColor = 'transparent';
        ctx.shadowBlur = 0;

        // Title
        ctx.fillStyle = '#ffffff';
        ctx.font = 'bold 14px sans-serif';
        ctx.textAlign = 'center';
        ctx.textBaseline = 'middle';
        ctx.fillText(e.name, x + w/2, y + 15);

        // Separator
        ctx.beginPath();
        ctx.moveTo(x + 8, y + 31);
        ctx.lineTo(x + w - 8, y + 31);
        ctx.strokeStyle = pal.primary;
        ctx.lineWidth = 1;
        ctx.stroke();

        // Attributes
        (e.attributes || []).forEach((attr, i) => {
          const ay = y + 44 + i * 20;
          const isId = attr.isIdentifier || false;

          // PK badge
          if (isId) {
            ctx.fillStyle = pal.primary;
            ctx.beginPath();
            ctx.roundRect(x + 8, ay - 6, 24, 14, 3);
            ctx.fill();
            ctx.fillStyle = '#ffffff';
            ctx.font = 'bold 8px sans-serif';
            ctx.textAlign = 'center';
            ctx.textBaseline = 'middle';
            ctx.fillText('PK', x + 20, ay);
          }

          // Attribute name
          ctx.fillStyle = isId ? pal.entityIdText : pal.entityText;
          ctx.font = isId ? 'bold 12px sans-serif' : '12px sans-serif';
          ctx.textAlign = 'left';
          ctx.textBaseline = 'middle';
          ctx.fillText(attr.code || '', x + (isId ? 38 : 12), ay);

          // Type badge
          ctx.fillStyle = pal.typeText;
          ctx.font = '10px sans-serif';
          ctx.textAlign = 'right';
          const typeStr = (attr.size && attr.size > 0) ? `${attr.type}(${attr.size})` : (attr.type || '');
          ctx.fillText(typeStr, x + w - 10, ay);

          // Underline for PK
          if (isId) {
            ctx.beginPath();
            ctx.moveTo(x + 10, ay + 8);
            ctx.lineTo(x + w - 10, ay + 8);
            ctx.strokeStyle = pal.primary;
            ctx.lineWidth = 0.5;
            ctx.stroke();
          }
        });
      } catch(e) { /* skip broken entity */ }
    });
  } catch(err) {
    console.error('Render error:', err);
  }
  ctx.restore();
}

// ============================================================
// DATA MANAGEMENT
// ============================================================
async function refreshAll() {
  try {
    const entitiesRaw = await GetEntities();
    state.entities = JSON.parse(entitiesRaw || '[]');
    // Preserve canvas positions: copy x,y (from Go) to _x,_y (used by canvas)
    state.entities.forEach(function(e) {
      if (e.x !== undefined && e.x !== null && (e.x !== 0 || e.y !== 0)) {
        e._x = e.x;
        e._y = e.y;
        e._customPos = true;
      }
    });

    const assocsRaw = await GetAssociations();
    state.associations = JSON.parse(assocsRaw || '[]');
    // Preserve canvas positions for associations (from .asi import)
    state.associations.forEach(function(a) {
      if (a.x !== undefined && a.x !== null && (a.x !== 0 || a.y !== 0)) {
        a._x = a.x;
        a._y = a.y;
        a._customPos = true;
      }
    });

    const linksRaw = await GetLinks();
    state.links = JSON.parse(linksRaw || '[]');

    renderUI();
    renderSchema();
  } catch(err) {
    console.error('refreshAll error:', err);
  }
}

function renderUI() {
  try {
    renderEntityList();
    renderAssocList();
    renderLinkList();
    renderDictionary();
    populateSelects();
  } catch(err) {
    console.error('renderUI error:', err);
  }
}

// --- Entities ---
function renderEntityList() {
  const el = document.getElementById('entityList');
  if (!el) return;

  const filter = (state.filter || '').toLowerCase();
  const filtered = filter
    ? (state.entities || []).filter(e => e.name.toLowerCase().includes(filter))
    : (state.entities || []);

  // Update count badge
  const countEl = document.getElementById('entityCount');
  if (countEl) countEl.textContent = `${filtered.length}/${state.entities.length}`;

  el.innerHTML = filtered.map(e => {
    const safeName = e.name.replace(/'/g, "\\'");
    return `
    <div class="entity-item">
      <span class="name" ondblclick="window.inlineRenameEntity('${safeName}', this)">🏛️ ${e.name}</span>
      <span class="actions">
        <button onclick="window.showAddAttr('${safeName}')" title="Ajouter un attribut">➕</button>
        <button onclick="window.focusEntity('${safeName}')" title="Centrer le canvas sur cette entité">👁️</button>
        <button onclick="window.deleteEntity('${safeName}')" title="Supprimer">🗑️</button>
      </span>
    </div>
    <div class="attr-list">
      ${(e.attributes || []).map(a => {
        const safeAttrCode = a.code.replace(/'/g, "\\'");
        return `
        <div class="attr-item">
          ${a.isIdentifier ? '<span class="id-badge">PK</span>' : ''}
          <span class="attr-name" ondblclick="window.inlineRenameAttr('${safeName}','${safeAttrCode}', this)">${a.code}</span>
          <span class="attr-type">${a.type || ''}${(a.size && a.size > 0) ? '('+a.size+')' : ''}</span>
          <button class="del-attr" onclick="window.deleteAttribute('${safeName}','${safeAttrCode}')">✕</button>
        </div>`;
      }).join('')}
      <div class="attr-add-form" id="attr-form-${safeName}" style="display:none;">
        <input type="text" id="attr-name-${safeName}" placeholder="nom" autocomplete="off" />
        <div class="attr-suggest" id="attr-suggest-${safeName}"></div>
        <select id="attr-type-${safeName}">
          <option>INT</option><option>VARCHAR</option><option>TEXT</option>
          <option>DATE</option><option>DATETIME</option><option>FLOAT</option>
          <option>DECIMAL</option><option>BOOLEAN</option><option>BIGINT</option>
        </select>
        <input type="number" id="attr-size-${safeName}" placeholder="taille" value="0" style="width:50px;" />
        <label style="font-size:11px;display:flex;align-items:center;gap:2px;white-space:nowrap;">
          <input type="checkbox" id="attr-id-${safeName}" /> PK
        </label>
        <button onclick="window.addAttribute('${safeName}')">OK</button>
      </div>
    </div>`;
  }).join('');
}

window.showAddAttr = function(name) {
  const form = document.getElementById(`attr-form-${name}`);
  if (form) {
    form.style.display = form.style.display === 'none' ? 'flex' : 'none';
    if (form.style.display === 'flex') {
      const input = document.getElementById(`attr-name-${name}`);
      if (input) input.focus();
    }
  }
};

// ============================================================
// AUTOCOMPLÉTION DES ATTRIBUTS DEPUIS LE DICTIONNAIRE
// ============================================================

// Attributs du dictionnaire non utilisés par une entité ou association
function getFreeDictionaryAttrs() {
  return (state.dictionary || []).filter(e => !e.inUse);
}

// Détermine le préfixe du formulaire (entité ou association) depuis l'id du champ
function attrFormPrefix(inputId) {
  if (inputId.startsWith('assoc-attr-name-')) return 'assoc-attr-';
  if (inputId.startsWith('attr-name-')) return 'attr-';
  return '';
}

function showAttrSuggestions(input) {
  const prefix = attrFormPrefix(input.id);
  if (!prefix) return;
  const target = input.id.slice((prefix + 'name-').length);
  const box = document.getElementById(prefix + 'suggest-' + target);
  if (!box) return;

  const q = (input.value || '').trim().toLowerCase();
  const matches = getFreeDictionaryAttrs().filter(e => e.code.toLowerCase().includes(q));
  if (matches.length === 0) {
    box.innerHTML = '';
    box.style.display = 'none';
    return;
  }

  box.innerHTML = matches.slice(0, 8).map(e => {
    const code = e.code.replace(/"/g, '&quot;').replace(/'/g, '&#39;');
    const type = (e.type || '').replace(/"/g, '&quot;');
    return `<div class="attr-suggest-item" data-code="${code}" data-type="${type}" data-size="${e.size}">` +
      `<span class="s-code">${code}</span>` +
      `<span class="s-meta">${e.type || ''}${(e.size && e.size > 0) ? '(' + e.size + ')' : ''}</span>` +
      `</div>`;
  }).join('');
  box.style.display = 'block';
}

function hideAttrSuggestions() {
  document.querySelectorAll('.attr-suggest').forEach(b => {
    b.style.display = 'none';
    b.innerHTML = '';
  });
}

function applyAttrSuggestion(input, item) {
  const prefix = attrFormPrefix(input.id);
  if (!prefix) return;
  const target = input.id.slice((prefix + 'name-').length);

  input.value = item.dataset.code;
  const typeSel = document.getElementById(prefix + 'type-' + target);
  const sizeInput = document.getElementById(prefix + 'size-' + target);
  if (typeSel && item.dataset.type) typeSel.value = item.dataset.type;
  if (sizeInput && item.dataset.size) sizeInput.value = item.dataset.size;
  hideAttrSuggestions();
}

// Délégation d'événements : le DOM est re-rendu à chaque refresh
// (les listeners attachés directement seraient perdus)
document.addEventListener('input', function(e) {
  const t = e.target;
  if (t && (t.id.startsWith('attr-name-') || t.id.startsWith('assoc-attr-name-'))) {
    showAttrSuggestions(t);
  }
});

document.addEventListener('click', function(e) {
  const item = e.target.closest('.attr-suggest-item');
  if (item) {
    const form = item.closest('.attr-add-form');
    const input = form ? form.querySelector('input[type="text"]') : null;
    if (input) applyAttrSuggestion(input, item);
    e.preventDefault();
    return;
  }
  if (!e.target.closest('.attr-add-form')) {
    hideAttrSuggestions();
  }
});

document.addEventListener('keydown', function(e) {
  const t = e.target;
  const isAttrInput = t && (t.id.startsWith('attr-name-') || t.id.startsWith('assoc-attr-name-'));

  // Échap : fermer les suggestions (le guide gère son propre Échap)
  if (e.key === 'Escape') {
    hideAttrSuggestions();
    return;
  }

  if (!isAttrInput) return;

  const prefix = attrFormPrefix(t.id);
  const target = t.id.slice((prefix + 'name-').length);
  const box = document.getElementById(prefix + 'suggest-' + target);
  const items = box ? Array.from(box.querySelectorAll('.attr-suggest-item')) : [];

  // ↑/↓ : naviguer dans les suggestions
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault();
    if (items.length === 0) return;
    const dir = e.key === 'ArrowDown' ? 1 : -1;
    const currentIdx = items.findIndex(i => i.classList.contains('active'));
    const nextIdx = currentIdx === -1
      ? (dir === 1 ? 0 : items.length - 1)
      : (currentIdx + dir + items.length) % items.length;
    items.forEach(i => i.classList.remove('active'));
    items[nextIdx].classList.add('active');
    return;
  }

  // Entrée : appliquer la suggestion active, sinon valider le formulaire
  if (e.key === 'Enter') {
    e.preventDefault();
    if (items.length > 0) {
      const active = items.find(i => i.classList.contains('active')) || items[0];
      applyAttrSuggestion(t, active);
    } else if (t.id.startsWith('assoc-attr-name-')) {
      window.addAssociationAttribute(target);
    } else {
      window.addAttribute(target);
    }
  }
});

// Entrée valide les formulaires de saisie (.add-form et .attr-add-form)
// en déclenchant leur bouton de soumission (sans toucher aux champs
// d'attribut déjà gérés par l'autocomplétion ci-dessus).
document.addEventListener('keydown', function(e) {
  if (e.key !== 'Enter') return;
  const t = e.target;
  if (!t) return;
  const tag = t.tagName;
  if (tag !== 'INPUT' && tag !== 'SELECT') return;
  if (t.id.startsWith('attr-name-') || t.id.startsWith('assoc-attr-name-')) return;

  const form = t.closest('.add-form, .attr-add-form');
  if (!form) return;
  const btn = form.querySelector('button');
  if (btn) {
    e.preventDefault();
    btn.click();
  }
});

window.addAttribute = async function(entityName) {
  try {
    const code = document.getElementById(`attr-name-${entityName}`)?.value?.trim();
    if (!code) return;
    const type = document.getElementById(`attr-type-${entityName}`)?.value || 'INT';
    const size = document.getElementById(`attr-size-${entityName}`)?.value || '0';
    const isID = document.getElementById(`attr-id-${entityName}`)?.checked || false;
    const result = await AddAttribute(entityName, code, type, size, isID);
    const data = JSON.parse(result);
    if (data.error) { alert(data.error); return; }
    const nameInput = document.getElementById(`attr-name-${entityName}`);
    if (nameInput) nameInput.value = '';
    const idCheck = document.getElementById(`attr-id-${entityName}`);
    if (idCheck) idCheck.checked = false;
    const form = document.getElementById(`attr-form-${entityName}`);
    if (form) form.style.display = 'none';
    await refreshAll();
  } catch(err) {
    console.error('addAttribute error:', err);
  }
};

window.addEntity = async function() {
  try {
    const input = document.getElementById('entityNameInput');
    const name = input?.value?.trim().toUpperCase();
    if (!name) return;
    await AddEntity(name);
    if (input) input.value = '';
    await refreshAll();
  } catch(err) {
    console.error('addEntity error:', err);
  }
};

window.focusEntity = function(name) {
  const e = state.entities.find(en => en.name === name);
  if (!e || !e._x) return;
  const rect = canvas.getBoundingClientRect();
  const cw = rect.width;
  const ch = rect.height;
  zoom = 1;
  offsetX = cw/2 - (e._x + e._w/2) * zoom;
  offsetY = ch/2 - (e._y + e._h/2) * zoom;
  // Highlight entity with a glow
  state.highlightedEntity = name;
  renderSchema();
  switchTab('modele');
  // Auto-clear highlight after 3s
  setTimeout(() => {
    if (state.highlightedEntity === name) {
      state.highlightedEntity = null;
      renderSchema();
    }
  }, 3000);
};

window.deleteEntity = async function(name) {
  if (!confirm(`Supprimer l'entité "${name}" ?`)) return;
  try {
    await DeleteEntity(name);
    await refreshAll();
  } catch(err) {
    console.error('deleteEntity error:', err);
  }
};

window.deleteAttribute = async function(entityName, code) {
  try {
    await DeleteAttribute(entityName, code);
    await refreshAll();
  } catch(err) {
    console.error('deleteAttribute error:', err);
  }
};

window.showAddAssocAttr = function(name) {
  const form = document.getElementById(`assoc-attr-form-${name}`);
  if (form) {
    form.style.display = form.style.display === 'none' ? 'flex' : 'none';
    if (form.style.display === 'flex') {
      const input = document.getElementById(`assoc-attr-name-${name}`);
      if (input) input.focus();
    }
  }
};

window.addAssociationAttribute = async function(assocName) {
  try {
    const code = document.getElementById(`assoc-attr-name-${assocName}`)?.value?.trim();
    if (!code) return;
    const type = document.getElementById(`assoc-attr-type-${assocName}`)?.value || 'INT';
    const size = document.getElementById(`assoc-attr-size-${assocName}`)?.value || '0';
    const result = await AddAssociationAttribute(assocName, code, type, size);
    const data = JSON.parse(result);
    if (data.error) { alert(data.error); return; }
    const input = document.getElementById(`assoc-attr-name-${assocName}`);
    if (input) input.value = '';
    const form = document.getElementById(`assoc-attr-form-${assocName}`);
    if (form) form.style.display = 'none';
    await refreshAll();
  } catch(err) {
    console.error('addAssociationAttribute error:', err);
  }
};

window.deleteAssociationAttribute = async function(assocName, code) {
  try {
    await DeleteAssociationAttribute(assocName, code);
    await refreshAll();
  } catch(err) {
    console.error('deleteAssociationAttribute error:', err);
  }
};

// --- Associations ---
function renderAssocList() {
  const el = document.getElementById('assocList');
  if (!el) return;
  el.innerHTML = (state.associations || []).map(a => {
    const safeName = a.name.replace(/'/g, "\\'");
    return `
    <div class="entity-item">
      <span class="name" ondblclick="window.inlineRenameAssoc('${safeName}', this)">🔷 ${a.name}</span>
      <span class="actions">
        <button onclick="window.showAddAssocAttr('${safeName}')" title="Ajouter un attribut">➕</button>
        <button onclick="window.deleteAssociation('${safeName}')" title="Supprimer">🗑️</button>
      </span>
    </div>
    <div class="attr-list">
      ${(a.attributes || []).map(attr => {
        const safeAttrCode = attr.code.replace(/'/g, "\\'");
        return `
        <div class="attr-item">
          <span class="attr-name" ondblclick="window.inlineRenameAssocAttr('${safeName}','${safeAttrCode}', this)">${attr.code}</span>
          <span class="attr-type">${attr.type || ''}${(attr.size && attr.size > 0) ? '('+attr.size+')' : ''}</span>
          <button class="del-attr" onclick="window.deleteAssociationAttribute('${safeName}','${safeAttrCode}')">✕</button>
        </div>`;
      }).join('')}
      <div class="attr-add-form" id="assoc-attr-form-${safeName}" style="display:none;">
        <input type="text" id="assoc-attr-name-${safeName}" placeholder="nom" autocomplete="off" />
        <div class="attr-suggest" id="assoc-attr-suggest-${safeName}"></div>
        <select id="assoc-attr-type-${safeName}">
          <option>INT</option><option>VARCHAR</option><option>TEXT</option>
          <option>DATE</option><option>DATETIME</option><option>FLOAT</option>
          <option>DECIMAL</option><option>BOOLEAN</option><option>BIGINT</option>
        </select>
        <input type="number" id="assoc-attr-size-${safeName}" placeholder="taille" value="0" style="width:50px;" />
        <button onclick="window.addAssociationAttribute('${safeName}')">OK</button>
      </div>
    </div>`;
  }).join('');
}

window.addAssociation = async function() {
  try {
    const input = document.getElementById('assocNameInput');
    const name = input?.value?.trim().toLowerCase();
    if (!name) return;
    await AddAssociation(name);
    if (input) input.value = '';
    await refreshAll();
  } catch(err) {
    console.error('addAssociation error:', err);
  }
};

window.deleteAssociation = async function(name) {
  if (!confirm(`Supprimer l'association "${name}" ?`)) return;
  try {
    await DeleteAssociation(name);
    await refreshAll();
  } catch(err) {
    console.error('deleteAssociation error:', err);
  }
};

// --- Links ---
function renderLinkList() {
  const el = document.getElementById('linkList');
  if (!el) return;
  el.innerHTML = (state.links || []).map(l => {
    const safeEntity = l.entityName.replace(/'/g, "\\'");
    const safeAssoc = l.associationName.replace(/'/g, "\\'");
    return `
    <div class="link-item">
      <span>${l.entityName} —(${l.cardMin},${l.cardMax})— ${l.associationName}</span>
      <button onclick="window.deleteLink('${safeEntity}','${safeAssoc}')" class="link-del">✕</button>
    </div>`;
  }).join('');
}

function populateSelects() {
  const entitySel = document.getElementById('linkEntity');
  const assocSel = document.getElementById('linkAssoc');
  if (entitySel) entitySel.innerHTML = (state.entities || []).map(e => `<option value="${e.name}">${e.name}</option>`).join('');
  if (assocSel) assocSel.innerHTML = (state.associations || []).map(a => `<option value="${a.name}">${a.name}</option>`).join('');
}

// --- Filter ---

// --- Inline rename ---
window.inlineRenameEntity = async function(oldName, span) {
  const input = document.createElement('input');
  input.type = 'text';
  input.value = oldName;
  input.className = 'search-input';
  input.style.width = '100%';
  input.style.padding = '2px 6px';
  span.textContent = '';
  span.style.flex = '1';
  span.appendChild(input);
  input.focus();
  input.select();
  input.onblur = async () => {
    const newName = input.value.trim().toUpperCase();
    if (newName && newName !== oldName) {
      const result = await RenameEntity(oldName, newName);
      const data = JSON.parse(result);
      if (data.error) { alert(data.error); }
    }
    await refreshAll();
  };
  input.onkeydown = (e) => { if (e.key === 'Enter') input.blur(); if (e.key === 'Escape') { input.value = oldName; input.blur(); } };
};

window.inlineRenameAssoc = async function(oldName, span) {
  const input = document.createElement('input');
  input.type = 'text';
  input.value = oldName;
  input.className = 'search-input';
  input.style.width = '100%';
  input.style.padding = '2px 6px';
  span.textContent = '';
  span.style.flex = '1';
  span.appendChild(input);
  input.focus();
  input.select();
  input.onblur = async () => {
    const newName = input.value.trim().toLowerCase();
    if (newName && newName !== oldName) {
      const result = await RenameAssociation(oldName, newName);
      const data = JSON.parse(result);
      if (data.error) { alert(data.error); }
    }
    await refreshAll();
  };
  input.onkeydown = (e) => { if (e.key === 'Enter') input.blur(); if (e.key === 'Escape') { input.value = oldName; input.blur(); } };
};

window.inlineRenameAttr = async function(entityName, oldCode, span) {
  // Get current type and size from state
  var entity = (state.entities || []).find(function(e) { return e.name === entityName; });
  var attr = entity ? (entity.attributes || []).find(function(a) { return a.code === oldCode; }) : null;
  var currentType = (attr && attr.type) || '';
  var currentSize = (attr && attr.size) || '';
  var currentIsID = !!(attr && attr.isIdentifier);

  // Create inline edit container
  var container = document.createElement('div');
  container.style.display = 'flex';
  container.style.gap = '4px';
  container.style.alignItems = 'center';
  container.style.flex = '1';

  var codeInput = document.createElement('input');
  codeInput.type = 'text';
  codeInput.value = oldCode;
  codeInput.style.flex = '1';
  codeInput.style.padding = '2px 6px';
  codeInput.style.fontSize = '11px';
  codeInput.style.border = '1px solid var(--primary)';
  codeInput.style.borderRadius = '3px';
  codeInput.style.background = 'var(--surface)';
  codeInput.style.color = 'var(--text)';

  var typeSelect = document.createElement('select');
  typeSelect.style.fontSize = '11px';
  typeSelect.style.padding = '2px';
  typeSelect.style.border = '1px solid var(--primary)';
  typeSelect.style.borderRadius = '3px';
  typeSelect.style.background = 'var(--surface)';
  typeSelect.style.color = 'var(--text)';
  ['INT','BIGINT','VARCHAR','TEXT','DATE','DATETIME','DECIMAL','FLOAT','BOOLEAN','BLOB'].forEach(function(t) {
    var opt = document.createElement('option');
    opt.value = t;
    opt.textContent = t;
    if (t === currentType) opt.selected = true;
    typeSelect.appendChild(opt);
  });

  var sizeInput = document.createElement('input');
  sizeInput.type = 'text';
  sizeInput.value = currentSize > 0 ? currentSize : '';
  sizeInput.style.width = '50px';
  sizeInput.style.padding = '2px 4px';
  sizeInput.style.fontSize = '11px';
  sizeInput.style.border = '1px solid var(--primary)';
  sizeInput.style.borderRadius = '3px';
  sizeInput.style.background = 'var(--surface)';
  sizeInput.style.color = 'var(--text)';
  sizeInput.placeholder = 'T';

  var pkLabel = document.createElement('label');
  pkLabel.style.fontSize = '11px';
  pkLabel.style.display = 'flex';
  pkLabel.style.alignItems = 'center';
  pkLabel.style.gap = '2px';
  pkLabel.style.whiteSpace = 'nowrap';
  var pkInput = document.createElement('input');
  pkInput.type = 'checkbox';
  pkInput.checked = currentIsID;
  pkLabel.appendChild(pkInput);
  pkLabel.appendChild(document.createTextNode('PK'));

  var okBtn = document.createElement('button');
  okBtn.textContent = 'OK';
  okBtn.style.fontSize = '11px';
  okBtn.style.padding = '2px 8px';
  okBtn.style.cursor = 'pointer';
  okBtn.style.border = '1px solid var(--primary)';
  okBtn.style.borderRadius = '3px';
  okBtn.style.background = 'var(--primary)';
  okBtn.style.color = '#fff';

  container.appendChild(codeInput);
  container.appendChild(typeSelect);
  container.appendChild(sizeInput);
  container.appendChild(pkLabel);
  container.appendChild(okBtn);

  span.textContent = '';
  span.style.flex = '1';
  span.appendChild(container);
  codeInput.focus();
  codeInput.select();

  async function save() {
    var newCode = codeInput.value.trim();
    var newType = typeSelect.value;
    var newSize = sizeInput.value.trim() || '0';
    var newIsID = pkInput.checked;
    if (newCode && (newCode !== oldCode || newType !== currentType || newSize !== String(currentSize) || newIsID !== currentIsID)) {
      const result = await UpdateAttribute(entityName, oldCode, newCode, newType, newSize, newIsID);
      const data = JSON.parse(result);
      if (data.error) { alert(data.error); return; }
    }
    refreshAll();
  }

  // Save on Enter (any field)
  function onKeydown(e) {
    if (e.key === 'Enter') { save(); }
    if (e.key === 'Escape') { refreshAll(); }
    e.stopPropagation();
  }
  codeInput.onkeydown = onKeydown;
  typeSelect.onkeydown = onKeydown;
  sizeInput.onkeydown = onKeydown;
  pkInput.onkeydown = onKeydown;

  // Save on OK button
  okBtn.onclick = function(e) { e.stopPropagation(); save(); };

  // Save on click outside
  var docHandler = function(e) {
    if (!container.contains(e.target)) {
      document.removeEventListener('mousedown', docHandler, true);
      save();
    }
  };
  document.addEventListener('mousedown', docHandler, true);
};

window.inlineRenameAssocAttr = async function(assocName, oldCode, span) {
  const input = document.createElement('input');
  input.type = 'text';
  input.value = oldCode;
  input.className = 'search-input';
  input.style.width = '100%';
  input.style.padding = '2px 6px';
  span.textContent = '';
  span.style.flex = '1';
  span.appendChild(input);
  input.focus();
  input.select();
  input.onblur = async () => {
    const newCode = input.value.trim();
    if (newCode && newCode !== oldCode) {
      const result = await RenameAssociationAttribute(assocName, oldCode, newCode);
      const data = JSON.parse(result);
      if (data.error) { alert(data.error); }
    }
    await refreshAll();
  };
  input.onkeydown = (e) => { if (e.key === 'Enter') input.blur(); if (e.key === 'Escape') { input.value = oldCode; input.blur(); } };
};

window.filterDictionary = function() {
  const input = document.getElementById('dicoSearch');
  state.dicoFilter = input?.value || '';
  renderDictionary();
};

window.filterEntities = function() {
  const input = document.getElementById('entitySearch');
  state.filter = input?.value || '';
  renderEntityList();
};

// --- Dictionary ---
async function renderDictionary() {
  try {
    const raw = await GetDictionary();
    const entries = JSON.parse(raw || '[]');
    state.dictionary = entries;
    const el = document.getElementById('dictionaryList');
    if (!el) return;

    const filter = (state.dicoFilter || '').toLowerCase();
    const filtered = filter
      ? entries.filter(e => e.code.toLowerCase().includes(filter) || (e.type || '').toLowerCase().includes(filter) || (e.usedBy || '').toLowerCase().includes(filter))
      : entries;

    el.innerHTML = filtered.map(e => {
      const safeCode = (e.code || '').replace(/'/g, "\\'").replace(/"/g, '&quot;');
      return `
      <div class="dico-entry">
        <span class="dico-code">${e.code}</span>
        <span class="dico-type">${e.type}${(e.size && e.size > 0) ? '('+e.size+')' : ''}</span>
        <span class="dico-used ${e.inUse ? 'yes' : 'no'}">${e.inUse ? '✓ utilisé' : '✗ libre'}</span>
        <span class="dico-entity">${e.usedBy || ''}</span>
        <button class="dico-del" onclick="window.deleteDictionaryEntry('${safeCode}')" title="Supprimer l'attribut du dictionnaire et des entités/associations qui l'utilisent">✕</button>
      </div>`;
    }).join('');
  } catch(err) {
    console.error('renderDictionary error:', err);
  }
}

window.addDictionaryEntry = async function() {
  try {
    const name = document.getElementById('dicoNameInput')?.value?.trim();
    if (!name) return;
    const type = document.getElementById('dicoTypeInput')?.value || 'INT';
    const size = document.getElementById('dicoSizeInput')?.value || '0';
    const result = await AddDictionaryEntry(name, type, size);
    const data = JSON.parse(result);
    if (data.error) { alert(data.error); return; }
    document.getElementById('dicoNameInput').value = '';
    document.getElementById('dicoSizeInput').value = '0';
    await renderDictionary();
  } catch(err) {
    console.error('addDictionaryEntry error:', err);
  }
};

window.deleteDictionaryEntry = async function(code) {
  try {
    const ok = confirm(`Supprimer l'attribut « ${code} » du dictionnaire et de toutes les entités/associations qui l'utilisent ?`);
    if (!ok) return;
    await DeleteDictionaryEntry(code);
    await refreshAll();
  } catch(err) {
    console.error('deleteDictionaryEntry error:', err);
  }
};

window.addLink = async function() {
  try {
    const entity = document.getElementById('linkEntity')?.value;
    const assoc = document.getElementById('linkAssoc')?.value;
    const cardMin = document.getElementById('linkCardMin')?.value || '0';
    const cardMax = document.getElementById('linkCardMax')?.value || 'N';
    if (!entity || !assoc) return;
    await AddLink(entity, assoc, cardMin, cardMax);
    await refreshAll();
  } catch(err) {
    console.error('addLink error:', err);
  }
};

window.deleteLink = async function(entity, assoc) {
  try {
    await DeleteLink(entity, assoc);
    await refreshAll();
  } catch(err) {
    console.error('deleteLink error:', err);
  }
};

// --- SQL Generation ---
window.generateSQL = async function() {
  try {
    const syntax = document.getElementById('sqlSyntax')?.value || 'MySQL';
    switchTab('sql');
    const output = document.getElementById('sqlOutput');
    const section = document.getElementById('sqlOutputSection');
    if (output) output.textContent = 'Génération en cours...';
    if (section) section.style.display = 'block';

    const sql = await GenerateSQL(syntax);

    if (sql.startsWith('-- Error:')) {
      if (output) output.textContent = sql;
      alert('⚠️ Erreur de génération :\n\n' + sql);
      return;
    }

    if (output) output.textContent = sql;
  } catch(err) {
    console.error('generateSQL error:', err);
    alert('⚠️ Erreur : ' + (err.message || err));
  }
};

window.copySQL = function() {
  const text = document.getElementById('sqlOutput')?.textContent || '';
  navigator.clipboard.writeText(text).then(() => {
    const btn = document.querySelector('#sqlOutputSection button');
    if (btn) {
      btn.textContent = '✅ Copié !';
      setTimeout(() => btn.textContent = '📋 Copier', 2000);
    }
  });
};

window.clearModel = async function() {
  if (state.entities.length === 0 && state.associations.length === 0) return;
  if (!confirm('Créer un nouveau modèle ? Les données actuelles seront perdues.')) return;
  try {
    await ClearModel();
    const section = document.getElementById('sqlOutputSection');
    if (section) section.style.display = 'none';
    await refreshAll();
  } catch(err) {
    console.error('clearModel error:', err);
  }
};



window.importFile = async function() {
  try {
    const result = await ImportFile();
    const data = JSON.parse(result);
    if (data.error) {
      alert('⚠️ Erreur : ' + data.error);
      return;
    }
    if (data.cancelled) return;
    switchTab('modele');
    document.getElementById('sqlOutputSection').style.display = 'none';
    await refreshAll();
    alert(`✅ ${data.tables || data.entities} éléments importés depuis ${data.format}`);
  } catch(err) {
    console.error('importFile error:', err);
  }
};

window.exportASI = async function() {
  try {
    const result = await ExportASIFile();
    const data = JSON.parse(result);
    if (data.error) {
      alert('Erreur : ' + data.error);
      return;
    }
    if (data.cancelled) return;
    alert('Modèle sauvegardé : ' + data.path);
  } catch(err) {
    console.error('export error:', err);
  }
};

// ============================================================
// TAB SWITCHING
// ============================================================
window.switchTab = function(tab) {
  document.querySelectorAll('.tab-btn').forEach(b => b.classList.remove('active'));
  document.getElementById('tab-' + tab).classList.add('active');
  document.querySelectorAll('.tab-content').forEach(p => p.style.display = 'none');
  document.getElementById('panel-' + tab).style.display = 'flex';
  // Refresh dictionary when switching to that tab
  if (tab === 'dico') renderDictionary();
  if (tab === 'sql') { /* refresh if needed */ }
};

// --- Guide ---
import guideHtml from './guide.html?raw';
import interfaceScreenshot from './assets/analysesi-interface.png';

window.openGuide = async function() {
  const overlay = document.getElementById('guideOverlay');
  const body = document.getElementById('guideBody');
  if (!overlay || !body) return;
  const version = await GetVersion();
  
  let html = guideHtml.replace(/\{\{VERSION\}\}/g, version);
  html = html.replace(/\{\{SCREENSHOT\}\}/g, interfaceScreenshot);
  body.innerHTML = html;
  
  // Fix TOC links: scroll inside the modal instead of the main page
  body.querySelectorAll('a[href^="#"]').forEach(function(a) {
    a.addEventListener('click', function(e) {
      e.preventDefault();
      const targetId = this.getAttribute('href').substring(1);
      const target = document.getElementById(targetId);
      if (target) {
        target.scrollIntoView({ behavior: 'smooth', block: 'start' });
      }
    });
  });
  
  overlay.style.display = 'flex';
  document.body.style.overflow = 'hidden';
};

window.closeGuide = function(e) {
  if (e && e.target !== e.currentTarget) return; // only close when clicking overlay or close button
  const overlay = document.getElementById('guideOverlay');
  if (overlay) overlay.style.display = 'none';
  document.body.style.overflow = '';
};

// Close on Escape key
document.addEventListener('keydown', function(e) {
  if (e.key === 'Escape') {
    const overlay = document.getElementById('guideOverlay');
    if (overlay && overlay.style.display === 'flex') {
      overlay.style.display = 'none';
      document.body.style.overflow = '';
    }
  }
});

// --- Custom DB select ---
window.toggleDbDropdown = function() {
  const dd = document.getElementById('dbDropdown');
  const sel = document.getElementById('dbSelect');
  if (!dd) return;
  const isOpen = dd.style.display === 'block';
  dd.style.display = isOpen ? 'none' : 'block';
  sel.classList.toggle('open', !isOpen);
};

window.selectDb = function(value) {
  document.getElementById('sqlSyntax').value = value;
  document.getElementById('dbLabel').textContent = value;
  // Update trigger icon
  const triggerIcon = document.querySelector('.db-select-trigger .db-icon');
  const selectedOption = document.querySelector(`.db-option[data-value="${value}"]`);
  if (triggerIcon && selectedOption) {
    triggerIcon.outerHTML = selectedOption.querySelector('.db-icon').outerHTML;
  }
  const dd = document.getElementById('dbDropdown');
  dd.querySelectorAll('.db-option').forEach(o => o.classList.remove('selected'));
  dd.querySelector(`[data-value="${value}"]`).classList.add('selected');
  dd.style.display = 'none';
  document.getElementById('dbSelect').classList.remove('open');
};

// Close dropdown on outside click
document.addEventListener('click', function(e) {
  const sel = document.getElementById('dbSelect');
  if (sel && !sel.contains(e.target)) {
    const dd = document.getElementById('dbDropdown');
    if (dd) { dd.style.display = 'none'; sel.classList.remove('open'); }
  }
});

// ============================================================
// CANVAS INTERACTION (pan, zoom & entity drag)
// ============================================================
let dragTarget = null;      // entity being dragged
let dragOffsetX = 0;
let dragOffsetY = 0;

// Hit-test: find entity at canvas coordinates (accounting for zoom & pan)
function hitTestEntity(screenX, screenY) {
  // Convert screen coordinates to world coordinates
  const wx = (screenX - offsetX) / zoom;
  const wy = (screenY - offsetY) / zoom;
  for (let i = state.entities.length - 1; i >= 0; i--) {
    const e = state.entities[i];
    if (!e._x || !e._y || !e._w || !e._h) continue;
    if (wx >= e._x && wx <= e._x + e._w && wy >= e._y && wy <= e._y + e._h) {
      return e;
    }
  }
  return null;
}

function hitTestAssociation(screenX, screenY) {
  // Convert screen coordinates to world coordinates
  const wx = (screenX - offsetX) / zoom;
  const wy = (screenY - offsetY) / zoom;
  for (let i = state.associations.length - 1; i >= 0; i--) {
    const a = state.associations[i];
    if (!a._x || !a._y || !a._w || !a._h) continue;
    if (wx >= a._x && wx <= a._x + a._w && wy >= a._y && wy <= a._y + a._h) {
      return a;
    }
  }
  return null;
}

canvas.addEventListener('wheel', (e) => {
  e.preventDefault();
  if (e.ctrlKey || e.metaKey) {
    // Ctrl+wheel → zoom
    const oldZoom = zoom;
    zoom *= 1 - e.deltaY * 0.001;
    zoom = Math.max(0.15, Math.min(5, zoom));
    const rect = canvas.getBoundingClientRect();
    const mx = (e.clientX - rect.left);
    const my = (e.clientY - rect.top);
    offsetX = mx - (mx - offsetX) * (zoom / oldZoom);
    offsetY = my - (my - offsetY) * (zoom / oldZoom);
  } else {
    offsetX -= e.deltaX;
    offsetY -= e.deltaY;
  }
  renderSchema();
}, { passive: false });

canvas.addEventListener('mousedown', (e) => {
  const rect = canvas.getBoundingClientRect();
  const mx = (e.clientX - rect.left);
  const my = (e.clientY - rect.top);

  let hit = hitTestEntity(mx, my);
  if (!hit) hit = hitTestAssociation(mx, my);
  if (hit && e.button === 0) {
    dragTarget = hit;
    dragOffsetX = (mx - offsetX) / zoom - hit._x;
    dragOffsetY = (my - offsetY) / zoom - hit._y;
    canvas.style.cursor = 'grabbing';
    return;
  }

  if (e.button === 1 || e.button === 0) {
    isPanning = true;
    panStart.x = e.clientX - offsetX;
    panStart.y = e.clientY - offsetY;
    canvas.style.cursor = 'grabbing';
  }
});

canvas.addEventListener('mousemove', (e) => {
  if (dragTarget) {
    const rect = canvas.getBoundingClientRect();
    dragTarget._x = ((e.clientX - rect.left) - offsetX) / zoom - dragOffsetX;
    dragTarget._y = ((e.clientY - rect.top) - offsetY) / zoom - dragOffsetY;
    dragTarget._customPos = true;
    renderSchema();
    return;
  }
  if (isPanning) {
    offsetX = e.clientX - panStart.x;
    offsetY = e.clientY - panStart.y;
    renderSchema();
  }
});

// Sauvegarde la position de l'objet déplacé (entité ou association)
function saveDragPosition() {
  if (!dragTarget) return;
  const name = dragTarget.name;
  const x = Math.round(dragTarget._x);
  const y = Math.round(dragTarget._y);
  const isAssoc = state.associations.includes(dragTarget);
  dragTarget = null;
  canvas.style.cursor = 'default';
  if (!name) return;
  if (isAssoc) {
    SetAssociationPosition(name, x, y);
  } else {
    SetEntityPosition(name, x, y);
  }
}

canvas.addEventListener('mouseup', () => {
  if (dragTarget) {
    saveDragPosition();
    return;
  }
  isPanning = false;
  canvas.style.cursor = 'default';
});

canvas.addEventListener('mouseleave', () => {
  if (dragTarget) {
    saveDragPosition();
  }
  isPanning = false;
  canvas.style.cursor = 'default';
});

// ============================================================
// THÈME (clair / sombre)
// ============================================================
const THEME_KEY = 'analysesi-theme';

function applyTheme(theme) {
  const dark = theme === 'dark';
  document.documentElement.setAttribute('data-theme', dark ? 'dark' : 'light');
  const btn = document.getElementById('themeToggle');
  if (btn) {
    btn.textContent = dark ? '☀️' : '🌙';
    btn.title = dark ? 'Passer au thème clair' : 'Passer au thème sombre';
  }
}

window.toggleTheme = function() {
  const isDark = document.documentElement.getAttribute('data-theme') === 'dark';
  const next = isDark ? 'light' : 'dark';
  try { localStorage.setItem(THEME_KEY, next); } catch (e) { /* stockage indisponible */ }
  applyTheme(next);
  renderSchema();
};

(function initTheme() {
  let saved = null;
  try { saved = localStorage.getItem(THEME_KEY); } catch (e) { /* stockage indisponible */ }
  applyTheme(saved === 'dark' ? 'dark' : 'light');
})();

// ============================================================
// INIT
// ============================================================
window.addEventListener('resize', resizeCanvas);
resizeCanvas();
refreshAll();

// Set version in header
GetVersion().then(v => {
  const el = document.getElementById('versionLabel');
  if (el) el.textContent = v;
});
