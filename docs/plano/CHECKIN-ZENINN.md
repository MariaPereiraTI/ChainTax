# Check-in — Issues atribuídas a Zeninn

> **Revisado em 09/12/2026.** O motivo de cada mudança e as medições estão em [REVISAO-2026-12-09.md](REVISAO-2026-12-09.md). **A trilha e a plataforma ainda precisam de decisão.**

**Fonte:** README, [`docs/06-chaintax-documento-tecnico.md`](../06-chaintax-documento-tecnico.md) e as decisões em [`docs/README.md`](../README.md) (app mobile, API em Go, USD). Plano criado em 09/12/2026.
**Prazo:** entrega em **14/12/2026**. As funcionalidades congelam no fim de **13/12**; o dia 14 fica para README, vídeo e envio.
**Divisão:** Zeninn fica com o **app mobile** e o **serviço de preços (CoinGecko)** da API. Wallace fica com a **leitura da Solana e a publicação da API** ([CHECKIN-WALLACE.md](CHECKIN-WALLACE.md)). Da noite de 09/12 até o envio cabem uns 5,5 dias para cada um, menos do que o plano pede (ver o resumo de carga).
**Estimativas:** todas são **[estimativa]**. O cronograma é apertado e não tem folga.
**Legenda:** 🟡 em andamento · 🟢 próxima/desbloqueada · ⬜ não iniciada · 🔒 bloqueada (decisão ou dependência)

---

## ⚠️ Urgente (hoje, 09/12)

