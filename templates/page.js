// Light or dark theme and the phone button. With no saved choice, the system's
// applies (through CSS). Loaded in <head>, without defer, so the page does not
// flash the wrong theme.
(function () {
  var root = document.documentElement;
  var dark = window.matchMedia('(prefers-color-scheme: dark)');

  try {
    var saved = window.localStorage.getItem('theme');
    if (saved === 'light' || saved === 'dark') root.setAttribute('data-theme', saved);
  } catch (e) { /* no storage: the system's applies */ }

  function current() {
    return root.getAttribute('data-theme') || (dark.matches ? 'dark' : 'light');
  }

  document.addEventListener('DOMContentLoaded', function () {
    var button = document.querySelector('.theme');
    if (!button) return;
    function label() {
      var text = button.getAttribute(current() === 'dark' ? 'data-light' : 'data-dark');
      button.setAttribute('aria-label', text);
      button.setAttribute('title', text);
    }
    button.addEventListener('click', function () {
      var next = current() === 'dark' ? 'light' : 'dark';
      root.setAttribute('data-theme', next);
      try { window.localStorage.setItem('theme', next); } catch (e) { /* this visit only */ }
      label();
    });
    if (dark.addEventListener) dark.addEventListener('change', label);
    label();
    button.hidden = false;
  });
})();

// The number is not in the HTML as text: it is assembled here, only on click.
document.addEventListener('DOMContentLoaded', function () {
  var button = document.querySelector('.phone');
  if (!button) return;
  var others = { p: '+', _: ' ', x: '(', y: ')', z: '-' };
  button.addEventListener('click', function () {
    var number = button.getAttribute('data-t').split('').reverse().map(function (c) {
      return Object.prototype.hasOwnProperty.call(others, c) ? others[c] : String(c.charCodeAt(0) - 'a'.charCodeAt(0));
    }).join('');
    var link = document.createElement('a');
    link.className = 'button';
    link.href = 'tel:' + number.replace(/[^+0-9]/g, '');
    link.textContent = number;
    button.parentNode.replaceChild(link, button);
    link.focus();
  });
  button.parentNode.hidden = false;
});

// Dialogs (<dialog>): buttons with data-open only show with JavaScript.
document.addEventListener('DOMContentLoaded', function () {
  if (!window.HTMLDialogElement) return;
  document.querySelectorAll('[data-open]').forEach(function (button) {
    var modal = document.getElementById(button.getAttribute('data-open'));
    button.addEventListener('click', function (event) {
      event.preventDefault(); // the PDF link only downloads directly without JavaScript
      // the dialog locks the rest of the page: the lamp goes in to stay clickable
      var theme = document.querySelector('.theme');
      if (theme) modal.appendChild(theme);
      modal.showModal();
    });
    button.hidden = false;
  });
  var lamp = document.querySelector('.theme');
  var after = lamp && lamp.nextElementSibling; // its place in the header
  document.querySelectorAll('dialog').forEach(function (modal) {
    modal.addEventListener('close', function () {
      var theme = modal.querySelector('.theme');
      if (theme) after.parentNode.insertBefore(theme, after);
    });
  });
  document.querySelectorAll('[data-close]').forEach(function (button) {
    button.addEventListener('click', function () { button.closest('dialog').close(); });
  });
});

// Update request: the visitor only gives name and email, which go to
// /api/request. If it fails (or on a copy with no server), the dialog says it
// could not be sent.
document.addEventListener('DOMContentLoaded', function () {
  var form = document.querySelector('#request form');
  if (!form) return;
  var notice = form.querySelector('.notice');
  form.addEventListener('submit', function (event) {
    event.preventDefault();
    var send = form.querySelector('[type="submit"]');
    function failed() {
      notice.textContent = form.getAttribute('data-send-failed');
      send.disabled = false;
    }
    send.disabled = true;
    notice.textContent = '';
    var fields = form.elements;
    fetch('/api/request', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: fields.namedItem('name').value, email: fields.namedItem('email').value, website: fields.namedItem('website').value })
    }).then(function (response) {
      if (!response.ok) { failed(); return; }
      notice.textContent = form.getAttribute('data-sent');
      form.reset();
      send.disabled = false;
    }, failed);
  });
  form.closest('dialog').addEventListener('close', function () {
    form.reset();
    notice.textContent = '';
  });
});

