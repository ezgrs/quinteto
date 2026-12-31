# Quinteto

Cinco pistas, cinco palavras. No desafio diário e no treino livre, a primeira pista pendente já vem selecionada. Monte o sinônimo ou antônimo no teclado compartilhado ou escolha outra pista. Cada tecla mostra quantas letras ainda estão disponíveis. A primeira dica preenche a inicial, e as seguintes preenchem outras posições em ordem estável para cada pista. Cada letra revelada fica fixa e desconta uma ocorrência do teclado. Apagar ou limpar devolve apenas as letras digitadas. Cada palavra começa valendo 100 pontos e perde 20 por dica parcial, até o mínimo de 10 no acerto. Revelar a resposta completa encerra a pista com zero. A partida pode ser retomada no mesmo navegador.

## Rodar localmente

Requer Go 1.26 e Node 22.12 ou mais recente na série 22.

```sh
npm --prefix web ci
npm --prefix web run build
go -C server run ./cmd/quinteto
```

Acesse [a aplicação local](http://127.0.0.1:8080). Para desenvolver com recarga automática, mantenha o Go rodando e execute `npm --prefix web run dev`. O Vite usa a mesma API por proxy. Defina `QUINTETO_API_ORIGIN` se a API estiver em outro endereço.

O catálogo inicial cobre 30 de dezembro de 2026 a 28 de janeiro de 2027 e tem 12 temas de treino. Cada dia abre à meia-noite de São Paulo. Os links por data permitem retornar a um desafio publicado. O treino segue disponível mesmo quando o calendário diário terminar.

## Arquitetura

- **Domínio Go.** `gameplay` contém Desafio diário, Rodada de treino, Pista, Palpite e Dica. Seus casos de uso dependem de um catálogo de leitura e de um relógio.
- **Publicação.** `editorial` valida o catálogo e compila as entradas para o domínio. Os adaptadores leem o arquivo e publicam apenas as projeções HTTP do tabuleiro. O [contrato OpenAPI](server/openapi.yml) descreve cada chamada.
- **Interface.** React controla a rodada, a entrada de palpites e a retomada. Go confere a grafia e calcula os pontos de cada acerto. O resultado diário compartilhável contém data, pontuação e link. O serviço não precisa de sessão ou banco de dados.

## Catálogo editorial

O [catálogo](content/catalog.json) usa `relation` (`synonym` ou `antonym`), `term` (palavra de referência), `context` (frase que contém a referência), `answer` e `explanation` (frase com a resposta). A frase de uso deve conter a resposta uma única vez. Ao carregar o catálogo, o servidor substitui essa ocorrência por uma lacuna e valida que a frase pública não revele respostas do grupo. Cada desafio ou grupo de treino precisa dos dois tipos. Os temas organizam o conteúdo editorial. Registre alternativas em `alternates` apenas quando tiverem a mesma inicial e usarem as mesmas letras nas mesmas quantidades. Preserve o ID quando as respostas aceitas e a dica continuarem iguais. Gere outro ID quando alguma dessas regras mudar, pois o navegador guarda o progresso por pista.

1. Escolha um tema e liste palavras candidatas. Use o OpenWordNet-PT para investigar grupos de sentido e o Wikcionário para conferir acepções e grafia. Para busca em lote, baixe o RDF ou JSONL em vez de consultar durante o jogo. [OpenWordNet-PT e licença CC BY 4.0](https://github.com/own-pt/openWordnet-PT#how-to-use-it) · [Kaikki](https://kaikki.org/ptwiktionary/)
2. Peça à IA enunciados originais curtos, possíveis respostas concorrentes e frases de uso. Entregue como entrada o tema e as palavras selecionadas. Ao reaproveitar dados das fontes, registre a versão, a licença, o crédito e a URL no campo `sources`.
3. Faça a revisão humana pelo enunciado e pelo número de letras. Reescreva pistas vagas e inclua somente variantes verificadas. O lote inicial fornece conteúdo para essa rodada de revisão e para o beta.
4. Valide e publique o catálogo junto com uma nova imagem do servidor. Projete pelo menos sete dias à frente durante a operação. Mantenha o catálogo e as imagens com respostas futuras em um repositório e registro privados.

```sh
go -C server run ./cmd/editorial -release
go -C server test ./...
go -C server vet ./...
npm --prefix web run build
npm --prefix web exec -- playwright install chromium
npm --prefix web run test:e2e
```

Defina `QUINTETO_E2E_CHANNEL` para selecionar outro canal de navegador no Playwright.

## Publicação

Gere as imagens separadamente a partir da raiz do projeto. O catálogo é incluído na imagem do server.

```sh
docker build -f server/Dockerfile -t quinteto-server .
docker build -t quinteto-web ./web
```

Na mesma máquina, crie a rede Docker uma vez. Os contêineres são iniciados em comandos separados e apenas o web publica a porta `8080`.

```sh
docker network create quinteto
docker run -d --rm --name quinteto-server --network quinteto quinteto-server
docker run -d --rm --name quinteto-web --network quinteto -p 8080:8080 quinteto-web
```

O Caddy entrega o React e encaminha `/api/*` e `/healthz` a `http://quinteto-server:8080` por padrão. Se os serviços estiverem em máquinas diferentes, defina `QUINTETO_API_ORIGIN` no contêiner web com a origem HTTP ou HTTPS da API acessível pelo Caddy, por exemplo `-e QUINTETO_API_ORIGIN=https://api.exemplo.com`. Publique o web no endereço já usado pelos jogadores para que partidas salvas no navegador continuem disponíveis.

Use HTTPS no ingress do ambiente público. A rota `/healthz` informa a cobertura diária restante. Os logs JSON incluem rota, status e duração das chamadas da API. O evento `catalog.low_coverage` indica menos de sete dias consecutivos de calendário. Antes do lançamento, valide o nome público e observe uma sessão de beta em dispositivos móveis.
