# online-cv

<div align="right">
  <a href="#en">🇺🇸 English</a> &nbsp;|&nbsp;
  <a href="#pt">🇧🇷 Português</a> &nbsp;|&nbsp;
  <a href="#es">🇪🇸 Español</a>
</div>

---

<a id="en"></a>
## English

An online résumé built from a single source of data. The same YAML files produce the web page, the PDFs and the text that systems and AI agents read, in Portuguese, English and Spanish. Command names, file names and code comments are in Portuguese.

### Features

- Static page with light and dark mode, language switch and share buttons.
- PDF in two formats: a visual one and a single-column one for applicant tracking systems (ATS).
- Visitors download the full résumé, the last N years or the last N jobs.
- Browser editor with preview, diff against what is published, publishing and restorable history.
- MCP server so an AI agent can read, review, change and publish the résumé.
- Privacy gate: the build fails if a term from your blocklist, or a phone number outside its own field, shows up.
- Optional "ask for an updated version" form that sends the visitor's name and email to a chat.

### Prerequisites

- Go, at the version in `go.mod`.
- Docker, for the PDFs (the image carries Chromium and `pdftotext`).
- For a server: Docker Compose, Traefik and Cloudflare in front.

### Installation / Setup

Clone and build the page without PDFs; the output goes to `dist/`:

```bash
go test ./...
go run ./cmd/cv gerar --sem-pdf
go run ./cmd/cv validar --sem-pdf
```

Full build with PDFs, inside the container:

```bash
docker build -t curriculo-online .
docker run --rm --network none --cap-drop ALL --security-opt no-new-privileges --user "$(id -u):$(id -g)" -e CV_TERMOS -v "$PWD:/trabalho" curriculo-online gerar
```

### Usage

Edit in the browser at `http://127.0.0.1:8766/` (local machine only). Saving writes to `conteudo/`; nothing is published or committed:

```bash
go run ./cmd/cv editar
```

| Command | What it does |
|---|---|
| `cv gerar [--sem-pdf]` | builds the site into `dist/` |
| `cv validar [--sem-pdf]` | checks `dist/` |
| `cv privacidade` | searches the current folder for blocked terms |
| `cv editar` | local editor |
| `cv mcp [folder]` | MCP server over stdio |
| `cv servir / gerador / aviso` | the three server processes |

To edit through Claude Code, from the repository root:

```bash
go build -o cv ./cmd/cv
claude mcp add curriculo -- "$PWD/cv" mcp "$PWD/conteudo"
```

Tools include `ler_curriculo` (read), `ver_texto` (read as a recruiter would), `gravar_campos` and `gravar_bloco` (write). On the server there are also `ver_mudancas`, `publicar`, `estado_publicacao`, `historico` and `restaurar`.

### Configuration

Content lives in `conteudo/`: facts in `comum.yaml`, texts in one file per language (`pt.yaml`, `en.yaml`, `es.yaml`). What ships here is a fictitious example: replace it with yours and remove `ficticio: true`. Interface texts are in `templates/rotulos/`. An unknown field, a missing required field or a translation with fewer lines than the Portuguese one fails the build.

Server variables, in `deploy/.env`:

| Variable | What it does |
|---|---|
| `CV_HOST` | domain of the site |
| `CV_USUARIO` | editor user |
| `CV_SENHA` | editor password, 24 characters or more |
| `CV_CHAVE_MCP` | MCP key, 24 characters or more, different from the password |
| `CHAT_BOT_URL` | HTTPS endpoint of your chat bot |
| `CHAT_BOT_TOKEN` | sent in the `x-bot-token` header |
| `CHAT_LABEL` | label sent with each message |

The form and publication notices go as a `POST` with `{"label": "...", "message": "..."}`; the bot must answer `{"sent": 1}`. Without a bot, remove the `aviso` service from the compose file: the form button stays on the page but reports that it could not send.

### Deploy

`deploy/docker-compose.yml` starts four services: the site (nginx), the editor with MCP, the generator (no network) and the notifier, the only one with internet access. It expects Traefik and Cloudflare; adjust the labels otherwise. Fill `deploy/.env`, and put your blocklist in `segredos/termos` before using real data:

```bash
cp deploy/exemplo.env deploy/.env && chmod 600 deploy/.env
cd deploy
mkdir -p dados/conteudo dados/historico fila publico estado segredos
cp ../conteudo/*.yaml dados/conteudo/
touch segredos/termos
sudo chown -R 65534:65534 dados fila publico estado
docker compose up -d --build
```

Open `https://cv.example.com/editar/`, sign in and publish once: the site is empty until the first publication. From then on, the content on the server is the one that counts. To connect an agent:

