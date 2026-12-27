// Tema claro ou escuro e botão do telefone. Sem escolha salva, vale o do sistema (pelo CSS).
// Carregado no <head>, sem defer, para a página não piscar no tema errado.
(function () {
  var raiz = document.documentElement;
  var escuro = window.matchMedia('(prefers-color-scheme: dark)');

  try {
    var salvo = window.localStorage.getItem('tema');
    if (salvo === 'claro' || salvo === 'escuro') raiz.setAttribute('data-tema', salvo);
  } catch (e) { /* sem armazenamento: vale o do sistema */ }

  function atual() {
    return raiz.getAttribute('data-tema') || (escuro.matches ? 'escuro' : 'claro');
  }

  document.addEventListener('DOMContentLoaded', function () {
    var botao = document.querySelector('.tema');
    if (!botao) return;
    function rotular() {
      var texto = botao.getAttribute(atual() === 'escuro' ? 'data-claro' : 'data-escuro');
      botao.setAttribute('aria-label', texto);
      botao.setAttribute('title', texto);
    }
    botao.addEventListener('click', function () {
      var novo = atual() === 'escuro' ? 'claro' : 'escuro';
      raiz.setAttribute('data-tema', novo);
      try { window.localStorage.setItem('tema', novo); } catch (e) { /* só nesta visita */ }
      rotular();
    });
    if (escuro.addEventListener) escuro.addEventListener('change', rotular);
    rotular();
    botao.hidden = false;
  });
})();

// O número não vai em texto no HTML: é montado aqui, só no clique.
document.addEventListener('DOMContentLoaded', function () {
  var botao = document.querySelector('.telefone');
  if (!botao) return;
  var fora = { p: '+', _: ' ', x: '(', y: ')', z: '-' };
  botao.addEventListener('click', function () {
    var numero = botao.getAttribute('data-t').split('').reverse().map(function (c) {
      return Object.prototype.hasOwnProperty.call(fora, c) ? fora[c] : String(c.charCodeAt(0) - 'a'.charCodeAt(0));
    }).join('');
    var link = document.createElement('a');
    link.className = 'botao';
    link.href = 'tel:' + numero.replace(/[^+0-9]/g, '');
    link.textContent = numero;
    botao.parentNode.replaceChild(link, botao);
    link.focus();
  });
  botao.parentNode.hidden = false;
});

// Janelas (<dialog>): os botões com data-abre só aparecem com JavaScript.
document.addEventListener('DOMContentLoaded', function () {
  if (!window.HTMLDialogElement) return;
  document.querySelectorAll('[data-abre]').forEach(function (botao) {
    var janela = document.getElementById(botao.getAttribute('data-abre'));
    botao.addEventListener('click', function (evento) {
      evento.preventDefault(); // o link do PDF só baixa direto sem JavaScript
      // a janela trava o resto da página: a lâmpada entra nela para seguir clicável
      var tema = document.querySelector('.tema');
      if (tema) janela.appendChild(tema);
      janela.showModal();
    });
    botao.hidden = false;
  });
  var lampada = document.querySelector('.tema');
  var depois = lampada && lampada.nextElementSibling; // o lugar dela no cabeçalho
  document.querySelectorAll('dialog').forEach(function (janela) {
    janela.addEventListener('close', function () {
      var tema = janela.querySelector('.tema');
      if (tema) depois.parentNode.insertBefore(tema, depois);
    });
  });
  document.querySelectorAll('[data-fecha]').forEach(function (botao) {
    botao.addEventListener('click', function () { botao.closest('dialog').close(); });
  });
});

// Pedido de atualização: o site vai disparar o aviso ao dono; quem visita só
// informa nome e e-mail, que vão para /api/pedido. Se falhar (ou numa cópia local
// sem servidor), a janela diz que não foi possível enviar.
document.addEventListener('DOMContentLoaded', function () {
  var formulario = document.querySelector('#pedido form');
  if (!formulario) return;
  var aviso = formulario.querySelector('.aviso');
  formulario.addEventListener('submit', function (evento) {
    evento.preventDefault();
    var enviar = formulario.querySelector('[type="submit"]');
    function falhou() {
      aviso.textContent = formulario.getAttribute('data-sem-envio');
      enviar.disabled = false;
    }
    enviar.disabled = true;
    aviso.textContent = '';
    fetch('/api/pedido', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ nome: formulario.nome.value, email: formulario.email.value, site: formulario.site.value })
    }).then(function (resposta) {
      if (!resposta.ok) { falhou(); return; }
      aviso.textContent = formulario.getAttribute('data-enviado');
      formulario.reset();
      enviar.disabled = false;
    }, falhou);
  });
  formulario.closest('dialog').addEventListener('close', function () {
    formulario.reset();
    aviso.textContent = '';
  });
});

