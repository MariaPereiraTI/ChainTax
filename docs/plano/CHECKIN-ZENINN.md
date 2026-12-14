# Check-in — Issues atribuídas a Zeninn

> **Revisado em 11/12/2026:** Santozz-x (backend) entrou no time e assumiu o serviço de preços (#033, #035, #033b, #034); ver [CHECKIN-SANTOZZ.md](CHECKIN-SANTOZZ.md#redistribuição-de-1112). Revisão anterior, de 09/12, em [REVISAO-2026-12-09.md](REVISAO-2026-12-09.md). **A trilha e a plataforma ainda precisam de decisão.**

**Fonte:** README, [`docs/06-chaintax-documento-tecnico.md`](../06-chaintax-documento-tecnico.md) e as decisões em [`docs/README.md`](../README.md) (app mobile, API em Go, USD). Plano criado em 09/12/2026.
**Prazo:** entrega em **14/12/2026**. As funcionalidades congelam no fim de **13/12**; o dia 14 fica para README, vídeo e envio.
**Divisão:** Zeninn fica com o **app mobile** e o **envio**. Wallace fica com a **leitura da Solana e a publicação da API** ([CHECKIN-WALLACE.md](CHECKIN-WALLACE.md)). Santozz-x fica com o **backend de preços** ([CHECKIN-SANTOZZ.md](CHECKIN-SANTOZZ.md)).
**Estimativas:** todas são **[estimativa]**. O cronograma é apertado e não tem folga.
**Legenda:** 🟡 em andamento · 🟢 próxima/desbloqueada · ⬜ não iniciada · 🔒 bloqueada (decisão ou dependência)

---

## ⚠️ Urgente (hoje, 11/12)

- [x] **Passar a chave da CoinGecko a Santozz-x e a Wallace por canal privado** (entregue em 11/12) (nunca por issue, PR ou chat público). Cada um guarda a chave só no `.env` local; Wallace também a coloca nas variáveis de ambiente do host (#018).
- [x] ~~Revisar o PR #3 de Wallace~~: a revisão passou para Santozz-x em 11/12.
- [x] ~~Decidir a trilha e a plataforma.~~ Decidido em 11/12 por Zeninn: o app React Native vale como nativo, então a entrega é o app Android (sem versão web). A #041 deixa de valer.

## Padrões obrigatórios

Os mesmos de Wallace (detalhes em [CHECKIN-WALLACE.md](CHECKIN-WALLACE.md#padrões-obrigatórios)):
- **GitFlow:** cada issue em `feature/<issue>-<descricao-curta>` a partir da `develop`, de volta por pull request; a `main` só recebe `release/*` e `hotfix/*`.
- **Commits em inglês**, no padrão Conventional Commits; pull requests também em inglês.
- **Código em inglês, com clean code:** nomes, comentários, mensagens de erro e de log em inglês; funções pequenas e nomes descritivos; nada de número mágico; erros sempre tratados; ESLint, `tsc` e `gofmt` sem avisos; testes junto com cada funcionalidade.

---

## Cronograma até a entrega

| Dia | Zeninn | Depende de |
|---|---|---|
| 09–10/12 | ✅ #003 contrato da API · #000b CI · #030 + #031 estrutura do app e tela de endereço (PR #4, validado no celular) | — |
| 11/12 (sex) | Chave para o time · decisão de plataforma · #032 linha do tempo (início, com dados de exemplo) | — |
| 12/12 (sáb) | #032 (fim, com a API real) · #017 tela de perguntas (feita) · #041 (cancelada, a entrega é o app Android) · #040 APK · #042 se o fluxo principal rodar ao meio-dia | #013 (Wallace), #035 (Santozz-x), #018 (Santozz-x) |
| 13/12 (dom) | #045 integração e teste como juiz *(com Wallace e Santozz-x)*. **Congelamento no fim do dia** | #035, #018 |
| 14/12 (seg) | #039 README, screenshots, vídeo e envio *(com apoio do time)* | tudo acima |

---

## ✅ Concluído

### [x] #000 — [DEVOPS] Ambiente de desenvolvimento
- [x] Expo SDK 58 + TypeScript + Expo Router + Tailwind CSS 4 (Uniwind)
- [x] Esqueleto da API em Go com `GET /v1/health`
- [x] `npm run check` (lint, tipos e testes do app e da API) e guia [rodar-no-celular.md](../rodar-no-celular.md)
- [x] Repositório no GitHub (`main`), commit `af3e166`

### [x] #000b — [CHORE] Correções da revisão do repositório
- [x] LICENSE MIT + NOTICE, CI, README e documento técnico alinhados, API lendo o `.env`, limpeza de dependências
- [x] Commitado na `develop` pelo GitFlow, com o CI passando

### [x] #003 — [DOCS] Contrato da API v1 *(revisado por Wallace)*
- [x] `docs/api-v1.md` + tipos TypeScript no app, mesclado no PR #2
- [x] Wallace implementou a #013 só com o documento (PR #3)

### [x] #030 — [FRONT] Estrutura do app
- [x] Rotas com Expo Router: entrada do endereço → linha do tempo
- [x] Cores dos selos (Referência / Sem preço) e modo escuro com Tailwind
- [x] Cliente HTTP usando `EXPO_PUBLIC_CHAINTAX_API_URL`, com tempo limite e estados de carregando, erro e vazio
- [x] Rodapé "Data provided by CoinGecko" com link em toda tela que mostra preço
- [x] Validado no celular pelo Expo Go em 11/12 (Samsung A15, Android 16); corrigido o corte de texto em `font-semibold` com o utilitário `font-strong`
- [x] Dados de exemplo: `EXPO_PUBLIC_CHAINTAX_SAMPLE_DATA=true` mostra dados sintéticos, com uma faixa "Sample data" na tela
- Mesclado no PR #4

### [x] #031 — [FRONT] Tela de entrada do endereço
- [x] Campo com colar e validação de endereço Solana (base58, 32 bytes), com mensagem de erro clara
- [x] Aviso de que o app só lê a carteira e nunca pede chave privada
- Mesclado no PR #4

---

## Entrega 14/12

### [ ] #032 — [FRONT] Linha do tempo mensal com selos 🟡
`priority: critical` · `dias: 11–12/12` · dep: #013 (Wallace), #035 (Santozz-x) · **1 dia**
- [x] Eventos agrupados por mês (no fuso do celular, datas em inglês como o resto da interface): tipo, ativo, quantidade, valor em USD e selo; Sem preço mostra o motivo. Transações sem horário ficam em "Unknown date"
- [x] Eventos "não classificados" numa seção própria, no fim, fora de qualquer total
- [x] Período coberto pela leitura no topo da lista
- [x] Carregar as páginas seguintes pelo `next_cursor`, sem duplicar, com "Try again" e respeitando o `Retry-After`
- [x] Tratar um valor fora do formato decimal sem fechar o app (mostrar só aquele valor como indisponível)
- [x] Validado no celular com os dados de exemplo (duas páginas) em 11/12
- [x] Testado em 11/12 no celular com a API local (`npm run api`) e uma carteira pública: preços reais com selo Referência, "Sem preço" para token fora da lista, paginação pelo `next_cursor`
- [ ] Repetir com a carteira da demo (a #044 está fechada: ver o adendo no fim deste arquivo) e com a API publicada na VM (a #018 é obrigatória desde 12/12)
- [x] Endereço da carteira da demo criado em 11/12 e registrado em `docs/demo-wallet.json` (`3jpeiA5Lws9cmnUeTh9DnuHomBk8KGdAtqL1sdQ6oBb3`); a chave secreta fica fora do repositório. **Atualização de 12/12:** a demo passou a ser `3iFKAQv2iiFH9u16qxqs9gaQmJz1pHBeMSc94GbyfVKe` (a chave do endereço anterior circulou) e a #044 está fechada, com swap, USDC e token fora da lista reais na devnet. A demo roda só na devnet; o app precisa mostrar a rede em cada tela
- [x] Aviso quando `page.unavailable_count` ou `page.failed_decode_count` for maior que 0: soma as páginas carregadas e diz que essas transações não aparecem nem entram em total. Validado no celular com os dados de exemplo em 11/12 (PR da branch `feature/032b-unreadable-transactions-notice`)
- ⚠️ Achados do teste real (para Wallace e Santozz-x): uma página de 20 transações levou de 20 a 25 s, e parte dos preços voltou `source_unavailable` (a primeira chamada deu timeout na CoinGecko). Precisa ficar bem mais rápida antes da demo
- [x] Primeira página mais rápida (#046): o app pede 8 transações por página em vez de 20 e mostra um esqueleto no formato da lista enquanto carrega. Testado em 11/12 no celular com a API local: primeira página em menos de 1 s com o cache da API quente; uma segunda página fria ainda levou cerca de 20 s na API (PR da branch `feature/046-fast-first-page`)
- **Critério de aceite:** a carteira da demo aparece inteira e sem travar o celular

### [x] #017 — [FRONT] Tela de perguntas *(a API é de Wallace)*
`priority: high` · dep: #016 (Santozz-x), #017 da API (Wallace) · feito em 12/12 (PR da branch `feature/017-questions-screen`)
- [x] Na carteira, o bloco "Answer questions" aparece quando há recebimentos que entram nos totais e abre a tela `questions/[address]`
- [x] A tela lê o histórico inteiro, chama `POST /v1/costing` e lista um cartão por recebimento, com valor, hora, preço de mercado na chegada e três respostas: paguei ou ganhei, foi de graça, não sei (a pergunta continua aberta)
- [x] Cada resposta vai para `POST /v1/answers`; o app guarda a cadeia no aparelho (`expo-file-system`) e manda o último `record_hash` como o próximo `prev_hash`. Uma resposta nova ao mesmo recebimento substitui a anterior sem apagá-la. Um arquivo que não é uma cadeia válida é avisado e nunca sobrescrito
- [x] Testado em 12/12 no celular com a API local em devnet: a tela lista os 2 recebimentos de 5 SOL da carteira da demo, a resposta é selada e continua marcada depois de sair e voltar. O teste achou que `/v1/costing` passou a exigir `network` (#44); o app agora o envia
- [x] Frase na folha "Why this number?" para preço da devnet: "mainnet price of the same asset, not a trade price" (PR #43, #047)
- [x] Testado em 13/12 no celular com o token **sem preço** `7anyY…`: a tela de perguntas diz "No market price when it arrived" e deixa responder
- [x] O resultado em faixa saiu na #036 (ver abaixo); a ordem da fila vem da API
- **Critério de aceite:** responder uma pergunta da carteira da demo e ver a resposta guardada no aparelho

### [ ] #045 — [QA] Integração e teste como juiz *(com Wallace e Santozz-x)*
`priority: critical` · `dia: 13/12` · dep: #035 (Santozz-x), #018 (Santozz-x) · **1 dia**
- [ ] Carteira da demo de ponta a ponta, na API publicada, num aparelho ou navegador limpo
- **Critério de aceite:** funciona só com o que o README manda fazer

### [ ] #039 — [DOCS] README final, screenshots, vídeo e envio *(owner Zeninn, apoio de Wallace e Santozz-x)*
`priority: critical` · `dia: 14/12` · dep: tudo acima · **0,5 a 1 dia**
- [x] Trocar os `TODO` do README pelo estado real e marcar como planejado tudo o que ficou para depois: feito em 11/12 (branch `docs/039-readme`): status do app, seções da CoinGecko e da Solana, instalação no Android, testes, link do Circuit Breaker. A cadeia até a resposta bruta, o resultado em faixa e a fila de perguntas estão como planejados
- [ ] Restam 3 `TODO` no README, só para o envio: screenshots, link do APK e link do vídeo
- [x] Reler o README contra o código, feito em 12/12 (branch `docs/039-readme-reread`): resumo do estado de hoje com a tela de perguntas, tabela de variáveis no lugar da cópia do `.env.example` (que tinha se desviado), tabela da API com `costing`, `answers` e `ledger/verify`, controles de segurança que já existem, e dois trechos que diziam mais do que o código faz (tabelas de lookup e swap em vários saltos). Falta reler de novo depois da escolha entre os caminhos A e B da #040, que muda a seção "Install on Android"
- [ ] 2 a 4 screenshots, link do APK (depende de gerar o build, #040) e vídeo de 3 minutos acessível sem login
- [ ] Envio no formulário do hackathon
- **Critério de aceite:** um avaliador entende e roda o projeto só com o README

### ~~#041 — [FRONT] Versão web publicada~~ *(cancelada em 11/12: a decisão foi entregar o app React Native)*
`priority: critical` · `dia: 12/12` · dep: #030, #018 (Santozz-x) · **0,5 dia**
- [ ] Gerar e publicar a versão web do app (o `expo export` para web já funciona; revisar `web.output` no `app.json`)
- [ ] CORS na API liberando só a origem da versão web (combinar com Wallace)
- **Critério de aceite:** o link abre num navegador limpo e mostra a linha do tempo da carteira da demo

### Só entra se o fluxo principal estiver rodando em 12/12 ao meio-dia

### [x] #042 — [FRONT] "Por que este número?" (versão curta) 🟡
`priority: high` · dep: #035 (Santozz-x) · **0,5 dia** · feito em 11/12, em revisão no PR da branch `feature/042-why-this-number`
- [x] Ao tocar num valor (a perna inteira ou a taxa de rede), abre uma folha com o valor, a faixa, o selo e uma frase de veredito; fonte, vela, distância, requisição, hora da consulta e hash vêm do claim da API e ficam recolhidos em "Show technical details"
- [x] Sem preço: explica o motivo e que o movimento não entra em nenhum total
- [x] Campo malformado aparece como "unavailable" sem esconder o resto; testado no celular com os dados de exemplo
- [ ] Resposta bruta inteira: a API v1 só devolve o hash dela, sem rota para buscar o conteúdo (fica para a #037, com Santozz-x)
- [x] Folha conferida em 13/12 com a API local (devnet) e a carteira da demo; falta repetir na API publicada (#018)
- Polimento de design da lista e da folha feito junto (alvo de toque de 44 pt, hierarquia dos valores, ritmo 4/8)

**Se atrasar, cortar nesta ordem:** #042, o agrupamento por mês e a paginação da #032, e o modo escuro. **Não cortar:** o selo de prova, a faixa do candle, o Sem preço honesto e a atribuição à CoinGecko.

---

## Depois da entrega (backlog)

### [ ] #036 — [FRONT] Resultado em faixa e fila de perguntas 🟡
`priority: high` · dep: #016 (Santozz-x), #017 (Wallace) · **2,5 dias**
- [x] "Resultado: entre $X e $Y" e quanto da faixa vem de cada operação (tela `result/[address]`, feita em 12/12; testada no celular com a carteira da demo nova `3iFKAQ…yfVKe`: -$0,36 a $58,13 sem respostas; com 2 recebimentos respondidos "de graça", FIFO $57,77 a $58,13 e custo médio $28,70 a $58,13)
- [x] Responder (inclusive "não sei") recalcula: o resultado refaz a conta ao voltar à tela
- [ ] Dizer na tela de perguntas por que a fila está nessa ordem (a API já ordena)
- [x] Comparação FIFO × custo médio como fato, nunca como recomendação

### [ ] #037 — [FRONT] "Por que este número?"
`priority: high` · dep: #014 (Wallace), #036 · **2 dias**
- [ ] De qualquer valor: resultado → lote → operação → preço → resposta bruta → hash
- [ ] **A API já tem a rota da resposta bruta (#037b):** `GET /v1/raw/{hash}` devolve o corpo guardado de um `raw_hash` (de `transactions[].raw_hash`, `price.raw_hash` ou `pools[].raw_hash`) depois de conferir o SHA-256. Contrato em [`docs/api-v1.md`](../api-v1.md). `404` quer dizer que a resposta não está mais guardada: o app mostra o hash e diz isso, sem inventar o corpo
- [ ] Link para o explorador Solana só por clique explícito

### [x] #038 — [FEATURE] Pacote do contador
`priority: medium` · dep: #014 (Wallace), #015 (Santozz-x), #036 · **2 dias**
- [x] CSV + metodologia + respostas brutas com hash + respostas do usuário, exportado pelo app (botão "Export for your accountant" na tela de resultado, 13/12; o ZIP gerado pela API com as páginas que o app guarda saiu com `replay` 0 e `verify-ledger` 0 na carteira da demo)
- [ ] **A API já monta o pacote (#038b):** `POST /v1/export` com `method`, `network`, `pages` (as páginas **exatamente como a API serviu**, de uma só carteira) e `records` (a cadeia do livro). Responde um ZIP (`application/zip`); o app o salva ou compartilha. Diferente do `/v1/costing`, que recebe só as transações. Contrato em [`docs/api-v1.md`](../api-v1.md)

### [ ] #040 — [DEVOPS] Build distribuível do app
`priority: medium` · dep: #030 · **1,5 dia**
- [x] Ícone e splash próprios (atualizar o `NOTICE`), `android.package` e `ios.bundleIdentifier` (`com.chaintax.app`), perfil `preview` no `eas.json` para APK. Configurado em 11/12 (PR da branch `feature/040-android-build`)
- [ ] **Gerar o APK ainda não foi feito.** Falta o login na Expo (`eas login`) e rodar `eas build -p android --profile preview`
- [ ] Definir `EXPO_PUBLIC_CHAINTAX_API_URL` no ambiente `preview` do EAS quando a API estiver publicada (#018); sem isso o app instalado diz que a API não está configurada
- [ ] Confirmar o nome do pacote `com.chaintax.app` antes do primeiro build (trocar depois cria outro app no aparelho)
- [x] **Decidido em 12/12: caminho A.** A API roda numa VM do time e a Cloudflare expõe com HTTPS (túnel nomeado, URL fixa; a #018 voltou a ser obrigatória, ver `CHECKIN-SANTOZZ.md`). O APK usa essa URL. O caminho B (tudo local, Expo Go) fica como plano B e o README continua dizendo como rodar assim
- [ ] **Depende da #018:** o `eas build` só sai depois de existir a URL fixa da API, porque ela fica gravada no APK. Se a URL mudar, o APK precisa ser gerado de novo

**Passaram para Santozz-x em 11/12:** #033 (serviço de preço CoinGecko), #035 (preço nos eventos), #033b (tokens fora de SOL, USDC e USDT) e #034 (tokens de cauda longa).

---

## Resumo de carga

| Bloco | Issues | Dias·dev |
|---|---|---|
| Entrega 14/12 (o que falta) | urgentes de hoje, #032, #045, #039 | 0,25 + 1 + 1 + 1 = **3,25** |
| Versão web | #041 (cancelada em 11/12) | 0 |
| Só se sobrar tempo | #042 (feita, falta o PR e a conferência com a API real) | 0,5 |
| Depois da entrega | #036, #037, #038 (a #040 passou para a entrega: o APK é o app que o avaliador instala) | 2,5 + 2 + 2 = 6,5 |

**Dependências que travam Zeninn:** #013 e #035 já estão na `develop` (PRs #5 e #9). A #044 (carteira da demo) está fechada: falta o seu teste no celular (adendo no fim) para fechar a #032. A #018 (API publicada) é opcional.

**Quem depende de Zeninn:** ninguém está travado por Zeninn hoje (a chave da CoinGecko foi entregue em 11/12).

## Adendo (12/12/2026): teste de ponta a ponta da #044 no app

> **O que falta da #044 é exatamente o e2e no app, e ele não foi feito.** Nenhum teste foi aberto no celular com a carteira da demo: o que existe são testes de máquina (API, fixtures, `verify-bundle`). A #044 só vale como entregue para a demo depois que este teste for feito e registrado aqui.

A #044 está fechada do lado da API e dos dados: a carteira da demo tem histórico real na devnet e as fixtures estão gravadas. **Falta o teste no celular com essa carteira, e esse é seu.** Nada aqui exige chave: o app só lê.

**Carteira da demo:** `3iFKAQv2iiFH9u16qxqs9gaQmJz1pHBeMSc94GbyfVKe` (devnet). O endereço anterior (`3jpe…`) deixou de ser a demo: a chave dele circulou em um chat.

**Como rodar**
1. `CHAINTAX_SOLANA_NETWORK=devnet npm run api` (RPC de devnet no `.env`) e `EXPO_PUBLIC_CHAINTAX_API_URL` apontando para a API local, **sem** `EXPO_PUBLIC_CHAINTAX_SAMPLE_DATA`. Faça uma vez assim e, quando a VM estiver no ar, **repita contra a URL pública** (é o que o APK usa).
2. Abra o app e cole o endereço acima. O app deve mostrar a rede **devnet** em cada tela e recusar se a API disser outra rede.

**O que deve aparecer (5 transações reais)**
- **Swap:** saem 1 SOL e entram 10 USDC. O USDC aparece como USDC.
- **Token fora da lista** (mint `7anyYQPSKGXxXRdoVCpyhomuceTz5ubTEUBimudKEiis`, 1.000 unidades): recebimento **sem preço** (`Sem preço`).
- **Recebimentos de SOL:** dois de 5 SOL do faucet e um de 0,01 SOL vindo do Circuit Breaker (`5RANzouW…`). Os preços de referência dizem que o valor é o preço da mainnet do mesmo ativo, não de negociação. O recebimento mais novo pode estar sem preço até a vela da hora fechar.
- **Perguntas (#017):** os recebimentos que entram nos totais viram perguntas. Responda uma e veja a resposta ficar no aparelho.
- **Folha (#032):** confira a folha com os mesmos dados.

**Resultado do e2e (13/12, Samsung A15, Expo Go, API local em devnet): PASSOU contra a API local; FALTA repetir contra a URL pública da VM.**
- Linha do tempo: as 5 transações aparecem, o selo "Solana devnet" está em cada tela, "Covering Dec 12, 2026 … This is the full history" e "No older transactions".
- Swap: −1 SOL (≈ $57.92, faixa $57.77–$58.13) e +10 USDC (≈ $10.00), mais a taxa de rede; o USDC aparece como USDC.
- Token fora da lista: `+1,000 7any…Eiis`, selo "No price", motivo "Asset not supported yet".
- Recebimentos de SOL: dois de +5 SOL (≈ $289.58) e +0,01 SOL (≈ $0.58, vindo do Circuit Breaker), todos com selo Reference.
- Perguntas (#017): 4 recebimentos viram perguntas; o token mostra "No market price when it arrived"; a resposta fica no aparelho.
- Resultado (#036): −$0,36 a $58,13 sem respostas; com 2 respostas "free", FIFO $57,77 a $58,13 e custo médio $28,70 a $58,13.
- "Por que este número?" (#037): a venda de 1 SOL abre os 4 passos e as duas respostas guardadas (6285 e 178 bytes) conferem o hash no aparelho.
- Sem capturas de tela neste arquivo (nenhuma tela do teste mostra chave ou URL de RPC; as imagens ficam fora do repositório).

**O que registrar neste arquivo** (marque os itens acima que fecham a #032 e a #018): o que passou, o que não passou, e uma captura de tela de cada tela. **Nenhuma captura pode mostrar chave, URL de RPC com chave ou o `.env`.** Se algo falhar, anote a tela e o passo, e não conserte no escuro.

Os testes de máquina que já passam (não substituem o seu): `TestRecordedDevnetFixtures` e `cmd/verify-bundle/recorded_test.go`. Passo a passo da carteira: [`docs/demo-wallet-runbook.md`](../demo-wallet-runbook.md).
