# Check-in — Issues atribuídas a Wallace

> **Revisado em 09/12/2026.** O motivo de cada mudança e as medições estão em [REVISAO-2026-12-09.md](REVISAO-2026-12-09.md). **A trilha e a plataforma ainda precisam de decisão.**

**Fonte:** README, [`docs/06-chaintax-documento-tecnico.md`](../06-chaintax-documento-tecnico.md) e as decisões em [`docs/README.md`](../README.md) (app mobile, API em Go, USD). Plano criado em 09/12/2026.
**Prazo:** entrega em **14/12/2026**. As funcionalidades congelam no fim de **13/12**; o dia 14 fica para README, vídeo e envio.
**Divisão:** Wallace fica com a **leitura da Solana, os eventos e a publicação da API**. Zeninn fica com o **app mobile** e o **serviço de preços** ([CHECKIN-ZENINN.md](CHECKIN-ZENINN.md)). Da noite de 09/12 até o envio cabem uns 5,5 dias para cada um, menos do que o plano pede (ver o resumo de carga).
**Estimativas:** todas são **[estimativa]**. O cronograma é apertado e não tem folga.
**Legenda:** 🟡 em andamento · 🟢 próxima/desbloqueada · ⬜ não iniciada · 🔒 bloqueada (decisão ou dependência)

---

## Antes de começar (hoje, 09/12)

- [ ] Clonar o repositório e seguir o Quick start do README (Node 22 via `.nvmrc`, Go 1.27)
- [ ] Rodar `npm run check` e ver tudo passar
- [ ] Ler "How Solana is used" no README e as seções 8 e 9 do documento técnico
- [ ] Regras do projeto:
  - A API usa só a biblioteca padrão do Go.
  - Dinheiro e quantidades **nunca** usam ponto flutuante.
  - Toda resposta externa é guardada com SHA-256 antes de ser interpretada.
  - Endereço completo e segredos nunca vão para log.

### Padrões obrigatórios

**Git: GitFlow**
- `main` recebe só código de entrega, vindo de `release/*` ou `hotfix/*`. Nunca commitar direto nela.
- `develop` é a base do trabalho diário.
- Cada issue tem a sua branch, criada a partir da `develop`: `feature/<issue>-<descricao-curta>` (ex.: `feature/011-solana-rpc-reader`).
- Ao terminar, abrir um pull request da feature para a `develop`, com `npm run check` passando.
- Na entrega: `release/<versão>` a partir da `develop`, mesclada na `main` e na `develop`. Correção urgente na entrega: `hotfix/<descricao>` a partir da `main`.

**Commits em inglês**
- Mensagens no padrão Conventional Commits: `feat:`, `fix:`, `test:`, `refactor:`, `docs:`, `chore:` (ex.: `feat(api): derive swap events from net balance flow`).
- Um commit por mudança lógica, com o título no imperativo e até 72 caracteres.
- Títulos e descrições de pull request também em inglês.

**Código em inglês, com clean code**
- Nomes de pacotes, tipos, funções e variáveis, comentários, mensagens de erro e de log, nomes de testes: tudo em inglês.
- Nomes descritivos e sem abreviações obscuras (`netBalanceChange`, não `nbc`).
- Funções pequenas, cada uma com uma única responsabilidade.
- Nada de número mágico: limites e parâmetros viram constantes com nome.
- Erros sempre tratados e com contexto (`fmt.Errorf("fetch transaction %s: %w", sig, err)`), nunca ignorados.
- Sem código morto ou comentado.
- Comentários explicam o porquê, não o quê.
- Código formatado com `gofmt` e sem avisos do `go vet`.
- Testes junto com cada funcionalidade.

---

## Cronograma até a entrega

