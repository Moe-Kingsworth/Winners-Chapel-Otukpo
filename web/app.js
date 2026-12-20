/* ==========================================================================
   Living Faith Church Otukpo · public website behavior
   The visual template (styles.css, index.html structure) is preserved; all
   content displayed by the interactive sections comes from the Go API.
   ========================================================================== */
(function () {
  'use strict';

  const $ = (id) => document.getElementById(id);
  const esc = (value) => String(value ?? '').replace(/[&<>"']/g, (c) => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  }[c]));
  const attr = esc;
  const pad2 = (n) => String(n).padStart(2, '0');
  const setStatus = (el, message, isError) => {
    if (!el) return;
    el.hidden = !message;
    el.textContent = message || '';
    el.classList.toggle('error', Boolean(isError));
  };
  const postJSON = async (url, payload) => {
    const response = await fetch(url, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'Accept': 'application/json' },
      body: JSON.stringify(payload),
    });
    const body = await response.json().catch(() => ({}));
    if (!response.ok) {
      const error = body && body.error ? body.error : {};
      const fieldMessages = error.fields ? Object.values(error.fields).join(' ') : '';
      throw new Error(fieldMessages || error.message || 'Something went wrong. Please try again.');
    }
    return body;
  };

  // ---- theme -------------------------------------------------------------
  const root = document.documentElement;
  const modeButton = $('mode');
  let dark = false;
  try { dark = localStorage.getItem('lfc-theme') === 'dark'; } catch (_) { /* storage unavailable */ }
  const applyTheme = () => {
    root.setAttribute('data-theme', dark ? 'dark' : 'light');
    if (modeButton) modeButton.textContent = dark ? '☀' : '☾';
  };
  applyTheme();
  if (modeButton) {
    modeButton.onclick = function () {
      dark = !dark;
      try { localStorage.setItem('lfc-theme', dark ? 'dark' : 'light'); } catch (_) { /* ignore */ }
      applyTheme();
    };
  }

  // ---- countdown to next Sunday service (template behavior preserved) -----
  function nextService() {
    const n = new Date();
    const t = new Date(Date.UTC(n.getUTCFullYear(), n.getUTCMonth(), n.getUTCDate(), 6, 0, 0));
    const add = (7 - t.getUTCDay()) % 7;
    t.setUTCDate(t.getUTCDate() + add);
    if (t < n && n - t > 3 * 3600e3) t.setUTCDate(t.getUTCDate() + 7);
    return t;
  }
  function tickCountdown() {
    let df = nextService() - new Date();
    if (df < 0) df = 0;
    const s = Math.floor(df / 1000);
    if ($('d')) $('d').textContent = pad2(Math.floor(s / 86400));
    if ($('h')) $('h').textContent = pad2(Math.floor((s % 86400) / 3600));
    if ($('m')) $('m').textContent = pad2(Math.floor((s % 3600) / 60));
    if ($('s')) $('s').textContent = pad2(s % 60);
  }
  tickCountdown();
  setInterval(tickCountdown, 1000);

  // ---- shared state ------------------------------------------------------
  let church = {};
  let programmeDays = [];
  let unitList = [];
  let prayerBulletin = null;
  let prayerDays = [];
  let announcementSlides = [];
  let hymnList = [];
  let programmeWat = true;
  let programmeActive = 0;
  let programmeCards = [];

  // Fallback weekly programme from the supplied template. Used only when the
  // public API is unavailable or returns no published programme items, so the
  // Programme section is never left empty on a slow/failing deployment.
  const FALLBACK_PROGRAMMES = [
    { day_of_week: 0, start_time: '07:00', title: 'First Service' },
    { day_of_week: 0, start_time: '09:00', title: 'Second Service' },
    { day_of_week: 1, start_time: '06:00', title: 'Covenant Hour of Prayers' },
    { day_of_week: 2, start_time: '06:00', title: 'Covenant Hour of Prayers' },
    { day_of_week: 3, start_time: '06:00', title: 'Covenant Hour of Prayers' },
    { day_of_week: 3, start_time: '17:00', title: 'Midweek Communion Service' },
    { day_of_week: 4, start_time: '06:00', title: 'Covenant Hour of Prayers' },
    { day_of_week: 4, start_time: '17:00', title: 'Week of Spiritual Emphasis*' },
    { day_of_week: 5, start_time: '06:00', title: 'Covenant Hour of Prayers' },
    { day_of_week: 5, start_time: '17:00', title: 'Week of Spiritual Emphasis*' },
    { day_of_week: 6, start_time: '06:00', title: 'Covenant Hour of Prayers' },
    { day_of_week: 6, start_time: '17:00', title: 'Winners’ Satellite Fellowship', highlight: true },
  ];

  // ---- church information / footer / static links -------------------------
  function renderChurchInfo(c) {
    church = c || {};
    const address = $('footerAddress');
    if (address && church.address) address.textContent = church.address;
    const phone = $('footerPhone');
    const phoneSep = $('footerPhoneSep');
    const email = $('footerEmail');
    const chat = $('chatCall');
    if (phone) phone.textContent = church.phone || '';
    if (phoneSep) phoneSep.hidden = !church.phone;
    if (email) email.textContent = church.email || '';
    if (chat) {
      if (church.phone) {
        chat.href = 'tel:' + church.phone.replace(/[^+\d]/g, '');
        chat.hidden = false;
      } else {
        chat.hidden = true;
      }
    }
    const social = $('footerSocial');
    if (social) {
      const links = [
        { url: church.facebook_url, label: 'Facebook', icon: 'f' },
        { url: church.x_url, label: 'X', icon: 'X' },
        { url: church.youtube_url, label: 'YouTube', icon: '▶' },
        { url: church.instagram_url, label: 'Instagram', icon: '◎' },
      ].filter((item) => item.url);
      social.innerHTML = links.map((item) =>
        '<a href="' + attr(item.url) + '" target="_blank" rel="noopener" aria-label="' + attr(item.label) + '">' + esc(item.icon) + '</a>'
      ).join('');
    }
    const note = $('programmeNote');
    if (note && church.programme_note) note.textContent = church.programme_note;
    const domi = $('domiListen');
    if (domi) {
      if (church.domi_radio_url) {
        domi.href = church.domi_radio_url;
        domi.hidden = false;
      } else {
        domi.hidden = true;
      }
    }
    const configureOptionalLink = (id, url, label) => {
      const el = $(id);
      if (!el) return;
      if (!url) {
        el.hidden = true;
        return;
      }
      const link = document.createElement('a');
      link.href = url;
      link.target = '_blank';
      link.rel = 'noopener';
      link.textContent = label;
      link.id = id;
      el.replaceWith(link);
    };
    configureOptionalLink('domiApp', church.domi_radio_app_url, 'App Store');
    configureOptionalLink('domiPlay', church.domi_radio_play_url, 'Google Play');
    // Connect section external links are configurable; keep template search
    // destinations as fallbacks when a setting has not been filled in.
    const connectLinks = document.querySelectorAll('#connect .list a');
    if (connectLinks[0] && church.youtube_url) connectLinks[0].href = church.youtube_url;
    if (connectLinks[1] && church.facebook_url) connectLinks[1].href = church.facebook_url;
    if (connectLinks[2] && church.domi_radio_url) connectLinks[2].href = church.domi_radio_url;
    const directions = document.querySelector('#join3 .jc .d a');
    if (directions && church.map_url) directions.href = church.map_url;
  }

  // ---- weekly programme --------------------------------------------------
  const DAY_NAMES = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
  function buildProgrammeDays(programmes) {
    const grouped = Array.from({ length: 7 }, () => []);
    let hasGold = false;
    (programmes || []).forEach((p) => {
      if (p.day_of_week < 0 || p.day_of_week > 6) return;
      grouped[p.day_of_week].push([p.start_time, p.title]);
      if (p.highlight) hasGold = true;
    });
    const now = new Date();
    const base = new Date(now);
    base.setHours(12, 0, 0, 0);
    base.setDate(base.getDate() + (7 - base.getDay()) % 7);
    return grouped.map((items, index) => {
      const d = new Date(base);
      d.setDate(d.getDate() + index);
      return {
        o: index,
        it: items.length ? items : [['—', 'No programme published']],
        d,
        gold: hasGold && index === 6 ? 1 : 0,
      };
    });
  }

  function initProgramme(programmes) {
    programmeDays = buildProgrammeDays(programmes);
    const track = $('track');
    const curve = $('curve');
    if (!track || !curve) return;
    // Remove any previously rendered cards so refreshes do not duplicate the timeline.
    Array.from(track.querySelectorAll('.day')).forEach(function (node) { node.remove(); });
    programmeCards = [];
    curve.innerHTML = '';
    let active = 0;
    let cards = programmeCards;
    let path1;
    let dash;
    let circles = [];
    let raf = 0;

    function hm(t, d) {
      if (programmeWat) return t + ' WAT';
      const a = String(t).split(':');
      const u = new Date(Date.UTC(d.getFullYear(), d.getMonth(), d.getDate(), Number(a[0]) - 1, Number(a[1] || 0)));
      const parts = new Intl.DateTimeFormat([], { timeZoneName: 'short' }).formatToParts(u);
      const tzPart = parts.filter((x) => x.type === 'timeZoneName')[0] || {};
      const tz = tzPart.value || '';
      return u.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hour12: false }) + ' ' + tz;
    }

    programmeDays.forEach(function (x, i) {
      const d = x.d;
      const c = document.createElement('div');
      c.className = 'day' + (x.gold ? ' gold' : '');
      c.tabIndex = 0;
      c.setAttribute('role', 'button');
      c.setAttribute('aria-label', DAY_NAMES[x.o] + ' programme');
      c.innerHTML = '<span class="dk">Day ' + (i + 1) + '</span><div class="n">' + pad2(d.getDate()) + '</div><span class="dk">' + esc(d.toLocaleDateString('en-GB', { month: 'short' })) + ' ' + esc(d.toLocaleDateString('en-GB', { weekday: 'short' })) + '</span><div class="its"></div>';
      c.onmouseenter = c.onfocus = c.onclick = function () { setProgramme(i); };
      c.onkeydown = function (e) { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); setProgramme(i); } };
      track.appendChild(c);
      cards.push(c);
    });

    function fillProgramme() {
      cards.forEach(function (c, i) {
        const items = programmeDays[i].it;
        c.querySelector('.its').innerHTML = items.map(function (t) {
          return '<div class="it"><i>' + esc(hm(t[0], programmeDays[i].d)) + '</i><b>' + esc(t[1]) + '</b></div>';
        }).join('');
      });
    }

    function cv(x0, y0, x1, y1) {
      const m = (x0 + x1) / 2;
      return ' C' + m + ',' + y0 + ' ' + m + ',' + y1 + ' ' + x1 + ',' + y1;
    }
    function buildCurve() {
      let h = '<defs><linearGradient id="cg" x1="0" x2="1"><stop offset="0" stop-color="#ff7a2f"/><stop offset="1" stop-color="#ffb02e"/></linearGradient></defs><path fill="none" stroke="url(#cg)" stroke-width="3" stroke-linecap="round"/><path fill="none" stroke="#ffb02e" stroke-width="3" stroke-linecap="round"/>';
      for (let i = 0; i < programmeDays.length - 1; i++) h += '<circle r="6.5" fill="#ff7a2f" stroke="#fff" stroke-width="3"/>';
      curve.innerHTML = h;
      const ps = curve.querySelectorAll('path');
      path1 = ps[0]; dash = ps[1]; circles = curve.querySelectorAll('circle');
    }
    function drawCurve() {
      if (!path1) buildCurve();
      const tr = track.getBoundingClientRect();
      const R = cards.slice(0, -1).map(function (c) {
        const r = c.getBoundingClientRect();
        return { l: r.left - tr.left, r: r.right - tr.left, c: (r.left + r.right) / 2 - tr.left, y: r.top - tr.top - 27 };
      });
      if (!R.length) return;
      let d = 'M' + R[0].l + ',' + (R[0].y + 14) + cv(R[0].l, R[0].y + 14, R[0].c, R[0].y);
      for (let i = 0; i < R.length - 1; i++) {
        const a = R[i]; const b = R[i + 1];
        if (b.y <= a.y) d += cv(a.c, a.y, a.r, b.y) + ' L' + b.c + ',' + b.y;
        else d += ' L' + b.l + ',' + a.y + cv(b.l, a.y, b.c, b.y);
      }
      path1.setAttribute('d', d);
      const e = R[R.length - 1];
      dash.setAttribute('d', 'M' + (e.c + 16) + ',' + (e.y - 4) + ' L' + (e.c + 28) + ',' + (e.y - 5));
      R.forEach(function (p, i) {
        if (!circles[i]) return;
        circles[i].setAttribute('cx', p.c); circles[i].setAttribute('cy', p.y); circles[i].setAttribute('r', i === active ? 9 : 6.5);
      });
    }
    function setProgramme(i) {
      active = i; programmeActive = i;
      cards.forEach(function (c, j) { c.classList.toggle('on', j === i); });
      const t0 = performance.now();
      cancelAnimationFrame(raf);
      (function frame() {
        drawCurve();
        if (performance.now() - t0 < 800) raf = requestAnimationFrame(frame);
      })();
    }
    fillProgramme();
    setProgramme(0);
    addEventListener('resize', drawCurve);
    if (document.fonts && document.fonts.ready) document.fonts.ready.then(drawCurve);

    function timeToggle(wat) {
      programmeWat = wat;
      const tw2 = $('tw2'), tl2 = $('tl2'), tw = $('tw'), tl = $('tl');
      if (tw2 && tl2) { tw2.className = wat ? 'on' : ''; tl2.className = wat ? '' : 'on'; }
      if (tw && tl) { tw.className = wat ? 'on' : ''; tl.className = wat ? '' : 'on'; }
      fillProgramme();
    }
    if ($('tw')) $('tw').onclick = function () { timeToggle(true); };
    if ($('tl')) $('tl').onclick = function () { timeToggle(false); };
    if ($('tw2')) $('tw2').onclick = function () { timeToggle(true); };
    if ($('tl2')) $('tl2').onclick = function () { timeToggle(false); };

    const base = new Date();
    base.setHours(12, 0, 0, 0);
    base.setDate(base.getDate() + (7 - base.getDay()) % 7);
    const calendar = $('cal');
    if (calendar) {
      const t = new Date(Date.UTC(base.getFullYear(), base.getMonth(), base.getDate(), 6, 0));
      const fmt = (x) => x.toISOString().replace(/[-:]|\.\d{3}/g, '');
      calendar.href = 'https://calendar.google.com/calendar/render?action=TEMPLATE&text=' +
        encodeURIComponent('Sunday First Service · Living Faith Church Otukpo') +
        '&dates=' + fmt(t) + '/' + fmt(new Date(t.getTime() + 1.5 * 3600e3)) +
        '&recur=RRULE:FREQ=WEEKLY';
    }
  }

  // ---- join cards --------------------------------------------------------
  function initJoinCards() {
    const cards = document.querySelectorAll('#join3 .jc');
    function activate(card) {
      cards.forEach(function (x) { x.classList.toggle('on', x === card); });
    }
    cards.forEach(function (c) {
      c.addEventListener('mouseenter', function () { activate(c); });
      c.addEventListener('focus', function () { activate(c); });
      c.addEventListener('click', function () { activate(c); });
      c.addEventListener('keydown', function (e) { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); activate(c); } });
    });
  }

  // ---- marquee strip (template clones its children once) ------------------
  function initStrip() {
    const t = document.querySelector('.strip .tr');
    if (!t) return;
    Array.prototype.slice.call(t.children).forEach(function (c) { t.appendChild(c.cloneNode(true)); });
  }

  // ---- hero slider -------------------------------------------------------
  function initHero() {
    const hero = $('welcome');
    if (!hero) return;
    const slides = hero.querySelectorAll('.sl');
    const tabs = hero.querySelectorAll('.tb');
    const counter = $('cn');
    const pause = $('pp');
    let current = 0;
    const two = (n) => ('0' + n).slice(-2);
    function go(i) {
      current = (i + slides.length) % slides.length;
      slides.forEach(function (x, j) { x.classList.toggle('on', j === current); });
      tabs.forEach(function (t) { t.classList.remove('on'); });
      void hero.offsetWidth;
      if (tabs[current]) tabs[current].classList.add('on');
      if (counter) counter.textContent = two(current + 1) + ' / ' + two(slides.length);
    }
    tabs.forEach(function (t, j) {
      t.onclick = function () { go(j); };
      t.addEventListener('animationend', function () { if (t.classList.contains('on')) go(current + 1); });
    });
    if ($('pv')) $('pv').onclick = function () { go(current - 1); };
    if ($('nx')) $('nx').onclick = function () { go(current + 1); };
    function pauseSlide(v) {
      hero.classList.toggle('paused', v);
      if (pause) {
        pause.textContent = v ? '▶ Play' : '❚❚ Pause';
        pause.setAttribute('aria-label', v ? 'Play slideshow' : 'Pause slideshow');
      }
    }
    if (pause) pause.onclick = function () { pauseSlide(!hero.classList.contains('paused')); };
    if (matchMedia('(prefers-reduced-motion:reduce)').matches) pauseSlide(true);
    go(0);
  }

  // ---- forms -------------------------------------------------------------
  function initForms() {
    let mode = 'Prayer request';
    const t1 = $('t1'), t2 = $('t2');
    function switchMode(prayer) {
      mode = prayer ? 'Prayer request' : 'Testimony';
      if (t1) t1.className = prayer ? 'on' : '';
      if (t2) t2.className = prayer ? '' : 'on';
    }
    if (t1) t1.onclick = function () { switchMode(true); };
    if (t2) t2.onclick = function () { switchMode(false); };
    const send = $('send');
    if (send) {
      send.onclick = async function (e) {
        e.preventDefault();
        const status = $('prayerStatus');
        const name = ($('nm') ? $('nm').value : '').trim();
        const message = ($('msg') ? $('msg').value : '').trim();
        if (!name || !message) {
          setStatus(status, 'Please enter your name and message.', true);
          return;
        }
        send.setAttribute('aria-disabled', 'true');
        try {
          const url = mode === 'Prayer request' ? '/api/v1/prayer-requests' : '/api/v1/testimonies';
          const result = await postJSON(url, { name, message });
          setStatus(status, result.message || 'Received. Thank you.', false);
          if ($('msg')) $('msg').value = '';
          if ($('nm')) $('nm').value = '';
        } catch (error) {
          setStatus(status, error.message || 'Something went wrong. Please try again.', true);
        } finally {
          send.removeAttribute('aria-disabled');
        }
      };
    }

    const wsfButton = $('wsfb');
    if (wsfButton) {
      wsfButton.onclick = async function (e) {
        e.preventDefault();
        const status = $('wsfStatus');
        const area = ($('q') ? $('q').value : '').trim();
        if (!area) {
          setStatus(status, 'Please enter your area or street in Otukpo.', true);
          return;
        }
        try {
          const result = await postJSON('/api/v1/fellowship-interests', { area });
          setStatus(status, result.message || 'Thank you. We will contact you.', false);
          if ($('q')) $('q').value = '';
        } catch (error) {
          setStatus(status, error.message || 'Something went wrong. Please try again.', true);
        }
      };
    }
  }

  // ---- service units -----------------------------------------------------
  const UNIT_CATEGORIES = { welcome: 'Welcome', order: 'Order & safety', teach: 'Teaching', worship: 'Worship & ministration', tech: 'Technical & resources' };

  function initUnits(units, unavailable = false) {
    unitList = units || [];
    const grid = $('ug');
    const drawer = $('dw');
    const panel = $('dpn');
    const select = $('jsel');
    if (!grid || !drawer || !panel || !select) return;
    if (!unitList.length) {
      grid.innerHTML = '<div class="box" style="grid-column:1/-1"><p class="note2">' +
        (unavailable ? 'Service unit information is temporarily unavailable. Please try again shortly.' : 'No service units are currently published.') +
        '</p></div>';
      select.innerHTML = '<option value="">No service unit available</option>';
      if ($('ucount')) $('ucount').textContent = '0 units';
      return;
    }
    let lastFocus = null;

    function normalizeUnit(u) {
      const leadership = (u.leadership || []).map((item) => [item.role, item.name]);
      return {
        id: u.id, slug: u.slug, n: u.name, c: u.category, i: u.icon || '✦', t: u.tagline || '',
        d: u.description || '', w: u.responsibilities || [], lead: leadership,
        mem: u.members || [], meeting: u.meeting_info || '', req: u.membership_requirements || [],
        join: u.how_to_join || [], contact: u.contact_info || '',
      };
    }
    const U = unitList.map(normalizeUnit);
    window.__lfcUnits = U;

    grid.innerHTML = U.map(function (u, i) {
      return '<button class="uc" data-c="' + attr(u.c) + '" data-i="' + i + '" style="animation-delay:' + (i * 40) + 'ms"><span class="ico">' + esc(u.i) + '</span><span class="no">' + pad2(i + 1) + '</span><h3>' + esc(u.n) + '</h3><p>' + esc(u.t) + '</p><span class="go">View unit →</span></button>';
    }).join('');
    select.innerHTML = '<option value="">Choose a service unit</option>' + U.map(function (u) {
      return '<option value="' + attr(u.id) + '">' + esc(u.n) + '</option>';
    }).join('');
    if ($('ucount')) $('ucount').textContent = U.length + (U.length === 1 ? ' unit' : ' units');

    grid.onclick = function (e) {
      const b = e.target.closest('.uc');
      if (b) openUnit(Number(b.dataset.i));
    };

    function openUnit(i) {
      const u = U[i];
      if (!u) return;
      lastFocus = document.activeElement;
      const leadership = u.lead && u.lead.length ? u.lead : [['Unit Head', 'To be announced'], ['Assistant Unit Head', 'To be announced'], ['Secretary', 'To be announced']];
      const leadHtml = leadership.map(function (l) {
        const initials = l[1] === 'To be announced' ? '?' : l[1].split(' ').map(function (w) { return w[0]; }).slice(0, 2).join('');
        return '<div class="ld"><i>' + esc(initials) + '</i><div><small>' + esc(l[0]) + '</small><b>' + esc(l[1]) + '</b></div></div>';
      }).join('');
      const membersHtml = u.mem && u.mem.length
        ? '<div class="mem">' + u.mem.map(function (m) { return '<span>' + esc(m) + '</span>'; }).join('') + '</div>'
        : '<p class="note2">The member list for this unit will be shown here.</p>';
      const joinItems = u.join && u.join.length ? u.join : [
        'Speak to an usher or any unit member after service.',
        'Or send your interest with the button below.',
        'The unit leadership will follow up with you.',
      ];
      const gradient = grid.children[i] ? getComputedStyle(grid.children[i]).backgroundImage : '';
      let html = '<div class="dh" style="background:' + attr(gradient) + '"><button class="xc" aria-label="Close">×</button><span class="mono">' +
        esc(UNIT_CATEGORIES[u.c] || 'Service unit') + ' · Unit ' + pad2(i + 1) + '</span><h2>' + esc(u.n) + '</h2><p>' + esc(u.d) + '</p></div><div class="db">' +
        '<h4>What we do</h4><ul>' + u.w.map(function (x) { return '<li>' + esc(x) + '</li>'; }).join('') + '</ul>';
      if (u.meeting) html += '<h4>Meeting information</h4><p class="note2">' + esc(u.meeting) + '</p>';
      html += '<h4>Leadership</h4><div class="lds">' + leadHtml + '</div><h4>Members</h4>' + membersHtml;
      if (u.req && u.req.length) html += '<h4>Membership requirements</h4><ul>' + u.req.map(function (x) { return '<li>' + esc(x) + '</li>'; }).join('') + '</ul>';
      html += '<h4>How to join</h4><ul>' + joinItems.map(function (x) { return '<li>' + esc(x) + '</li>'; }).join('') + '</ul>';
      if (u.contact) html += '<h4>Contact</h4><p class="note2">' + esc(u.contact) + '</p>';
      html += '<p style="margin:26px 0 0"><button class="pill" data-j="' + i + '">Join this unit</button></p></div>';
      panel.innerHTML = html;
      drawer.classList.add('open');
      drawer.setAttribute('aria-hidden', 'false');
      panel.scrollTop = 0;
      document.documentElement.style.overflow = 'hidden';
      const closeButton = panel.querySelector('.xc');
      if (closeButton) closeButton.focus();
    }
    function closeUnit() {
      drawer.classList.remove('open');
      drawer.setAttribute('aria-hidden', 'true');
      document.documentElement.style.overflow = '';
      if (lastFocus && lastFocus.focus) lastFocus.focus();
    }
    function toJoin(i) {
      closeUnit();
      if (i !== undefined && U[i]) select.value = U[i].id;
      setTimeout(function () {
        const target = $('join-unit');
        if (target) target.scrollIntoView({ behavior: 'smooth' });
      }, 60);
    }
    panel.onclick = function (e) {
      if (e.target.closest('.xc')) closeUnit();
      const j = e.target.closest('[data-j]');
      if (j) toJoin(Number(j.dataset.j));
    };
    if ($('dbk')) $('dbk').onclick = closeUnit;
    document.addEventListener('keydown', function (e) { if (e.key === 'Escape' && drawer.classList.contains('open')) closeUnit(); });
    if ($('jgo')) $('jgo').onclick = function () { toJoin(); };

    if ($('cf')) {
      $('cf').onclick = function (e) {
        const b = e.target.closest('.cf');
        if (!b) return;
        const f = b.dataset.f;
        let n = 0;
        document.querySelectorAll('#cf .cf').forEach(function (x) { x.classList.toggle('on', x === b); });
        Array.prototype.forEach.call(grid.children, function (c, i) {
          const show = f === 'all' || c.dataset.c === f;
          c.style.display = show ? '' : 'none';
          if (show) {
            n++;
            c.style.animation = 'none';
            void c.offsetWidth;
            c.style.animation = '';
            c.style.animationDelay = (n * 40) + 'ms';
          }
        });
        if ($('ucount')) $('ucount').textContent = n + (n === 1 ? ' unit' : ' units');
      };
    }

    const send = $('jsend');
    if (send) {
      send.onclick = async function (e) {
        e.preventDefault();
        const status = $('unitStatus');
        const name = ($('jn') ? $('jn').value : '').trim();
        const phone = ($('jp') ? $('jp').value : '').trim();
        const unitId = select.value;
        const unitName = unitId && select.options[select.selectedIndex] ? select.options[select.selectedIndex].text : '';
        const message = ($('jm') ? $('jm').value : '').trim();
        if (!name || !phone || !unitId) {
          setStatus(status, 'Please enter your name, phone number and choose a service unit.', true);
          return;
        }
        try {
          const result = await postJSON('/api/v1/service-unit-interests', {
            name, phone, unit_id: unitId, unit_name: unitName, message,
          });
          setStatus(status, result.message || 'Thank you. The unit leadership will follow up.', false);
          if ($('jm')) $('jm').value = '';
        } catch (error) {
          setStatus(status, error.message || 'Something went wrong. Please try again.', true);
        }
      };
    }
  }

  // ---- prayer bulletin ---------------------------------------------------
  function formatLongDate(isoDate) {
    const parts = isoDate.split('-').map(Number);
    if (parts.length !== 3) return isoDate;
    const d = new Date(Date.UTC(parts[0], parts[1] - 1, parts[2]));
    const day = parts[2];
    const suffix = (day % 10 === 1 && day % 100 !== 11) ? 'st' : (day % 10 === 2 && day % 100 !== 12) ? 'nd' : (day % 10 === 3 && day % 100 !== 13) ? 'rd' : 'th';
    return day + suffix + ' ' + d.toLocaleDateString('en-GB', { month: 'long', year: 'numeric', timeZone: 'UTC' });
  }
  function formatWeekRange(start, end) {
    if (!start || !end) return '';
    const s = new Date(start + 'T00:00:00Z');
    const e = new Date(end + 'T00:00:00Z');
    const sameMonth = s.getUTCFullYear() === e.getUTCFullYear() && s.getUTCMonth() === e.getUTCMonth();
    const sm = s.toLocaleDateString('en-GB', { month: 'short', timeZone: 'UTC' });
    const em = e.toLocaleDateString('en-GB', { month: 'short', timeZone: 'UTC' });
    if (sameMonth) return sm + ' ' + s.getUTCDate() + ' – ' + e.getUTCDate() + ', ' + e.getUTCFullYear();
    if (s.getUTCFullYear() === e.getUTCFullYear()) {
      return sm + ' ' + s.getUTCDate() + ' – ' + em + ' ' + e.getUTCDate() + ', ' + e.getUTCFullYear();
    }
    return sm + ' ' + s.getUTCDate() + ', ' + s.getUTCFullYear() + ' – ' + em + ' ' + e.getUTCDate() + ', ' + e.getUTCFullYear();
  }

  function initPrayer(bulletin, unavailable = false) {
    prayerBulletin = bulletin || null;
    const grid = $('pg');
    const drawer = $('dw2');
    const panel = $('dpn2');
    if (!grid || !drawer || !panel) return;
    if (!prayerBulletin || !(prayerBulletin.days || []).length) {
      grid.innerHTML = '<div class="box" style="grid-column:1/-1"><p class="note2">' +
        (unavailable ? 'Prayer bulletin information is temporarily unavailable. Please try again shortly.' : 'No prayer bulletin is currently published.') +
        '</p></div>';
      if ($('bulletinRange')) $('bulletinRange').textContent = unavailable ? 'Unavailable' : 'No bulletin';
      if ($('prayerGuidelines')) $('prayerGuidelines').textContent = '';
      return;
    }
    let lastFocus = null;
    const B = [];
    if (prayerBulletin) {
      if ($('bulletinRange')) $('bulletinRange').textContent = formatWeekRange(prayerBulletin.week_start, prayerBulletin.week_end);
      if ($('prayerGuidelines')) {
        $('prayerGuidelines').textContent = prayerBulletin.guidelines ? ('Prayer guidelines: ' + prayerBulletin.guidelines) : '';
      }
      (prayerBulletin.days || []).forEach(function (day) {
        const parts = String(day.day_date).split('-');
        B.push({
          d: day.day_name,
          date: day.day_date,
          n: parts.length === 3 ? Number(parts[2]) : '',
          th: day.theme || '',
          it: (day.points || []).map(function (p) { return [p.prayer_text, p.scripture_ref, p.scripture_text]; }),
        });
      });
    }
    prayerDays = B;
    const BG = ['welcome', 'order', 'teach', 'worship', 'tech', 'welcome'];
    const watToday = new Date(Date.now() + 3600e3).toISOString().slice(0, 10);
    grid.innerHTML = B.map(function (b, i) {
      const today = b.date === watToday;
      const dateObj = new Date(b.date + 'T00:00:00Z');
      const dayNumber = partsNumber(b.date);
      const month = dateObj.toLocaleDateString('en-GB', { month: 'short', timeZone: 'UTC' });
      const weekday = dateObj.toLocaleDateString('en-GB', { weekday: 'short', timeZone: 'UTC' });
      return '<button class="uc" data-c="' + BG[i % BG.length] + '" data-i="' + i + '" style="animation-delay:' + (i * 50) + 'ms"><span class="ico">☩</span>' +
        (today ? '<span class="tg">Today</span>' : '') +
        '<span class="no">' + esc(dayNumber) + '</span><h3>' + esc(b.d) + '</h3><p>' + esc(b.th) + '</p><span class="go">Open ' + b.it.length + ' prayers →</span></button>';
    }).join('');
    function partsNumber(date) { return date ? String(Number(date.slice(-2))).padStart(2, '0') : ''; }

    grid.onclick = function (e) {
      const b = e.target.closest('.uc');
      if (b) openBulletin(Number(b.dataset.i));
    };
    function openBulletin(i) {
      const b = B[i];
      if (!b) return;
      lastFocus = document.activeElement;
      const prev = B[i - 1], next = B[i + 1];
      const gradient = grid.children[i] ? getComputedStyle(grid.children[i]).backgroundImage : '';
      const pointsHtml = b.it.map(function (x, k) {
        return '<div class="ip"><span class="mono">Intercession ' + (k + 1) + '</span><p>' + esc(x[0]) + '</p><div class="sv"><span class="rf2">' + esc(x[1]) + '</span><q>' + esc(x[2]) + '</q></div></div>';
      }).join('');
      panel.innerHTML = '<div class="dh" style="background:' + attr(gradient) + '"><button class="xc" aria-label="Close">×</button><span class="mono">Covenant Hour of Prayers · 6:00 AM WAT</span><h2>' + esc(b.d) + '</h2><p>' + esc(formatLongDate(b.date)) + ' · ' + esc(b.th) + '</p></div><div class="db"><h4>Five intercessions</h4>' + pointsHtml +
        '<div class="pnav">' +
        (prev ? '<button class="pill out" data-go="' + (i - 1) + '">← ' + esc(prev.d) + '</button>' : '') +
        (next ? '<button class="pill out" data-go="' + (i + 1) + '">' + esc(next.d) + ' →</button>' : '') +
        '<button class="pill" data-cp="' + i + '">Copy prayer points</button></div></div>';
      drawer.classList.add('open');
      drawer.setAttribute('aria-hidden', 'false');
      panel.scrollTop = 0;
      document.documentElement.style.overflow = 'hidden';
      const closeButton = panel.querySelector('.xc');
      if (closeButton) closeButton.focus();
    }
    function closeBulletin() {
      drawer.classList.remove('open');
      drawer.setAttribute('aria-hidden', 'true');
      document.documentElement.style.overflow = '';
      if (lastFocus && lastFocus.focus) lastFocus.focus();
    }
    panel.onclick = function (e) {
      if (e.target.closest('.xc')) return closeBulletin();
      const go = e.target.closest('[data-go]');
      if (go) return openBulletin(Number(go.dataset.go));
      const copy = e.target.closest('[data-cp]');
      if (copy) {
        const b = B[Number(copy.dataset.cp)];
        const text = 'Covenant Hour of Prayers · ' + b.d + ', ' + formatLongDate(b.date) + '\n\n' +
          b.it.map(function (x, k) { return (k + 1) + '. ' + x[0] + ' – ' + x[1] + '\n' + x[2]; }).join('\n\n');
        const done = function () { copy.textContent = 'Copied'; };
        const failed = function () { copy.textContent = 'Copy not allowed'; };
        try {
          if (navigator.clipboard && navigator.clipboard.writeText) navigator.clipboard.writeText(text).then(done, failed);
          else failed();
        } catch (_) { failed(); }
      }
    };
    if ($('dbk2')) $('dbk2').onclick = closeBulletin;
    document.addEventListener('keydown', function (e) { if (e.key === 'Escape' && drawer.classList.contains('open')) closeBulletin(); });
  }

  // ---- announcements -----------------------------------------------------
  function initAnnouncements(items, unavailable = false) {
    announcementSlides = items || [];
    const slides = $('sls');
    const dots = $('adt');
    const counter = $('acn');
    const progress = $('apr');
    const prevButton = $('apv');
    const nextButton = $('anx');
    if (!slides || !dots || !counter || !progress || !prevButton || !nextButton) return;
    if (!announcementSlides.length) {
      const message = unavailable
        ? 'Announcement information is temporarily unavailable. Please try again shortly.'
        : 'No announcements are currently published.';
      slides.innerHTML = '<div class="sd b2 on"><span class="lb">Announcement Bulletin</span><h2>' + esc(message) + '</h2></div>';
      dots.innerHTML = '';
      counter.textContent = '';
      progress.style.width = '0';
      prevButton.disabled = true;
      nextButton.disabled = true;
      window.__lfcAnnouncementGo = function () {};
      window.__lfcAnnouncementNext = function () {};
      window.__lfcAnnouncementPrev = function () {};
      return;
    }
    let current = 0;
    const S = announcementSlides.map(function (x) {
      return {
        bg: x.bg_variant || 2, k: x.slide_type || 'content', lab: x.label || '', h: x.title || '',
        body: x.body || '', items: x.items || [], sub: x.subtitle || '', image: x.image_url || '',
      };
    });
    slides.innerHTML = S.map(function (x, i) {
      const cls = 'sd b' + x.bg + ((x.bg === 1 || x.bg === 5) ? ' lt' : '') + ((x.k === 'title' || x.k === 'close') ? ' ct' : '');
      let h = '<div class="' + cls + '" data-n="' + pad2(i + 1) + '">';
      if (x.image) h += '<img class="sd-image" src="' + attr(x.image) + '" alt="">';
      if (x.lab) h += '<span class="lb">' + esc(x.lab) + '</span>';
      h += '<h2>' + x.h + '</h2>';
      if (x.body) h += '<p>' + String(x.body).replace(/\n/g, '<br>') + '</p>';
      if (x.items && x.items.length) {
        h += '<div class="its2">' + x.items.map(function (t) {
          return '<div class="it2"><b>' + esc(t[0]) + '</b><span>' + esc(t[1]) + '</span></div>';
        }).join('') + '</div>';
      }
      if (x.sub) h += '<p class="sb2">' + esc(x.sub) + '</p>';
      return h + '</div>';
    }).join('');
    dots.innerHTML = S.map(function (x, i) {
      return '<i data-i="' + i + '" aria-label="Slide ' + (i + 1) + '"></i>';
    }).join('');
    function go(n) {
      if (!S.length) return;
      current = Math.max(0, Math.min(S.length - 1, n));
      Array.prototype.forEach.call(slides.children, function (e, i) {
        e.classList.toggle('on', i === current);
        e.classList.toggle('past', i < current);
      });
      Array.prototype.forEach.call(dots.children, function (e, i) { e.classList.toggle('on', i === current); });
      counter.textContent = pad2(current + 1) + ' / ' + pad2(S.length);
      progress.style.width = ((current + 1) / S.length * 100) + '%';
      prevButton.disabled = current === 0;
      nextButton.disabled = current === S.length - 1;
    }
    dots.onclick = function (e) { const d = e.target.closest('i'); if (d) go(Number(d.dataset.i)); };
    prevButton.onclick = function () { go(current - 1); };
    nextButton.onclick = function () { go(current + 1); };
    if ($('afs')) $('afs').onclick = function () { toggleFullscreen($('afw')); };
    let touchX = 0;
    const stage = $('ast');
    if (stage) {
      stage.addEventListener('touchstart', function (e) { touchX = e.changedTouches[0].clientX; }, { passive: true });
      stage.addEventListener('touchend', function (e) {
        const d = e.changedTouches[0].clientX - touchX;
        if (Math.abs(d) > 45) go(current + (d < 0 ? 1 : -1));
      }, { passive: true });
    }
    go(0);
    window.__lfcAnnouncementGo = go;
    window.__lfcAnnouncementNext = function () { go(current + 1); };
    window.__lfcAnnouncementPrev = function () { go(current - 1); };
  }

  function toggleFullscreen(el) {
    try {
      if (document.fullscreenElement) document.exitFullscreen();
      else if (el && el.requestFullscreen) el.requestFullscreen().catch(function () {});
    } catch (_) { /* fullscreen unsupported */ }
  }

  // ---- hymns -------------------------------------------------------------
  function initHymns(items, unavailable = false) {
    hymnList = items || [];
    const list = $('hl');
    const face = $('hf');
    const dots = $('hdt');
    const counter = $('hcn');
    const progress = $('hpr');
    const stage = $('hst');
    const prevButton = $('hpv');
    const nextButton = $('hnx');
    if (!list || !face || !dots || !counter || !progress || !stage || !prevButton || !nextButton) return;
    const H = hymnList.map(function (h) {
      return {
        n: h.number, t: h.title, a: h.author || '', g: h.group_label || '',
        v: h.verses || [], r: h.refrain || '',
      };
    });
    if (!H.length) {
      list.innerHTML = '';
      face.innerHTML = '<p class="sb2">' +
        (unavailable ? 'Hymn information is temporarily unavailable. Please try again shortly.' : 'No hymns are currently published. Please check back soon.') +
        '</p>';
      counter.textContent = '';
      dots.innerHTML = '';
      progress.style.width = '0';
      prevButton.disabled = true;
      nextButton.disabled = true;
      window.__lfcHymnNext = function () {};
      window.__lfcHymnPrev = function () {};
      return;
    }
    let hymnIndex = 0;
    let frameIndex = 0;
    let fontSize = 1;
    let frames = [];
    list.innerHTML = H.map(function (h, i) {
      return '<button class="hi" data-i="' + i + '"><b>' + pad2(h.n) + '</b><span>' + esc(h.t) + (h.g ? '<small>' + esc(h.g) + '</small>' : '') + '</span></button>';
    }).join('');
    function brk(value) { return esc(value).replace(/\n/g, '<br>'); }
    function buildHymn() {
      const h = H[hymnIndex];
      frames = [{ k: 't' }];
      h.v.forEach(function (v, i) {
        frames.push({ k: 'v', i: i });
        if (i === 0 && h.r) frames.push({ k: 'r' });
      });
      dots.innerHTML = frames.map(function (f, i) { return '<i data-i="' + i + '"></i>'; }).join('');
      Array.prototype.forEach.call(list.children, function (b, i) { b.classList.toggle('on', i === hymnIndex); });
    }
    function showFrame(n) {
      if (!frames.length) return;
      frameIndex = Math.max(0, Math.min(frames.length - 1, n));
      const f = frames[frameIndex];
      const h = H[hymnIndex];
      let html;
      if (f.k === 't') {
        html = '<span class="lb">Hymn ' + h.n + '</span><h2>' + esc(h.t) + '</h2><p class="sb2">' + esc(h.a) + '</p>';
      } else if (f.k === 'v') {
        html = '<span class="tag">Verse ' + (f.i + 1) + '</span><div class="ly">' + brk(h.v[f.i]) + '</div>' + ((h.r && f.i > 0) ? '<span class="ft2">↻ Then sing the refrain</span>' : '');
      } else {
        html = '<span class="tag rt">Refrain</span><div class="ly rf">' + brk(h.r) + '</div>';
      }
      face.innerHTML = html;
      face.style.animation = 'none';
      void face.offsetWidth;
      face.style.animation = '';
      Array.prototype.forEach.call(dots.children, function (e, i) { e.classList.toggle('on', i === frameIndex); });
      counter.textContent = (f.k === 't' ? 'Title' : f.k === 'v' ? 'Verse ' + (f.i + 1) : 'Refrain') + ' · ' + (frameIndex + 1) + ' / ' + frames.length;
      progress.style.width = ((frameIndex + 1) / frames.length * 100) + '%';
      prevButton.disabled = frameIndex === 0;
      nextButton.disabled = frameIndex === frames.length - 1;
    }
    list.onclick = function (e) {
      const b = e.target.closest('.hi');
      if (b) { hymnIndex = Number(b.dataset.i); buildHymn(); showFrame(0); }
    };
    dots.onclick = function (e) { const d = e.target.closest('i'); if (d) showFrame(Number(d.dataset.i)); };
    prevButton.onclick = function () { showFrame(frameIndex - 1); };
    nextButton.onclick = function () { showFrame(frameIndex + 1); };
    if ($('hfs')) $('hfs').onclick = function () { toggleFullscreen($('hfw')); };
    function adjustFont(delta) {
      fontSize = Math.max(0.7, Math.min(1.5, fontSize + delta));
      stage.style.setProperty('--fs', fontSize);
    }
    if ($('hfm')) $('hfm').onclick = function () { adjustFont(-0.1); };
    if ($('hfp')) $('hfp').onclick = function () { adjustFont(0.1); };
    let touchX = 0;
    stage.addEventListener('touchstart', function (e) { touchX = e.changedTouches[0].clientX; }, { passive: true });
    stage.addEventListener('touchend', function (e) {
      const d = e.changedTouches[0].clientX - touchX;
      if (Math.abs(d) > 45) showFrame(frameIndex + (d < 0 ? 1 : -1));
    }, { passive: true });
    buildHymn();
    showFrame(0);
    window.__lfcHymnNext = function () { showFrame(frameIndex + 1); };
    window.__lfcHymnPrev = function () { showFrame(frameIndex - 1); };
  }

  // ---- routing / navigation ----------------------------------------------
  function initRouting() {
    const home = $('top'), media = $('media'), bulletin = $('bulletin'), ann = $('ann'), hymns = $('hymns');
    const nmedia = $('nmedia'), dmc = $('dmc'), links = $('links');
    const dw = $('dw'), dw2 = $('dw2');
    const views = {
      '#service-units': media,
      '#prayer-bulletin': bulletin,
      '#announcements': ann,
      '#hymns': hymns,
    };
    const dockTargets = {
      '#service-units': dmc,
      '#prayer-bulletin': $('dpb'),
      '#announcements': $('dan'),
      '#hymns': $('dhy'),
    };
    let wasRoute = false;
    function closePanels() {
      if (dw && dw.classList.contains('open') && dw.querySelector('.xc')) dw.querySelector('.xc').click();
      if (dw2 && dw2.classList.contains('open') && dw2.querySelector('.xc')) dw2.querySelector('.xc').click();
    }
    function route() {
      const hash = location.hash;
      const current = views[hash];
      if (home) home.hidden = Boolean(current);
      Object.keys(views).forEach(function (key) {
        if (views[key]) views[key].hidden = views[key] !== current;
        if (dockTargets[key]) dockTargets[key].style.display = key === hash ? 'none' : '';
      });
      if (nmedia) nmedia.classList.toggle('act', hash === '#service-units');
      if (links) links.classList.remove('open');
      closePanels();
      if (document.fullscreenElement && !current) document.exitFullscreen();
      if (current) {
        scrollTo(0, 0);
      } else if (wasRoute) {
        const id = hash.slice(1);
        const el = id && document.getElementById(id);
        if (el) setTimeout(function () { el.scrollIntoView(); }, 30);
        else scrollTo(0, 0);
      }
      const hadRoute = wasRoute;
      wasRoute = Boolean(current);
      if (!current && hadRoute) refreshSiteContent();
    }
    addEventListener('hashchange', route);
    route();
    if ($('burger')) $('burger').onclick = function () { if (links) links.classList.toggle('open'); };
    const lang = $('lang'), lb = $('lb');
    if (lang && lb) {
      lb.onclick = function (e) {
        e.stopPropagation();
        const open = lang.classList.toggle('open');
        lb.setAttribute('aria-expanded', open ? 'true' : 'false');
      };
      document.addEventListener('click', function () { lang.classList.remove('open'); lb.setAttribute('aria-expanded', 'false'); });
    }
    // Keyboard shortcuts for announcement and hymn presentations.
    document.addEventListener('keydown', function (e) {
      const k = e.key;
      if (ann && !ann.hidden) {
        if (k === 'ArrowRight' || k === ' ') { e.preventDefault(); if (window.__lfcAnnouncementNext) window.__lfcAnnouncementNext(); }
        else if (k === 'ArrowLeft') { if (window.__lfcAnnouncementPrev) window.__lfcAnnouncementPrev(); }
        else if (k === 'f' || k === 'F') toggleFullscreen($('afw'));
      } else if (hymns && !hymns.hidden) {
        if (k === 'ArrowRight' || k === ' ') { e.preventDefault(); if (window.__lfcHymnNext) window.__lfcHymnNext(); }
        else if (k === 'ArrowLeft') { if (window.__lfcHymnPrev) window.__lfcHymnPrev(); }
        else if (k === 'f' || k === 'F') toggleFullscreen($('hfw'));
      }
    });
  }

  // ---- bootstrap ---------------------------------------------------------
  // Static interactions (hero slider, theme, countdown, navigation, forms and
  // routing) must work even if the content API is temporarily unavailable.
  function initStaticUI() {
    initJoinCards();
    initStrip();
    initHero();
    initForms();
    initRouting();
  }

  async function fetchJSON(url) {
    const response = await fetch(url, { headers: { 'Accept': 'application/json' } });
    if (!response.ok) {
      const error = new Error('Request failed with ' + response.status);
      error.status = response.status;
      throw error;
    }
    return response.json();
  }

  function itemsOf(payload) {
    if (payload && Array.isArray(payload.items)) return payload.items;
    return Array.isArray(payload) ? payload : [];
  }

  async function loadSiteData() {
    try {
      const data = await fetchJSON('/api/v1/site');
      if (data && typeof data === 'object') return { data, unavailable: {} };
    } catch (error) {
      console.error('Site aggregate failed; loading public endpoints individually:', error);
    }
    const definitions = [
      ['church', '/api/v1/church', (p) => p],
      ['programmes', '/api/v1/programmes', itemsOf],
      ['service_units', '/api/v1/service-units', itemsOf],
      ['announcements', '/api/v1/announcements', itemsOf],
      ['prayer_bulletin', '/api/v1/prayer-bulletins/current', (p) => p],
      ['hymns', '/api/v1/hymns', itemsOf],
      ['events', '/api/v1/events', itemsOf],
    ];
    const data = {};
    const unavailable = {};
    let successes = 0;
    await Promise.all(definitions.map(async ([key, url, extract]) => {
      try {
        const payload = await fetchJSON(url);
        data[key] = extract(payload);
        unavailable[key] = false;
        successes++;
      } catch (error) {
        if (key === 'prayer_bulletin' && error.status === 404) {
          data[key] = null;
          unavailable[key] = false;
          successes++;
        } else {
          data[key] = undefined;
          unavailable[key] = true;
        }
      }
    }));
    if (successes === 0) throw new Error('All public content endpoints failed');
    return { data, unavailable };
  }

  async function refreshSiteContent() {
    try {
      const result = await loadSiteData();
      if (!result || !result.data) return;
      const data = result.data;
      if (data.church) renderChurchInfo(data.church);
      if (Array.isArray(data.programmes)) initProgramme(data.programmes.length ? data.programmes : FALLBACK_PROGRAMMES);
      if (Array.isArray(data.service_units)) initUnits(data.service_units);
      if (data.prayer_bulletin !== undefined) initPrayer(data.prayer_bulletin);
      if (Array.isArray(data.announcements)) initAnnouncements(data.announcements);
      if (Array.isArray(data.hymns)) initHymns(data.hymns);
    } catch (_) { /* keep current content */ }
  }

  async function bootstrap() {
    let result = null;
    try {
      result = await loadSiteData();
    } catch (error) {
      console.error('Unable to load church content:', error);
    }

    if (result && result.data) {
      const data = result.data;
      const unavailable = result.unavailable || {};
      renderChurchInfo(data.church || {});
      const programmes = Array.isArray(data.programmes) && data.programmes.length
        ? data.programmes
        : FALLBACK_PROGRAMMES;
      initProgramme(programmes);
      initUnits(data.service_units || [], Boolean(unavailable.service_units || data.service_units === undefined));
      initPrayer(data.prayer_bulletin || null, Boolean(unavailable.prayer_bulletin || data.prayer_bulletin === undefined));
      initAnnouncements(data.announcements || [], Boolean(unavailable.announcements || data.announcements === undefined));
      initHymns(data.hymns || [], Boolean(unavailable.hymns || data.hymns === undefined));
      return;
    }

    // API unavailable: keep the template layout alive with the original
    // weekly schedule and clear, non-blank status content in other sections.
    initProgramme(FALLBACK_PROGRAMMES);
    initUnits([], true);
    initPrayer(null, true);
    initAnnouncements([], true);
    initHymns([], true);
  }

  initStaticUI();
  bootstrap();
})();
