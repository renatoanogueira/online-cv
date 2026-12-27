# curriculo-online

Currículo online a partir de uma única fonte de dados. Os mesmos arquivos YAML geram a página, os PDFs e o texto que sistemas e agentes de IA leem, em português, inglês e espanhol.

## O que faz

- Página estática com modo claro e escuro, troca de idioma e botões de compartilhar.
- PDF em dois formatos: visual e de uma coluna, para sistemas de recrutamento (ATS).
- Quem baixa escolhe o currículo completo, os últimos N anos ou os últimos N empregos.
- Editor no navegador, com prévia, comparação com o publicado, publicação e histórico para restaurar.
- Servidor MCP, para um agente de IA ler, revisar, alterar e publicar o currículo.
- Barreira de privacidade: a geração falha se aparecer um termo da sua lista proibida ou um telefone fora do campo próprio.
- Formulário opcional "pedir versão atualizada", que envia nome e e-mail do visitante para um chat.

## Como rodar

Na máquina (Go na versão do `go.mod`):

```sh
go test ./...
go run ./cmd/cv gerar --sem-pdf     # produz dist/ só com a página
go run ./cmd/cv validar --sem-pdf   # confere dist/
```

Os PDFs precisam do Chromium e do `pdftotext`, que estão na imagem: sem `--sem-pdf`, rode no contêiner.

No contêiner, com versões fixadas (o `gerar` completo, com os PDFs, precisa da lista de termos; ver Privacidade):

```sh
docker build -t curriculo-online .
docker run --rm --network none --cap-drop ALL --security-opt no-new-privileges --user "$(id -u):$(id -g)" -e CV_TERMOS -v "$PWD:/trabalho" curriculo-online gerar
```

A página é montada de `templates/`; para ver: gere o `dist/`, depois `open dist/index.html`.

O conteúdo fica em `conteudo/`: os fatos em `comum.yaml` e os textos em um arquivo por idioma (`pt.yaml`, `en.yaml`, `es.yaml`); o que vem no repositório é um exemplo fictício, para você trocar pelo seu (`ficticio: true` dispensa a lista de termos: apague essa linha ao pôr dados reais). Os textos da interface (botões, títulos, meses) são do programa, em `templates/rotulos/`. Campo desconhecido, campo obrigatório vazio, bloco sem texto ou tradução com menos linhas que o português derruba a geração.

## Servidor

`deploy/docker-compose.yml` sobe quatro peças: o site (nginx), o editor com o MCP, o gerador (sem rede) e o aviso, que é a única com saída para a internet. O arquivo pressupõe um Traefik já instalado e a Cloudflare na frente; sem eles, ajuste os rótulos.

1. Copie `deploy/exemplo.env` para `deploy/.env` (modo 600) e preencha. Senha e chave do MCP são diferentes, com 24 caracteres ou mais.
2. Em `deploy/`, crie as pastas `dados/conteudo` (com uma cópia de `conteudo/`), `dados/historico`, `fila`, `publico`, `estado` e `segredos`, com a lista de termos em `segredos/termos`. As que o programa grava precisam ser do usuário 65534.
3. Rode `docker compose -f deploy/docker-compose.yml up -d --build`.

O editor fica em `/editar/` (com login) e o MCP em `/mcp` (com a chave). Depois da primeira subida, **o conteúdo que vale é o do servidor**; o `conteudo/` do repositório é o ponto de partida.

Para ligar um agente ao MCP do servidor:

```sh
claude mcp add --transport http curriculo https://SEU_DOMINIO/mcp --header "Authorization: Bearer SUA_CHAVE"
```

## Editar o currículo

```sh
go run ./cmd/cv editar     # tela em http://127.0.0.1:8766/ (só neste computador; Ctrl+C encerra)
```

Salvar grava em `conteudo/`; nada é publicado nem commitado. "Ver prévia" mostra a página sem os PDFs; para gerar os PDFs, use o contêiner (acima).

Para pedir mudanças pelo Claude Code (MCP), a partir da raiz do repositório:

```sh
go build -o cv ./cmd/cv
claude mcp add curriculo -- "$PWD/cv" mcp "$PWD/conteudo"
```

Se a pasta do repositório mudar de lugar, repita os dois comandos (antes, `claude mcp remove curriculo`).

## Privacidade

`cv gerar` e `cv validar` barram telefone fora de `telefone.numero` e termos de uma lista que **fica fora do repositório**, um por linha (comentário com `#`, só em linha própria):

1. variável `CV_TERMOS` com o conteúdo (no CI, o segredo `CV_TERMOS`: `gh secret set CV_TERMOS < arquivo`);
2. variável `CV_TERMOS_ARQUIVO` com o caminho;
3. `~/.config/curriculo-online/termos-proibidos.txt`.

Sem lista, só passa conteúdo com `ficticio: true`. O contêiner não enxerga o arquivo de `~/.config`; passe o conteúdo dele:

```sh
CV_TERMOS="$(cat ~/.config/curriculo-online/termos-proibidos.txt)" docker run --rm --network none --cap-drop ALL --security-opt no-new-privileges --user "$(id -u):$(id -g)" -e CV_TERMOS -v "$PWD:/trabalho" curriculo-online gerar
```

`cv privacidade` procura os termos em todos os arquivos da pasta atual.

Ligue o hook de commit uma vez por clone:

```sh
git config core.hooksPath .githooks
```

## Licença

Código sob a [licença MIT](LICENSE). A licença cobre o programa, não o currículo: os textos e dados pessoais em `conteudo/` não podem ser reutilizados. As fontes em `templates/fontes/` têm licença própria (OFL), nos arquivos ao lado delas.