| Dia | Wallace | Depende de |
|---|---|---|
| 09/12 (qua) | Preparar o ambiente · revisar o contrato da API (#003) · #044 carteira da demo | — |
| 10/12 (qui) | #010 decimal exato · #018 publicar o esqueleto da API · #013 em esqueleto (eventos sem preço) · #011 início | #003 |
| 11/12 (sex) | #011 (fim) · #012 eventos | — |
| 12/12 (sáb) | #012 (fim) · #013 completa · #018 limite de requisições | #003 |
| 13/12 (dom) | #045 integração e teste como juiz · #043 levar para a `main`. **Congelamento no fim do dia** | #035 (Zeninn) |
| 14/12 (seg) | Apoio na #039 (README e vídeo) e envio | tudo acima |

---

## Entrega 14/12

### [ ] #010 — [BACKEND] Decimal exato (Go) 🟢
`priority: critical` · `dia: 10/12` · **0,5 dia**
- [ ] Tipo decimal sobre `math/big`, com leitura e escrita em texto, sem `float64`
- [ ] Soma, subtração e multiplicação; conversão de unidades inteiras (lamports, unidades de token) com o número de casas certo
- [ ] Testes de caminho feliz, bordas (zero, valores enormes, muitas casas) e erros de leitura
- **Critério de aceite:** Zeninn usa esse tipo no serviço de preço (#033) a partir de 10/12

### [ ] #011 — [BACKEND] Leitura da Solana por RPC
`priority: critical` · `dias: 10–11/12` · dep: #010 · **1,5 dia**
- [ ] `getSignaturesForAddress` com paginação e `getTransaction` com `maxSupportedTransactionVersion: 1` (com `0`, as transações de versão 1 voltam como erro) e `encoding: jsonParsed`. Com `jsonParsed`, as contas das Address Lookup Tables já vêm na lista, então não é preciso resolver as tabelas à parte
- [ ] Guardar cada resposta bruta com SHA-256; a URL do RPC nunca vai para log
- [ ] No máximo 20 transações por página, tempo limite e novas tentativas respeitando o `Retry-After` do `429`
- [ ] Informar o período realmente coberto
- [ ] Testes com respostas gravadas, sem rede
- **Critério de aceite:** a primeira página da carteira da demo é lida sem erro, e importar duas vezes não duplica nada

### [ ] #012 — [BACKEND] Eventos a partir do fluxo líquido
`priority: critical` · `dias: 11–12/12` · dep: #011 · **1,5 dia**
- [ ] Diferença pré/pós de SOL (`preBalances`/`postBalances`) e de tokens (`preTokenBalances`/`postTokenBalances`) só do dono
- [ ] Classificar na entrega: **troca, pagamento/saída, entrada e taxa**. O resto fica "não classificado" e fora dos totais
- [ ] Token sem preço fica fora dos totais (a quarentena de dust espera um limiar definido)
- [ ] Fixtures rotuladas como reais ou sintéticas para cada tipo
- [ ] Teste: a soma dos eventos de cada ativo é igual à variação do saldo
- **Critério de aceite:** uma troca gera exatamente um evento de saída e um de entrada

### [ ] #013 — [BACKEND] Endpoint de eventos da carteira
`priority: critical` · `dia: 12/12` · dep: #003 (Zeninn), #012 · **0,5 dia**
- [ ] `GET /v1/wallets/{address}/events` conforme o contrato da #003
- [ ] Validação do endereço e erros no formato combinado; endereço nunca inteiro no log
- **Critério de aceite:** o app da Zeninn (#032) monta a linha do tempo só com essa rota

### [ ] #018 — [DEVOPS] Publicar a API
`priority: critical` · `dia: 12/12` · dep: #013 · **1 dia**
- [ ] Escolher o host, publicar com HTTPS e guardar os segredos (chave da CoinGecko, URL do RPC) só nas variáveis de ambiente do host
- [ ] Passar a URL pública para o app (`EXPO_PUBLIC_CHAINTAX_API_URL`)
- [ ] Limite simples de requisições, para a chave da CoinGecko não se esgotar: é obrigatório
- [ ] Manter a API no ar até o resultado (22/12), porque o avaliador testa depois do envio
- [ ] Conferir se o log de acesso do host grava o endereço da carteira, que vai no caminho da URL
- [ ] Documentar como subir e atualizar
- **Critério de aceite:** o app no celular, fora da rede de casa, consulta a API publicada

### [ ] #044 — [QA] Carteira da demo
`priority: critical` · `dia: 09/12` · **0,25 dia**
- [ ] Escolher uma carteira da mainnet, de preferência do time, só para leitura, com trocas entre SOL e USDC e pelo menos um token fora da lista
- **Critério de aceite:** o endereço está registrado no repositório e todos testam com ele

### [ ] #043 — [DEVOPS] Entrega na `main`
`priority: critical` · `dia: 13/12` · dep: #045 · **0,5 dia**
- [ ] `release/<versão>` a partir da `develop`, mesclada na `main` (a branch que o avaliador vê) e na `develop`
- [ ] Procurar chaves no repositório e no histórico antes de enviar
- **Critério de aceite:** a `main` tem o código entregue, a licença e o CI verde

### [ ] #045 — [QA] Integração e teste como juiz *(com Zeninn)*
`priority: critical` · `dia: 13/12` · dep: #018, #035 (Zeninn) · **1 dia**
- [ ] Carteira da demo de ponta a ponta, na API publicada, num aparelho ou navegador limpo
- **Critério de aceite:** funciona só com o que o README manda fazer

**Se atrasar, cortar nesta ordem:** a segunda página em diante, a classificação de pagamento/saída e taxa (viram "não classificado") e o apoio na #039. **Não cortar:** o limite de requisições, a API no ar até o resultado, o hash das respostas brutas e o "não classificado" fora dos totais.

---

## Depois da entrega (backlog)

### [ ] #002 — [DECISÃO] Onde fica o livro-razão
`priority: high` · **0,5 dia**
- [ ] Sem persistência, servidor ou aparelho; o que a API guarda sobre endereços e por quanto tempo
- [ ] Registrar em `docs/README.md` e atualizar a seção de privacidade do README

### [ ] #012b — [BACKEND] Casos especiais de eventos
`priority: high` · dep: #012 · **1,5 dia**
- [ ] Aluguel de conta, wrap/unwrap de SOL, taxa de transação falha, troca com vários saltos, depósito de liquidez

### [ ] #014 — [BACKEND] Livro-razão com registros encadeados
`priority: high` · dep: #002 · **2 dias**
- [ ] Envelope único, JCS (RFC 8785) + SHA-256 + `prev_hash`, só de anexar
- [ ] Teste: alterar um campo quebra o hash e é detectado

### [ ] #015 — [BACKEND] Replay
`priority: high` · dep: #014 · **1,5 dia**
- [ ] Recalcular a partir das respostas brutas guardadas, sem rede e sem IA; sair com 0, 1 ou 2

### [ ] #016 — [BACKEND] Lotes e resultado em faixa
`priority: high` · dep: #010, #012, #035 (Zeninn) · **2,5 dias**
- [ ] Aritmética de intervalos; lotes por FIFO e custo médio; resultado de cada venda como faixa
- [ ] Testes de propriedade: lote nunca negativo, quantidade conservada

### [ ] #017 — [BACKEND] Perguntas e respostas
`priority: high` · dep: #014, #016 · **2,5 dias**
- [ ] Hipóteses plausíveis, fila ordenada pelo quanto cada resposta estreita a faixa, resposta selada no livro

### [ ] #019 — [SECURITY] Proteções da API
`priority: high` · dep: #018 · **1,5 dia**
- [ ] Tipo `Secret` que imprime `[redacted]`, testes de não vazamento em log, varredura de segredos no CI

### [ ] #020 — [INTEGRATION] Pacote de evidência do Circuit Breaker (fluxo A) 🔒
`priority: medium` · dep: #014, exemplo real de pacote · **3 dias**
- [ ] 🔒 Obter um pacote de exemplo com o responsável pelo Circuit Breaker
- [ ] Verificador próprio; o que bate vira Comprovado, o que não confere aparece e nunca some

---

## Resumo de carga

| Bloco | Issues | Dias·dev |
|---|---|---|
| Entrega 14/12 | preparação, #010, #011, #012, #013, #018, #044, #045, #043 | 0,5 + 0,5 + 1,5 + 1,5 + 0,5 + 1 + 0,25 + 1 + 0,5 = **7,25** |
| Depois da entrega | #002, #012b, #014, #015, #016, #017, #019, #020 | 0,5 + 1,5 + 2 + 1,5 + 2,5 + 2,5 + 1,5 + 3 = 15 |

**Dependências de Zeninn que travam Wallace:** o contrato da API (#003) em 09/12 para a #013, e o preço nos eventos (#035) em 12/12 para a integração de 13/12.

**A conta não fecha:** são 7,25 dias·dev para cerca de 5,5 disponíveis. É preciso cortar mais, ou confirmar que o ritmo real é maior que o estimado.
