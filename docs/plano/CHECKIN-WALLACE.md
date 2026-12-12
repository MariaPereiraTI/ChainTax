# Check-in — Issues atribuídas a Wallace

> **Revisado em 11/12/2026:** Santozz-x (backend) entrou no time e recebeu parte do backlog de Wallace (#015, #016, #019); ver [CHECKIN-SANTOZZ.md](CHECKIN-SANTOZZ.md#redistribuição-de-1112). Revisão anterior, de 09/12, em [REVISAO-2026-12-09.md](REVISAO-2026-12-09.md). **A trilha e a plataforma ainda precisam de decisão.**

**Fonte:** README, [`docs/06-chaintax-documento-tecnico.md`](../06-chaintax-documento-tecnico.md) e as decisões em [`docs/README.md`](../README.md) (app mobile, API em Go, USD). Plano criado em 09/12/2026.
**Prazo:** entrega em **14/12/2026**. As funcionalidades congelam no fim de **13/12**; o dia 14 fica para README, vídeo e envio.
**Divisão:** Wallace fica com a **leitura da Solana, os eventos, a publicação da API e a entrega na `main`**. Santozz-x fica com o **backend de preços** ([CHECKIN-SANTOZZ.md](CHECKIN-SANTOZZ.md)). Zeninn fica com o **app mobile** e o envio ([CHECKIN-ZENINN.md](CHECKIN-ZENINN.md)).
**Estimativas:** todas são **[estimativa]**. O cronograma é apertado e não tem folga.
**Legenda:** 🟡 em andamento · 🟢 próxima/desbloqueada · ⬜ não iniciada · 🔒 bloqueada (decisão ou dependência)

---

> **Decisão de 12/12/2026 (o APK acessa a API pela VM e pela Cloudflare): a #018 deixa de ser opcional.** O APK instalado não alcança a API do computador de ninguém. A API roda numa **VM do time** e um túnel da **Cloudflare** (`cloudflared`, só conexão de saída, com HTTPS) a expõe; o app usa essa URL pública em `EXPO_PUBLIC_CHAINTAX_API_URL`. Escolhido o caminho A da #040. **Pendente:** um domínio na Cloudflare para um **túnel nomeado com URL fixa**: o túnel rápido (`trycloudflare.com`) muda de URL a cada reinício e a URL fica gravada no APK. Localhost e o modo de dados de exemplo continuam como plano B de quem não instalar o APK.
>
> **Decisão de 11/12/2026 (Santozz-x), superada pela de 12/12 no que diz respeito à API publicada: a demo e os testes rodam em localhost.** Nada precisa estar online para a entrega. Publicar a API (#018: host, túnel, URL pública) fica **opcional, só se sobrar tempo**. O que continua valendo: a carteira da demo (#044), um RPC com chave no `.env` local (o público devolve `429`) e uma entrega que quem avalia consiga rodar sozinho (Quick start do README, vídeo e o modo de dados de exemplo `EXPO_PUBLIC_CHAINTAX_SAMPLE_DATA`, que o app rotula em cada tela). Se a regra do hackathon exigir algo online, a #018 volta a ser prioridade.

## ⚠️ Urgente (hoje, 11/12)

- [x] **#044 carteira da demo.** Dados e API fechados em 12/12: endereço em [`docs/demo-wallet.json`](../demo-wallet.json), histórico real na devnet, fixtures gravadas e a transferência do Circuit Breaker conferida como `proven`. **O que falta é o teste de ponta a ponta (e2e) no app, no celular, com essa carteira. Ele não foi feito** e é da Zeninn (adendo em `CHECKIN-ZENINN.md`).
- [ ] **Ajustar e mesclar o PR #3** (#010 a #013 e #018) depois da revisão. Santozz-x começa a #033 em cima do `Decimal` e a #035 em cima do endpoint, então eles precisam estar na `develop` hoje.

## Padrões obrigatórios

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

**Regras do projeto**
- A API usa só a biblioteca padrão do Go.
- Dinheiro e quantidades **nunca** usam ponto flutuante.
- Toda resposta externa é guardada com SHA-256 antes de ser interpretada.
- Endereço completo e segredos nunca vão para log.

---

## Cronograma até a entrega

| Dia | Wallace | Depende de |
|---|---|---|
| 09–10/12 | ✅ Ambiente · contrato revisado · PR #3 aberto com #010, #011 (parte), #012, #013 e #018 (parte) | — |
| 11/12 (sex) | **#044 carteira da demo** · ajustes e merge do PR #3 · #011 (fim) | revisão do PR #3 (Santozz-x) |
| 12/12 (sáb) | API rodando em localhost com RPC com chave · carteira da demo · #018 publicar na VM com a Cloudflare (obrigatória desde 12/12) | #044 |
| 13/12 (dom) | #045 integração e teste como juiz · #043 levar para a `main`. **Congelamento no fim do dia** | #035 (Santozz-x), #032 (Zeninn) |
| 14/12 (seg) | Apoio na #039 (README e vídeo) e envio | tudo acima |

---

## 🟡 Em revisão no PR #3

### [ ] #010 — [BACKEND] Decimal exato (Go)
`priority: critical` · **0,5 dia**
- [x] Tipo decimal sobre `math/big`, com leitura e escrita em texto, sem `float64`
- [x] Soma, subtração e multiplicação; conversão de unidades inteiras (lamports, unidades de token) com o número de casas certo
- [x] Testes de caminho feliz, bordas (zero, valores enormes, muitas casas) e erros de leitura
- [ ] Mesclado na `develop`
- **Critério de aceite:** Santozz-x usa esse tipo no serviço de preço (#033)

### [ ] #012 — [BACKEND] Eventos a partir do fluxo líquido
`priority: critical` · **1,5 dia**
- [x] Diferença pré/pós de SOL e de tokens só do dono
- [x] Classificar na entrega: **troca, pagamento/saída, entrada e taxa**. O resto fica "não classificado" e fora dos totais
- [x] Fixtures sintéticas rotuladas para cada tipo
- [x] Teste: a soma dos eventos de cada ativo (mais a taxa) é igual à variação do saldo
- [x] Fixture real da carteira da demo (#044, gravada em 12/12 em `api/testdata/devnet-demo/`)
- [ ] Mesclado na `develop`
- **Critério de aceite:** uma troca gera exatamente um evento de saída e um de entrada

### [ ] #013 — [BACKEND] Endpoint de eventos da carteira
`priority: critical` · **0,5 dia**
- [x] `GET /v1/wallets/{address}/events` conforme o contrato da #003, com `limit` e `cursor` validados antes de chamar o RPC
- [x] Validação do endereço e erros no formato combinado; endereço nunca inteiro no log
- [x] Todo evento traz um claim de preço (`no_price` até a #035 de Santozz-x)
- [x] Mesclado na `develop` (PR 3 e PR 5)
- **Critério de aceite:** o app de Zeninn (#032) monta a linha do tempo só com essa rota

---

## Entrega 14/12

### [x] #044 — [QA] Carteira da demo 🟡
`priority: critical` · `dia: 11/12` · **0,25 dia** · **dados e API fechados em 12/12; FALTA o e2e no app (Zeninn), ainda não feito**
- [x] Escolher a carteira da demo e registrar o endereço em [`docs/demo-wallet.json`](../demo-wallet.json). Só o endereço público: o ChainTax nunca precisa da chave privada
- [x] Conferido em 11/12: a API local, com RPC com chave, responde `200` para ela, e a leitura direta da devnet mostra a carteira só com SOL de teste e sem trocas. **A carteira ainda não tem histórico de demo**
- [x] **Transações da demo na devnet feitas em 12/12** pelo Jeiel, com as próprias chaves: USDC da Circle, troca de 1 SOL por 10 USDC e um token fora da lista (`7anyYQPSKGXxXRdoVCpyhomuceTz5ubTEUBimudKEiis`). As assinaturas estão em [`api/testdata/devnet-demo/manifest.json`](../../api/testdata/devnet-demo/manifest.json) e no PR #46
- [x] **Transferência do Circuit Breaker para a carteira da demo feita em 12/12** (`5RANzouWfFi88aPfr2dGcsj2T5PKfbtvXEgTNoWhwEwJNFMWHQhKpPuUsoR1pzgnZEihvzGSmFKRUsYQD7QC6kMT`, 0,01 SOL) e conferida com `verify-bundle -online -page`: `proven`. Gravada em `api/testdata/devnet-demo-cb/`
- [x] 12/12: a carteira da demo passou a ser `3iFKAQv2iiFH9u16qxqs9gaQmJz1pHBeMSc94GbyfVKe`, criada pelo Jeiel, porque a chave do endereço anterior (`3jpe…`) circulou em um chat. O histórico real do endereço anterior continua nas fixtures de teste já gravadas
- [x] Ferramentas prontas (12/12, ainda sem transação real): `tools/demo-wallet` (preparar, assinar, enviar e conferir na devnet; recusa qualquer rede que não seja a devnet), `api/cmd/capture-fixtures` (grava as fixtures reais) e `verify-bundle -page` (só marca `proven` com a âncora na rede, a transferência confirmada e no histórico da carteira). Passo a passo em [`docs/demo-wallet-runbook.md`](../demo-wallet-runbook.md)
- **Critério de aceite:** o endereço está registrado no repositório, tem as transações acima na devnet e todos testam com ele. A demo roda só na devnet (decisão de 12/12/2026)

### [ ] #011 — [BACKEND] Leitura da Solana por RPC 🟡
`priority: critical` · `dia: 11/12` · dep: #010 · **0,5 dia restante**
- [x] `getSignaturesForAddress` com paginação e `getTransaction` com `maxSupportedTransactionVersion: 1` e `encoding: jsonParsed`
- [x] Guardar cada resposta bruta com SHA-256; a URL do RPC nunca vai para log
- [x] No máximo 20 transações por página, tempo limite e novas tentativas respeitando o `Retry-After` do `429`
- [x] Informar o período realmente coberto
- [x] Testes com respostas gravadas, sem rede
- [x] `getTokenAccountsByOwner` e eliminação de duplicadas (cursor com âncora por conta; medição em [`docs/spike-rpc.md`](../spike-rpc.md))
- [x] Fixtures reais gravadas da carteira da demo em 12/12 (`api/testdata/devnet-demo/`, 4 transações, o replay confere; `TestRecordedDevnetFixtures` passa)
- **Critério de aceite:** a primeira página da carteira da demo é lida sem erro, e importar duas vezes não duplica nada

### [ ] #018 — [DEVOPS] Publicar a API *(obrigatória desde 12/12: o APK usa a API da VM, pela Cloudflare)*
`priority: critical` · `dia: 13/12` · dep: #013 · **0,5 dia restante**
- [x] Imagem multi-stage e guia de deploy com as rotas, os erros e as variáveis da v1
- [x] Limite simples de requisições, para a chave da CoinGecko não se esgotar
- [x] URL do RPC só em HTTPS (`http://` só para loopback), a porta só é anunciada depois de aberta e `HEAD` na rota de saúde, para monitor de uptime *(revisão de 11/12, Santozz-x)*
- [x] `npm run smoke:api -- <url> [carteira]` confere a API publicada: HTTPS, saúde, formato dos erros e uma página de eventos
- [ ] **RPC com chave, também para a demo local.** O RPC público devolve `429` (e `403` para clientes Go nesta máquina); com ele a API responde `502` com frequência. A URL com a chave (RPC da devnet) vai só no `.env` local (ignorado pelo Git) em `SOLANA_DEVNET_RPC_URL`. **Esta linha não é opcional**
- [ ] **Host decidido em 12/12: uma VM do time com `cloudflared` na frente.** Subir a API na VM com os segredos (chave da CoinGecko, URL do RPC de devnet) só no `.env` da VM; a API escuta só em `127.0.0.1` (`CHAINTAX_API_ADDR=127.0.0.1:8080`) e `CHAINTAX_SOLANA_NETWORK=devnet`
- [ ] **URL fixa:** túnel **nomeado** da Cloudflare com um domínio do time (o túnel rápido muda de URL a cada reinício e a URL fica no APK). **Falta definir o domínio**
- [ ] `CHAINTAX_TRUSTED_PROXY_HEADER=CF-Connecting-IP`, senão o limite por IP vê todo mundo como `127.0.0.1`
- [ ] API e `cloudflared` como serviços que sobem no boot da VM; escrever a seção Linux em [`docs/DEPLOY.md`](../DEPLOY.md) (hoje só cobre Windows e o túnel rápido)
- [ ] Passar a URL pública para o app (`EXPO_PUBLIC_CHAINTAX_API_URL`, no ambiente `preview` do EAS, antes de gerar o APK) e conferir com `npm run smoke:api -- <url> <carteira da demo>`
- [ ] Manter a VM e o túnel no ar até o resultado (22/12). A entrega continua reproduzível sem a VM (#045)
- [ ] Conferir se o log de acesso da VM e do `cloudflared` grava o endereço da carteira, que vai no caminho da URL
- **Critério de aceite da entrega:** `npm run api` com RPC com chave responde a carteira da demo e o app (celular na mesma rede, ou emulador) a consulta. **Agora obrigatório:** o app (APK) no celular, fora da rede de casa, consulta a API publicada

### [ ] #045 — [QA] Integração e teste como juiz *(com Zeninn e Santozz-x)*
`priority: critical` · `dia: 13/12` · dep: #044, #035 (Santozz-x) · **1 dia**
- [ ] Carteira da demo de ponta a ponta, na API local (`npm run api`), num aparelho ou navegador limpo
- [ ] **Entrega reproduzível mesmo sem a VM:** o Quick start do README leva do zero à demo numa máquina limpa; vídeo da demo gravado; o modo de dados de exemplo funciona sem API e rotula cada tela. A VM é o caminho do APK; este é o plano B se ela cair *(sem estimativa ainda)*
- **Critério de aceite:** funciona só com o que o README manda fazer

### [ ] #043 — [DEVOPS] Entrega na `main`
`priority: critical` · `dia: 13/12` · dep: #045 · **0,5 dia**
- [ ] `release/<versão>` a partir da `develop`, mesclada na `main` (a branch que o avaliador vê) e na `develop`
- [ ] Procurar chaves no repositório e no histórico antes de enviar
- **Critério de aceite:** a `main` tem o código entregue, a licença e o CI verde

**Se atrasar, cortar nesta ordem:** a segunda página em diante, o `getTokenAccountsByOwner` da #011, a classificação de pagamento/saída e taxa (viram "não classificado") e o apoio na #039. **Não cortar:** o limite de requisições, a entrega rodar localmente do zero, o hash das respostas brutas e o "não classificado" fora dos totais.

---

## Depois da entrega (backlog)

### [x] #002 — [DECISÃO] Onde fica o livro-razão
`priority: high` · **0,5 dia**
- [x] Sem persistência, servidor ou aparelho; o que a API guarda sobre endereços e por quanto tempo: livro no aparelho, API sela e verifica sem guardar, brutos e logs por até 30 dias
- [x] Registrar em `docs/README.md` e atualizar a seção de privacidade do README

### [x] #012b — [BACKEND] Casos especiais de eventos
`priority: high` · dep: #012 · **1,5 dia**
- [x] Aluguel de conta, wrap/unwrap de SOL, taxa de transação falha, troca com vários saltos, depósito de liquidez: fixture sintética para cada um, sem ganho ou perda indevidos (RF-03); `excluded_reason` em [`api-v1.md`](../api-v1.md)
- Fixtures reais desses casos dependem da carteira da demo (#044)

### [x] #014 — [BACKEND] Livro-razão com registros encadeados
`priority: high` · dep: #002 · **2 dias**
- [x] Envelope único, JCS (RFC 8785) + SHA-256 + `prev_hash`, só de anexar ([`docs/ledger.md`](../ledger.md))
- [x] Teste: alterar um campo quebra o hash e é detectado
- Onde o livro fica e quais registros entram nele vêm da #002 e da #017; o pacote não depende disso

### [x] #017 — [BACKEND] Perguntas e respostas
`priority: high` · dep: #014, #016 (Santozz-x) · **2,5 dias**
- [x] Hipóteses plausíveis, fila ordenada pelo quanto cada resposta estreita a faixa, resposta selada no livro ([`docs/questions.md`](../questions.md); `POST /v1/answers` e `POST /v1/ledger/verify`)
- A fila de uma carteira na API e a tela de perguntas dependem do motor de custo ligado ao histórico inteiro (#016) e do app (Zeninn)

### [ ] #020 — [INTEGRATION] Pacote de evidência do Circuit Breaker (fluxo A) 🔒
`priority: medium` · dep: #014, exemplo real de pacote · **3 dias**
- [x] Pacote real: `cbctl export` no Circuit Breaker (PR 1 de `Santozz-x/circuit-breaker`), exportado do banco de amostras de uma execução real na devnet
- [x] Verificador próprio, no formato real `cb-evidence/1`; o que bate **online** e está no histórico da carteira vira Comprovado, o que não confere aparece e nunca some ([`docs/circuit-breaker.md`](../circuit-breaker.md)). Verificado em 12/12 contra a devnet pública
- [ ] Ligar o verificador ao app e à API (a API ainda não lê pacotes; `proven` está fora do contrato v1)

**Passaram para Santozz-x em 11/12:** #015 (replay), #016 (lotes e resultado em faixa) e #019 (proteções da API).

---

## Resumo de carga

| Bloco | Issues | Dias·dev |
|---|---|---|
| Entrega 14/12 (o que falta) | ~~#044~~ (fechada em 12/12), ajustes do PR #3, #011, #045, #043 (a #018 voltou a ser obrigatória em 12/12: a VM com a Cloudflare) | 0,25 + 0,25 + 0,5 + 1 + 0,5 = **2,5** |
| Depois da entrega | #002, #012b, #014, #017, #020 | 0,5 + 1,5 + 2 + 2,5 + 3 = 9,5 |

**A conta fecha:** são 2,5 dias·dev para os 3 dias até o congelamento, com o 0,5 que sobrou da #018 reservado para a entrega reproduzível (README, vídeo e modo de dados de exemplo), que ainda não tem estimativa.

**Quem depende de Wallace:** Santozz-x precisa do PR #3 mesclado hoje (#010 e #013); todos precisam da carteira da demo (#044) hoje; Zeninn e Santozz-x precisam da API rodando em localhost, com RPC com chave, em 12/12 para a integração.

**Dependências que travam Wallace:** a revisão do PR #3 (Santozz-x) hoje, e a #035 (Santozz-x) em 12/12 para a integração de 13/12.