```bash
claude mcp add --transport http curriculo https://cv.example.com/mcp --header "Authorization: Bearer $CV_CHAVE_MCP"
```

### File Structure

```text
cmd/cv/       command line
internal/     content, site, editor, privacy, notifier
templates/    HTML, CSS, fonts, interface texts
conteudo/     the résumé (example)
deploy/       compose, nginx, variables
```

### Security

- Never commit `deploy/.env` or your blocklist.
- `cv gerar` and `cv validar` read the blocklist from `CV_TERMOS`, `CV_TERMOS_ARQUIVO` or `~/.config/curriculo-online/termos-proibidos.txt`, one term per line. Without a list, only content marked `ficticio: true` passes. For the container and CI, pass it in `CV_TERMOS`.
- The editor has a login, a rate limit and a Content-Security-Policy; the MCP requires the key.

Enable the commit hook once per clone:

```bash
git config core.hooksPath .githooks
```

### Contributing

Open an issue or a pull request. `gofmt`, `go vet` and `go test ./...` must pass.

### License

Code under the [MIT license](LICENSE). The license covers the program, not anyone's résumé: texts and personal data placed in `conteudo/` are not reusable. The fonts in `templates/fontes/` have their own license (OFL), in the files next to them.

---

<a id="pt"></a>
## Português

Currículo online a partir de uma única fonte de dados. Os mesmos arquivos YAML geram a página, os PDFs e o texto que sistemas e agentes de IA leem, em português, inglês e espanhol.

### O que faz

- Página estática com modo claro e escuro, troca de idioma e botões de compartilhar.
- PDF em dois formatos: visual e de uma coluna, para sistemas de recrutamento (ATS).
- Quem baixa escolhe o currículo completo, os últimos N anos ou os últimos N empregos.
- Editor no navegador, com prévia, comparação com o publicado, publicação e histórico para restaurar.
- Servidor MCP, para um agente de IA ler, revisar, alterar e publicar o currículo.
- Barreira de privacidade: a geração falha se aparecer um termo da sua lista proibida ou um telefone fora do campo próprio.
- Formulário opcional "pedir versão atualizada", que envia nome e e-mail do visitante para um chat.

### Pré-requisitos

- Go, na versão do `go.mod`.
- Docker, para os PDFs (a imagem traz o Chromium e o `pdftotext`).
- Para um servidor: Docker Compose, Traefik e a Cloudflare na frente.

### Instalação / Configuração inicial

Clone e gere a página sem os PDFs; a saída vai para `dist/`:

```bash
go test ./...
go run ./cmd/cv gerar --sem-pdf
go run ./cmd/cv validar --sem-pdf
```

Geração completa, com os PDFs, no contêiner:

```bash
docker build -t curriculo-online .
docker run --rm --network none --cap-drop ALL --security-opt no-new-privileges --user "$(id -u):$(id -g)" -e CV_TERMOS -v "$PWD:/trabalho" curriculo-online gerar
```

### Uso

Edite no navegador em `http://127.0.0.1:8766/` (só neste computador). Salvar grava em `conteudo/`; nada é publicado nem commitado:

```bash
go run ./cmd/cv editar
```

| Comando | O que faz |
|---|---|
| `cv gerar [--sem-pdf]` | gera o site em `dist/` |
| `cv validar [--sem-pdf]` | confere `dist/` |
| `cv privacidade` | procura termos proibidos na pasta atual |
| `cv editar` | editor local |
| `cv mcp [pasta]` | servidor MCP por stdio |
| `cv servir / gerador / aviso` | os três processos do servidor |

Para editar pelo Claude Code, a partir da raiz do repositório:

```bash
go build -o cv ./cmd/cv
claude mcp add curriculo -- "$PWD/cv" mcp "$PWD/conteudo"
```

Entre as ferramentas estão `ler_curriculo`, `ver_texto` (como o recrutador lê), `gravar_campos` e `gravar_bloco`. No servidor há também `ver_mudancas`, `publicar`, `estado_publicacao`, `historico` e `restaurar`.

### Configuração

O conteúdo fica em `conteudo/`: os fatos em `comum.yaml` e os textos em um arquivo por idioma (`pt.yaml`, `en.yaml`, `es.yaml`). O que vem aqui é um exemplo fictício: troque pelo seu e apague `ficticio: true`. Os textos da interface ficam em `templates/rotulos/`. Campo desconhecido, campo obrigatório vazio ou tradução com menos linhas que o português derruba a geração.

Variáveis do servidor, em `deploy/.env`:

