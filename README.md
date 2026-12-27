# online-cv

<div align="right">
  <a href="#en">🇺🇸 English</a> &nbsp;|&nbsp;
  <a href="#pt">🇧🇷 Português</a> &nbsp;|&nbsp;
  <a href="#es">🇪🇸 Español</a>
</div>

---

<a id="en"></a>
## English

### Tired of sending recruiters a new résumé file?

With online-cv you update your résumé **in one place** and give recruiters **one link**. They open it and download the latest version themselves.

**What you get:**

- **A page with your résumé**, to share by link.
- **A PDF anyone can download**, with the whole career or only the recent years or jobs.
- **A version for recruiting systems** (ATS), the software that reads your résumé before a person does.
- **Help from AI:** connect an AI assistant (it talks to the program through MCP) and ask it to review your text.
- **Three languages:** English, Portuguese and Spanish.

### See how it looks

The page a recruiter opens:

<img src="docs/images/page-en.png" alt="Résumé page" width="100%">

They choose what to download, and get a PDF like this:

<p><img src="docs/images/download-en.png" alt="Download options" width="49%"> <img src="docs/images/pdf-en.png" alt="PDF résumé" width="40%"></p>

You edit everything on one screen, the three languages side by side:

<img src="docs/images/editor-en.png" alt="Résumé editor" width="100%">

There is a dark mode too:

<img src="docs/images/page-dark.png" alt="Page in dark mode" width="100%">

The person in these pictures is made up.

### Put it online

A résumé is only useful online. Running it on your computer is for trying it out. There are two ways to publish it:

| | Static site | Your own server |
|---|---|---|
| What you need | Docker, and any static hosting | Docker Compose, and HTTPS in front |
| Page and PDFs | yes | yes |
| Browser editor and MCP over the internet | **no** (edit on your computer and publish again) | yes |
| Request form and notices | **no** | yes, with a bot |

#### Way A: static site

Put your data in `content/` and remove `fictitious: true` from `content/common.yaml`. With real content the build needs your blocklist (at least one term, one per line, in a file outside the repository):

```bash
export CV_TERMS="$(cat ~/.config/online-cv/blocked-terms.txt)"
```

Then Docker builds the pages and PDFs into `dist/`:

```bash
docker build -t online-cv .
docker run --rm --network none --cap-drop ALL --security-opt no-new-privileges \
  --user "$(id -u):$(id -g)" -e CV_TERMS -v "$PWD:/work" online-cv build
```

