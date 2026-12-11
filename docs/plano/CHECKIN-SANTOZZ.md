# Check-in — Issues atribuídas a Santozz-x

> **Criado em 11/12/2026**, quando Santozz-x entrou no time. As issues vieram de Zeninn (preços) e de Wallace (backlog do backend); o motivo está em "Redistribuição de 11/12" no fim deste arquivo.

**Fonte:** README, [`docs/06-chaintax-documento-tecnico.md`](../06-chaintax-documento-tecnico.md), o contrato [`docs/api-v1.md`](../api-v1.md) e as decisões em [`docs/README.md`](../README.md) (app mobile, API em Go, USD).
**Prazo:** entrega em **14/12/2026**. As funcionalidades congelam no fim de **13/12**; o dia 14 fica para README, vídeo e envio.
**Divisão:** Santozz-x fica com o **backend de preços** (CoinGecko) e com parte do backlog do backend. Wallace fica com a **leitura da Solana, os eventos e a publicação da API** ([CHECKIN-WALLACE.md](CHECKIN-WALLACE.md)). Zeninn fica com o **app mobile** e o envio ([CHECKIN-ZENINN.md](CHECKIN-ZENINN.md)).
**Estimativas:** todas são **[estimativa]**. O cronograma é apertado e não tem folga.
**Legenda:** 🟡 em andamento · 🟢 próxima/desbloqueada · ⬜ não iniciada · 🔒 bloqueada (decisão ou dependência)

---

## Antes de começar (hoje, 11/12)

- [ ] Clonar o repositório e seguir o Quick start do README (Node 22 via `.nvmrc`, Go 1.27)
- [ ] Rodar `npm run check` e ver tudo passar
- [x] Receber a chave da CoinGecko **por canal privado** (nunca por issue, PR ou chat público) e colocá-la em `COINGECKO_API_KEY` no `.env` local, que é ignorado pelo Git (entregue em 11/12)
- [ ] **Revisar o PR #3 de Wallace** (#010 a #013 e #018) para ser mesclado hoje: a #033 usa o `Decimal` e a #035 usa o endpoint que estão nele. Conferir o formato das respostas com [`docs/api-v1.md`](../api-v1.md) e pedir merge com "Create a merge commit"
- [ ] Ler o contrato [`docs/api-v1.md`](../api-v1.md), em especial o claim de preço (`PriceClaim`) e os motivos de **Sem preço**
- [ ] Ler o código do PR #3 de Wallace: o tipo `Decimal` (`api/internal/decimal`) e o `priceClaim` em `api/internal/httpapi/server.go`, que hoje devolve sempre `no_price` e é onde a #035 entra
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
| 12/12 (sáb) | #033 (fim) · #035 preço nos eventos | #013 na `develop` (PR #3 de Wallace) |
| 13/12 (dom) | #045 integração: corrigir o backend de preços · #033b só se o fluxo principal rodava em 12/12 ao meio-dia. **Congelamento no fim do dia** | #018 (Wallace) |
| 14/12 (seg) | Apoio na #039: conferir a parte de preços do README | tudo acima |

---

## Entrega 14/12

### [ ] #033 — [BACKEND] Serviço de preço CoinGecko (Go) 🟢
`priority: critical` · `dias: 11–12/12` · dep: chave da CoinGecko, #010 (Wallace) · **1 dia**
- [ ] Cliente HTTP com host fixo e sem seguir redirecionamentos; a chave fica só em variável de ambiente e nunca aparece em log ou erro
- [ ] `/coins/{id}/ohlc/range` com `vs_currency=usd` e `interval=hourly` (no máximo 31 dias por chamada): a faixa é a mínima e a máxima do candle da hora da operação; o ponto é a abertura ou o fechamento, o que estiver mais perto. O horário do candle é o do fechamento
- [ ] Operação na hora corrente (candle ainda não fechado) → **Sem preço** com esse motivo
- [ ] Mapa mint → id da CoinGecko só para **SOL, USDC e USDT**; USDC e USDT **sem** assumir US$ 1,00
- [ ] Guardar a resposta bruta com SHA-256 e o instante da consulta, e montar o claim com `proof_level = reference`
- [ ] Cache em memória por `(ativo, hora)`
- [ ] Ativo fora do mapa ou sem dado → **Sem preço** com o motivo, nunca o preço de hoje nem um valor inventado
- [ ] Testes com respostas gravadas, sem rede
- **Critério de aceite:** a mesma operação, com o candle já fechado, gera o mesmo claim, byte a byte, sem contar `queried_at`

### [ ] #035 — [BACKEND] Preço anexado aos eventos
`priority: critical` · `dia: 12/12` · dep: #013 (Wallace), #033 · **0,5 dia**
- [ ] Trocar o `no_price` fixo do `priceClaim` em `api/internal/httpapi/server.go` pelo claim do serviço de preço, em cada evento e na taxa de rede
- [ ] Valor em USD (`value_usd`) = quantidade × ponto e faixa, arredondado para fora, como manda o contrato
- [ ] Falha da CoinGecko vira **Sem preço** com `source_unavailable` naquele evento, e nunca derruba a resposta inteira
- **Critério de aceite:** nenhum valor em USD sai da API sem claim