// Baixar PDF: a escolha troca o destino do link; os arquivos já vêm prontos.
document.addEventListener('DOMContentLoaded', function () {
  var formulario = document.querySelector('#baixar form');
  if (!formulario) return;
  var link = formulario.querySelector('a[download]');
  var campos = formulario.elements;

  // o arquivo servido (href) pode valer para várias escolhas; o nome salvo diz a escolha
  function escolha() {
    var recorte = campos.recorte.value;
    var nomes = recorte === 'completo' ? [] : formulario.getAttribute('data-' + recorte).split(',');
    var base = formulario.getAttribute('data-completo').replace(/\.pdf$/, '');
    var nome = base;
    var salvar = base;
    if (nomes.length) {
      var n = Math.floor(Number(campos[recorte].value));
      if (!(n >= 1)) n = Number(campos[recorte].defaultValue); // vazio ou inválido: o já preenchido
      n = Math.min(n, nomes.length);
      nome = nomes[n - 1];
      salvar = [base, formulario.getAttribute('data-ultimos'), n, formulario.getAttribute('data-palavra-' + recorte)].join('-');
    }
    var fim = campos.formato.value + '.pdf';
    return { arquivo: nome + fim, salvar: salvar + fim };
  }
  function atualizar() {
    var e = escolha();
    link.setAttribute('href', formulario.getAttribute('data-raiz') + e.arquivo);
    link.setAttribute('download', e.salvar);
  }

  // mexer no número já escolhe a opção dele
  ['anos', 'empregos'].forEach(function (nome) {
    campos[nome].addEventListener('input', function () { campos.recorte.value = nome; });
  });
  formulario.addEventListener('input', atualizar);
  formulario.addEventListener('change', atualizar);
  formulario.addEventListener('submit', function (evento) { evento.preventDefault(); link.click(); });
  atualizar();
});

// Compartilhar: o botão vira uma fileira de ícones. São links comuns, sem
// script de terceiros; nada sai antes do clique.
document.addEventListener('DOMContentLoaded', function () {
  var caixa = document.querySelector('.partilha');
  if (!caixa) return;
  var botao = caixa.querySelector('.botao');
  var fileira = caixa.querySelector('.destinos');
  var aviso = caixa.querySelector('.aviso');
  var endereco = window.location.href.split(/[?#]/)[0];
  caixa.querySelectorAll('[data-destino]').forEach(function (link) {
    link.href = link.getAttribute('data-destino')
      .replace('{url}', encodeURIComponent(endereco))
      .replace('{texto}', encodeURIComponent(document.title));
  });

  var abertaEm = 0;
  function abrir(sim) {
    if (sim && !caixa.classList.contains('aberta')) abertaEm = Date.now();
    if (sim) ajustar();
    caixa.classList.toggle('aberta', sim);
    botao.setAttribute('aria-expanded', String(sim));
    if (!sim) aviso.textContent = '';
  }
  // passar o mouse abre por cima do botão: o clique que vinha para ele não
  // pode cair num destino
  fileira.addEventListener('click', function (e) {
    if (Date.now() - abertaEm < 300) { e.preventDefault(); e.stopPropagation(); }
  }, true);
  // no toque não há passar o mouse: abre no clique
  caixa.addEventListener('pointerenter', function (e) { if (e.pointerType === 'mouse') abrir(true); });
  caixa.addEventListener('pointerleave', function (e) { if (e.pointerType === 'mouse') abrir(false); });
  botao.addEventListener('click', function () {
    abrir(true);
    fileira.querySelector('a').focus({ preventScroll: true });
  });
  caixa.addEventListener('focusout', function (e) {
    if (e.relatedTarget && !caixa.contains(e.relatedTarget)) abrir(false);
  });
  // pointerdown: o Safari do iPhone não entrega "click" em área sem ação
  document.addEventListener('pointerdown', function (e) { if (!caixa.contains(e.target)) abrir(false); });
  document.addEventListener('keydown', function (e) {
    if (e.key !== 'Escape' || !caixa.classList.contains('aberta')) return;
    if (caixa.contains(document.activeElement)) botao.focus();
    abrir(false);
  });

  var copiar = caixa.querySelector('[data-copiar]');
  copiar.addEventListener('click', function () {
    function dizer(qual) { aviso.textContent = copiar.getAttribute(qual); }
    if (!navigator.clipboard) return dizer('data-falhou');
    navigator.clipboard.writeText(endereco).then(
      function () { dizer('data-feito'); },
      function () { dizer('data-falhou'); });
  });

  caixa.hidden = false;
  // a fileira é mais larga que o botão: puxa para a esquerda se passar da tela
  function ajustar() {
    fileira.style.left = '0px';
    var sobra = fileira.getBoundingClientRect().right - document.documentElement.clientWidth + 8;
    if (sobra > 0) fileira.style.left = -sobra + 'px';
  }
  ajustar();
  window.addEventListener('resize', ajustar);
  // a fonte carregada muda a largura dos botões e a posição da fileira
  window.addEventListener('load', ajustar);
  if (document.fonts) document.fonts.ready.then(ajustar);
});