Upload the contents of `dist/` to any static hosting. With [Vercel](https://vercel.com) as an example (needs Node.js and an account):

```bash
npx vercel deploy dist --prod --project my-resume --create-if-missing
```

Run the same commands again after each change. `dist/` is not in git, so connecting the repository to the hosting does not publish it. The security headers set by `deploy/nginx.conf` do not apply there: configure them on the hosting if you want them.

Vercel cannot run the editor, the MCP or the generator as they are: they need a process that stays running, a persistent disk and Chromium.

#### Way B: your own server

The only prerequisite is Docker Compose. The site listens on `127.0.0.1:8080` (change it with `CV_PORT`), and you put your HTTPS reverse proxy in front of it, on your domain. The proxy must keep the original `Host` header. HTTPS is required: the editor does not sign you in without it.

```bash
cp deploy/example.env deploy/.env && chmod 600 deploy/.env   # fill it in
cd deploy
mkdir -p data/content data/history queue public state secrets
cp ../content/*.yaml data/content/
nano secrets/terms                                           # your blocklist, see below
nano data/content/common.yaml                                # your data, or later in the editor
sudo chown -R 65534:65534 data queue public state            # the containers run as this user
docker compose up -d --build
```

**Before using real data**, write your blocklist in `secrets/terms`: at least one term, one per line (words that must never appear in your résumé, such as your street or ID number), and remove `fictitious: true` from `data/content/common.yaml`. With real content and no list, nothing is built. If you change the list later, run `docker compose restart editor generator`; after the `chown`, editing these files needs `sudo`.

Open `https://cv.example.com/edit/`, sign in and publish once: the site is empty until the first publication. From then on, the content on the server is the one that counts.

**Example infrastructure: Traefik and Cloudflare.** Traefik is a reverse proxy that runs in Docker and gets the HTTPS certificate for you. Cloudflare is a service that manages your domain's DNS and sits between visitors and your server. If that is what you use, the override file publishes the site through them instead of a local port (see the comments inside it):

```bash
docker compose -f docker-compose.yml -f docker-compose.traefik.yml up -d --build
```

**Visitor's address behind a proxy.** The attempt limits (sign-in, MCP key, request form) count per address. By default no header is trusted, because anyone can write one, so behind a proxy all visitors share a single limit (3 form requests per hour in total). If your proxy **overwrites** a header with the visitor's single address, name it in `CV_CLIENT_IP_HEADER` (for example `X-Real-IP`). The Cloudflare example already sets `CF-Connecting-IP`, and only lets Cloudflare in.

### Chat bot (optional)

The request form and the publication notices go to your chat. Without a bot the program works normally and the form button is not shown. Choose one of the two options in `deploy/.env`, and uncomment `COMPOSE_PROFILES=bot`. Then run `docker compose up -d` and publish again, so the site is rebuilt with the form.

**Telegram**

1. In Telegram, open [@BotFather](https://t.me/BotFather), send `/newbot` and follow the questions. Copy the token into `TELEGRAM_BOT_TOKEN`.
2. Send any message to your new bot.
3. Open the address below and copy `message.chat.id` into `TELEGRAM_CHAT_ID`. The token is a password: do not share this address.

```text
https://api.telegram.org/bot<TOKEN>/getUpdates
```

**Your own webhook**, set with `CHAT_BOT_URL` (HTTPS) and `CHAT_BOT_TOKEN`:

```text
POST $CHAT_BOT_URL
x-bot-token: $CHAT_BOT_TOKEN
Content-Type: application/json

{"message": "..."}

→ 200 {"sent": 1}
```

If both are set, Telegram is used.

### Try it on your computer

With Go (version in `go.mod`), the local editor runs at `http://127.0.0.1:8766/`. Saving writes to `content/`; nothing is published or committed:

```bash
go run ./cmd/cv edit
```

| Command | What it does |
|---|---|
| `cv build [--no-pdf]` | builds the site into `dist/` |
| `cv validate [--no-pdf]` | checks `dist/` |
| `cv privacy` | searches the current folder for blocked terms |
| `cv edit` | local editor |
| `cv mcp [folder]` | MCP server over stdio |
| `cv serve / generator / notifier` | the three server processes |

PDFs need Chromium and `pdftotext`, which come in the Docker image.

### AI agents (MCP)

On your computer, with Claude Code, from the repository root:

```bash
go build -o cv ./cmd/cv
claude mcp add resume -- "$PWD/cv" mcp "$PWD/content"
```

On your server:

```bash
claude mcp add --transport http resume https://cv.example.com/mcp --header "Authorization: Bearer $CV_MCP_KEY"
```

Tools: `read_resume`, `view_text` (as a recruiter would read it), `save_fields`, `save_block`, `move_block`, `remove_block`. On the server also `view_changes`, `publish`, `publish_status`, `view_pdf_text`, `history`, `restore`.

### Your content

Content lives in `content/`: facts in `common.yaml`, texts in one file per language (`en.yaml`, `pt.yaml`, `es.yaml`). English is required. What ships here is a fictitious example: replace it with yours and remove `fictitious: true`. Interface texts are in `templates/labels/`. An unknown field, a missing required field or a translation with a different number of lines than the English one fails the build.

The pages ask search engines **not** to index them. To be found, remove the `robots` meta tag in `templates/index.html` and the `X-Robots-Tag` line in `deploy/nginx.conf`.

### Server variables (`deploy/.env`)

| Variable | What it does |
|---|---|
| `CV_HOST` | domain of the site |
| `CV_USER` | editor user |
| `CV_PASSWORD` | editor password, 24 characters or more |
| `CV_MCP_KEY` | MCP key, 24 characters or more, different from the password |
| `CV_PORT` | port on `127.0.0.1` (default 8080) |
| `CV_CLIENT_IP_HEADER` | header with the visitor's address, set by your proxy (empty by default) |
| `TELEGRAM_BOT_TOKEN`, `TELEGRAM_CHAT_ID` | Telegram notices |
| `CHAT_BOT_URL`, `CHAT_BOT_TOKEN` | webhook notices |

### Files

```text
cmd/cv/       command line
internal/     content, site, editor, privacy, notifier
templates/    HTML, CSS, fonts, interface texts
content/      the résumé (example)
deploy/       compose, nginx, variables
```

### Security

- Never commit `deploy/.env` or your blocklist.
- `cv build` and `cv validate` read the blocklist from `CV_TERMS` (the content), `CV_TERMS_FILE` (a path outside the repository) or `~/.config/online-cv/blocked-terms.txt`, one term per line. Without a list, only content marked `fictitious: true` passes. For the container and CI, pass it in `CV_TERMS`.
- The editor has a login, a rate limit and a Content-Security-Policy; the MCP requires the key.
- The bot tokens are only given to the notifier, the one part of the server that reaches the internet on its own.

Enable the commit hook once per clone:

```bash
git config core.hooksPath .githooks
```

### Contributing

Open an issue or a pull request. `gofmt`, `go vet` and `go test ./...` must pass.

### License

Code under the [MIT license](LICENSE). The license covers the program, not anyone's résumé: texts and personal data placed in `content/` are not reusable. The fonts in `templates/fonts/` have their own license (OFL), in the files next to them.

### Features

- Static page with light and dark mode, language switch and share buttons.
- PDF in two formats: a visual one and a single-column one for applicant tracking systems (ATS).
- Visitors download the full résumé, the last N years or the last N jobs.
- Browser editor (English or Portuguese) with preview, diff against what is published, publishing and restorable history.
- MCP server so an AI agent can read, review, change and publish the résumé.
- Privacy gate: the build fails if a term from your blocklist, or a phone number outside its own field, shows up.
- Optional "ask for an updated version" form that reaches you on Telegram or through your own webhook.

---

<a id="pt"></a>
## Português

### Cansado de atualizar o currículo e reenviar para cada recrutador?

Com o online-cv você atualiza o currículo **em um único lugar** e entrega ao recrutador **um link**. Ele abre e baixa sozinho a versão atualizada.

**O que você ganha:**

- **Uma página com o seu currículo**, para compartilhar pelo link.
- **Um PDF que qualquer pessoa baixa**, com a carreira inteira ou só os últimos anos ou empregos.
- **Uma versão para sistemas de recrutamento** (ATS), os programas que leem o seu currículo antes de uma pessoa.
- **Revisão com ajuda da IA:** conecte um assistente de IA (ele conversa com o programa por MCP) e peça para revisar o texto.
- **Três idiomas:** português, inglês e espanhol.

### Veja como fica

A página que o recrutador abre:

<img src="docs/images/page-pt.png" alt="Página do currículo" width="100%">

Ele escolhe o que quer baixar e recebe um PDF como este:

<p><img src="docs/images/download-pt.png" alt="Opções para baixar" width="49%"> <img src="docs/images/pdf-pt.png" alt="Currículo em PDF" width="40%"></p>

Você edita tudo em uma tela, com os três idiomas lado a lado:

<img src="docs/images/editor-pt.png" alt="Editor do currículo" width="100%">

Também tem modo escuro:

<img src="docs/images/page-dark.png" alt="Página no modo escuro" width="100%">

A pessoa das imagens é fictícia.

### Coloque no ar

Currículo só serve online. Rodar no seu computador é para experimentar. Há dois caminhos para publicar:

| | Site estático | Servidor próprio |
|---|---|---|
| O que precisa | Docker e qualquer hospedagem estática | Docker Compose e HTTPS na frente |
| Página e PDFs | sim | sim |
| Editor no navegador e MCP pela internet | **não** (edite no computador e publique de novo) | sim |
| Formulário e avisos | **não** | sim, com um bot |

#### Caminho A: site estático

Coloque os seus dados em `content/` e apague `fictitious: true` de `content/common.yaml`. Com conteúdo real, a geração exige a sua lista de termos (ao menos um, um por linha, num arquivo fora do repositório):

```bash
export CV_TERMS="$(cat ~/.config/online-cv/blocked-terms.txt)"
```

Depois o Docker gera as páginas e os PDFs em `dist/`:

```bash
docker build -t online-cv .
docker run --rm --network none --cap-drop ALL --security-opt no-new-privileges \
  --user "$(id -u):$(id -g)" -e CV_TERMS -v "$PWD:/work" online-cv build
```

Envie o conteúdo de `dist/` para qualquer hospedagem estática. Com a [Vercel](https://vercel.com) como exemplo (precisa de Node.js e de uma conta):

```bash
npx vercel deploy dist --prod --project my-resume --create-if-missing
```

Repita os mesmos comandos depois de cada mudança. `dist/` não vai para o git, então ligar o repositório à hospedagem não publica nada. Os cabeçalhos de segurança do `deploy/nginx.conf` não valem lá: configure na hospedagem, se quiser.

A Vercel não roda o editor, o MCP nem o gerador como estão: eles precisam de um processo sempre no ar, de disco persistente e do Chromium.

#### Caminho B: servidor próprio

O único pré-requisito é o Docker Compose. O site escuta em `127.0.0.1:8080` (mude com `CV_PORT`), e você põe o seu proxy reverso com HTTPS na frente, no seu domínio. O proxy precisa manter o cabeçalho `Host` original. O HTTPS é obrigatório: sem ele o editor não deixa entrar.

```bash
cp deploy/example.env deploy/.env && chmod 600 deploy/.env   # preencha
cd deploy
mkdir -p data/content data/history queue public state secrets
cp ../content/*.yaml data/content/
nano secrets/terms                                           # a sua lista de termos, veja abaixo
nano data/content/common.yaml                                # os seus dados, ou depois no editor
sudo chown -R 65534:65534 data queue public state            # os contêineres rodam com este usuário
docker compose up -d --build
```

**Antes de usar dados reais**, escreva a sua lista de termos em `secrets/terms`: ao menos um termo, um por linha (palavras que nunca podem aparecer no seu currículo, como a sua rua ou um número de documento), e apague `fictitious: true` de `data/content/common.yaml`. Com conteúdo real e sem lista, nada é gerado. Se mudar a lista depois, rode `docker compose restart editor generator`; depois do `chown`, editar esses arquivos pede `sudo`.

Abra `https://cv.example.com/edit/`, entre e publique uma vez: o site fica vazio até a primeira publicação. Daí em diante, vale o conteúdo do servidor.

**Exemplo de infraestrutura: Traefik e Cloudflare.** O Traefik é um proxy reverso que roda no Docker e tira o certificado HTTPS para você. A Cloudflare é um serviço que cuida do DNS do domínio e fica entre os visitantes e o seu servidor. Se é isso que você usa, o arquivo de override publica o site por eles em vez de uma porta local (veja os comentários dentro dele):

```bash
docker compose -f docker-compose.yml -f docker-compose.traefik.yml up -d --build
```

**Endereço do visitante atrás de um proxy.** Os limites de tentativas (login, chave do MCP, formulário) contam por endereço. Por padrão nenhum cabeçalho é aceito, porque qualquer um pode escrevê-lo; por isso, atrás de um proxy todos os visitantes dividem um limite só (3 pedidos do formulário por hora no total). Se o seu proxy **sobrescreve** um cabeçalho com o endereço único do visitante, informe o nome em `CV_CLIENT_IP_HEADER` (por exemplo, `X-Real-IP`). O exemplo da Cloudflare já usa `CF-Connecting-IP` e só deixa a Cloudflare entrar.

### Bot de chat (opcional)

O pedido do formulário e os avisos de publicação vão para o seu chat. Sem bot o programa funciona normalmente e o botão do formulário não aparece. Escolha uma das duas opções no `deploy/.env` e descomente `COMPOSE_PROFILES=bot`. Depois rode `docker compose up -d` e publique de novo, para o site ser gerado com o formulário.

**Telegram**

1. No Telegram, abra o [@BotFather](https://t.me/BotFather), envie `/newbot` e responda às perguntas. Copie o token para `TELEGRAM_BOT_TOKEN`.
2. Envie qualquer mensagem para o seu novo bot.
3. Abra o endereço abaixo e copie `message.chat.id` para `TELEGRAM_CHAT_ID`. O token é uma senha: não compartilhe esse endereço.

```text
https://api.telegram.org/bot<TOKEN>/getUpdates
```

**Webhook seu**, com `CHAT_BOT_URL` (HTTPS) e `CHAT_BOT_TOKEN`:

```text
POST $CHAT_BOT_URL
x-bot-token: $CHAT_BOT_TOKEN
Content-Type: application/json

{"message": "..."}

→ 200 {"sent": 1}
```

Com os dois preenchidos, vale o Telegram.

### Experimente no seu computador

Com o Go (na versão do `go.mod`), o editor local roda em `http://127.0.0.1:8766/`. Salvar grava em `content/`; nada é publicado nem commitado:

```bash
go run ./cmd/cv edit
```

| Comando | O que faz |
|---|---|
| `cv build [--no-pdf]` | gera o site em `dist/` |
| `cv validate [--no-pdf]` | confere `dist/` |
| `cv privacy` | procura termos proibidos na pasta atual |
| `cv edit` | editor local |
| `cv mcp [pasta]` | servidor MCP por stdio |
| `cv serve / generator / notifier` | os três processos do servidor |

Os PDFs precisam do Chromium e do `pdftotext`, que vêm na imagem Docker.

### Agentes de IA (MCP)

No seu computador, com o Claude Code, a partir da raiz do repositório:

```bash
go build -o cv ./cmd/cv
claude mcp add resume -- "$PWD/cv" mcp "$PWD/content"
```

No seu servidor:

```bash
claude mcp add --transport http resume https://cv.example.com/mcp --header "Authorization: Bearer $CV_MCP_KEY"
```

Ferramentas: `read_resume`, `view_text` (como o recrutador lê), `save_fields`, `save_block`, `move_block`, `remove_block`. No servidor há também `view_changes`, `publish`, `publish_status`, `view_pdf_text`, `history`, `restore`.

### O seu conteúdo

O conteúdo fica em `content/`: os fatos em `common.yaml` e os textos em um arquivo por idioma (`en.yaml`, `pt.yaml`, `es.yaml`). O inglês é obrigatório. O que vem aqui é um exemplo fictício: troque pelo seu e apague `fictitious: true`. Os textos da interface ficam em `templates/labels/`. Campo desconhecido, campo obrigatório vazio ou tradução com número de linhas diferente do inglês derruba a geração.

As páginas pedem aos buscadores que **não** as indexem. Para ser encontrado, apague a meta `robots` de `templates/index.html` e a linha `X-Robots-Tag` de `deploy/nginx.conf`.

### Variáveis do servidor (`deploy/.env`)

| Variável | O que faz |
|---|---|
| `CV_HOST` | domínio do site |
| `CV_USER` | usuário do editor |
| `CV_PASSWORD` | senha do editor, 24 caracteres ou mais |
| `CV_MCP_KEY` | chave do MCP, 24 caracteres ou mais, diferente da senha |
| `CV_PORT` | porta em `127.0.0.1` (padrão 8080) |
| `CV_CLIENT_IP_HEADER` | cabeçalho com o endereço do visitante, escrito pelo seu proxy (vazio por padrão) |
| `TELEGRAM_BOT_TOKEN`, `TELEGRAM_CHAT_ID` | avisos pelo Telegram |
| `CHAT_BOT_URL`, `CHAT_BOT_TOKEN` | avisos por webhook |

### Estrutura de arquivos

```text
cmd/cv/       linha de comando
internal/     conteúdo, site, editor, privacidade, avisos
templates/    HTML, CSS, fontes, textos da interface
content/      o currículo (exemplo)
deploy/       compose, nginx, variáveis
```

### Segurança

- Nunca faça commit do `deploy/.env` nem da lista de termos.
- `cv build` e `cv validate` leem a lista de `CV_TERMS` (o conteúdo), `CV_TERMS_FILE` (um caminho fora do repositório) ou `~/.config/online-cv/blocked-terms.txt`, um termo por linha. Sem lista, só passa conteúdo com `fictitious: true`. No contêiner e no CI, passe em `CV_TERMS`.
- O editor tem login, limite de tentativas e Content-Security-Policy; o MCP exige a chave.
- Os tokens do bot só vão para o serviço de avisos, a única parte do servidor que sai para a internet por conta própria.

Ligue o hook de commit uma vez por clone:

```bash
git config core.hooksPath .githooks
```

### Contribuição

Abra uma issue ou um pull request. `gofmt`, `go vet` e `go test ./...` precisam passar.

### Licença

Código sob a [licença MIT](LICENSE). A licença cobre o programa, não o currículo de ninguém: os textos e dados pessoais colocados em `content/` não podem ser reutilizados. As fontes em `templates/fonts/` têm licença própria (OFL), nos arquivos ao lado delas.

### O que faz

- Página estática com modo claro e escuro, troca de idioma e botões de compartilhar.
- PDF em dois formatos: visual e de uma coluna, para sistemas de recrutamento (ATS).
- Quem baixa escolhe o currículo completo, os últimos N anos ou os últimos N empregos.
- Editor no navegador (inglês ou português), com prévia, comparação com o publicado, publicação e histórico para restaurar.
- Servidor MCP, para um agente de IA ler, revisar, alterar e publicar o currículo.
- Barreira de privacidade: a geração falha se aparecer um termo da sua lista proibida ou um telefone fora do campo próprio.
- Formulário opcional "pedir versão atualizada", que chega a você pelo Telegram ou por um webhook seu.

---

<a id="es"></a>
## Español

### ¿Cansado de actualizar el currículum y reenviarlo a cada reclutador?

Con online-cv actualizas el currículum **en un solo lugar** y das al reclutador **un enlace**. Lo abre y descarga él mismo la versión actualizada.

**Lo que consigues:**

- **Una página con tu currículum**, para compartir por enlace.
- **Un PDF que cualquiera puede descargar**, con toda la carrera o solo los últimos años o empleos.
- **Una versión para sistemas de selección** (ATS), los programas que leen tu currículum antes que una persona.
- **Revisión con ayuda de la IA:** conecta un asistente de IA (habla con el programa por MCP) y pídele que revise el texto.
- **Tres idiomas:** español, inglés y portugués.

### Así se ve

La página que abre el reclutador:

<img src="docs/images/page-es.png" alt="Página del currículum" width="100%">

Elige qué descargar y recibe un PDF como este:

<p><img src="docs/images/download-es.png" alt="Opciones de descarga" width="49%"> <img src="docs/images/pdf-es.png" alt="Currículum en PDF" width="40%"></p>

Editas todo en una pantalla, con los tres idiomas uno al lado del otro:

<img src="docs/images/editor-en.png" alt="Editor del currículum" width="100%">

También hay modo oscuro:

<img src="docs/images/page-dark.png" alt="Página en modo oscuro" width="100%">

La persona de las imágenes es ficticia.

### Ponlo en línea

Un currículum solo sirve en línea. Ejecutarlo en tu equipo es para probarlo. Hay dos caminos para publicarlo:

| | Sitio estático | Servidor propio |
|---|---|---|
| Qué necesitas | Docker y cualquier alojamiento estático | Docker Compose y HTTPS delante |
| Página y PDF | sí | sí |
| Editor en el navegador y MCP por internet | **no** (edita en tu equipo y publica de nuevo) | sí |
| Formulario y avisos | **no** | sí, con un bot |

#### Camino A: sitio estático

Pon tus datos en `content/` y borra `fictitious: true` de `content/common.yaml`. Con contenido real, la generación exige tu lista de términos (al menos uno, uno por línea, en un archivo fuera del repositorio):

```bash
export CV_TERMS="$(cat ~/.config/online-cv/blocked-terms.txt)"
```

Después Docker genera las páginas y los PDF en `dist/`:

```bash
docker build -t online-cv .
docker run --rm --network none --cap-drop ALL --security-opt no-new-privileges \
  --user "$(id -u):$(id -g)" -e CV_TERMS -v "$PWD:/work" online-cv build
```

Sube el contenido de `dist/` a cualquier alojamiento estático. Con [Vercel](https://vercel.com) como ejemplo (requiere Node.js y una cuenta):

```bash
npx vercel deploy dist --prod --project my-resume --create-if-missing
```

Repite los mismos comandos después de cada cambio. `dist/` no está en git, así que conectar el repositorio al alojamiento no publica nada. Las cabeceras de seguridad de `deploy/nginx.conf` no se aplican allí: configúralas en el alojamiento si las quieres.

Vercel no puede ejecutar el editor, el MCP ni el generador tal como están: necesitan un proceso siempre en marcha, disco persistente y Chromium.

#### Camino B: servidor propio

El único requisito es Docker Compose. El sitio escucha en `127.0.0.1:8080` (cámbialo con `CV_PORT`) y tú pones delante tu proxy inverso con HTTPS, en tu dominio. El proxy debe conservar la cabecera `Host` original. HTTPS es obligatorio: sin él el editor no deja iniciar sesión.

```bash
cp deploy/example.env deploy/.env && chmod 600 deploy/.env   # rellénalo
cd deploy
mkdir -p data/content data/history queue public state secrets
cp ../content/*.yaml data/content/
nano secrets/terms                                           # tu lista de términos, ver abajo
nano data/content/common.yaml                                # tus datos, o después en el editor
sudo chown -R 65534:65534 data queue public state            # los contenedores se ejecutan con este usuario
docker compose up -d --build
```

**Antes de usar datos reales**, escribe tu lista en `secrets/terms`: al menos un término, uno por línea (palabras que nunca deben aparecer en tu currículum, como tu calle o un número de documento), y borra `fictitious: true` de `data/content/common.yaml`. Con contenido real y sin lista no se genera nada. Si cambias la lista después, ejecuta `docker compose restart editor generator`; tras el `chown`, editar esos archivos requiere `sudo`.

Abre `https://cv.example.com/edit/`, entra y publica una vez: el sitio está vacío hasta la primera publicación. Desde entonces vale el contenido del servidor.

**Ejemplo de infraestructura: Traefik y Cloudflare.** Traefik es un proxy inverso que corre en Docker y obtiene el certificado HTTPS por ti. Cloudflare es un servicio que gestiona el DNS de tu dominio y se sitúa entre los visitantes y tu servidor. Si es lo que usas, el archivo de override publica el sitio a través de ellos en lugar de un puerto local (lee sus comentarios):

```bash
docker compose -f docker-compose.yml -f docker-compose.traefik.yml up -d --build
```

**Dirección del visitante detrás de un proxy.** Los límites de intentos (inicio de sesión, clave MCP, formulario) cuentan por dirección. Por defecto no se confía en ninguna cabecera, porque cualquiera puede escribirla; por eso, detrás de un proxy todos los visitantes comparten un solo límite (3 solicitudes del formulario por hora en total). Si tu proxy **sobrescribe** una cabecera con la dirección única del visitante, indícala en `CV_CLIENT_IP_HEADER` (por ejemplo, `X-Real-IP`). El ejemplo de Cloudflare ya usa `CF-Connecting-IP` y solo deja entrar a Cloudflare.

### Bot de chat (opcional)

La solicitud del formulario y los avisos de publicación llegan a tu chat. Sin bot el programa funciona con normalidad y el botón del formulario no aparece. Elige una de las dos opciones en `deploy/.env` y descomenta `COMPOSE_PROFILES=bot`. Después ejecuta `docker compose up -d` y publica de nuevo, para que el sitio se genere con el formulario.

**Telegram**

1. En Telegram, abre [@BotFather](https://t.me/BotFather), envía `/newbot` y responde a las preguntas. Copia el token en `TELEGRAM_BOT_TOKEN`.
2. Envía cualquier mensaje a tu nuevo bot.
3. Abre la dirección de abajo y copia `message.chat.id` en `TELEGRAM_CHAT_ID`. El token es una contraseña: no compartas esa dirección.

```text
https://api.telegram.org/bot<TOKEN>/getUpdates
```

**Tu propio webhook**, con `CHAT_BOT_URL` (HTTPS) y `CHAT_BOT_TOKEN`:

```text
POST $CHAT_BOT_URL
x-bot-token: $CHAT_BOT_TOKEN
Content-Type: application/json

{"message": "..."}

→ 200 {"sent": 1}
```

Si rellenas los dos, se usa Telegram.

### Pruébalo en tu equipo

Con Go (en la versión de `go.mod`), el editor local corre en `http://127.0.0.1:8766/`. Guardar escribe en `content/`; no se publica ni se confirma nada:

```bash
go run ./cmd/cv edit
```

| Comando | Qué hace |
|---|---|
| `cv build [--no-pdf]` | genera el sitio en `dist/` |
| `cv validate [--no-pdf]` | comprueba `dist/` |
| `cv privacy` | busca términos prohibidos en la carpeta actual |
| `cv edit` | editor local |
| `cv mcp [carpeta]` | servidor MCP por stdio |
| `cv serve / generator / notifier` | los tres procesos del servidor |

Los PDF requieren Chromium y `pdftotext`, incluidos en la imagen Docker.

### Agentes de IA (MCP)

En tu equipo, con Claude Code, desde la raíz del repositorio:

```bash
go build -o cv ./cmd/cv
claude mcp add resume -- "$PWD/cv" mcp "$PWD/content"
```

En tu servidor:

```bash
claude mcp add --transport http resume https://cv.example.com/mcp --header "Authorization: Bearer $CV_MCP_KEY"
```

Herramientas: `read_resume`, `view_text` (como lo lee un reclutador), `save_fields`, `save_block`, `move_block`, `remove_block`. En el servidor hay además `view_changes`, `publish`, `publish_status`, `view_pdf_text`, `history`, `restore`.

### Tu contenido

El contenido está en `content/`: los hechos en `common.yaml` y los textos en un archivo por idioma (`en.yaml`, `pt.yaml`, `es.yaml`). El inglés es obligatorio. Lo que viene aquí es un ejemplo ficticio: cámbialo por el tuyo y borra `fictitious: true`. Los textos de la interfaz están en `templates/labels/`. Un campo desconocido, uno obligatorio vacío o una traducción con un número de líneas distinto al inglés hace fallar la generación.

Las páginas piden a los buscadores que **no** las indexen. Para que te encuentren, quita la meta `robots` de `templates/index.html` y la línea `X-Robots-Tag` de `deploy/nginx.conf`.

### Variables del servidor (`deploy/.env`)

| Variable | Qué hace |
|---|---|
| `CV_HOST` | dominio del sitio |
| `CV_USER` | usuario del editor |
| `CV_PASSWORD` | contraseña del editor, 24 caracteres o más |
| `CV_MCP_KEY` | clave del MCP, 24 caracteres o más, distinta de la contraseña |
| `CV_PORT` | puerto en `127.0.0.1` (8080 por defecto) |
| `CV_CLIENT_IP_HEADER` | cabecera con la dirección del visitante, escrita por tu proxy (vacía por defecto) |
| `TELEGRAM_BOT_TOKEN`, `TELEGRAM_CHAT_ID` | avisos por Telegram |
| `CHAT_BOT_URL`, `CHAT_BOT_TOKEN` | avisos por webhook |

### Estructura de archivos

```text
cmd/cv/       línea de comandos
internal/     contenido, sitio, editor, privacidad, avisos
templates/    HTML, CSS, fuentes, textos de la interfaz
content/      el currículum (ejemplo)
deploy/       compose, nginx, variables
```

### Seguridad

- Nunca confirmes `deploy/.env` ni tu lista de términos.
- `cv build` y `cv validate` leen la lista de `CV_TERMS` (el contenido), `CV_TERMS_FILE` (una ruta fuera del repositorio) o `~/.config/online-cv/blocked-terms.txt`, un término por línea. Sin lista, solo pasa contenido con `fictitious: true`. En el contenedor y en CI, pásala en `CV_TERMS`.
- El editor tiene inicio de sesión, límite de intentos y Content-Security-Policy; el MCP exige la clave.
- Los tokens del bot solo se entregan al servicio de avisos, la única parte del servidor que sale a internet por sí misma.

Activa el hook de commit una vez por clon:

```bash
git config core.hooksPath .githooks
```

### Contribuir

Abre una issue o un pull request. `gofmt`, `go vet` y `go test ./...` deben pasar.

### Licencia

Código bajo la [licencia MIT](LICENSE). La licencia cubre el programa, no el currículum de nadie: los textos y datos personales puestos en `content/` no se pueden reutilizar. Las fuentes de `templates/fonts/` tienen licencia propia (OFL), en los archivos junto a ellas.

### Qué hace

- Página estática con modo claro y oscuro, cambio de idioma y botones para compartir.
- PDF en dos formatos: visual y de una columna, para sistemas de selección (ATS).
- Quien descarga elige el currículum completo, los últimos N años o los últimos N empleos.
- Editor en el navegador (inglés o portugués), con vista previa, comparación con lo publicado, publicación e historial para restaurar.
- Servidor MCP, para que un agente de IA lea, revise, cambie y publique el currículum.
- Barrera de privacidad: la generación falla si aparece un término de tu lista o un teléfono fuera de su campo.
- Formulario opcional para pedir una versión actualizada, que te llega por Telegram o por un webhook tuyo.