// Download PDF: the choice changes the link target; the files are already built.
document.addEventListener('DOMContentLoaded', function () {
  var form = document.querySelector('#download form');
  if (!form) return;
  var link = form.querySelector('a[download]');
  var fields = form.elements;

  // the served file (href) may serve several choices; the saved name tells which
  function choice() {
    var scope = fields.scope.value;
    var names = scope === 'full' ? [] : form.getAttribute('data-' + scope).split(',');
    var base = form.getAttribute('data-full').replace(/\.pdf$/, '');
    var name = base;
    var saveAs = base;
    if (names.length) {
      var n = Math.floor(Number(fields[scope].value));
      if (!(n >= 1)) n = Number(fields[scope].defaultValue); // empty or invalid: the prefilled one
      n = Math.min(n, names.length);
      name = names[n - 1];
      saveAs = [base, form.getAttribute('data-last'), n, form.getAttribute('data-word-' + scope)].join('-');
    }
    var end = fields.format.value + '.pdf';
    return { file: name + end, saveAs: saveAs + end };
  }
  function update() {
    var c = choice();
    link.setAttribute('href', form.getAttribute('data-root') + c.file);
    link.setAttribute('download', c.saveAs);
  }

  // touching the number already selects its option
  ['years', 'jobs'].forEach(function (name) {
    fields[name].addEventListener('input', function () { fields.scope.value = name; });
  });
  form.addEventListener('input', update);
  form.addEventListener('change', update);
  form.addEventListener('submit', function (event) { event.preventDefault(); link.click(); });
  update();
});

// Share: the button turns into a row of icons. Plain links, no third-party
// script; nothing goes out before the click.
document.addEventListener('DOMContentLoaded', function () {
  var box = document.querySelector('.share');
  if (!box) return;
  var button = box.querySelector('.button');
  var row = box.querySelector('.targets');
  var notice = box.querySelector('.notice');
  var address = window.location.href.split(/[?#]/)[0];
  box.querySelectorAll('[data-target]').forEach(function (link) {
    link.href = link.getAttribute('data-target')
      .replace('{url}', encodeURIComponent(address))
      .replace('{text}', encodeURIComponent(document.title));
  });

  var openedAt = 0;
  function open(yes) {
    if (yes && !box.classList.contains('open')) openedAt = Date.now();
    if (yes) fit();
    box.classList.toggle('open', yes);
    button.setAttribute('aria-expanded', String(yes));
    if (!yes) notice.textContent = '';
  }
  // hovering opens over the button: the click meant for it must not land on a
  // target
  row.addEventListener('click', function (e) {
    if (Date.now() - openedAt < 300) { e.preventDefault(); e.stopPropagation(); }
  }, true);
  // there is no hover on touch: opens on click
  box.addEventListener('pointerenter', function (e) { if (e.pointerType === 'mouse') open(true); });
  box.addEventListener('pointerleave', function (e) { if (e.pointerType === 'mouse') open(false); });
  button.addEventListener('click', function () {
    open(true);
    row.querySelector('a').focus({ preventScroll: true });
  });
  box.addEventListener('focusout', function (e) {
    if (e.relatedTarget && !box.contains(e.relatedTarget)) open(false);
  });
  // pointerdown: Safari on iPhone does not fire "click" on an area with no action
  document.addEventListener('pointerdown', function (e) { if (!box.contains(e.target)) open(false); });
  document.addEventListener('keydown', function (e) {
    if (e.key !== 'Escape' || !box.classList.contains('open')) return;
    if (box.contains(document.activeElement)) button.focus();
    open(false);
  });

  var copy = box.querySelector('[data-copy]');
  copy.addEventListener('click', function () {
    function say(which) { notice.textContent = copy.getAttribute(which); }
    if (!navigator.clipboard) return say('data-failed');
    navigator.clipboard.writeText(address).then(
      function () { say('data-done'); },
      function () { say('data-failed'); });
  });

  box.hidden = false;
  // the row is wider than the button: pull it left if it goes off screen
  function fit() {
    row.style.left = '0px';
    var excess = row.getBoundingClientRect().right - document.documentElement.clientWidth + 8;
    if (excess > 0) row.style.left = -excess + 'px';
  }
  fit();
  window.addEventListener('resize', fit);
  // the loaded font changes button widths and the row position
  window.addEventListener('load', fit);
  if (document.fonts) document.fonts.ready.then(fit);
});
