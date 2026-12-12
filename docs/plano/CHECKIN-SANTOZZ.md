# Check-in — Issues atribuídas a Santozz-x

> **Criado em 11/12/2026**, quando Santozz-x entrou no time. As issues vieram de Zeninn (preços) e de Wallace (backlog do backend); o motivo está em "Redistribuição de 11/12" no fim deste arquivo.

**Fonte:** README, [`docs/06-chaintax-documento-tecnico.md`](../06-chaintax-documento-tecnico.md), o contrato [`docs/api-v1.md`](../api-v1.md) e as decisões em [`docs/README.md`](../README.md) (app mobile, API em Go, USD).
**Prazo:** entrega em **14/12/2026**. As funcionalidades congelam no fim de **13/12**; o dia 14 fica para README, vídeo e envio.
**Divisão:** Santozz-x fica com o **backend de preços** (CoinGecko), com **a publicação da API (#018, desde 12/12)** e com parte do backlog do backend. Wallace fica com a **leitura da Solana, os eventos e a entrega na `main`** ([CHECKIN-WALLACE.md](CHECKIN-WALLACE.md)). Zeninn fica com o **app mobile** e o envio ([CHECKIN-ZENINN.md](CHECKIN-ZENINN.md)).
**Estimativas:** todas são **[estimativa]**. O cronograma é apertado e não tem folga.
**Legenda:** 🟡 em andamento · 🟢 próxima/desbloqueada · ⬜ não iniciada · 🔒 bloqueada (decisão ou dependência)

> **Decisão de 12/12/2026 (o APK acessa a API pela VM e pela Cloudflare): a #018 é da Santozz-x e deixa de ser opcional.** O APK instalado não alcança a API do computador de ninguém. A API roda numa **VM do time** e um túnel da **Cloudflare** (`cloudflared`, só conexão de saída, com HTTPS) a expõe; o app usa essa URL pública em `EXPO_PUBLIC_CHAINTAX_API_URL`. É o caminho A da #040. **Pendente:** um domínio na Cloudflare para um **túnel nomeado com URL fixa**: o túnel rápido (`trycloudflare.com`) muda de URL a cada reinício e a URL fica gravada no APK. Localhost e o modo de dados de exemplo continuam como plano B.
>
> **Decisão de 11/12/2026 (Santozz-x), superada pela de 12/12 no que diz respeito à API publicada: a demo e os testes rodam em localhost.** Nada precisa estar online para a entrega. Publicar a API (#018: host, túnel, URL pública) fica **opcional, só se sobrar tempo**. O que continua valendo: a carteira da demo (#044), um RPC com chave no `.env` local (o público devolve `429`) e uma entrega que quem avalia consiga rodar sozinho (Quick start do README, vídeo e o modo de dados de exemplo `EXPO_PUBLIC_CHAINTAX_SAMPLE_DATA`, que o app rotula em cada tela). Se a regra do hackathon exigir algo online, a #018 volta a ser prioridade.

## Estado em 11/12/2026 (fim do dia)

| Item | Estado | Onde |
|---|---|---|
| #033 serviço de preço | ✅ mesclado | PRs #6 e #7 |
| #035 preço nos eventos | ✅ mesclado | PR #9 |
| #033b token listado fora de SOL, USDC e USDT | ✅ mesclado | PR #10 |
| #019 proteções da API | ✅ mesclado | PR #13 |
| #016 lotes e resultado em faixa | ✅ motor mesclado; **ligado à API** em `POST /v1/costing` (PR em revisão) | PR #14 |
| #034 preço por pools (cauda longa) | ✅ mesclado, **desligado por padrão**; o app explica o preço por pools | PR #15 e `feature/034b-app-pool-prices` |
| #015 replay | ✅ mesclado: `go run ./cmd/replay`, ver [`docs/replay.md`](../replay.md) | PR #32 |
| #045 integração como juiz | 🔒 falta histórico na carteira da demo (#044: endereço registrado em [`docs/demo-wallet.json`](../demo-wallet.json), sem transações ainda) e um RPC com chave no `.env` local; roda em localhost | PR #22 |

Também revisados e mesclados por Santozz-x: PR #11 (documentação do host local, #018) e PR #12 (linha do tempo mensal, #032). Depois: #18 (RPC só em HTTPS, log verdadeiro, `HEAD` na saúde, `npm run smoke:api`), #19 ("Por que esse número?"), #20 (ledger, #014), #21 (contas de token, #011), #22, #23, #24, #25 (decisão #002), #26 (#012b), #27 (pacote Android), #28 (#017) e #29 (teste instável de `prices`). O PR #17 foi fechado sem mesclar: não trazia nada que a `develop` não tivesse e levaria a `main` a uma versão antiga. A `develop` passou em `npm run check`, nos testes Go com `-race`, no `npm audit` (22 moderate, 0 high ou critical) e no `scan:secrets`. **Não rodado:** `govulncheck`.

---

## Antes de começar (hoje, 11/12)

- [x] Clonar o repositório e seguir o Quick start do README (Node 22 via `.nvmrc`, Go 1.27)
- [x] Rodar `npm run check` e ver tudo passar
- [x] Receber a chave da CoinGecko **por canal privado** (nunca por issue, PR ou chat público) e colocá-la em `COINGECKO_API_KEY` no `.env` local, que é ignorado pelo Git (entregue em 11/12)
- [x] **Revisar o PR #3 de Wallace** (#010 a #013 e #018) para ser mesclado hoje: a #033 usa o `Decimal` e a #035 usa o endpoint que estão nele. Conferir o formato das respostas com [`docs/api-v1.md`](../api-v1.md) e pedir merge com "Create a merge commit"
- [x] Ler o contrato [`docs/api-v1.md`](../api-v1.md), em especial o claim de preço (`PriceClaim`) e os motivos de **Sem preço**
- [x] Ler o código do PR #3 de Wallace: o tipo `Decimal` (`api/internal/decimal`) e o `priceClaim` em `api/internal/httpapi/server.go`, que hoje devolve sempre `no_price` e é onde a #035 entra
- [ ] Regras do projeto:
  - A API usa só a biblioteca padrão do Go.
  - Dinheiro e quantidades **nunca** usam ponto flutuante.
  - Toda resposta externa é guardada com SHA-256 antes de ser interpretada.
  - Endereço completo e segredos nunca vão para log.

### Padrões obrigatórios

Os mesmos de todo o time (detalhes em [CHECKIN-WALLACE.md](CHECKIN-WALLACE.md#padrões-obrigatórios)):
- **GitFlow:** cada issue em `feature/<issue>-<descricao-curta>` a partir da `develop` (ex.: `feature/033-coingecko-price-service`), de volta por pull request com `npm run check` passando; a `main` só recebe `release/*` e `hotfix/*`.
- **Commits em inglês**, no padrão Conventional Commits (ex.: `feat(prices): fetch hourly candles from CoinGecko`); pull requests também em inglês.
- **Código em inglês, com clean code:** nomes, comentários, mensagens de erro e de log em inglês; funções pequenas e nomes descritivos; nada de número mágico; erros sempre tratados e com contexto; `gofmt` e `go vet` sem avisos; testes junto com cada funcionalidade.

---

## Cronograma até a entrega

| Dia | Santozz-x | Depende de |
|---|---|---|
| 11/12 (sex) | Preparar o ambiente · **revisar o PR #3 de Wallace** · #033 serviço de preço (início, com respostas gravadas) | #010 na `develop` (PR #3 de Wallace) |
| 12/12 (sáb) | #033 (fim) · #035 preço nos eventos · **#018 API na VM com a Cloudflare** | #013 na `develop` (PR #3 de Wallace) · um domínio na Cloudflare |
| 13/12 (dom) | #045 integração, agora **contra a URL pública**: corrigir o backend de preços · #033b só se o fluxo principal rodava em 12/12 ao meio-dia. **Congelamento no fim do dia** | #044 |
| 14/12 (seg) | Apoio na #039: conferir a parte de preços do README | tudo acima |

---

## Entrega 14/12

### [x] #033 — [BACKEND] Serviço de preço CoinGecko (Go) *(PRs #6 e #7, mesclados em 11/12)*
`priority: critical` · `dias: 11–12/12` · dep: chave da CoinGecko, #010 (Wallace) · **1 dia**
- [x] Cliente HTTP com host fixo e sem seguir redirecionamentos; a chave fica só em variável de ambiente e nunca aparece em log ou erro
- [x] `/coins/{id}/ohlc/range` com `vs_currency=usd` e `interval=hourly` (no máximo 31 dias por chamada): a faixa é a mínima e a máxima do candle da hora da operação; o ponto é a abertura ou o fechamento, o que estiver mais perto. O horário do candle é o do fechamento
- [x] Operação na hora corrente (candle ainda não fechado) → **Sem preço** com esse motivo
- [x] Mapa mint → id da CoinGecko para **SOL, USDC e USDT**, sem assumir US$ 1,00 para as stablecoins (os demais tokens foram para a #033b)
- [x] Guardar a resposta bruta com SHA-256 e o instante da consulta, e montar o claim com `proof_level = reference`
- [x] Cache em memória por `(ativo, hora)`
- [x] Ativo fora do mapa ou sem dado → **Sem preço** com o motivo, nunca o preço de hoje nem um valor inventado
- [x] Testes com respostas gravadas, sem rede
- **Critério de aceite:** a mesma operação, com o candle já fechado, gera o mesmo claim, byte a byte, sem contar `queried_at`

### [x] #035 — [BACKEND] Preço anexado aos eventos *(PR #9, mesclado em 11/12)*
`priority: critical` · `dia: 12/12` · dep: #013 (Wallace), #033 · **0,5 dia**
- [x] Trocar o `no_price` fixo do `priceClaim` em `api/internal/httpapi/server.go` pelo claim do serviço de preço, em cada evento e na taxa de rede
- [x] Valor em USD (`value_usd`) = quantidade × ponto e faixa, arredondado para fora, como manda o contrato
- [x] Falha da CoinGecko vira **Sem preço** com `source_unavailable` naquele evento, e nunca derruba a resposta inteira
- **Critério de aceite:** nenhum valor em USD sai da API sem claim

### [ ] #018 — [DEVOPS] Publicar a API *(passou do Wallace para a Santozz-x em 12/12; obrigatória: o APK usa a API da VM, pela Cloudflare)*
`priority: critical` · `dia: 12 a 13/12` · dep: #013 (mesclada) · **0,5 dia**
- [x] Imagem multi-stage e guia de deploy com as rotas, os erros e as variáveis da v1; limite de requisições; RPC só em HTTPS; `HEAD` na saúde; `npm run smoke:api -- <url> [carteira]` (feitos em 10 e 11/12)
- [x] **RPC de devnet com chave**, no `.env` da VM e no local (Helius, 12/12). O público devolve `429`; com ele a API responde `502` com frequência
- [x] **Subir a API na VM** com a chave da CoinGecko e a URL do RPC só no `.env` da VM; `CHAINTAX_API_ADDR=127.0.0.1:8080` e `CHAINTAX_SOLANA_NETWORK=devnet` (12/12, VM Ubuntu 22.04). O binário é compilado fora da VM: ela não tem Go
- [ ] **URL fixa:** túnel **nomeado** da Cloudflare com um domínio do time. O túnel rápido muda de URL a cada reinício e a URL fica gravada no APK. **Falta definir o domínio.** Hoje roda o túnel rápido com um paliativo: a VM grava a URL sorteada e um timer no computador reescreve o `.env` local sozinho. Isso resolve o desenvolvimento e **não resolve o APK**, que leva a URL gravada no build
- [x] `CHAINTAX_TRUSTED_PROXY_HEADER=CF-Connecting-IP`, senão o limite por IP vê todo mundo como `127.0.0.1` (só no `.env` da VM; na máquina de desenvolvimento fica vazio, que é o certo sem proxy na frente)
- [x] API e `cloudflared` como serviços que sobem no boot da VM: unidades de **usuário** com `loginctl enable-linger`, mais `virsh autostart` na VM. Testado com reboot de verdade. Seção Linux escrita em [`docs/DEPLOY.md`](../DEPLOY.md) (PR #55, mesclada em 12/12), com a retenção junto
- [x] `npm run smoke:api -- <url> <carteira da demo>` contra a URL pública: **22 de 22 passaram** em 12/12, incluindo a leitura de uma página real de devnet
- [ ] Passar a URL à Zeninn para o ambiente `preview` do EAS (#040) — **depende da URL fixa acima**: não adianta entregar uma URL que muda
- [x] Conferir se o log de acesso da VM e do `cloudflared` grava o endereço da carteira, que vai no caminho da URL. **Não grava:** zero ocorrências do endereço nos dois journals; a API registra o padrão da rota (`/v1/raw/{hash}`, `/v1/wallets/{address}/events`), não o valor
- [ ] Manter a VM e o túnel no ar até o resultado (22/12)
- **Critério de aceite:** o app (APK) no celular, fora da rede de casa, consulta a carteira da demo pela URL pública

### [x] #045 — [QA] Integração e teste como juiz *(a parte da API, feita em 12/12)*
`priority: critical` · `dia: 13/12` · dep: #044, #035 · **1 dia**
- [x] Carteira da demo de ponta a ponta **contra a URL pública da VM**, pelo caminho do README: página lida, os 8 corpos brutos baixados por `GET /v1/raw/{hash}` com o SHA-256 de cada um conferido, `replay` offline saindo 0 (5 transações, 7 eventos, 7 preços refeitos, 1 sem preço), `POST /v1/costing` e `POST /v1/export`. O pacote exportado foi aberto e conferido **sem a API e sem rede**: os hashes batem e o `replay` sai 0 sobre ele. `npm run check` 0 com 182 testes e `scan:secrets` limpo. Nada apareceu para corrigir no backend de preços
- [ ] **Falta a parte do time:** o teste no celular com o APK, que depende da URL fixa (Zeninn)
- **Critério de aceite:** funciona só com o que o README manda fazer

### Só entra se o fluxo principal estiver rodando em 12/12 ao meio-dia

### [x] #033b — [BACKEND] Preço de token fora de SOL, USDC e USDT *(PR #10, mesclado em 11/12)*
`priority: high` · dep: #033 · **0,5 dia**
- [x] Token listado na CoinGecko: id descoberto por `/onchain/networks/solana/tokens/{mint}` e preço pelo candle agregado de `/coins/{id}/ohlc/range`, como o SOL
- [x] Token não listado continua **Sem preço**. O preço de um único pool (`/ohlcv/hour`, previsto antes) ficou de fora: um token com liquidez zero devolvia preço, e um airdrop entraria no total em USD. Pools ficam na #034, com seleção

**Se atrasar, cortar nesta ordem:** #033b e o cache por `(ativo, hora)` (o limite de requisições da API segura o consumo da chave). **Não cortar:** a faixa do candle, o Sem preço honesto, a resposta bruta com hash e a chave fora de log.

---

## Depois da entrega (backlog)

### [x] #034 — [BACKEND] Preço de tokens de cauda longa (pools onchain) *(mesclado em 11/12 no PR #15, **desligado por padrão**)*
`priority: high` · dep: #033 · **2,5 dias**
- [x] Endpoints onchain da CoinGecko (rede `solana`): lista de pools do token e OHLCV horário de cada pool. O preço do token e os trades não são usados (ver `is_anomalous` abaixo)
- [x] Seleção de pool por regra fixa, com constantes nomeadas em `api/internal/prices/pools.go`: reserva atual mínima de US$ 5.000, pool criado antes da abertura da hora, volume mínimo de US$ 100 naquela hora, descarte de preço a mais de 25% da mediana (limite inclusive) e **mínimo de 2 pools que concordam**, porque com um só não há como testar contra a mediana. No máximo os 4 pools de maior reserva
- [x] Faixa = menor mínima e maior máxima dos pools aceitos, e o ponto é a mediana dos pontos deles. A operação aconteceu dentro da hora, então mínima–máxima já a cobre e não há alargamento por distância. Nenhum pool aceito → **Sem preço** com `unsupported_asset`; falha passageira do CoinGecko → `source_unavailable` (nunca um preço parcial)
- [x] Testes adversariais: pool manipulado (10×), reserva absurda, dois pools que discordam, um pool só, pool sem liquidez, pool nascido depois da hora, pool quieto, limite exato; mais a comparação com um cálculo independente (Python, `Decimal` exato) sobre dados reais gravados e sobre a CoinGecko ao vivo, com resultado idêntico
- [x] **`is_anomalous` ficou de fora, de propósito:** só existe nos trades das últimas 24 h, então não dá para reproduzir para uma hora antiga. A reserva também é a de agora e não a da hora; por isso a lista de pools é guardada com SHA-256 e o claim cita a lista e cada pool consultado
- **Desligado por padrão** (`CHAINTAX_POOL_PRICES=1` liga). O contrato v1 diz que o preço de um único pool nunca é usado; ligar muda o que a API precifica, então é **decisão do time** antes de ligar no host. Quando ligado, o claim ganha os campos opcionais `basis: "pools"` e `pools` (cada pool com reserva, volume, números da hora, se contou e por que não); sem eles, o claim é idêntico ao da v1
- [x] **App:** a folha "Why this number?" diz que o preço vem de pools ("2 of 3 liquidity pools … weaker evidence"), lista cada pool e por que um não contou, e não chama o preço de candle agregado. Sem isso, ligar a variável faria o app afirmar uma origem errada
- [ ] **Antes de ligar no host** (decisão do time): conferir com o time a mudança da promessa da v1, calibrar os limiares com mais tokens e testar no celular um preço por pools (nada disso foi feito em aparelho real)
- **Limite conhecido:** pools criados por quem espalha o token e que concordam entre si ainda passariam pela regra. Por isso o claim diz que veio de pools, e os limiares ainda precisam de calibração com mais tokens

### [x] #015 — [BACKEND] Replay *(PR #32, mesclado em 11/12)*
`priority: high` · dep: #014 (mesclada, PR #20) · **1,5 dia**
- [x] Recalcular uma página a partir das respostas brutas guardadas, sem rede e sem IA; sair com 0, 1 ou 2 ([`docs/replay.md`](../replay.md)). Refaz transações, preços de candle e o intervalo da página; cada corpo é conferido contra o hash
- [ ] **Fora do que foi feito:** preço por pools (sai 2), conferir que um preço não foi trocado por "sem preço" (cabe ao ledger) e o replay do livro inteiro, que depende de a página ser gravada no livro no app

### [x] #016 — [BACKEND] Lotes e resultado em faixa *(PR #14, mesclado em 11/12)*
`priority: high` · dep: #010 e #012 (Wallace), #035 · **2,5 dias**
- [x] Aritmética de intervalos; lotes por FIFO e custo médio; resultado de cada venda como faixa (`api/internal/costing`, 11/12)
- [x] Testes de propriedade: lote nunca negativo, quantidade conservada, e o resultado exato (calculado à parte, em racionais) sempre dentro da faixa
- Venda sem preço, lote sem preço ou venda maior que o estoque dá **resultado desconhecido com o motivo** (`sale_unpriced`, `lot_unpriced`, `insufficient_lots`); o total soma só as vendas conhecidas e diz quantas ficaram de fora
- **Ligado à API em `POST /v1/costing`** (12/12): o app manda as páginas que já leu e a cadeia do livro; a API monta os movimentos a partir dos eventos e das faixas de preço da #035, roda o motor por ativo e devolve o resultado em faixa, o total e a fila de perguntas da #017. Sem estado: não lê a rede nem busca preço. Taxas de rede não entram; só vale com o histórico inteiro (`complete`). Tela de perguntas é do app

### [x] #019 — [SECURITY] Proteções da API *(PR #13, mesclado em 11/12)*
`priority: high` · dep: #018 · **1,5 dia**
- [x] Tipo `Secret` que imprime `[redacted]`, testes de não vazamento em log, varredura de segredos no CI
- Feito em `api/internal/secret` (tipo e filtro), `api/internal/secretscan` e `api/cmd/scan-secrets` (varredura de arquivos e histórico), com teste de vazamento ponta a ponta contra upstreams hostis em `api/internal/prices/leak_test.go`. A URL do RPC e a chave da CoinGecko usam o tipo; os erros do RPC têm a URL, o host e o token retirados antes do log.

### [x] #037b — [BACKEND] Rota da resposta bruta *(pedida pelo app em 12/12; feita em 12/12)*
`priority: high` · dep: #014 (mesclada), #035 · **1 dia** [estimativa]
- [x] `GET /v1/raw/{hash}` devolve o corpo guardado que um `raw_hash` nomeia: a resposta do RPC de uma transação (`transactions[].raw_hash`) e as da CoinGecko de um preço (`price.raw_hash` e `pools[].raw_hash`). Antes de responder, a API confere que o SHA-256 do corpo é o hash pedido
- [x] **De onde vem a resposta: do que a API já guarda** em `data/raw` (`CHAINTAX_RAW_STORE_DIR`), nomeado pelo hash, o mesmo que o `replay` e o `capture-fixtures` leem. Nada novo é guardado. O app pode buscar por aqui; o livro do aparelho continua sendo a alternativa, e isso é com a Zeninn
- [x] Somente leitura, com o hash como chave: `400 invalid_hash`, `404 not_found`, `500 raw_body_corrupt` (um corpo que não bate com o hash **nunca** é servido nem entra no log, só os 12 primeiros dígitos do hash) e `500 internal` sem caminho nenhum na mensagem
- [x] Documentado em [`docs/api-v1.md`](../api-v1.md) e testado: hash inexistente, hash malformado, corpo adulterado, falha de leitura, sem armazenamento e método diferente de GET
- [ ] **Não é desta tarefa, mas falta:** o app mostrar o corpo (#037, Zeninn) e dizer que um hash de mais de 30 dias responde `404`
- [x] **Retenção:** a API não apaga nada, quem apaga é o job do host. A VM da #018 roda um `.timer` diário desde 12/12 que apaga corpos brutos com mais de 30 dias e limita o journal à mesma janela (`docs/DEPLOY.md`, "Retenção (obrigatória)"). Conferido com um arquivo de 40 dias, que sumiu, enquanto os recentes ficaram
- **Critério de aceite:** dado o `raw_hash` de uma transação da carteira da demo, o corpo obtido tem o SHA-256 igual ao hash. **Conferido** numa API local de verdade (porta 8099, contra as fixtures gravadas): o SHA-256 do corpo baixado bate com o `raw_hash` da primeira transação

### [x] #038b — [BACKEND] Exportação do pacote do contador *(pedida pelo app em 12/12; feita em 12/12, só a API)*
`priority: medium` · dep: #015 (mesclada), #016 (mesclada), #037b · **2 dias** [estimativa]
- [x] `POST /v1/export` devolve um ZIP (`chaintax.export/v1`), sem estado como o `/v1/costing`. **O que o app precisa enviar é diferente do costing:** `method`, `network`, `pages` (as páginas **exatamente como a API serviu**, sem mexer, de uma só carteira) e `records` (a cadeia do livro). O costing recebe só as transações; aqui o pacote leva a página inteira para o `replay` poder rodar sobre ela
- [x] Conteúdo: `events.csv`, `results.csv`, `questions.csv`, `costing.json`, `methodology.md`, `README.md`, `ledger.jsonl` (as respostas do usuário), `pages/` (as páginas como vieram), `raw/` (as respostas brutas citadas, nomeadas pelo hash) e `manifest.json` com o SHA-256 de cada arquivo
- [x] **Conferível por quem recebe:** o `replay` e o `verify-ledger` rodam sobre o pacote aberto numa pasta. Testado com a história real da carteira da demo (`TestExportOfTheRecordedDemoWalletPassesTheReplayAndTheLedgerCheck`) e **conferido com os comandos de verdade** numa API local: `replay` saiu 0 ("matches: 5 transactions, 7 events, 6 prices rebuilt"), `verify-ledger` saiu 0 ("verified: 1 records"), e com um corpo adulterado o `replay` saiu 1
- [x] Uma resposta que a API não tem mais não derruba o pacote: vai em `raw_missing`, `evidence_complete` fica `false` e o `replay` diz `2` para o que não consegue refazer. Um corpo guardado que não bate com o hash derruba a exportação (`raw_body_corrupt`)
- [x] Células de planilha seguras: um símbolo que começa com `=`, `+`, `-`, `@` vira texto (o símbolo de um token é escolhido por quem o criou). Mesma entrada e mesmo relógio dão os mesmos bytes
- [x] Documentado em [`docs/api-v1.md`](../api-v1.md), no README e em [`docs/replay.md`](../replay.md)
- [ ] **Fica de fora, dito:** o botão de exportar no app (#038, Zeninn); a taxa de cada transação (está nas páginas, não nos CSV, e as taxas não entram nos custos); o replay dos **custos** do livro inteiro, que continua planejado
- **Critério de aceite:** um pacote gerado para a carteira da demo passa no `replay` e no verificador do livro. **Cumprido**, com a história real gravada e na API local

---

## Resumo de carga

| Bloco | Issues | Dias·dev |
|---|---|---|
| Entrega 14/12 | preparação, revisão do PR #3, #033, #035, #018, #045 | 0,25 + 0,25 + 1 + 0,5 + 0,5 + 1 = **3,5** (a #045 fechou em 12/12; da #018 só falta a URL fixa e manter no ar) |
| Só se sobrar tempo | #033b | 0,5 (feito) |
| Depois da entrega | #034, #015, #016, #019 | 2,5 + 1,5 + 2,5 + 1,5 = 8 (#015, #016, #019 e #034 mesclados) |
| Pedidas pelo app em 12/12 | #037b (resposta bruta), #038b (pacote do contador) | 1 + 2 = 3 (feitas em 12/12, só a API; o app é a #037 e a #038 da Zeninn) |

**Dependências que travam Santozz-x:** a chave da CoinGecko (Zeninn, hoje), o PR #3 de Wallace mesclado na `develop` (traz o `Decimal` da #010 e o endpoint da #013) e a API rodando em localhost, com um RPC com chave, para a integração de 13/12 (a #018, a VM com a Cloudflare, passou a ser sua e obrigatória em 12/12).

**Quem depende de Santozz-x:** Zeninn precisa da #035 em 12/12 para mostrar preços reais na linha do tempo (#032) e para a #042. Zeninn também precisa da **URL fixa da #018** para gerar o APK (#040): ela fica gravada no app.

---

## Redistribuição de 11/12

Com três pessoas e três dias até o congelamento:
- **De Zeninn para Santozz-x:** #033, #035 e #033b (preços, todo o backend que estava com Zeninn) e #034 no backlog. Zeninn fica só com o app e o envio.
- **De Wallace para Santozz-x:** #015, #016 e #019 no backlog. Wallace termina a leitura da Solana e cuida da entrega na `main`. *(Em 12/12 a publicação da API, #018, passou também para Santozz-x.)*