| Variável | O que faz |
|---|---|
| `CV_HOST` | domínio do site |
| `CV_USUARIO` | usuário do editor |
| `CV_SENHA` | senha do editor, 24 caracteres ou mais |
| `CV_CHAVE_MCP` | chave do MCP, 24 caracteres ou mais, diferente da senha |
| `CHAT_BOT_URL` | endereço HTTPS do seu bot de chat |
| `CHAT_BOT_TOKEN` | vai no cabeçalho `x-bot-token` |
| `CHAT_LABEL` | rótulo enviado em cada mensagem |

Os pedidos do formulário e os avisos de publicação saem como `POST` com `{"label": "...", "message": "..."}`; o bot precisa responder `{"sent": 1}`. Sem bot, tire o serviço `aviso` do compose: o botão continua na página, mas avisa que não conseguiu enviar.

### Deploy

`deploy/docker-compose.yml` sobe quatro peças: o site (nginx), o editor com o MCP, o gerador (sem rede) e o aviso, a única com saída para a internet. Ele pressupõe Traefik e Cloudflare; sem eles, ajuste os rótulos. Preencha o `deploy/.env` e ponha a sua lista de termos em `segredos/termos` antes de usar dados reais:

```bash
cp deploy/exemplo.env deploy/.env && chmod 600 deploy/.env
cd deploy
mkdir -p dados/conteudo dados/historico fila publico estado segredos
cp ../conteudo/*.yaml dados/conteudo/
touch segredos/termos
sudo chown -R 65534:65534 dados fila publico estado
docker compose up -d --build
```

Abra `https://cv.example.com/editar/`, entre e publique uma vez: o site fica vazio até a primeira publicação. Daí em diante, vale o conteúdo do servidor. Para ligar um agente:

```bash
claude mcp add --transport http curriculo https://cv.example.com/mcp --header "Authorization: Bearer $CV_CHAVE_MCP"
```

### Estrutura de arquivos

```text
cmd/cv/       linha de comando
internal/     conteúdo, site, editor, privacidade, aviso
templates/    HTML, CSS, fontes, textos da interface
conteudo/     o currículo (exemplo)
deploy/       compose, nginx, variáveis
```

### Segurança

- Nunca faça commit do `deploy/.env` nem da lista de termos.
- `cv gerar` e `cv validar` leem a lista de `CV_TERMOS`, `CV_TERMOS_ARQUIVO` ou `~/.config/curriculo-online/termos-proibidos.txt`, um termo por linha. Sem lista, só passa conteúdo com `ficticio: true`. No contêiner e no CI, passe em `CV_TERMOS`.
- O editor tem login, limite de tentativas e Content-Security-Policy; o MCP exige a chave.

Ligue o hook de commit uma vez por clone:

```bash
git config core.hooksPath .githooks
```

### Contribuição

Abra uma issue ou um pull request. `gofmt`, `go vet` e `go test ./...` precisam passar.

### Licença

Código sob a [licença MIT](LICENSE). A licença cobre o programa, não o currículo de ninguém: os textos e dados pessoais colocados em `conteudo/` não podem ser reutilizados. As fontes em `templates/fontes/` têm licença própria (OFL), nos arquivos ao lado delas.

---

<a id="es"></a>
## Español

Currículum en línea a partir de una única fuente de datos. Los mismos archivos YAML generan la página, los PDF y el texto que leen sistemas y agentes de IA, en portugués, inglés y español. Los nombres de comandos, archivos y comentarios del código están en portugués.

### Qué hace

- Página estática con modo claro y oscuro, cambio de idioma y botones para compartir.
- PDF en dos formatos: visual y de una columna, para sistemas de selección (ATS).
- Quien descarga elige el currículum completo, los últimos N años o los últimos N empleos.
- Editor en el navegador, con vista previa, comparación con lo publicado, publicación e historial para restaurar.
- Servidor MCP, para que un agente de IA lea, revise, cambie y publique el currículum.
- Barrera de privacidad: la generación falla si aparece un término de tu lista o un teléfono fuera de su campo.
- Formulario opcional para pedir una versión actualizada, que envía nombre y correo del visitante a un chat.

### Requisitos

- Go, en la versión de `go.mod`.
- Docker, para los PDF (la imagen incluye Chromium y `pdftotext`).
- Para un servidor: Docker Compose, Traefik y Cloudflare delante.

### Instalación

Clona y genera la página sin PDF; la salida va a `dist/`:

```bash
go test ./...
go run ./cmd/cv gerar --sem-pdf
go run ./cmd/cv validar --sem-pdf
```

Generación completa, con PDF, en el contenedor:

```bash
docker build -t curriculo-online .
docker run --rm --network none --cap-drop ALL --security-opt no-new-privileges --user "$(id -u):$(id -g)" -e CV_TERMOS -v "$PWD:/trabalho" curriculo-online gerar
```

### Uso

Edita en el navegador en `http://127.0.0.1:8766/` (solo en este equipo). Guardar escribe en `conteudo/`; no se publica ni se confirma nada:

