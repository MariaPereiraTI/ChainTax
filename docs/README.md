# Documentos do ChainTax

| Arquivo | O que é | Estado |
|---|---|---|
| [06-chaintax-documento-tecnico.md](06-chaintax-documento-tecnico.md) | Especificação técnica: requisitos, arquitetura, dados, algoritmos, ameaças | Rascunho 0.1, com um aviso no topo sobre o que mudou |
| [05-chaintax-visao-expandida.md](05-chaintax-visao-expandida.md) | Visão do produto e integração com o Circuit Breaker | Teórico, anterior às decisões abaixo |
| [04-chaintax-e-integracao.md](04-chaintax-e-integracao.md) | Primeira proposta v2, com plano de prazo | Parcialmente superado |
| [api-v1.md](api-v1.md) | Contrato da API v1 entre o app e a API (em inglês) | Rascunho para a entrega de 14/12 |
| [rodar-no-celular.md](rodar-no-celular.md) | Como rodar o app no celular com o Expo Go | Atual |
| [plano/CHECKIN-ZENINN.md](plano/CHECKIN-ZENINN.md) | Tarefas de Zeninn: app mobile, revisão e envio | Revisado em 11/12/2026 |
| [plano/CHECKIN-WALLACE.md](plano/CHECKIN-WALLACE.md) | Tarefas de Wallace: Solana, eventos e publicação da API | Revisado em 11/12/2026 |
| [plano/CHECKIN-SANTOZZ.md](plano/CHECKIN-SANTOZZ.md) | Tarefas de Santozz-x: backend de preços (CoinGecko) | Plano de 11/12/2026 |
| [plano/REVISAO-2026-12-09.md](plano/REVISAO-2026-12-09.md) | Revisão do plano: o que mudou, por quê e o que foi medido | 09/12/2026 |

## Decisões que prevalecem

Quando estes documentos discordarem do README, valem estas decisões.

| Data | Decisão |
|---|---|
| 2026-12-08 | O ChainTax é um app mobile em React Native (Expo), com Tailwind e TypeScript |
| 2026-12-08 | O motor é uma API em Go (`api/`), não uma biblioteca local em WebAssembly |
| 2026-12-09 | A moeda é USD, sem regra de nenhum país no código |
| 2026-12-09 | Licença MIT |
| 2026-12-09 | Entrega em 14/12/2026; funcionalidades congeladas no fim de 13/12. Circuit Breaker, faixas, perguntas e livro-razão ficam para depois |
| 2026-12-09 | GitFlow (`main`, `develop`, `feature/*`, `release/*`, `hotfix/*`), com código e commits em inglês |

Ainda em aberto: a trilha e a plataforma da entrega (app ou web), onde o livro-razão fica (servidor ou aparelho), autenticação e limite de requisições da API, e a retenção de endereços de carteira.

## Arquivos citados que não estão neste repositório

Os documentos 04 a 06 citam estes arquivos, que não foram versionados aqui:

- `coingecko-endpoints-validados.md`: medições reais da CoinGecko (as marcas `[medido]` dependem dele)
- `03-trilha-consumer-apps.md`
- `Fisco_Sol_Proposta_Integrada_Agente_IA.pdf` (proposta original)
- `ANCORA_VERIFY.md`, `AUDITORIA.md`, `GATEWAY.md` e `DECISOES.md`, do repositório do Circuit Breaker
