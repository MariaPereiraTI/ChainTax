# Contexto da entrega da API v1 — #010, #011, #012, #013 e #018

> **Histórico (12/12/2026):** este documento descreve a API quando ela lia só a mainnet-beta. A demo agora roda só na devnet (`CHAINTAX_SOLANA_NETWORK=devnet`); o que vale hoje está em [`docs/api-v1.md`](../api-v1.md#networks-devnet-by-default-mainnet-on-purpose).

> **Última atualização:** 11/12/2026.
> **PR ativo:** [#5 — feat(api): deliver the v1 wallet events contract](https://github.com/MariaPereiraTI/ChainTax/pull/5) (`feature/018-publish-api` → `develop`).
> **Contrato de referência:** [`docs/api-v1.md`](../api-v1.md).
>
> Este documento registra o que foi feito, por que cada decisão foi tomada, como verificar e o que ainda falta. Ele existe para que qualquer pessoa do time consiga revisar ou continuar o trabalho sem reconstruir o histórico de commits.

---

## 1. Resumo

A API em Go passou a entregar o contrato v1 para leitura de histórico de carteira na Solana **mainnet-beta**, com classificação de eventos e sem usar ponto flutuante para dinheiro.

| Issue | Entrega | Estado |
|---|---|---|
| **#010** | Tipo decimal exato (`math/big`), formatação com casas fixas, JSON sempre string | ✅ no PR |
| **#011** | Leitura por RPC: assinaturas, transações versão 1, hash e armazenamento do corpo bruto, cobertura, paginação, mainnet only | ✅ no PR, com 2 itens abertos |
| **#012** | Eventos a partir do fluxo líquido do dono: `swap`, `payment`, `receipt`, `fee`, `unclassified`; taxa separada; conservação testada | ✅ no PR |
| **#013** | `GET /v1/wallets/{address}/events` e `GET /v1/health`, validação antes do RPC, erros do contrato, `no_price` | ✅ no PR |
| **#018** | Imagem multi-stage, guia de deploy, variáveis e healthcheck | ✅ no PR, deploy ainda não executado |

**Números do PR:** 23 commits e 44 arquivos. `npm run check` verde e CI verde no topo atual.

**O que ainda impede a entrega:** `getTokenAccountsByOwner` e fixtures reais da #011, escolha do host e publicação da #018, preços reais da #035 (Santozz-x) e a carteira da demo (#044).

---

## 2. Processo e branches

- GitFlow: `develop` é a base; `main` só recebe release.
- Uma branch por issue, no padrão `feature/<issue>-<resumo>`.
- A pilha abaixo é **empilhada**: cada branch contém a anterior. Só a ponta (`018`) está no PR.
- **Retrabalho entra como commit novo na mesma PR.** PR não é fechado, apagado nem recriado sem combinar antes.
- Aprendizado: renomear a branch de um PR aberto fecha o PR no GitHub. Foi o que aconteceu com o #3; o #5 é o PR ativo e contém a resposta ao review.

| Ordem | Branch | Contém | Topo local |
|---|---|---|---|
| 1 | `feature/010-exact-decimal` | decimal | `a21f530` |
| 2 | `feature/011-solana-rpc-reader` | 010 + leitura RPC | `62260bb` |
| 3 | `feature/012-net-flow-events` | 010–011 + eventos | `e6fde53` |
| 4 | `feature/013-wallet-events-endpoint` | 010–012 + HTTP + tipos do app | `a7a870c` |
| 5 | `feature/018-publish-api` | 010–013 + Docker/docs | `1295220` |

Os commits foram reorganizados na ordem das issues e o commit intermediário de “quarentena de dust” foi eliminado: o contrato não tem quarentena e o código que nascia e morria no mesmo PR não deveria aparecer no histórico.

---

## 3. O contrato que a API entrega

### 3.1 Rotas

| Rota | Método | Resposta |
|---|---|---|
| `/v1/health` | `GET` | `{"status":"ok"}` |
| `/healthz` | `GET` | Mesmo corpo, para o healthcheck do host |
| `/v1/wallets/{address}/events` | `GET` | Transações classificadas, página e `next_cursor` |
| Qualquer outra | — | `404 not_found`; método errado em rota existente → `405 method_not_allowed` |

Parâmetros da rota de eventos:

- `limit`: inteiro de **1 a 20**, padrão **20**. Fora da faixa → `400 invalid_limit`.
- `cursor`: opaco, `base64url` de `"<address>:<signature>"`. Inválido, malformado ou de outra carteira → `400 invalid_cursor`.

### 3.2 Forma da resposta

```json
{
  "address": "<address>",
  "network": "mainnet-beta",
  "transactions": [
    {
      "signature": "<signature>",
      "slot": 287500000,
      "block_time": "2026-11-03T14:22:05Z",
      "succeeded": true,
      "kind": "swap",
      "events": [
        {
          "id": "<signature>:0",
          "direction": "out",
          "asset": {"kind": "token", "mint": "<mint>", "symbol": "USDC", "decimals": 6},
          "amount": "100.000000",
          "in_totals": true,
          "price": {"proof_level": "no_price", "reason": "source_unavailable"}
        }
      ],
      "fee": {"paid_by_owner": true, "amount": "0.000005000", "price": {"proof_level": "no_price", "reason": "source_unavailable"}},
      "raw_hash": "<sha256>"
    }
  ],
  "page": {
    "from": "2026-11-03T14:22:05Z",
    "to": "2026-12-09T20:01:44Z",
    "history_complete": false,
    "unavailable_count": 0,
    "failed_decode_count": 0
  },
  "next_cursor": "<opaque-cursor>"
}
```

Regras que a API garante:

- Todo valor monetário ou de quantidade é **string** com casas fixas (`^-?[0-9]+(\.[0-9]+)?$`), nunca número JSON.
- `price` está sempre presente; sem preço é `no_price`, nunca erro.
- `page.from`/`page.to` vêm do `block_time` das transações realmente devolvidas.
- `history_complete` só é `true` quando não há transação mais antiga a ler **na fonte consultada**.
- `unavailable_count` e `failed_decode_count` dizem quantas transações da página existiam, mas não puderam ser lidas. Elas não são descartadas em silêncio.
- `next_cursor` só aparece quando a página foi truncada e há pelo menos uma transação.

### 3.3 Erros

Envelope único: `{"error":{"code":"...","message":"..."}}`.

| Código | HTTP | Quando |
|---|---|---|
| `invalid_address` | 400 | Endereço não é base58 de 32 bytes |
| `invalid_limit` | 400 | `limit` fora de 1–20 ou não inteiro |
| `invalid_cursor` | 400 | Cursor malformado ou de outra carteira |
| `rate_limited` | 429 | Limite por IP estourado; inclui `Retry-After` |
| `upstream_unavailable` | 502 | RPC falhou, estourou tempo ou devolveu erro |
| `internal` | 500 | Falha interna; detalhe nunca vai para o cliente |
| `not_found` | 404 | Rota desconhecida |
| `method_not_allowed` | 405 | Método errado; inclui `Allow` |

### 3.4 Preços

Desde a #035 cada evento e cada taxa levam o claim do serviço de preço (`api/internal/prices`): candle horário da CoinGecko para SOL, wSOL, USDC e USDT. Sem preço, o claim é `no_price` com um dos motivos do contrato.

Nenhum número é inventado e nenhum valor sem preço entra em total de USD.

---

## 4. Decisões que moldaram o código

| Decisão | Por quê | Consequência |
|---|---|---|
| Contrato A (`address`/`transactions`/`page`/`next_cursor`, kinds `swap`/`payment`/`receipt`/`fee`/`unclassified`) | Foi a opção escolhida pelo time para o app | Tipos de `src/api/types.ts` batem com a API |
| Só `mainnet-beta` | O contrato não tem devnet; dados de devnet não servem para imposto | `CHAINTAX_DEMO_DEVNET` e `SOLANA_DEVNET_RPC_URL` deixaram de existir no código |
| `Decimal` sobre `math/big`, sem divisão | Dinheiro não pode passar por `float64` | Operação ou é exata ou falha com `ErrPrecisionLoss` |
| `StringFixed(scale)` para renderizar | Cada ativo tem casas fixas; arredondar esconderia perda | `0.000005000` em vez de `0.000005` |
| SHA-256 + `Put` do corpo bruto **antes** de `json.Unmarshal` | A prova tem de ser dos bytes recebidos, não do que o código entendeu | `raw_hash` é o SHA-256 do campo `result` do `getTransaction` |
| Manter a ordem do RPC (mais recente primeiro) | O cursor é uma assinatura; reordenar transações do mesmo slot repetiria ou pularia linhas | `sortRecords` foi removido; teste cobre 3 transações no mesmo slot |
| Página parcial em vez de `502` quando o tempo estoura | O padrão é `limit=20` e o RPC público limita chamadas | Devolve prefixo contíguo com `history_complete: false` e `next_cursor` |
| Wrap/unwrap de SOL é `unclassified` | É o mesmo valor mudando de conta, não uma troca | Fica visível, com `in_totals: false` |
| Contadores de indisponível/falha na página | Descartar transação em silêncio mentiria sobre a cobertura | Campos aditivos no contrato e em `src/api/types.ts` |
| Último valor do header encaminhado vence | Proxy que anexa coloca o cliente real no fim; o primeiro valor é forjável | Teste com dois IPs forjados no mesmo cliente real |
| Raw store em disco, nomeado pelo hash | Prova reproduzível e economia de chamadas ao RPC | Cresce sem limite até a decisão de retenção (#8) |
| Limite de 30 req/min por IP, janela fixa de 1 min | Proteger a cota da CoinGecko e o RPC público | `429` + `Retry-After`; `0` desliga |
| Timeout de consulta 20 s, `WriteTimeout` 30 s | O host corta em 30 s; a consulta precisa terminar antes | Margem de 10 s para escrever a resposta |
| Um PR só, empilhado por issue | Revisão única, histórico legível | Cada branch compila e testa sozinha |

---

## 5. #010 — Decimal exato

**Pacote:** `api/internal/decimal`.

- `Decimal` imutável = `unscaled * 10^-scale`, com `scale` de 0 a `MaxScale = 36` e literal de até 128 bytes.
- Operações: `Add`, `Sub`, `Mul`, `Neg`, `Cmp`, `Equal`, `IsZero`, `Sign`. Não há divisão.
- Conversão: `FromUnits`, `ToUnits` (falha se precisar arredondar), `StringFixed`.
- Serialização: `MarshalJSON` e `MarshalText` sempre string; `Parse` rejeita expoente, espaço, `+` e ponto solto.
- Erros nomeados: `ErrInvalidDecimal`, `ErrScaleTooLarge`, `ErrLiteralTooLong`, `ErrPrecisionLoss`.

**Testes:** caminho feliz, zero, negativos, valores enormes, muitas casas, imutabilidade, JSON/texto, `ToUnits`, `StringFixed` e `FuzzParse`.

**Commits:** `ace5a08`, `35c562b`, `308e80a`.

---

## 6. #011 — Leitura da Solana

**Pacote:** `api/internal/solana`.

### 6.1 Endereço e assinatura

- `Address` é `[32]byte`, lido/escrito em base58, com limite de tamanho antes de decodificar.
- `ParseSignature` exige 64 bytes; usado no cursor, então um cursor forjado não chega ao RPC.

### 6.2 Cliente JSON-RPC

- `POST` JSON-RPC, corpo limitado a **8 MiB**.
- Timeout por requisição de **15 s**, até **4 tentativas**, espera exponencial de **200 ms a 5 s**, respeitando `Retry-After` em `429`.
- A URL do RPC nunca aparece em erro ou log; o erro é embrulhado sem o endereço.
- Qualquer status inesperado ou corpo grande demais vira erro tipado, nunca resposta parcial.

### 6.3 Reader

1. Na primeira página, `getTokenAccountsByOwner` (Token e Token-2022) lista as contas de token da carteira, até 16; as demais são contadas em `skipped_token_accounts`. As páginas seguintes usam as contas guardadas no cursor.
2. `getSignaturesForAddress` em cada origem (carteira e contas de token) com `limit = pedido + 1`, `before` = âncora daquela origem, `commitment = confirmed`. O `+1` detecta se há mais histórico.
3. Junta as origens do slot mais novo para o mais antigo, mantendo a ordem do RPC dentro de cada uma, e devolve cada assinatura uma vez. O cursor guarda a âncora de cada origem, o slot da fronteira e as assinaturas já devolvidas nesse slot.
4. Busca cada transação com 4 workers, `encoding = jsonParsed` e `maxSupportedTransactionVersion = 1` (transações versão 1 falham com `-32015` se o parâmetro for 0).
5. Antes de decodificar, calcula o SHA-256 do `result` e grava os bytes brutos no store.
6. `result: null` marca a transação como indisponível, sem falhar a página.
7. Falha de decodificação é contada (`failed_decode_count`) e não aborta a consulta.
8. Falha de transporte/RPC aborta, exceto quando o tempo da consulta estourou.
9. No estouro de tempo, devolve o **prefixo contíguo** já buscado, marca `truncated` e permite `next_cursor`.

**Cobertura (`Coverage`):** período mais antigo/novo, total buscado, indisponíveis, falhas de decodificação e truncamento.

**Limite de página:** `MaxTransactionsPerQuery = 20`, alinhado ao contrato e ao RPC público.

**Testes:** 43 funções, com `httptest` e respostas gravadas. Cobrem ordem do RPC, página parcial, base58, retry/`Retry-After`, corpo grande, `null`, decodificação, cursor, mainnet only e validação de configuração.

**Itens abertos:**

- Contas de token já fechadas não voltam no RPC: o que passou só por elas fica fora (limitação no contrato). O `getTokenAccountsByOwner` com cursor por origem está feito; medição em [`docs/spike-rpc.md`](../spike-rpc.md).
- Fixtures reais gravadas da carteira da demo (hoje só sintéticas).

**Commits:** `6721124`, `639771d`, `0c1d27b`, `5ef5ed9`, `a50c5a3`, `e4bfd88`, `292b876`, `62260bb`.

---

## 7. #012 — Eventos a partir do fluxo líquido

**Pacote:** `api/internal/events`.

O motor calcula a variação de cada ativo **do dono** (pré/pós de SOL nativo e de token balances com `owner` igual ao endereço) e classifica:

| Situação | `kind` | `in_totals` |
|---|---|---|
| Transação falhou | `fee` (só a taxa foi cobrada) | — |
| Sem fluxo e com taxa | `fee` | — |
| Uma saída, nenhuma entrada | `payment` | `true` |
| Nenhuma saída, uma entrada | `receipt` | `true` |
| Uma saída e uma entrada de **ativos diferentes** | `swap` | `true` |
| SOL nativo + wSOL na mesma transação (wrap/unwrap) | `unclassified` | `false` |
| Várias saídas/entradas, mesmo ativo dos dois lados, dado faltando ou `owner` nulo | `unclassified` | `false` |
| Transação que não toca o dono | fora da página | — |

- A taxa é reportada em `fee`, **nunca** como evento, e só quando o dono é o pagador.
- O evento tem `id = "<signature>:<index>"`, direção `in`/`out`, ativo (nativo ou token com mint/símbolo/casas) e valor exato.
- **Conservação:** a soma dos eventos de cada ativo, mais a taxa em SOL, é igual à variação do saldo do dono. Há teste para isso.
- Se o dado não permite afirmar o tipo, o motor **não adivinha**: vira `unclassified`, com eventos visíveis e fora dos totais.
- Fixtures sintéticas rotuladas: troca, pagamento, entrada, taxa, falha, dado faltando, múltiplos ativos, dust, wrap, não relacionada.

**Commits:** `3a20c04`, `e6fde53`.

---

## 8. #013 — Endpoint e tipos do app

**Pacote:** `api/internal/httpapi`, com o wiring em `api/cmd/chaintax-api/main.go`.

- Validação de endereço, `limit` e `cursor` acontece **antes** de qualquer chamada ao RPC.
- Cursor: `base64url("<address>:<signature>")`; o endereço dentro dele impede reutilizar o cursor em outra carteira.
- Resposta montada em `buildResponse`: classifica, monta página, calcula `from`/`to` e só emite `next_cursor` quando truncou.
- Falha do reader → `502 upstream_unavailable`; erro de renderização exata → `500 internal`; nenhum detalhe interno vaza.
- Middleware: `X-Request-ID`, log estruturado, recuperação de `panic`, limite por IP.
- Log nunca leva endereço completo: aparece `wallet` abreviado (4 primeiros + 4 últimos caracteres).
- Health em `/v1/health` e `/healthz`.
- `src/api/types.ts` foi sincronizado com os contadores da página; `src/api/sample-data.ts` também.

**Testes:** 24 funções no `httpapi`, cobrindo contrato feliz, `limit` inválido, cursor de outra carteira, erro do reader, health, header encaminhado, contadores e método/rota.

**Commits:** `6e5e568`, `3e79948`, `787f10f`, `a7a870c`.

---

## 9. #018 — Publicação

- `Dockerfile` multi-stage: build `golang:1.27-alpine` com `CGO_ENABLED=0`, runtime `alpine:3.22`, usuário sem privilégios, `PORT=8080`, raw store em `/var/lib/chaintax/raw`.
- `HEALTHCHECK` bate em `/healthz`.
- `docs/DEPLOY.md` documenta rotas, erros, variáveis, volume, limite de requisições, atualização e reversão.
- Variáveis: `CHAINTAX_SOLANA_RPC_URL` (ou `SOLANA_RPC_URL`), `PORT`, `CHAINTAX_RATE_LIMIT_PER_MINUTE`, `CHAINTAX_TRUSTED_PROXY_HEADER`, `CHAINTAX_RAW_STORE_DIR`, `COINGECKO_API_KEY` (reservada para a #035).

**Ainda não feito:**

- Escolher o host, publicar com HTTPS e cadastrar os segredos só nas variáveis do host.
- Passar a URL pública para o app (`EXPO_PUBLIC_CHAINTAX_API_URL`).
- Testar de um celular fora da rede de casa.
- Rodar a imagem de verdade — nesta máquina não há Docker, então o build não foi executado.
- Conferir se o log de acesso do host grava o endereço da carteira (ele vai no caminho da URL).

**Commits:** `68c9a66`, `01799b5`, `549b216`, `1295220`.

---

## 10. Review do PR #3 — o que foi corrigido

O review (não aprovador) apontou 8 correções e 3 miudezas. Situação:

| # | Achado | Situação |
|---|---|---|
| 1 | `limit=20` devolvia `502` depois de 20 s | **Corrigido**: página parcial com `next_cursor`; cache por assinatura ainda não existe |
| 2 | `GET /v1/health` dava `404` | **Corrigido**: rota adicionada |
| 3 | Wrap de SOL virava `swap` | **Corrigido**: `unclassified`, `in_totals: false`, teste + fixture |
| 4 | Paginação repetia transação | **Corrigido**: ordem do RPC preservada; teste com mesmo slot |
| 5 | Recebimentos de token somem com `history_complete: true` | **Aberto**: depende do cursor por origem; limitação documentada no contrato |
| 6 | Transação descartada em silêncio | **Corrigido**: `unavailable_count` e `failed_decode_count` |
| 7 | `X-Forwarded-For` forjável | **Corrigido**: último valor vence; teste |
| 8 | Raw store cresce sem limite | **Decisão aberta** de retenção (#8) |
| m1 | `raw_hash` não era do corpo inteiro | **Corrigido na doc**: hasheia o campo `result`, que é o correto |
| m2 | Nome da variável CoinGecko divergia | **Corrigido**: `COINGECKO_API_KEY` no guia |
| m3 | README/contrato diziam “só health” | **Corrigido** |

---

## 11. Verificação

Executado no topo atual (o mesmo código de `1295220`, mais a documentação):

```bash
cd api && gofmt -l .          # vazio
cd api && go vet ./...        # ok
cd api && go test ./...       # 5 pacotes ok
npm run check                 # lint + typecheck + 42 testes Jest + api:test
```

- **CI do GitHub Actions:** `check` passou (1m11s) no commit de documentação do PR.
- Testes nunca usam rede: `httptest` + `testdata/`.
- `go test -race` **não** foi executado: não há `gcc`/cgo nesta máquina.
- `docker build` **não** foi executado: Docker não está instalado aqui.

---

## 12. Segurança e privacidade

- Endereço completo, URL do RPC e chaves nunca vão para log, resposta de erro ou commit.
- O `.env` está no `.gitignore` e não é versionado; o agente não lê nem edita esse arquivo.
- O `.env` local ainda contém `CHAINTAX_DEMO_DEVNET` e `SOLANA_DEVNET_RPC_URL`; são ignorados pelo código e podem ser apagados.
- O raw store guarda os bytes de **toda** carteira consultada, indexados por SHA-256. Isso é deliberado para prova, mas exige uma política de retenção antes de produção (#8).
- Testes são offline e não dependem de credencial.

---

## 13. Pendências e próximos passos

| Item | Dono | Depende de | Próximo passo |
|---|---|---|---|
| #011 fixtures reais da demo | Wallace | #044 | Gravar respostas da carteira escolhida em `testdata/` |
| Retenção do raw store (#8) | Time | decisão de produto | Definir TTL/tamanho e registrar em `docs/README.md` |
| #018 publicar | Wallace | host/segredos | Escolher host, subir imagem, HTTPS, testar no celular |
| #035 preços reais | Santozz-x | — | Ligar o serviço de preço ao claim; hoje é `no_price` |
| #044 carteira da demo | Time | — | Escolher carteira mainnet só de leitura com SOL/USDC |
| #045 integração + #043 `main` | Time | #018, #035, #044 | Rodar de ponta a ponta e cortar release |
| Mesclar o PR #5 | Maria/Santozz-x | review | Santozz-x precisa do `Decimal` (#010) e do endpoint (#013) na `develop` |

**Decisões que precisam de resposta:**

1. Qual a política de retenção do raw store?
2. Qual host para a #018 (e quem cadastra os segredos)?

---

## 14. Como rodar e testar

```bash
# raiz do repositório, Node 22 e Go 1.27
npm ci
npm run check          # tudo: lint, typecheck, Jest, gofmt, vet, go test
npm run api            # API em :8080, carrega .env

curl -s http://localhost:8080/v1/health
curl -s "http://localhost:8080/v1/wallets/<address>/events?limit=20"
```

- Variáveis mínimas: `CHAINTAX_SOLANA_RPC_URL` (obrigatória) e, para a #035, `COINGECKO_API_KEY`.
- O app usa `EXPO_PUBLIC_CHAINTAX_API_URL`; em celular, use o IP da máquina, não `localhost`.

---

## 15. Mapa de arquivos

| Arquivo | Responsabilidade |
|---|---|
| `api/internal/decimal/decimal.go` | Decimal exato, parsing, aritmética, JSON/texto, `StringFixed` |
| `api/internal/solana/address.go` | Endereço base58 de 32 bytes e assinatura de 64 bytes |
| `api/internal/solana/config.go` | `CHAINTAX_SOLANA_RPC_URL` / `SOLANA_RPC_URL`, mainnet only |
| `api/internal/solana/rpc.go` | Cliente JSON-RPC com limite de corpo, timeout, retry e `Retry-After` |
| `api/internal/solana/store.go` | Raw store em disco, nomeado pelo SHA-256 |
| `api/internal/solana/types.go` | Tipos do RPC (`jsonParsed`), `Coverage`, `QueryResult` |
| `api/internal/solana/reader.go` | Listagem, fetch concorrente, página parcial, cobertura |
| `api/internal/events/types.go` | Ativos, eventos, taxa, kinds do contrato |
| `api/internal/events/engine.go` | Fluxo líquido, classificação, conservação |
| `api/internal/httpapi/server.go` | Rotas, validação, cursor, resposta, `no_price` |
| `api/internal/httpapi/errors.go` | Códigos e envelope de erro |
| `api/internal/httpapi/middleware.go` | Request ID, log sem endereço completo, panic, IP do cliente |
| `api/internal/httpapi/ratelimit.go` | Janela fixa por IP |
| `api/cmd/chaintax-api/main.go` | Configuração, timeouts do servidor, shutdown gracioso |
| `Dockerfile`, `docs/DEPLOY.md` | Imagem e operação |
| `docs/api-v1.md` | Contrato (fonte da verdade) |
| `src/api/types.ts` | Tipos do app sincronizados com o contrato |

---

## 16. Commits do PR (#5)

Até `1295220`; os dois commits de documentação no topo são `dd2bf18` (guia do proxy) e o commit deste documento.

```text
1295220 docs(api): align the contract and the guide with the delivered routes
549b216 docs(deploy): describe the v1 wallet events contract
01799b5 docs(deploy): document the SOLANA_RPC_URL alias
68c9a66 build(api): add multi-stage image and deploy guide
a7a870c feat(types): type the page coverage counters
787f10f fix(httpapi): serve the v1 health route and honour the proxy chain
3e79948 feat(httpapi): serve the wallet events contract
6e5e568 feat(httpapi): expose wallet events endpoint
e6fde53 fix(events): keep SOL wrapping out of the totals
3a20c04 feat(events): classify transactions with the v1 contract kinds
308e80a feat(decimal): format values with a fixed number of fraction digits
35c562b test(decimal): cover parsing, arithmetic, encoding and fuzz
ace5a08 feat(decimal): add exact decimal type, arithmetic and encoding
62260bb fix(solana): keep RPC order and answer a partial page on timeout
292b876 feat(solana): read mainnet only and drop the devnet mode
e4bfd88 feat(solana): paginate from a cursor and validate signatures
a50c5a3 chore(git): ignore the raw store written from api/
5ef5ed9 fix(solana): read version 1 transactions and cap pages at 20
0c1d27b feat(solana): add wallet reader, config and coverage
639771d feat(solana): add retrying JSON-RPC client and raw store
6721124 feat(solana): add base58 address type
```