### [ ] #045 — [QA] Integração e teste como juiz *(com Wallace e Zeninn)*
`priority: critical` · `dia: 13/12` · dep: #018 (Wallace), #035 · **1 dia**
- [ ] Carteira da demo de ponta a ponta, na API publicada; corrigir o que aparecer no backend de preços
- **Critério de aceite:** funciona só com o que o README manda fazer

### Só entra se o fluxo principal estiver rodando em 12/12 ao meio-dia

### [ ] #033b — [BACKEND] Preço de token fora de SOL, USDC e USDT
`priority: high` · dep: #033 · **0,5 dia**
- [ ] Token listado na CoinGecko: id descoberto por `/onchain/networks/solana/tokens/{mint}` e preço pelo candle agregado de `/coins/{id}/ohlc/range`, como o SOL
- [ ] Token não listado continua **Sem preço**. O preço de um único pool (`/ohlcv/hour`, previsto antes) ficou de fora: um token com liquidez zero devolvia preço, e um airdrop entraria no total em USD. Pools ficam na #034, com seleção

**Se atrasar, cortar nesta ordem:** #033b e o cache por `(ativo, hora)` (o limite de requisições da API segura o consumo da chave). **Não cortar:** a faixa do candle, o Sem preço honesto, a resposta bruta com hash e a chave fora de log.

---

## Depois da entrega (backlog)

### [ ] #034 — [BACKEND] Preço de tokens de cauda longa (pools onchain)
`priority: high` · dep: #033 · **2,5 dias**
- [ ] Endpoints onchain da CoinGecko (rede `solana`): preço do token, pools, OHLCV e trades
- [ ] Seleção de pool por regra fixa: reserva mínima, volume coerente, descarte de `is_anomalous` e de preço longe da mediana
- [ ] Faixa = mínimo e máximo dos pools aceitos, alargada pela distância no tempo; nenhum pool aceito → Sem preço
- [ ] Testes adversariais: pool manipulado, reserva absurda

### [ ] #015 — [BACKEND] Replay
`priority: high` · dep: #014 (Wallace) · **1,5 dia**
- [ ] Recalcular a partir das respostas brutas guardadas, sem rede e sem IA; sair com 0, 1 ou 2

### [ ] #016 — [BACKEND] Lotes e resultado em faixa
`priority: high` · dep: #010 e #012 (Wallace), #035 · **2,5 dias**
- [x] Aritmética de intervalos; lotes por FIFO e custo médio; resultado de cada venda como faixa (`api/internal/costing`, 11/12)
- [x] Testes de propriedade: lote nunca negativo, quantidade conservada, e o resultado exato (calculado à parte, em racionais) sempre dentro da faixa
- Venda sem preço, lote sem preço ou venda maior que o estoque dá **resultado desconhecido com o motivo** (`sale_unpriced`, `lot_unpriced`, `insufficient_lots`); o total soma só as vendas conhecidas e diz quantas ficaram de fora
- **Ainda não está ligado à API:** o motor recebe movimentos e devolve o livro, mas nenhum endpoint o chama. Quem monta os movimentos a partir dos eventos e dos preços da #035 é a próxima etapa (#045 ou antes)

### [ ] #019 — [SECURITY] Proteções da API
`priority: high` · dep: #018 (Wallace) · **1,5 dia**
- [ ] Tipo `Secret` que imprime `[redacted]`, testes de não vazamento em log, varredura de segredos no CI
- Feito em `api/internal/secret` (tipo e filtro), `api/internal/secretscan` e `api/cmd/scan-secrets` (varredura de arquivos e histórico), com teste de vazamento ponta a ponta contra upstreams hostis em `api/internal/prices/leak_test.go`. A URL do RPC e a chave da CoinGecko usam o tipo; os erros do RPC têm a URL, o host e o token retirados antes do log.

---

## Resumo de carga

| Bloco | Issues | Dias·dev |
|---|---|---|
| Entrega 14/12 | preparação, revisão do PR #3, #033, #035, #045 | 0,25 + 0,25 + 1 + 0,5 + 1 = **3** |
| Só se sobrar tempo | #033b | 0,5 |
| Depois da entrega | #034, #015, #016, #019 | 2,5 + 1,5 + 2,5 + 1,5 = 8 |

**Dependências que travam Santozz-x:** a chave da CoinGecko (Zeninn, hoje), o PR #3 de Wallace mesclado na `develop` (traz o `Decimal` da #010 e o endpoint da #013) e a API publicada (#018) para a integração de 13/12.

**Quem depende de Santozz-x:** Zeninn precisa da #035 em 12/12 para mostrar preços reais na linha do tempo (#032) e para a #042.

---

## Redistribuição de 11/12

Com três pessoas e três dias até o congelamento:
- **De Zeninn para Santozz-x:** #033, #035 e #033b (preços, todo o backend que estava com Zeninn) e #034 no backlog. Zeninn fica só com o app e o envio.
- **De Wallace para Santozz-x:** #015, #016 e #019 no backlog. Wallace termina a leitura da Solana, publica a API e cuida da entrega na `main`.