```bash
go run ./cmd/cv editar
```

| Comando | Qué hace |
|---|---|
| `cv gerar [--sem-pdf]` | genera el sitio en `dist/` |
| `cv validar [--sem-pdf]` | comprueba `dist/` |
| `cv privacidade` | busca términos prohibidos en la carpeta actual |
| `cv editar` | editor local |
| `cv mcp [carpeta]` | servidor MCP por stdio |
| `cv servir / gerador / aviso` | los tres procesos del servidor |

Para editar con Claude Code, desde la raíz del repositorio:

```bash
go build -o cv ./cmd/cv
claude mcp add curriculo -- "$PWD/cv" mcp "$PWD/conteudo"
```

Entre las herramientas están `ler_curriculo`, `ver_texto` (como lo lee un reclutador), `gravar_campos` y `gravar_bloco`. En el servidor hay además `ver_mudancas`, `publicar`, `estado_publicacao`, `historico` y `restaurar`.

### Configuración

El contenido está en `conteudo/`: los hechos en `comum.yaml` y los textos en un archivo por idioma (`pt.yaml`, `en.yaml`, `es.yaml`). Lo que viene aquí es un ejemplo ficticio: cámbialo por el tuyo y borra `ficticio: true`. Los textos de la interfaz están en `templates/rotulos/`. Un campo desconocido, uno obligatorio vacío o una traducción con menos líneas que la portuguesa hace fallar la generación.

Variables del servidor, en `deploy/.env`:

| Variable | Qué hace |
|---|---|
| `CV_HOST` | dominio del sitio |
| `CV_USUARIO` | usuario del editor |
| `CV_SENHA` | contraseña del editor, 24 caracteres o más |
| `CV_CHAVE_MCP` | clave del MCP, 24 caracteres o más, distinta de la contraseña |
| `CHAT_BOT_URL` | dirección HTTPS de tu bot de chat |
| `CHAT_BOT_TOKEN` | va en la cabecera `x-bot-token` |
| `CHAT_LABEL` | etiqueta enviada en cada mensaje |

Las solicitudes del formulario y los avisos de publicación salen como `POST` con `{"label": "...", "message": "..."}`; el bot debe responder `{"sent": 1}`. Sin bot, quita el servicio `aviso` del compose: el botón sigue en la página, pero avisa de que no pudo enviar.

### Despliegue

`deploy/docker-compose.yml` levanta cuatro piezas: el sitio (nginx), el editor con el MCP, el generador (sin red) y el avisador, la única con salida a internet. Presupone Traefik y Cloudflare; si no, ajusta las etiquetas. Rellena `deploy/.env` y pon tu lista de términos en `segredos/termos` antes de usar datos reales:

```bash
cp deploy/exemplo.env deploy/.env && chmod 600 deploy/.env
cd deploy
mkdir -p dados/conteudo dados/historico fila publico estado segredos
cp ../conteudo/*.yaml dados/conteudo/
touch segredos/termos
sudo chown -R 65534:65534 dados fila publico estado
docker compose up -d --build
```

Abre `https://cv.example.com/editar/`, entra y publica una vez: el sitio está vacío hasta la primera publicación. Desde entonces vale el contenido del servidor. Para conectar un agente:

```bash
claude mcp add --transport http curriculo https://cv.example.com/mcp --header "Authorization: Bearer $CV_CHAVE_MCP"
```

### Estructura de archivos

```text
cmd/cv/       línea de comandos
internal/     contenido, sitio, editor, privacidad, avisos
templates/    HTML, CSS, fuentes, textos de la interfaz
conteudo/     el currículum (ejemplo)
deploy/       compose, nginx, variables
```

### Seguridad

- Nunca confirmes `deploy/.env` ni tu lista de términos.
- `cv gerar` y `cv validar` leen la lista de `CV_TERMOS`, `CV_TERMOS_ARQUIVO` o `~/.config/curriculo-online/termos-proibidos.txt`, un término por línea. Sin lista, solo pasa contenido con `ficticio: true`. En el contenedor y en CI, pásala en `CV_TERMOS`.
- El editor tiene inicio de sesión, límite de intentos y Content-Security-Policy; el MCP exige la clave.

Activa el hook de commit una vez por clon:

```bash
git config core.hooksPath .githooks
```

### Contribuir

Abre una issue o un pull request. `gofmt`, `go vet` y `go test ./...` deben pasar.

### Licencia

Código bajo la [licencia MIT](LICENSE). La licencia cubre el programa, no el currículum de nadie: los textos y datos personales puestos en `conteudo/` no se pueden reutilizar. Las fuentes de `templates/fontes/` tienen licencia propia (OFL), en los archivos junto a ellas.
