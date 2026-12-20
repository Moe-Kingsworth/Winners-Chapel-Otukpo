/* Living Faith Church Otukpo · administration interface */
(function () {
  'use strict';

  const $ = (id) => document.getElementById(id);
  const qs = (sel, root = document) => root.querySelector(sel);
  const qsa = (sel, root = document) => Array.from(root.querySelectorAll(sel));
  const esc = (value) => String(value ?? '').replace(/[&<>"']/g, (c) => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  }[c]));
  const attr = esc;
  const stripHtml = (value) => String(value ?? '').replace(/<[^>]*>/g, '');
  const pad2 = (n) => String(n).padStart(2, '0');
  const DAY_NAMES = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];

  const state = {
    user: null,
    view: 'dashboard',
    editing: null,
    reviewItem: null,
    submissionFilters: { kind: '', status: '' },
    prayerDraft: null,
    mediaEdit: null,
  };

  function getCookie(name) {
    const prefix = name + '=';
    for (const part of document.cookie.split(';')) {
      const trimmed = part.trim();
      if (trimmed.startsWith(prefix)) return decodeURIComponent(trimmed.slice(prefix.length));
    }
    return '';
  }

  function showBanner(message, isError) {
    const banner = $('statusBanner');
    if (!banner) return;
    banner.textContent = message || '';
    banner.hidden = !message;
    banner.classList.toggle('error', Boolean(isError));
    if (message) banner.scrollIntoView({ block: 'nearest' });
  }
  function clearBanner() { showBanner(''); }

  async function api(path, options = {}) {
    const method = (options.method || 'GET').toUpperCase();
    const headers = Object.assign({ 'Accept': 'application/json' }, options.headers || {});
    let body = options.body;
    if (body !== undefined && !(body instanceof FormData)) {
      headers['Content-Type'] = 'application/json';
      body = JSON.stringify(body);
    }
    if (['POST', 'PUT', 'PATCH', 'DELETE'].includes(method) && !path.startsWith('/admin/login')) {
      const csrf = getCookie('lfc_admin_csrf');
      if (csrf) headers['X-CSRF-Token'] = csrf;
    }
    const response = await fetch('/api/v1' + path, {
      method,
      headers,
      body,
      credentials: 'same-origin',
      cache: 'no-store',
    });
    if (response.status === 204) return null;
    const data = await response.json().catch(() => ({}));
    if (!response.ok) {
      if (response.status === 401 && !path.startsWith('/admin/login')) {
        showLogin();
      }
      const error = data && data.error ? data.error : {};
      const fields = error.fields ? Object.values(error.fields).join(' ') : '';
      const err = new Error(fields || error.message || ('Request failed with ' + response.status));
      err.status = response.status;
      err.code = error.code || '';
      throw err;
    }
    return data;
  }

  function showLogin() {
    state.user = null;
    $('adminShell').hidden = true;
    $('loginView').hidden = false;
    $('loginStatus').hidden = true;
    $('loginStatus').textContent = '';
    setTimeout(() => { if ($('loginEmail')) $('loginEmail').focus(); }, 30);
  }

  function showShell() {
    $('loginView').hidden = true;
    $('adminShell').hidden = false;
    renderNav();
    renderWhoAmI();
  }

  function renderWhoAmI() {
    if (!state.user) return;
    $('whoAmI').innerHTML = '<strong>' + esc(state.user.name) + '</strong><br>' + esc(state.user.email) + '<br><span class="eyebrow">' + esc(state.user.role) + '</span>';
  }

  const NAV_ITEMS = [
    { id: 'dashboard', label: 'Dashboard', title: 'Dashboard', eyebrow: 'Overview' },
    { id: 'church', label: 'Church settings', title: 'Church settings', eyebrow: 'Contact & site information', adminOnly: true },
    { id: 'programmes', label: 'Weekly programmes', title: 'Weekly programmes', eyebrow: 'Services & weekly gatherings' },
    { id: 'units', label: 'Service units', title: 'Service units', eyebrow: 'Ministries & teams' },
    { id: 'announcements', label: 'Announcements', title: 'Announcement bulletin', eyebrow: 'Slides & notices' },
    { id: 'prayer', label: 'Prayer bulletins', title: 'Prayer bulletins', eyebrow: 'Covenant Hour of Prayers' },
    { id: 'hymns', label: 'Hymns', title: 'Congregational hymns', eyebrow: 'Praise & worship' },
    { id: 'events', label: 'Events', title: 'Church events', eyebrow: 'Calendar & special programmes' },
    { id: 'submissions', label: 'Prayer, testimonies & enquiries', title: 'Submissions', eyebrow: 'Prayer requests, testimonies & interests' },
    { id: 'media', label: 'Media library', title: 'Media library', eyebrow: 'Images & uploads' },
    { id: 'users', label: 'Administrators', title: 'Administrators', eyebrow: 'Access & roles', adminOnly: true },
  ];

  function isAdmin() { return state.user && state.user.role === 'admin'; }

  function renderNav() {
    const nav = $('adminNav');
    nav.innerHTML = NAV_ITEMS.filter((item) => !item.adminOnly || isAdmin()).map((item) =>
      '<button type="button" data-view="' + item.id + '" class="' + (state.view === item.id ? 'active' : '') + '">' + esc(item.label) + '</button>'
    ).join('');
    nav.onclick = function (e) {
      const button = e.target.closest('[data-view]');
      if (!button) return;
      state.editing = null;
      state.reviewItem = null;
      state.prayerDraft = null;
      state.mediaEdit = null;
      switchView(button.dataset.view);
    };
  }

  function switchView(view, options = {}) {
    const item = NAV_ITEMS.find((n) => n.id === view);
    if (!item || (item.adminOnly && !isAdmin())) {
      showBanner('You do not have permission to open that section.', true);
      return;
    }
    if (state.view === view && options.fromLocation && !options.force) return;
    state.view = view;
    state.editing = null;
    state.reviewItem = null;
    state.prayerDraft = null;
    state.mediaEdit = null;
    if (!options.fromLocation) {
      try { history.pushState({ view }, '', '#' + view); } catch (_) { /* history unavailable */ }
    }
    renderNav();
    $('sidebar').classList.remove('open');
    clearBanner();
    renderView();
  }

  function viewFromLocation() {
    const hash = String(location.hash || '').replace(/^#/, '').trim();
    const item = NAV_ITEMS.find((n) => n.id === hash);
    if (item && (!item.adminOnly || isAdmin())) return item.id;
    return 'dashboard';
  }

  async function renderView() {
    const item = NAV_ITEMS.find((n) => n.id === state.view) || NAV_ITEMS[0];
    $('viewTitle').textContent = item.title;
    $('viewEyebrow').textContent = item.eyebrow;
    const root = $('mainContent');
    root.innerHTML = '<div class="panel"><p class="muted">Loading…</p></div>';
    try {
      switch (state.view) {
        case 'dashboard': await renderDashboard(root); break;
        case 'church': await renderChurch(root); break;
        case 'programmes': await renderProgrammes(root); break;
        case 'units': await renderUnits(root); break;
        case 'announcements': await renderAnnouncements(root); break;
        case 'prayer': await renderPrayer(root); break;
        case 'hymns': await renderHymns(root); break;
        case 'events': await renderEvents(root); break;
        case 'submissions': await renderSubmissions(root); break;
        case 'media': await renderMedia(root); break;
        case 'users': await renderUsers(root); break;
        default: root.innerHTML = '<div class="panel"><p class="muted">Select a section.</p></div>';
      }
    } catch (error) {
      root.innerHTML = '<div class="panel"><p class="form-error">' + esc(error.message || 'Could not load this section.') + '</p><button class="btn" type="button" id="retryView">Try again</button></div>';
      const retry = $('retryView');
      if (retry) retry.onclick = () => renderView();
    }
  }

  function panelHead(title, subtitle, actionsHtml) {
    return '<div class="panel-head"><div><h2>' + esc(title) + '</h2>' + (subtitle ? '<p>' + esc(subtitle) + '</p>' : '') + '</div><div class="actions">' + (actionsHtml || '') + '</div></div>';
  }

  function listActions(id, editLabel = 'Edit') {
    return '<div class="actions"><button class="btn ghost small" type="button" data-edit="' + attr(id) + '">' + esc(editLabel) + '</button>' +
      '<button class="btn danger small" type="button" data-delete="' + attr(id) + '">Delete</button></div>';
  }

  function publishedPill(value) {
    return value ? '<span class="pill pub">Published</span>' : '<span class="pill">Draft</span>';
  }

  function contentStatusPill(item) {
    if (item && item.archived_at) return '<span class="pill archived">Archived</span>';
    return publishedPill(Boolean(item && item.is_published));
  }

  function publicRouteFor(resource, item) {
    const routes = {
      programmes: '/#programme',
      'service-units': '/#service-units',
      announcements: '/#announcements',
      'prayer-bulletins': '/#prayer-bulletin',
      hymns: '/#hymns',
    };
    if (!routes[resource]) return '';
    if (!item || !item.is_published || item.archived_at) return '';
    return routes[resource];
  }

  function contentActions(item, resource) {
    const id = attr(item.id);
    let html = '<div class="actions"><button class="btn ghost small" type="button" data-edit="' + id + '">Edit</button>';
    const viewUrl = publicRouteFor(resource, item);
    if (viewUrl) html += '<a class="btn ghost small" href="' + attr(viewUrl) + '" target="_blank" rel="noopener">View</a>';
    if (item.archived_at) {
      html += '<button class="btn ghost small" type="button" data-archive="false" data-id="' + id + '">Restore</button>';
    } else {
      html += '<button class="btn ghost small" type="button" data-publish="' + (item.is_published ? 'false' : 'true') + '" data-id="' + id + '">' + (item.is_published ? 'Unpublish' : 'Publish') + '</button>';
      html += '<button class="btn ghost small" type="button" data-archive="true" data-id="' + id + '">Archive</button>';
    }
    html += '<button class="btn danger small" type="button" data-delete="' + id + '">Delete</button></div>';
    return html;
  }

  function bindContentActions(root, endpoint, resource, items, onEdit) {
    bindDelete(root, endpoint);
    qsa('[data-edit]', root).forEach((btn) => {
      btn.onclick = () => {
        const item = items.find((x) => x.id === btn.dataset.edit);
        if (onEdit) onEdit(item); else { state.editing = item; renderView(); }
      };
    });
    qsa('[data-publish]', root).forEach((btn) => {
      btn.onclick = async function () {
        const publish = btn.dataset.publish === 'true';
        if (!publish && !confirm('Unpublish this item? It will no longer be visible on the public website.')) return;
        try {
          await api('/admin/content/' + encodeURIComponent(resource) + '/' + btn.dataset.id + '/publish', {
            method: 'PATCH', body: { is_published: publish },
          });
          showBanner(publish ? 'Published.' : 'Unpublished.');
          await renderView();
        } catch (error) { showBanner(error.message, true); }
      };
    });
    qsa('[data-archive]', root).forEach((btn) => {
      btn.onclick = async function () {
        const archive = btn.dataset.archive === 'true';
        if (archive && !confirm('Archive this item? It will be unpublished and hidden from the public website.')) return;
        try {
          await api('/admin/content/' + encodeURIComponent(resource) + '/' + btn.dataset.id + '/archive', {
            method: 'PATCH', body: { archived: archive },
          });
          showBanner(archive ? 'Archived.' : 'Restored to draft.');
          await renderView();
        } catch (error) { showBanner(error.message, true); }
      };
    });
  }

  function splitLines(value) {
    return String(value || '').split(/\r?\n/).map((x) => x.trim()).filter(Boolean);
  }

  function splitPairs(value) {
    return splitLines(value).map((line) => {
      const idx = line.indexOf('|');
      if (idx === -1) return [line.trim(), ''];
      return [line.slice(0, idx).trim(), line.slice(idx + 1).trim()];
    }).filter((pair) => pair[0] || pair[1]);
  }

  function importBoxHtml(prefix, hint) {
    return '<div class="import-box full"><div><strong>Import from DOCX or TXT</strong>' +
      '<p class="help">' + esc(hint) + '</p></div>' +
      '<div class="import-row"><input id="' + prefix + '_file" type="file" accept=".docx,.txt" aria-label="Upload document for import">' +
      '<button class="btn ghost small" type="button" id="' + prefix + '_import">Import document</button></div>' +
      '<p class="import-status" id="' + prefix + '_status" role="status" aria-live="polite" hidden></p></div>';
  }

  function setImportStatus(el, message, isError) {
    if (!el) return;
    el.hidden = !message;
    el.textContent = message || '';
    el.classList.toggle('error', Boolean(isError));
  }

  function bindImport(prefix, kind, onImported) {
    const input = $(prefix + '_file');
    const button = $(prefix + '_import');
    const status = $(prefix + '_status');
    if (!input || !button) return;
    button.onclick = async function () {
      const file = input.files && input.files[0];
      if (!file) {
        setImportStatus(status, 'Choose a .docx or .txt document first.', true);
        return;
      }
      button.disabled = true;
      setImportStatus(status, 'Importing document…', false);
      const form = new FormData();
      form.append('file', file);
      form.append('kind', kind);
      try {
        const result = await api('/admin/imports', { method: 'POST', body: form });
        onImported(result);
        const warnings = result.warnings || [];
        const name = result.document ? result.document.original_name : file.name;
        const message = warnings.length
          ? 'Imported ' + name + ' as a draft. Review before saving. ' + warnings.join(' ')
          : 'Imported ' + name + ' as a draft. Review all fields before saving.';
        setImportStatus(status, message, warnings.length > 0);
        showBanner('Document imported as a draft. Review before saving.');
      } catch (error) {
        setImportStatus(status, error.message || 'Document import failed.', true);
        showBanner(error.message || 'Document import failed.', true);
      } finally {
        button.disabled = false;
        input.value = '';
      }
    };
  }

  function formatBytes(bytes) {
    const n = Number(bytes || 0);
    if (n < 1024) return n + ' B';
    if (n < 1024 * 1024) return (n / 1024).toFixed(1) + ' KB';
    return (n / (1024 * 1024)).toFixed(1) + ' MB';
  }

  function toLocalInput(iso) {
    if (!iso) return '';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return '';
    return d.getFullYear() + '-' + pad2(d.getMonth() + 1) + '-' + pad2(d.getDate()) + 'T' + pad2(d.getHours()) + ':' + pad2(d.getMinutes());
  }

  function bindDelete(root, endpoint) {
    qsa('[data-delete]', root).forEach((btn) => {
      btn.onclick = async function () {
        if (!confirm('Delete this record permanently?')) return;
        try {
          await api(endpoint + '/' + btn.dataset.delete, { method: 'DELETE' });
          showBanner('Deleted.');
          state.editing = null;
          await renderView();
        } catch (error) { showBanner(error.message, true); }
      };
    });
  }

  // ---- dashboard ---------------------------------------------------------
  async function renderDashboard(root) {
    const d = await api('/admin/dashboard');
    const contentCard = (label, counts, view) => {
      const c = counts || { total: 0, published: 0, draft: 0, archived: 0 };
      return '<button class="stat stat-button" type="button" data-go="' + view + '"><b>' + c.published + '</b><span>' + esc(label) + '<br><small>' + c.draft + ' draft · ' + c.archived + ' archived · ' + c.total + ' total</small></span></button>';
    };
    root.innerHTML =
      '<div class="cards">' +
      contentCard('Published programme items', d.programmes, 'programmes') +
      contentCard('Published service units', d.service_units, 'units') +
      contentCard('Published announcements', d.announcements, 'announcements') +
      contentCard('Published prayer bulletins', d.prayer_bulletins, 'prayer') +
      contentCard('Published hymns', d.hymns, 'hymns') +
      contentCard('Published events', d.events, 'events') +
      '<button class="stat stat-button" type="button" data-go="submissions"><b>' + Number(d.submissions_new || 0) + '</b><span>New submissions<br><small>' + Number(d.submissions_total || 0) + ' total</small></span></button>' +
      '<button class="stat stat-button" type="button" data-go="media"><b>' + Number(d.media_assets || 0) + '</b><span>Media assets<br><small>' + Number(d.import_documents || 0) + ' imported documents</small></span></button>' +
      '</div>' +
      '<div class="panel">' + panelHead('Welcome, ' + state.user.name, 'Manage website content, review submissions and uploads. Changes persist to the Supabase-backed API.') +
      '<div class="actions">' +
      '<button class="btn" type="button" data-go="prayer">Update prayer bulletin</button>' +
      '<button class="btn ghost" type="button" data-go="announcements">Manage announcements</button>' +
      '<button class="btn ghost" type="button" data-go="units">Manage service units</button>' +
      '<button class="btn ghost" type="button" data-go="submissions">Review submissions</button>' +
      '<a class="btn ghost" href="/" target="_blank" rel="noopener">View public website ↗</a>' +
      '</div></div>';
    qsa('[data-go]', root).forEach((btn) => { btn.onclick = () => switchView(btn.dataset.go); });
  }

  // ---- church settings ---------------------------------------------------
  async function renderChurch(root) {
    const c = await api('/admin/church');
    const textFields = [
      ['church_name', 'Church name', true], ['alias', 'Also known as', true], ['tagline', 'Tagline', true],
      ['address', 'Address', true], ['phone', 'Phone number', false], ['email', 'Email address', false],
      ['office_hours', 'Office hours', false], ['giving_info', 'Giving information', true],
      ['map_url', 'Map directions URL', true], ['facebook_url', 'Facebook URL', true], ['youtube_url', 'YouTube URL', true],
      ['instagram_url', 'Instagram URL', true], ['x_url', 'X URL', true], ['domi_radio_url', 'DOMI Radio URL', true],
      ['domi_radio_app_url', 'DOMI Radio App Store URL', true], ['domi_radio_play_url', 'DOMI Radio Google Play URL', true],
      ['programme_note', 'Weekly programme note', true],
    ];
    root.innerHTML = '<div class="panel">' + panelHead('Church information & contact', 'These values populate the footer, contact areas and public API. Leave unverified contact fields blank rather than inventing details.') +
      '<form id="churchForm" class="form-grid">' +
      textFields.map(([name, label, full]) => {
        const value = c[name] || '';
        const long = name === 'giving_info' || name === 'programme_note' || name === 'address';
        const input = long
          ? '<textarea name="' + name + '" id="cf_' + name + '" rows="' + (name === 'address' ? 2 : 3) + '">' + esc(value) + '</textarea>'
          : '<input name="' + name + '" id="cf_' + name + '" value="' + attr(value) + '">';
        return '<label class="' + (full ? 'full' : '') + '">' + esc(label) + input + '</label>';
      }).join('') +
      '<div class="form-actions full"><button class="btn" type="submit">Save church settings</button></div></form></div>';
    $('churchForm').onsubmit = async function (e) {
      e.preventDefault();
      const payload = {};
      textFields.forEach(([name]) => { payload[name] = $('cf_' + name).value; });
      try {
        await api('/admin/church', { method: 'PUT', body: payload });
        showBanner('Church settings saved.');
        await renderView();
      } catch (error) { showBanner(error.message, true); }
    };
  }

  // ---- weekly programmes ------------------------------------------------
  async function renderProgrammes(root) {
    const response = await api('/admin/programmes');
    const items = response.items || [];
    if (state.editing !== null) return renderProgrammeForm(root, state.editing);
    root.innerHTML = '<div class="panel">' + panelHead('Weekly programmes', 'Published items appear in the weekly programme timeline and power the public API.', '<button class="btn" type="button" id="newItem">New programme</button>') +
      '<div class="table-wrap"><table><thead><tr><th>Day</th><th>Time</th><th>Title</th><th>Note</th><th>Order</th><th>Status</th><th>Actions</th></tr></thead><tbody>' +
      (items.length ? items.map((p) =>
        '<tr><td>' + esc(DAY_NAMES[p.day_of_week] || p.day_of_week) + '</td><td>' + esc(p.start_time) + (p.end_time ? ' – ' + esc(p.end_time) : '') + '</td><td>' + esc(p.title) + (p.highlight ? ' <span class="pill">Gold</span>' : '') + '</td><td>' + esc(p.note || '') + '</td><td>' + p.display_order + '</td><td>' + contentStatusPill(p) + '</td><td>' + contentActions(p, 'programmes') + '</td></tr>'
      ).join('') : '<tr><td colspan="7" class="empty">No weekly programme items yet.</td></tr>') +
      '</tbody></table></div></div>';
    bindContentActions(root, '/admin/programmes', 'programmes', items);
    if ($('newItem')) $('newItem').onclick = () => { state.editing = { blank: true }; renderView(); };
  }

  function renderProgrammeForm(root, item) {
    const isNew = !item.id;
    const p = isNew ? { day_of_week: 0, start_time: '07:00', end_time: '', title: '', note: '', highlight: false, display_order: 0, is_published: false } : item;
    root.innerHTML = '<div class="panel">' + panelHead(isNew ? 'New programme' : 'Edit programme', 'Weekly gathering time shown in the timeline.') +
      '<form id="programmeForm" class="form-grid">' +
      '<label>Day<select id="pf_day">' + DAY_NAMES.map((d, i) => '<option value="' + i + '"' + (i === Number(p.day_of_week) ? ' selected' : '') + '>' + d + '</option>').join('') + '</select></label>' +
      '<label>Start time<input id="pf_start" type="time" value="' + attr(p.start_time) + '" required></label>' +
      '<label>End time (optional)<input id="pf_end" type="time" value="' + attr(p.end_time || '') + '"></label>' +
      '<label>Title<input id="pf_title" value="' + attr(p.title) + '" required maxlength="160"></label>' +
      '<label class="full">Note<textarea id="pf_note" rows="2">' + esc(p.note || '') + '</textarea></label>' +
      '<label>Display order<input id="pf_order" type="number" min="0" value="' + Number(p.display_order || 0) + '"></label>' +
      '<label class="check"><input id="pf_gold" type="checkbox"' + (p.highlight ? ' checked' : '') + '> Highlight (gold card)</label>' +
      '<label class="check"><input id="pf_pub" type="checkbox"' + (p.is_published ? ' checked' : '') + '> Published</label>' +
      '<div class="form-actions full"><button class="btn ghost" type="button" id="cancelForm">Cancel</button><button class="btn" type="submit">' + (isNew ? 'Create programme' : 'Save changes') + '</button></div></form></div>';
    $('cancelForm').onclick = () => { state.editing = null; renderView(); };
    $('programmeForm').onsubmit = async function (e) {
      e.preventDefault();
      const payload = {
        day_of_week: Number($('pf_day').value), start_time: $('pf_start').value,
        end_time: $('pf_end').value, title: $('pf_title').value, note: $('pf_note').value,
        highlight: $('pf_gold').checked, display_order: Number($('pf_order').value || 0),
        is_published: $('pf_pub').checked,
      };
      try {
        await api('/admin/programmes' + (isNew ? '' : '/' + item.id), { method: isNew ? 'POST' : 'PUT', body: payload });
        state.editing = null;
        showBanner('Programme saved.');
        await renderView();
      } catch (error) { showBanner(error.message, true); }
    };
  }

  // ---- service units -----------------------------------------------------
  const UNIT_CATEGORIES = [['welcome', 'Welcome'], ['order', 'Order & safety'], ['teach', 'Teaching'], ['worship', 'Worship & ministration'], ['tech', 'Technical & resources']];

  async function renderUnits(root) {
    const response = await api('/admin/service-units');
    const items = response.items || [];
    if (state.editing !== null) return renderUnitForm(root, state.editing);
    root.innerHTML = '<div class="panel">' + panelHead('Service units', 'Cards, filters, detail drawer and join form on the public Service Units page.', '<button class="btn" type="button" id="newItem">New service unit</button>') +
      '<div class="table-wrap"><table><thead><tr><th>Name</th><th>Category</th><th>Slug</th><th>Order</th><th>Status</th><th>Actions</th></tr></thead><tbody>' +
      (items.length ? items.map((u) =>
        '<tr><td><strong>' + esc(u.name) + '</strong><br><span class="help">' + esc(u.tagline || '') + '</span></td><td>' + esc((UNIT_CATEGORIES.find((c) => c[0] === u.category) || [u.category, u.category])[1]) + '</td><td><code>' + esc(u.slug) + '</code></td><td>' + u.display_order + '</td><td>' + contentStatusPill(u) + '</td><td>' + contentActions(u, 'service-units') + '</td></tr>'
      ).join('') : '<tr><td colspan="6" class="empty">No service units yet.</td></tr>') +
      '</tbody></table></div></div>';
    bindContentActions(root, '/admin/service-units', 'service-units', items);
    if ($('newItem')) $('newItem').onclick = () => { state.editing = { blank: true }; renderView(); };
  }

  function renderUnitForm(root, item) {
    const isNew = !item.id;
    const u = isNew ? {
      name: '', slug: '', category: 'welcome', icon: '✦', tagline: '', description: '',
      responsibilities: [], leadership: [], members: [], meeting_info: '',
      membership_requirements: [], how_to_join: [], contact_info: '', display_order: 0, is_published: false,
    } : item;
    const lines = (arr) => (arr || []).join('\n');
    const leadLines = (arr) => (arr || []).map((x) => x.role + ' | ' + x.name).join('\n');
    root.innerHTML = '<div class="panel">' + panelHead(isNew ? 'New service unit' : 'Edit service unit', 'Each list field accepts one item per line. Leadership entries use “Role | Name”.') +
      '<form id="unitForm" class="form-grid">' +
      '<label>Unit name<input id="uf_name" value="' + attr(u.name) + '" required maxlength="160"></label>' +
      '<label>Slug (optional)<input id="uf_slug" value="' + attr(u.slug) + '" placeholder="auto-generated from name" maxlength="100"></label>' +
      '<label>Category<select id="uf_category">' + UNIT_CATEGORIES.map(([v, l]) => '<option value="' + v + '"' + (u.category === v ? ' selected' : '') + '>' + l + '</option>').join('') + '</select></label>' +
      '<label>Icon / symbol<input id="uf_icon" value="' + attr(u.icon) + '" maxlength="8"></label>' +
      '<label class="full">Tagline<input id="uf_tagline" value="' + attr(u.tagline) + '" maxlength="240"></label>' +
      '<label class="full">Description<textarea id="uf_desc" rows="3" required>' + esc(u.description) + '</textarea></label>' +
      '<label class="full">What we do (one per line)<textarea id="uf_resp" rows="4">' + esc(lines(u.responsibilities)) + '</textarea></label>' +
      '<label class="full">Leadership (Role | Name per line)<textarea id="uf_lead" rows="3">' + esc(leadLines(u.leadership)) + '</textarea></label>' +
      '<label class="full">Members (one per line)<textarea id="uf_mem" rows="3">' + esc(lines(u.members)) + '</textarea></label>' +
      '<label class="full">Meeting information<textarea id="uf_meeting" rows="2">' + esc(u.meeting_info || '') + '</textarea></label>' +
      '<label class="full">Membership requirements (one per line)<textarea id="uf_req" rows="3">' + esc(lines(u.membership_requirements)) + '</textarea></label>' +
      '<label class="full">How to join (one per line)<textarea id="uf_join" rows="3">' + esc(lines(u.how_to_join)) + '</textarea></label>' +
      '<label class="full">Contact information<textarea id="uf_contact" rows="2">' + esc(u.contact_info || '') + '</textarea></label>' +
      '<label>Display order<input id="uf_order" type="number" min="0" value="' + Number(u.display_order || 0) + '"></label>' +
      '<label class="check"><input id="uf_pub" type="checkbox"' + (u.is_published ? ' checked' : '') + '> Published</label>' +
      '<div class="form-actions full"><button class="btn ghost" type="button" id="cancelForm">Cancel</button><button class="btn" type="submit">' + (isNew ? 'Create unit' : 'Save changes') + '</button></div></form></div>';
    $('cancelForm').onclick = () => { state.editing = null; renderView(); };
    $('unitForm').onsubmit = async function (e) {
      e.preventDefault();
      const payload = {
        name: $('uf_name').value, slug: $('uf_slug').value, category: $('uf_category').value,
        icon: $('uf_icon').value, tagline: $('uf_tagline').value, description: $('uf_desc').value,
        responsibilities: splitLines($('uf_resp').value),
        leadership: splitLines($('uf_lead').value).map((line) => {
          const i = line.indexOf('|');
          return i === -1 ? { role: line.trim(), name: '' } : { role: line.slice(0, i).trim(), name: line.slice(i + 1).trim() };
        }),
        members: splitLines($('uf_mem').value),
        meeting_info: $('uf_meeting').value,
        membership_requirements: splitLines($('uf_req').value),
        how_to_join: splitLines($('uf_join').value),
        contact_info: $('uf_contact').value,
        display_order: Number($('uf_order').value || 0),
        is_published: $('uf_pub').checked,
      };
      try {
        await api('/admin/service-units' + (isNew ? '' : '/' + item.id), { method: isNew ? 'POST' : 'PUT', body: payload });
        state.editing = null;
        showBanner('Service unit saved.');
        await renderView();
      } catch (error) { showBanner(error.message, true); }
    };
  }

  // ---- announcements -----------------------------------------------------
  async function renderAnnouncements(root) {
    const response = await api('/admin/announcements');
    const items = response.items || [];
    if (state.editing !== null) return renderAnnouncementForm(root, state.editing);
    root.innerHTML = '<div class="panel">' + panelHead('Announcement bulletin', 'Slides appear in order on the public Announcement Bulletin page.', '<button class="btn" type="button" id="newItem">New slide</button>') +
      '<div class="table-wrap"><table><thead><tr><th>#</th><th>Label</th><th>Title</th><th>Type</th><th>BG</th><th>Status</th><th>Actions</th></tr></thead><tbody>' +
      (items.length ? items.map((a) =>
        '<tr><td>' + a.display_order + '</td><td>' + esc(a.label) + '</td><td>' + esc(stripHtml(a.title)) + '</td><td>' + esc(a.slide_type) + '</td><td>' + a.bg_variant + '</td><td>' + contentStatusPill(a) + '</td><td>' + contentActions(a, 'announcements') + '</td></tr>'
      ).join('') : '<tr><td colspan="7" class="empty">No announcement slides yet.</td></tr>') +
      '</tbody></table></div></div>';
    bindContentActions(root, '/admin/announcements', 'announcements', items);
    if ($('newItem')) $('newItem').onclick = () => { state.editing = { blank: true }; renderView(); };
  }

  function renderAnnouncementForm(root, item) {
    const isNew = !item.id;
    const a = isNew ? { label: '', title: '', body: '', slide_type: 'content', bg_variant: 2, items: [], subtitle: '', image_url: '', display_order: 0, is_published: false } : item;
    const itemsText = (a.items || []).map((pair) => pair.join(' | ')).join('\n');
    root.innerHTML = '<div class="panel">' + panelHead(isNew ? 'New announcement slide' : 'Edit announcement slide', 'Titles and bodies support template emphasis such as <em>Living Faith</em>.') +
      '<form id="annForm" class="form-grid">' +
      importBoxHtml('af', 'Upload an announcement DOCX or TXT. Supported metadata: Title, Date, Category, Subtitle, Body and optional item lines such as “07:00 AM — First Service”. Imported content is always saved as a draft.') +
      '<label>Label (category)<input id="af_label" value="' + attr(a.label) + '" maxlength="160"></label>' +
      '<label>Slide type<select id="af_type">' + ['title', 'content', 'close'].map((t) => '<option value="' + t + '"' + (a.slide_type === t ? ' selected' : '') + '>' + t + '</option>').join('') + '</select></label>' +
      '<label class="full">Title (HTML emphasis allowed)<input id="af_title" value="' + attr(a.title) + '" required maxlength="500"></label>' +
      '<label class="full">Body<textarea id="af_body" rows="3">' + esc(a.body || '') + '</textarea></label>' +
      '<label class="full">Items (Label | Description per line)<textarea id="af_items" rows="3">' + esc(itemsText) + '</textarea></label>' +
      '<label>Background variant<select id="af_bg">' + [1, 2, 3, 4, 5].map((n) => '<option value="' + n + '"' + (Number(a.bg_variant) === n ? ' selected' : '') + '>' + n + '</option>').join('') + '</select></label>' +
      '<label>Subtitle / date<input id="af_sub" value="' + attr(a.subtitle || '') + '" maxlength="500"></label>' +
      '<label class="full">Image URL (optional)<input id="af_image" value="' + attr(a.image_url || '') + '" placeholder="Use /media/... from the media library or an https:// URL"></label>' +
      '<label>Display order<input id="af_order" type="number" min="0" value="' + Number(a.display_order || 0) + '"></label>' +
      '<label class="check"><input id="af_pub" type="checkbox"' + (a.is_published ? ' checked' : '') + '> Published</label>' +
      '<div class="form-actions full"><button class="btn ghost" type="button" id="cancelForm">Cancel</button><button class="btn" type="submit">' + (isNew ? 'Create slide' : 'Save changes') + '</button></div></form></div>';
    bindImport('af', 'announcement', function (result) {
      const d = result.draft || {};
      $('af_label').value = d.label || '';
      $('af_title').value = d.title || '';
      $('af_body').value = d.body || '';
      $('af_type').value = d.slide_type || 'content';
      $('af_bg').value = String(d.bg_variant || 2);
      $('af_items').value = (d.items || []).map((pair) => pair.join(' | ')).join('\n');
      $('af_sub').value = d.subtitle || '';
      $('af_image').value = d.image_url || '';
      $('af_order').value = Number(d.display_order || 0);
      $('af_pub').checked = false;
    });
    $('cancelForm').onclick = () => { state.editing = null; renderView(); };
    $('annForm').onsubmit = async function (e) {
      e.preventDefault();
      const payload = {
        label: $('af_label').value, title: $('af_title').value, body: $('af_body').value,
        slide_type: $('af_type').value, bg_variant: Number($('af_bg').value),
        items: splitPairs($('af_items').value), subtitle: $('af_sub').value,
        image_url: $('af_image').value, display_order: Number($('af_order').value || 0),
        is_published: $('af_pub').checked,
      };
      try {
        await api('/admin/announcements' + (isNew ? '' : '/' + item.id), { method: isNew ? 'POST' : 'PUT', body: payload });
        state.editing = null;
        showBanner('Announcement slide saved.');
        await renderView();
      } catch (error) { showBanner(error.message, true); }
    };
  }

  // ---- prayer bulletins --------------------------------------------------
  async function renderPrayer(root) {
    const response = await api('/admin/prayer-bulletins');
    const items = response.items || [];
    if (state.editing !== null) return renderPrayerForm(root, state.editing);
    root.innerHTML = '<div class="panel">' + panelHead('Prayer bulletins', 'The most recent published bulletin appears on the public Prayer Bulletin page.', '<button class="btn" type="button" id="newItem">New bulletin</button>') +
      '<div class="table-wrap"><table><thead><tr><th>Week</th><th>Title</th><th>Days</th><th>Prayers</th><th>Status</th><th>Actions</th></tr></thead><tbody>' +
      (items.length ? items.map((b) => {
        const points = (b.days || []).reduce((sum, d) => sum + (d.points || []).length, 0);
        return '<tr><td>' + esc(b.week_start) + ' – ' + esc(b.week_end) + '</td><td>' + esc(b.title) + '</td><td>' + (b.days || []).length + '</td><td>' + points + '</td><td>' + contentStatusPill(b) + '</td><td>' + contentActions(b, 'prayer-bulletins') + '</td></tr>';
      }).join('') : '<tr><td colspan="6" class="empty">No prayer bulletins yet.</td></tr>') +
      '</tbody></table></div></div>';
    bindContentActions(root, '/admin/prayer-bulletins', 'prayer-bulletins', items, (item) => {
      state.editing = item;
      state.prayerDraft = JSON.parse(JSON.stringify(item));
      renderView();
    });
    if ($('newItem')) $('newItem').onclick = () => {
      state.editing = { blank: true };
      state.prayerDraft = { title: '', week_start: '', week_end: '', guidelines: '', is_published: false, days: [] };
      renderView();
    };
  }

  function renderPrayerDaysEditor(container) {
    const draft = state.prayerDraft;
    container.innerHTML = draft.days.map((day, di) =>
      '<div class="row-card" data-day="' + di + '">' +
      '<label>Day name<input data-field="day_name" data-day="' + di + '" value="' + attr(day.day_name || '') + '" placeholder="Monday"></label>' +
      '<label>Date<input data-field="day_date" data-day="' + di + '" type="date" value="' + attr(day.day_date || '') + '"></label>' +
      '<label class="full">Theme<input data-field="theme" data-day="' + di + '" value="' + attr(day.theme || '') + '"></label>' +
      '<div class="full section-label">Intercessions</div>' +
      (day.points || []).map((point, pi) =>
        '<div class="row-card full" data-point="' + pi + '" data-day="' + di + '" style="grid-column:1/-1">' +
        '<label class="full">Prayer text<textarea data-point-field="prayer_text" data-day="' + di + '" data-point="' + pi + '" rows="3">' + esc(point.prayer_text || '') + '</textarea></label>' +
        '<label>Scripture reference<input data-point-field="scripture_ref" data-day="' + di + '" data-point="' + pi + '" value="' + attr(point.scripture_ref || '') + '"></label>' +
        '<label>Scripture passage<textarea data-point-field="scripture_text" data-day="' + di + '" data-point="' + pi + '" rows="2">' + esc(point.scripture_text || '') + '</textarea></label>' +
        '<div class="row-actions"><button class="btn danger small" type="button" data-remove-point="' + pi + '" data-day="' + di + '">Remove intercession</button></div></div>'
      ).join('') +
      '<div class="full actions"><button class="btn ghost small" type="button" data-add-point="' + di + '">+ Add intercession</button><button class="btn danger small" type="button" data-remove-day="' + di + '">Remove day</button></div>' +
      '</div>'
    ).join('');
  }

  function renderPrayerForm(root, item) {
    const isNew = !item.id;
    if (!state.prayerDraft) state.prayerDraft = JSON.parse(JSON.stringify(item));
    const draft = state.prayerDraft;
    root.innerHTML = '<div class="panel">' + panelHead(isNew ? 'New prayer bulletin' : 'Edit prayer bulletin', 'Use dates in YYYY-MM-DD format. Day dates must fall within the bulletin week.') +
      '<form id="prayerForm" class="form-grid">' +
      importBoxHtml('pbf', 'Upload a prayer bulletin DOCX or TXT with a title, date range, daily sections (Monday–Saturday), themes, numbered prayer points and Scripture references/passages. Imported content is always a draft.') +
      '<label>Title<input id="pbf_title" value="' + attr(draft.title || '') + '" required maxlength="200"></label>' +
      '<div class="field">Published status<label class="check"><input id="pbf_pub" type="checkbox"' + (draft.is_published ? ' checked' : '') + '> Published</label></div>' +
      '<label>Week start<input id="pbf_start" type="date" value="' + attr(draft.week_start || '') + '" required></label>' +
      '<label>Week end<input id="pbf_end" type="date" value="' + attr(draft.week_end || '') + '" required></label>' +
      '<label class="full">Guidelines<textarea id="pbf_guidelines" rows="2">' + esc(draft.guidelines || '') + '</textarea></label>' +
      '<div class="full"><div class="panel-head"><div><h2>Days & intercessions</h2><p>Add each day of the bulletin and its prayer points.</p></div><button class="btn ghost small" type="button" id="pbf_add_day">+ Add day</button></div>' +
      '<div class="stack" id="pbf_days"></div></div>' +
      '<div class="form-actions full"><button class="btn ghost" type="button" id="cancelForm">Cancel</button><button class="btn" type="submit">' + (isNew ? 'Create bulletin' : 'Save changes') + '</button></div></form></div>';
    const daysEl = $('pbf_days');
    renderPrayerDaysEditor(daysEl);

    function syncBulletinFields() {
      draft.title = $('pbf_title').value;
      draft.week_start = $('pbf_start').value;
      draft.week_end = $('pbf_end').value;
      draft.guidelines = $('pbf_guidelines').value;
      draft.is_published = $('pbf_pub').checked;
    }
    daysEl.addEventListener('input', function (e) {
      const t = e.target;
      const di = Number(t.dataset.day);
      if (Number.isNaN(di) || !draft.days[di]) return;
      if (t.dataset.field) {
        draft.days[di][t.dataset.field] = t.value;
      } else if (t.dataset.pointField) {
        const pi = Number(t.dataset.point);
        if (draft.days[di].points && draft.days[di].points[pi]) {
          draft.days[di].points[pi][t.dataset.pointField] = t.value;
        }
      }
    });
    daysEl.addEventListener('click', function (e) {
      const addDay = e.target.closest('[data-add-day]');
      const removeDay = e.target.closest('[data-remove-day]');
      const addPoint = e.target.closest('[data-add-point]');
      const removePoint = e.target.closest('[data-remove-point]');
      if (addDay) {
        draft.days.push({ day_name: '', day_date: '', theme: '', display_order: draft.days.length, points: [{ prayer_text: '', scripture_ref: '', scripture_text: '', display_order: 0 }] });
        renderPrayerDaysEditor(daysEl);
      } else if (removeDay) {
        draft.days.splice(Number(removeDay.dataset.removeDay), 1);
        renderPrayerDaysEditor(daysEl);
      } else if (addPoint) {
        const di = Number(addPoint.dataset.addPoint);
        draft.days[di].points.push({ prayer_text: '', scripture_ref: '', scripture_text: '', display_order: draft.days[di].points.length });
        renderPrayerDaysEditor(daysEl);
      } else if (removePoint) {
        const di = Number(removePoint.dataset.day);
        draft.days[di].points.splice(Number(removePoint.dataset.removePoint), 1);
        renderPrayerDaysEditor(daysEl);
      }
    });
    if ($('pbf_add_day')) $('pbf_add_day').onclick = function () {
      syncBulletinFields();
      draft.days.push({ day_name: '', day_date: '', theme: '', display_order: draft.days.length, points: [{ prayer_text: '', scripture_ref: '', scripture_text: '', display_order: 0 }] });
      renderPrayerDaysEditor(daysEl);
    };
    bindImport('pbf', 'prayer_bulletin', function (result) {
      const d = result.draft || {};
      draft.title = d.title || '';
      draft.week_start = d.week_start || '';
      draft.week_end = d.week_end || '';
      draft.guidelines = d.guidelines || '';
      draft.is_published = false;
      draft.days = (d.days || []).map((day, di) => ({
        day_name: day.day_name || '',
        day_date: day.day_date || '',
        theme: day.theme || '',
        display_order: di,
        points: (day.points || []).map((point, pi) => ({
          prayer_text: point.prayer_text || '',
          scripture_ref: point.scripture_ref || '',
          scripture_text: point.scripture_text || '',
          display_order: pi,
        })),
      }));
      $('pbf_title').value = draft.title;
      $('pbf_start').value = draft.week_start;
      $('pbf_end').value = draft.week_end;
      $('pbf_guidelines').value = draft.guidelines;
      $('pbf_pub').checked = false;
      renderPrayerDaysEditor(daysEl);
    });
    $('cancelForm').onclick = () => { state.editing = null; state.prayerDraft = null; renderView(); };
    $('prayerForm').onsubmit = async function (e) {
      e.preventDefault();
      syncBulletinFields();
      draft.days.forEach((day, di) => {
        day.display_order = di;
        (day.points || []).forEach((point, pi) => { point.display_order = pi; });
      });
      try {
        await api('/admin/prayer-bulletins' + (isNew ? '' : '/' + item.id), { method: isNew ? 'POST' : 'PUT', body: draft });
        state.editing = null;
        state.prayerDraft = null;
        showBanner('Prayer bulletin saved.');
        await renderView();
      } catch (error) { showBanner(error.message, true); }
    };
  }

  // ---- hymns -------------------------------------------------------------
  async function renderHymns(root) {
    const response = await api('/admin/hymns');
    const items = response.items || [];
    if (state.editing !== null) return renderHymnForm(root, state.editing);
    root.innerHTML = '<div class="panel">' + panelHead('Congregational hymns', 'The public hymns page displays hymn title, verses and refrain in order.', '<button class="btn" type="button" id="newItem">New hymn</button>') +
      '<div class="table-wrap"><table><thead><tr><th>No.</th><th>Title</th><th>Author</th><th>Verses</th><th>Status</th><th>Actions</th></tr></thead><tbody>' +
      (items.length ? items.map((h) =>
        '<tr><td>' + h.number + '</td><td>' + esc(h.title) + (h.group_label ? '<br><span class="help">' + esc(h.group_label) + '</span>' : '') + '</td><td>' + esc(h.author) + '</td><td>' + (h.verses || []).length + '</td><td>' + contentStatusPill(h) + '</td><td>' + contentActions(h, 'hymns') + '</td></tr>'
      ).join('') : '<tr><td colspan="6" class="empty">No hymns yet.</td></tr>') +
      '</tbody></table></div></div>';
    bindContentActions(root, '/admin/hymns', 'hymns', items);
    if ($('newItem')) $('newItem').onclick = () => { state.editing = { blank: true }; renderView(); };
  }

  function renderHymnForm(root, item) {
    const isNew = !item.id;
    const h = isNew ? { number: 1, title: '', author: '', group_label: '', verses: [], refrain: '', display_order: 0, is_published: false } : item;
    root.innerHTML = '<div class="panel">' + panelHead(isNew ? 'New hymn' : 'Edit hymn', 'Separate verses with a blank line. Line breaks inside a verse are preserved.') +
      '<form id="hymnForm" class="form-grid">' +
      importBoxHtml('hf', 'Upload a hymn DOCX or TXT with title, hymn number (where available), author/composer, group, verses (Verse 1, Verse 2…) and Refrain/Chorus. Imported content is always a draft.') +
      '<label>Hymn number<input id="hf_number" type="number" min="1" max="9999" value="' + Number(h.number || 1) + '" required></label>' +
      '<label>Display order<input id="hf_order" type="number" min="0" value="' + Number(h.display_order || 0) + '"></label>' +
      '<label class="full">Title<input id="hf_title" value="' + attr(h.title) + '" required maxlength="300"></label>' +
      '<label>Author / composer<input id="hf_author" value="' + attr(h.author || '') + '" maxlength="200"></label>' +
      '<label>Group label<input id="hf_group" value="' + attr(h.group_label || '') + '" maxlength="200" placeholder="Sunday’s hymn"></label>' +
      '<label class="full">Verses (blank line between verses)<textarea id="hf_verses" rows="8" required>' + esc((h.verses || []).join('\n\n')) + '</textarea></label>' +
      '<label class="full">Refrain<textarea id="hf_refrain" rows="4">' + esc(h.refrain || '') + '</textarea></label>' +
      '<label class="check"><input id="hf_pub" type="checkbox"' + (h.is_published ? ' checked' : '') + '> Published</label>' +
      '<div class="form-actions full"><button class="btn ghost" type="button" id="cancelForm">Cancel</button><button class="btn" type="submit">' + (isNew ? 'Create hymn' : 'Save changes') + '</button></div></form></div>';
    bindImport('hf', 'hymn', function (result) {
      const d = result.draft || {};
      $('hf_number').value = d.number > 0 ? String(d.number) : '';
      $('hf_order').value = Number(d.display_order || 0);
      $('hf_title').value = d.title || '';
      $('hf_author').value = d.author || '';
      $('hf_group').value = d.group_label || '';
      $('hf_verses').value = (d.verses || []).join('\n\n');
      $('hf_refrain').value = d.refrain || '';
      $('hf_pub').checked = false;
    });
    $('cancelForm').onclick = () => { state.editing = null; renderView(); };
    $('hymnForm').onsubmit = async function (e) {
      e.preventDefault();
      const payload = {
        number: Number($('hf_number').value), title: $('hf_title').value,
        author: $('hf_author').value, group_label: $('hf_group').value,
        verses: $('hf_verses').value.split(/\n\s*\n/).map((v) => v.trim()).filter(Boolean),
        refrain: $('hf_refrain').value, display_order: Number($('hf_order').value || 0),
        is_published: $('hf_pub').checked,
      };
      try {
        await api('/admin/hymns' + (isNew ? '' : '/' + item.id), { method: isNew ? 'POST' : 'PUT', body: payload });
        state.editing = null;
        showBanner('Hymn saved.');
        await renderView();
      } catch (error) { showBanner(error.message, true); }
    };
  }

  // ---- events ------------------------------------------------------------
  async function renderEvents(root) {
    const response = await api('/admin/events');
    const items = response.items || [];
    if (state.editing !== null) return renderEventForm(root, state.editing);
    root.innerHTML = '<div class="panel">' + panelHead('Church events', 'Manage upcoming events and special programmes. Published events are available from the public API.', '<button class="btn" type="button" id="newItem">New event</button>') +
      '<div class="table-wrap"><table><thead><tr><th>Title</th><th>Starts</th><th>Location</th><th>Status</th><th>Actions</th></tr></thead><tbody>' +
      (items.length ? items.map((ev) =>
        '<tr><td>' + esc(ev.title) + '</td><td>' + esc(new Date(ev.starts_at).toLocaleString()) + '</td><td>' + esc(ev.location || '') + '</td><td>' + contentStatusPill(ev) + '</td><td>' + contentActions(ev, 'events') + '</td></tr>'
      ).join('') : '<tr><td colspan="5" class="empty">No events yet.</td></tr>') +
      '</tbody></table></div></div>';
    bindContentActions(root, '/admin/events', 'events', items);
    if ($('newItem')) $('newItem').onclick = () => { state.editing = { blank: true }; renderView(); };
  }

  function renderEventForm(root, item) {
    const isNew = !item.id;
    const ev = isNew ? { title: '', description: '', starts_at: '', ends_at: '', location: '', image_url: '', is_published: false } : item;
    root.innerHTML = '<div class="panel">' + panelHead(isNew ? 'New event' : 'Edit event', 'Times are entered in your browser local time and stored as UTC.') +
      '<form id="eventForm" class="form-grid">' +
      '<label class="full">Title<input id="ef_title" value="' + attr(ev.title) + '" required maxlength="200"></label>' +
      '<label class="full">Description<textarea id="ef_desc" rows="3">' + esc(ev.description || '') + '</textarea></label>' +
      '<label>Starts at<input id="ef_start" type="datetime-local" value="' + attr(toLocalInput(ev.starts_at)) + '" required></label>' +
      '<label>Ends at (optional)<input id="ef_end" type="datetime-local" value="' + attr(toLocalInput(ev.ends_at)) + '"></label>' +
      '<label>Location<input id="ef_location" value="' + attr(ev.location || '') + '" maxlength="300"></label>' +
      '<label>Image URL<input id="ef_image" value="' + attr(ev.image_url || '') + '" placeholder="/media/... or https://..."></label>' +
      '<label class="check"><input id="ef_pub" type="checkbox"' + (ev.is_published ? ' checked' : '') + '> Published</label>' +
      '<div class="form-actions full"><button class="btn ghost" type="button" id="cancelForm">Cancel</button><button class="btn" type="submit">' + (isNew ? 'Create event' : 'Save changes') + '</button></div></form></div>';
    $('cancelForm').onclick = () => { state.editing = null; renderView(); };
    $('eventForm').onsubmit = async function (e) {
      e.preventDefault();
      const payload = {
        title: $('ef_title').value, description: $('ef_desc').value,
        starts_at: new Date($('ef_start').value).toISOString(),
        location: $('ef_location').value, image_url: $('ef_image').value,
        is_published: $('ef_pub').checked,
      };
      if ($('ef_end').value) payload.ends_at = new Date($('ef_end').value).toISOString();
      try {
        await api('/admin/events' + (isNew ? '' : '/' + item.id), { method: isNew ? 'POST' : 'PUT', body: payload });
        state.editing = null;
        showBanner('Event saved.');
        await renderView();
      } catch (error) { showBanner(error.message, true); }
    };
  }

  // ---- submissions -------------------------------------------------------
  async function renderSubmissions(root) {
    const f = state.submissionFilters;
    const params = new URLSearchParams();
    if (f.kind) params.set('kind', f.kind);
    if (f.status) params.set('status', f.status);
    const query = params.toString() ? '?' + params.toString() : '';
    const response = await api('/admin/submissions' + query);
    const items = response.items || [];
    const detail = state.reviewItem ? '<div class="panel" id="reviewPanel">' + panelHead('Review submission', state.reviewItem.name + ' · ' + state.reviewItem.kind) +
      '<div class="stack"><div class="row-card full"><div class="full"><strong>Contact</strong><br>' + esc(state.reviewItem.phone || '—') + ' · ' + esc(state.reviewItem.area || state.reviewItem.unit_name || '—') + '</div>' +
      '<div class="full"><strong>Message</strong><br>' + esc(state.reviewItem.message || '').replace(/\n/g, '<br>') + '</div></div>' +
      '<label class="field">Review status<select id="rv_status">' + ['new', 'reviewed', 'archived'].map((s) => '<option value="' + s + '"' + (state.reviewItem.status === s ? ' selected' : '') + '>' + s + '</option>').join('') + '</select></label>' +
      '<label class="field">Internal notes<textarea id="rv_notes" rows="3">' + esc(state.reviewItem.admin_notes || '') + '</textarea></label>' +
      '<div class="actions"><button class="btn" type="button" id="rv_save">Save review</button><button class="btn ghost" type="button" id="rv_cancel">Close</button></div></div></div>' : '';
    root.innerHTML = detail + '<div class="panel">' + panelHead('Submissions', 'Prayer requests, testimonies, service unit interests and fellowship enquiries.') +
      '<div class="filter-bar"><select id="sf_kind"><option value="">All kinds</option>' + [['prayer_request', 'Prayer request'], ['testimony', 'Testimony'], ['service_unit_interest', 'Service unit interest'], ['fellowship_interest', 'Fellowship interest']].map(([v, l]) => '<option value="' + v + '"' + (f.kind === v ? ' selected' : '') + '>' + l + '</option>').join('') + '</select>' +
      '<select id="sf_status"><option value="">All statuses</option>' + ['new', 'reviewed', 'archived'].map((s) => '<option value="' + s + '"' + (f.status === s ? ' selected' : '') + '>' + s + '</option>').join('') + '</select></div>' +
      '<div class="table-wrap"><table><thead><tr><th>Received</th><th>Kind</th><th>Name</th><th>Contact</th><th>Message</th><th>Status</th><th>Actions</th></tr></thead><tbody>' +
      (items.length ? items.map((sub) =>
        '<tr><td>' + esc(new Date(sub.created_at).toLocaleString()) + '</td><td>' + esc(sub.kind.replace(/_/g, ' ')) + '</td><td>' + esc(sub.name) + '</td><td>' + esc([sub.phone, sub.area, sub.unit_name].filter(Boolean).join(' · ')) + '</td><td>' + esc((sub.message || '').slice(0, 100)) + (sub.message && sub.message.length > 100 ? '…' : '') + '</td><td><span class="pill ' + attr(sub.status) + '">' + esc(sub.status) + '</span></td>' +
        '<td><div class="actions"><button class="btn ghost small" type="button" data-review="' + attr(sub.id) + '">Review</button>' + (isAdmin() ? '<button class="btn danger small" type="button" data-delete="' + attr(sub.id) + '">Delete</button>' : '') + '</div></td></tr>'
      ).join('') : '<tr><td colspan="7" class="empty">No submissions match these filters.</td></tr>') +
      '</tbody></table></div></div>';
    $('sf_kind').onchange = () => { state.submissionFilters.kind = $('sf_kind').value; renderView(); };
    $('sf_status').onchange = () => { state.submissionFilters.status = $('sf_status').value; renderView(); };
    qsa('[data-review]', root).forEach((btn) => { btn.onclick = () => { state.reviewItem = items.find((x) => x.id === btn.dataset.review); renderView(); }; });
    if (isAdmin()) bindDelete(root, '/admin/submissions');
    if ($('rv_save')) $('rv_save').onclick = async function () {
      try {
        await api('/admin/submissions/' + state.reviewItem.id, { method: 'PUT', body: { status: $('rv_status').value, admin_notes: $('rv_notes').value } });
        state.reviewItem = null;
        showBanner('Review saved.');
        await renderView();
      } catch (error) { showBanner(error.message, true); }
    };
    if ($('rv_cancel')) $('rv_cancel').onclick = () => { state.reviewItem = null; renderView(); };
  }

  // ---- media -------------------------------------------------------------
  async function renderMedia(root) {
    const [response, documentsResponse] = await Promise.all([
      api('/admin/media'),
      api('/admin/import-documents').catch(() => ({ items: [] })),
    ]);
    const items = response.items || [];
    const documents = documentsResponse.items || [];
    const documentsHtml = '<div class="panel">' + panelHead('Uploaded documents', 'DOCX/TXT documents uploaded through Prayer Bulletin, Hymn and Announcement imports.') +
      (documents.length ? '<div class="document-list">' + documents.map((doc) =>
        '<div class="document-row"><div><strong>' + esc(doc.original_name) + '</strong><br><small>' + esc(doc.kind.replace(/_/g, ' ')) + ' · ' + formatBytes(doc.size_bytes) + ' · ' + esc(new Date(doc.created_at).toLocaleString()) + '</small></div>' +
        '<div class="actions"><a class="btn ghost small" href="/api/v1/admin/import-documents/' + attr(doc.id) + '/download" target="_blank" rel="noopener">Download</a>' +
        (isAdmin() ? '<button class="btn danger small" type="button" data-delete-document="' + attr(doc.id) + '">Delete</button>' : '') + '</div></div>'
      ).join('') + '</div>' : '<p class="empty">No documents uploaded yet.</p>') + '</div>';
    root.innerHTML = '<div class="panel">' + panelHead('Media library', 'Upload official church photographs and images. JPEG, PNG and WebP only; files are stored under a random safe name.') +
      '<form id="mediaForm" class="form-grid"><label>Image file<input id="mf_file" type="file" accept="image/jpeg,image/png,image/webp" required></label>' +
      '<label>Alt text<input id="mf_alt" maxlength="300" placeholder="Describe the image"></label>' +
      '<div class="form-actions full"><button class="btn" type="submit">Upload image</button></div></form></div>' +
      '<div class="panel">' + panelHead('Uploaded images', items.length + ' file' + (items.length === 1 ? '' : 's')) +
      (items.length ? '<div class="media-grid">' + items.map((m) =>
        '<div class="media-card"><img src="' + attr(m.url_path) + '" alt="' + attr(m.alt_text || m.original_name) + '" loading="lazy"><div class="meta"><strong>' + esc(m.original_name) + '</strong><span class="url">' + esc(m.url_path) + '</span>' +
        '<input aria-label="Alt text" data-alt-input="' + attr(m.id) + '" value="' + attr(m.alt_text || '') + '" maxlength="300">' +
        '<div class="actions"><button class="btn ghost small" type="button" data-alt-save="' + attr(m.id) + '">Save alt</button><button class="btn ghost small" type="button" data-copy="' + attr(m.url_path) + '">Copy URL</button><a class="btn ghost small" href="' + attr(m.url_path) + '" target="_blank" rel="noopener">Open</a>' +
        (isAdmin() ? '<button class="btn danger small" type="button" data-delete="' + attr(m.id) + '">Delete</button>' : '') +
        '</div></div></div>'
      ).join('') + '</div>' : '<p class="empty">No images uploaded yet.</p>') + '</div>' + documentsHtml;
    $('mediaForm').onsubmit = async function (e) {
      e.preventDefault();
      const file = $('mf_file').files[0];
      if (!file) { showBanner('Choose an image file to upload.', true); return; }
      const form = new FormData();
      form.append('file', file);
      form.append('alt_text', $('mf_alt').value);
      try {
        await api('/admin/media', { method: 'POST', body: form });
        showBanner('Image uploaded.');
        await renderView();
      } catch (error) { showBanner(error.message, true); }
    };
    qsa('[data-alt-save]', root).forEach((btn) => {
      btn.onclick = async function () {
        const input = qs('[data-alt-input="' + btn.dataset.altSave + '"]', root);
        try {
          await api('/admin/media/' + btn.dataset.altSave, { method: 'PATCH', body: { alt_text: input ? input.value : '' } });
          showBanner('Image alt text saved.');
          await renderView();
        } catch (error) { showBanner(error.message, true); }
      };
    });
    qsa('[data-copy]', root).forEach((btn) => {
      btn.onclick = async function () {
        const url = window.location.origin + btn.dataset.copy;
        try { await navigator.clipboard.writeText(url); showBanner('Image URL copied.'); }
        catch (_) { showBanner(url, false); }
      };
    });
    if (isAdmin()) bindDelete(root, '/admin/media');
    qsa('[data-delete-document]', root).forEach((btn) => {
      btn.onclick = async function () {
        if (!confirm('Delete this uploaded document permanently?')) return;
        try {
          await api('/admin/import-documents/' + btn.dataset.deleteDocument, { method: 'DELETE' });
          showBanner('Document deleted.');
          await renderView();
        } catch (error) { showBanner(error.message, true); }
      };
    });
  }

  // ---- admin users -------------------------------------------------------
  async function renderUsers(root) {
    const response = await api('/admin/users');
    const items = response.items || [];
    if (state.editing !== null) return renderUserForm(root, state.editing);
    root.innerHTML = '<div class="panel">' + panelHead('Administrators', 'Admins manage settings and users. Editors manage website content, submissions and media.', '<button class="btn" type="button" id="newItem">New administrator</button>') +
      '<div class="table-wrap"><table><thead><tr><th>Name</th><th>Email</th><th>Role</th><th>Status</th><th>Actions</th></tr></thead><tbody>' +
      (items.length ? items.map((u) =>
        '<tr><td>' + esc(u.name) + (u.id === state.user.id ? ' <span class="pill">You</span>' : '') + '</td><td>' + esc(u.email) + '</td><td>' + esc(u.role) + '</td><td>' + (u.is_active ? '<span class="pill pub">Active</span>' : '<span class="pill">Inactive</span>') + '</td><td>' + listActions(u.id) + '</td></tr>'
      ).join('') : '<tr><td colspan="5" class="empty">No administrators yet.</td></tr>') +
      '</tbody></table></div></div>';
    bindDelete(root, '/admin/users');
    if ($('newItem')) $('newItem').onclick = () => { state.editing = { blank: true }; renderView(); };
    qsa('[data-edit]', root).forEach((btn) => { btn.onclick = () => { state.editing = items.find((x) => x.id === btn.dataset.edit); renderView(); }; });
  }

  function renderUserForm(root, item) {
    const isNew = !item.id;
    const u = isNew ? { email: '', name: '', role: 'editor', is_active: true } : item;
    root.innerHTML = '<div class="panel">' + panelHead(isNew ? 'New administrator' : 'Edit administrator', isNew ? 'Password must be at least 10 characters.' : 'Leave password blank to keep the current password.') +
      '<form id="userForm" class="form-grid">' +
      '<label>Email<input id="usf_email" type="email" value="' + attr(u.email) + '" required maxlength="254"></label>' +
      '<label>Full name<input id="usf_name" value="' + attr(u.name) + '" required maxlength="120"></label>' +
      '<label>Role<select id="usf_role"><option value="editor"' + (u.role === 'editor' ? ' selected' : '') + '>Editor</option><option value="admin"' + (u.role === 'admin' ? ' selected' : '') + '>Administrator</option></select></label>' +
      '<label>Password' + (isNew ? '' : ' (optional)') + '<input id="usf_password" type="password" minlength="10" autocomplete="new-password"' + (isNew ? ' required' : '') + '></label>' +
      '<label class="check"><input id="usf_active" type="checkbox"' + (u.is_active ? ' checked' : '') + '> Active</label>' +
      '<div class="form-actions full"><button class="btn ghost" type="button" id="cancelForm">Cancel</button><button class="btn" type="submit">' + (isNew ? 'Create administrator' : 'Save changes') + '</button></div></form></div>';
    $('cancelForm').onclick = () => { state.editing = null; renderView(); };
    $('userForm').onsubmit = async function (e) {
      e.preventDefault();
      const payload = {
        email: $('usf_email').value, name: $('usf_name').value, role: $('usf_role').value,
        is_active: $('usf_active').checked,
      };
      if ($('usf_password').value) payload.password = $('usf_password').value;
      try {
        await api('/admin/users' + (isNew ? '' : '/' + item.id), { method: isNew ? 'POST' : 'PUT', body: payload });
        state.editing = null;
        if (!isNew && item.id === state.user.id) {
          // Keep the current session user name/role fresh.
          state.user.name = payload.name;
          state.user.role = payload.role;
          renderWhoAmI();
          renderNav();
        }
        showBanner('Administrator saved.');
        await renderView();
      } catch (error) { showBanner(error.message, true); }
    };
  }

  // ---- login / bootstrap -------------------------------------------------
  async function boot() {
    const loginForm = $('loginForm');
    if (loginForm) {
      loginForm.onsubmit = async function (e) {
        e.preventDefault();
        const status = $('loginStatus');
        const email = $('loginEmail').value.trim();
        const password = $('loginPassword').value;
        if (!email || !password) {
          status.textContent = 'Email and password are required.';
          status.hidden = false;
          return;
        }
        const btn = $('loginSubmit');
        btn.disabled = true;
        status.hidden = true;
        try {
          const result = await api('/admin/login', { method: 'POST', body: { email, password } });
          state.user = result.user;
          loginForm.reset();
          showShell();
          switchView(viewFromLocation(), { fromLocation: true, force: true });
        } catch (error) {
          status.textContent = error.message || 'Sign-in failed.';
          status.hidden = false;
        } finally { btn.disabled = false; }
      };
    }
    if ($('logoutButton')) {
      $('logoutButton').onclick = async function () {
        try { await api('/admin/logout', { method: 'POST' }); } catch (_) { /* clear locally regardless */ }
        showLogin();
      };
    }
    if ($('menuToggle')) $('menuToggle').onclick = function () { $('sidebar').classList.toggle('open'); };
    if ($('refreshButton')) $('refreshButton').onclick = function () { clearBanner(); renderView(); };
    window.addEventListener('popstate', function () {
      if (state.user) switchView(viewFromLocation(), { fromLocation: true, force: true });
    });
    window.addEventListener('hashchange', function () {
      if (state.user) switchView(viewFromLocation(), { fromLocation: true, force: true });
    });

    try {
      const me = await api('/admin/me');
      state.user = me.user;
      showShell();
      switchView(viewFromLocation(), { fromLocation: true, force: true });
    } catch (_) {
      showLogin();
    }
  }

  boot();
})();