- [ ] **Confirmar a chave da CoinGecko (plano Analyst).** Antes de pedir uma nova, ver se o time já tem a chave do hackathon e se ela serve para a ChainTax (a regra é não pedir várias). O formulário fecha em 12/12, às 23:59 UTC, e a #033 precisa da chave em 11/12. Guarde a chave só no `.env` local e no host da API, nunca no repositório. Enquanto ela não chega, desenvolva com respostas gravadas.
- [ ] **Escrever o contrato da API (#003)**: ele destrava o Wallace.
- [ ] **Decidir a trilha e a plataforma.** O listing da Consumer Apps manda app Android nativo para a Seeker Mobile Apps. Perguntar aos organizadores se um app React Native conta como nativo; na dúvida, entregar a versão web (#041).

## Padrões obrigatórios

Os mesmos do Wallace (detalhes em [CHECKIN-WALLACE.md](CHECKIN-WALLACE.md#padrões-obrigatórios)):
- **GitFlow:** cada issue em `feature/<issue>-<descricao-curta>` a partir da `develop`, de volta por pull request; a `main` só recebe `release/*` e `hotfix/*`.
- **Commits em inglês**, no padrão Conventional Commits; pull requests também em inglês.
- **Código em inglês, com clean code:** nomes, comentários, mensagens de erro e de log em inglês; funções pequenas e nomes descritivos; nada de número mágico; erros sempre tratados; ESLint, `tsc` e `gofmt` sem avisos; testes junto com cada funcionalidade.

---

## Cronograma até a entrega

| Dia | Zeninn | Depende de |
|---|---|---|
| 09/12 (qua) | #003 contrato da API · #000b conferir o CI · decisão de plataforma | — |
| 10/12 (qui) | #030 + #031 estrutura do app e tela de endereço, já chamando a API publicada (sem preço) | #003, #013 em esqueleto (Wallace) |
| 11/12 (sex) | #033 serviço de preço CoinGecko · #041 versão web, se for essa a decisão | chave da CoinGecko, #010 (Wallace) |
| 12/12 (sáb) | #035 preço nos eventos · #032 linha do tempo | #013 (Wallace) |
| 13/12 (dom) | #045 integração e teste como juiz *(com Wallace)*. **Congelamento no fim do dia** | #035, #018 (Wallace) |
| 14/12 (seg) | #039 README, screenshots, vídeo e envio *(com Wallace)* | tudo acima |

---

## ✅ Concluído

### [x] #000 — [DEVOPS] Ambiente de desenvolvimento
- [x] Expo SDK 58 + TypeScript + Expo Router + Tailwind CSS 4 (Uniwind)
- [x] Esqueleto da API em Go com `GET /v1/health`
- [x] `npm run check` (lint, tipos e testes do app e da API) e guia [rodar-no-celular.md](../rodar-no-celular.md)
- [x] Repositório no GitHub (`main`), commit `af3e166`

## 🟡 Em andamento

### [ ] #000b — [CHORE] Correções da revisão do repositório
- [x] LICENSE MIT + NOTICE, CI, README e documento técnico alinhados, API lendo o `.env`, limpeza de dependências
- [x] Commitar na `develop` pelo GitFlow (`feature/repository-review-fixes`)
- [ ] Conferir que o CI passa no primeiro envio

---

## Entrega 14/12

### [ ] #003 — [DOCS] Contrato da API v1 *(owner Zeninn, revisão de Wallace)* 🟢
`priority: critical` · `dia: 09/12` · **0,5 dia**
- [x] Endpoints da entrega: `GET /v1/wallets/{address}/events` (eventos com preço) e `GET /v1/health`
- [x] Paginação por cursor, com no máximo **20 transações por página**: o servidor corta a resposta em 30 s e o RPC público limita as chamadas
- [x] Campos JSON de evento e de claim de preço (`point_usd`, `lo_usd`, `hi_usd`, `distance`, `proof_level`, `raw_hash`, motivo do Sem preço)
- [x] Dinheiro e quantidade sempre como **texto decimal** (ex.: `"12.345000"`), nunca como número de ponto flutuante
- [x] Formato de erro: `400` endereço inválido, `429` com `Retry-After`, `502` falha do RPC. **Sem preço** não é erro: é um campo de cada evento, com o motivo
- [x] Arquivo `docs/api-v1.md` + tipos TypeScript correspondentes no app
- [ ] Revisão do Wallace no pull request
- **Critério de aceite:** Wallace consegue implementar a #013 só olhando esse documento

### [ ] #030 — [FRONT] Estrutura do app
`priority: critical` · `dia: 10/12` · dep: #003 · **0,5 dia**
- [x] Rotas com Expo Router: entrada do endereço → linha do tempo
- [x] Cores dos selos (Referência / Sem preço) e modo escuro com Tailwind
- [x] Cliente HTTP usando `EXPO_PUBLIC_CHAINTAX_API_URL`, com tempo limite e estados de carregando, erro e vazio
- [x] Rodapé "Data provided by CoinGecko" com link em toda tela que mostra preço
- [x] **Validar no celular pelo Expo Go** que o Tailwind funciona (validado em 11/12 num Samsung A15, Android 16; corrigido o corte de texto em `font-semibold` com o utilitário `font-strong`)
- Dados de exemplo: `EXPO_PUBLIC_CHAINTAX_SAMPLE_DATA=true` no `.env` mostra dados sintéticos, com uma faixa "Sample data" na tela, até a API do Wallace estar no ar
- **Critério de aceite:** o app abre no celular e navega com dados falsos rotulados como falsos

### [ ] #031 — [FRONT] Tela de entrada do endereço
`priority: critical` · `dia: 10/12` · dep: #030 · **0,5 dia**
- [x] Campo com colar e validação de endereço Solana (base58, 32 bytes), com mensagem de erro clara
- [x] Aviso de que o app só lê a carteira e nunca pede chave privada
- **Critério de aceite:** endereço inválido nunca chega à API

### [ ] #033 — [BACKEND] Serviço de preço CoinGecko (Go)
`priority: critical` · `dia: 11/12` · dep: chave da CoinGecko, #010 (Wallace) · **1 dia**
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
- [ ] Cada evento devolvido pela API traz o seu claim de preço (ou Sem preço)
- **Critério de aceite:** nenhum valor em USD sai da API sem claim

### [ ] #032 — [FRONT] Linha do tempo mensal com selos
`priority: critical` · `dia: 12/12` · dep: #013 (Wallace), #035 · **1 dia**
- [ ] Eventos agrupados por mês: tipo, ativo, quantidade, valor em USD e selo; Sem preço mostra o motivo
- [ ] Eventos "não classificados" e da quarentena separados e fora de qualquer total
- [ ] Período coberto pela leitura (o RPC pode não ter histórico antigo)
- **Critério de aceite:** a carteira da demo aparece inteira e sem travar o celular

### [ ] #039 — [DOCS] README final, screenshots, vídeo e envio *(owner Zeninn, apoio de Wallace)*
`priority: critical` · `dia: 14/12` · dep: tudo acima · **0,5 a 1 dia**
- [ ] Trocar cada `TODO` do README pelo estado real e marcar como planejado tudo o que ficou para depois
- [ ] 2 a 4 screenshots, link ao vivo (da plataforma decidida) e vídeo de 3 minutos acessível sem login
- [ ] Envio no formulário do hackathon
- **Critério de aceite:** um avaliador entende e roda o projeto só com o README

### [ ] #041 — [FRONT] Versão web publicada *(só se a decisão for web)*
`priority: critical` · `dia: 11/12` · dep: #030, #018 (Wallace) · **0,5 dia**
- [ ] Gerar e publicar a versão web do app (ainda não testado com o Uniwind; revisar `web.output` no `app.json`)
- [ ] CORS na API liberando só a origem da versão web
- **Critério de aceite:** o link abre num navegador limpo e mostra a linha do tempo da carteira da demo

### Só entram se o fluxo principal estiver rodando em 12/12 ao meio-dia

### [ ] #033b — [BACKEND] Preço de token fora de SOL, USDC e USDT
`priority: high` · dep: #033 · **0,5 dia**
- [ ] `/onchain/networks/solana/tokens/{mint}/ohlcv/hour`, rotulado como referência de um único pool (a seleção de pools continua na #034)

### [ ] #042 — [FRONT] "Por que este número?" (versão curta)
`priority: high` · dep: #035 · **0,5 dia**
- [ ] Ao tocar num valor: endpoint, horário do candle, distância, hash e resposta bruta (a #037 continua sendo a cadeia completa)

**Se atrasar, cortar nesta ordem:** #042, #033b, o agrupamento por mês da #032 e o modo escuro. **Não cortar:** o selo de prova, a faixa do candle, o Sem preço honesto e a atribuição à CoinGecko.

---

## Depois da entrega (backlog)

### [ ] #034 — [BACKEND] Preço de tokens de cauda longa (pools onchain)
`priority: high` · dep: #033 · **2,5 dias**
- [ ] Endpoints onchain da CoinGecko (rede `solana`): preço do token, pools, OHLCV e trades
- [ ] Seleção de pool por regra fixa: reserva mínima, volume coerente, descarte de `is_anomalous` e de preço longe da mediana
- [ ] Faixa = mínimo e máximo dos pools aceitos, alargada pela distância no tempo; nenhum pool aceito → Sem preço
- [ ] Testes adversariais: pool manipulado, reserva absurda

### [ ] #036 — [FRONT] Resultado em faixa e fila de perguntas
`priority: high` · dep: #016, #017 (Wallace) · **2,5 dias**
- [ ] "Resultado: entre $X e $Y" e quanto da faixa vem de cada operação
- [ ] Perguntas ordenadas pelo quanto cada resposta estreita a faixa; responder (inclusive "não sei") recalcula
- [ ] Comparação FIFO × custo médio como fato, nunca como recomendação

### [ ] #037 — [FRONT] "Por que este número?"
`priority: high` · dep: #014 (Wallace), #036 · **2 dias**
- [ ] De qualquer valor: resultado → lote → operação → preço → resposta bruta → hash
- [ ] Link para o explorador Solana só por clique explícito

### [ ] #038 — [FEATURE] Pacote do contador
`priority: medium` · dep: #014, #015 (Wallace), #036 · **2 dias**
- [ ] CSV + metodologia + respostas brutas com hash + respostas do usuário, exportado pelo app

### [ ] #040 — [DEVOPS] Build distribuível do app
`priority: medium` · dep: #030 · **1,5 dia**
- [ ] Ícone e splash próprios (atualizar o `NOTICE`), `android.package` e `ios.bundleIdentifier`, APK via EAS Build

---

## Resumo de carga

| Bloco | Issues | Dias·dev |
|---|---|---|
| Entrega 14/12 | #003, #030, #031, #033, #035, #032, #045, #039 | 0,5 + 0,5 + 0,5 + 1 + 0,5 + 1 + 1 + 1 = **6** |
| Se a decisão for web | #041 | **+0,5** |
| Só se sobrar tempo | #033b, #042 | 1 |
| Depois da entrega | #034, #036, #037, #038, #040 | 2,5 + 2,5 + 2 + 2 + 1,5 = 10,5 |

**Dependências de Wallace que travam Zeninn:** #013 em esqueleto e #018 (API publicada) em 10/12 para a #030, #010 (decimal) em 10/12 para a #033, e #013 completa em 12/12 para a #035 e a #032.
