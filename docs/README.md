# Documentos do ChainTax

| Arquivo | O que é | Estado |
|---|---|---|
| [06-chaintax-documento-tecnico.md](06-chaintax-documento-tecnico.md) | Especificação técnica: requisitos, arquitetura, dados, algoritmos, ameaças | Rascunho 0.1, com um aviso no topo sobre o que mudou |
| [05-chaintax-visao-expandida.md](05-chaintax-visao-expandida.md) | Visão do produto e integração com o Circuit Breaker | Teórico, anterior às decisões abaixo |
| [04-chaintax-e-integracao.md](04-chaintax-e-integracao.md) | Primeira proposta v2, com plano de prazo | Parcialmente superado |
| [api-v1.md](api-v1.md) | Contrato da API v1 entre o app e a API (em inglês) | Rascunho para a entrega de 14/12 |
| [rodar-no-celular.md](rodar-no-celular.md) | Como rodar o app no celular com o Expo Go | Atual |
| [RELEASE.md](RELEASE.md) | Tag de versão: APK assinado, release no GitHub e landing na Vercel | Escrito em 14/12/2026, workflow ainda não rodou de ponta a ponta |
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
| 2026-12-11 | O livro-razão fica no aparelho. A API sela e verifica registros sem guardá-los e apaga respostas brutas e logs com mais de 30 dias (#002, [detalhes abaixo](#onde-fica-o-livro-razão-002)) |

Ainda em aberto: a trilha e a plataforma da entrega (app ou web) e a autenticação da API.

## Onde fica o livro-razão (#002)

Decisão de 11/12/2026, aprovada no merge do PR da #002. Ela parte do que o
documento técnico já recomendava (§14, local-first) e do RNF-03 (o histórico e
as respostas do usuário não ficam num servidor), ajustados à decisão de 08/12:
o motor é uma API, então o endereço chega ao servidor.

**O livro fica no aparelho.** O app guarda a cadeia de registros (as respostas
seladas da #017 e, depois, os pacotes da #020). A API não tem conta, não guarda
livro e não liga um endereço a uma pessoa.

**A API sela e verifica sem guardar.** O app não calcula nada, então o hash
também vem da API: o app manda o rascunho e o `prev_hash` do seu último
registro, e a API devolve o registro selado (pacote `api/internal/ledger`,
`Seal`). Para conferir o livro, o app manda a cadeia e a API responde com
`Verify`. Nada disso é gravado no servidor.

**O que a API guarda sobre endereços, e por quanto tempo:**

| Dado | Tem o endereço? | Onde | Quanto tempo |
|---|---|---|---|
| Respostas brutas do RPC (`CHAINTAX_RAW_STORE_DIR`) | Sim, e o histórico da carteira | Disco do host, diretório 0700 | Até 30 dias, depois apagadas |
| Respostas brutas da CoinGecko | Não | Mesmo diretório | Até 30 dias, como as outras |
| Log de acesso (`api.log`) | Abreviado (4 + 4 caracteres), com o IP | Disco do host | Até 30 dias |
| Limite de requisições | Não; guarda o IP | Memória | Um minuto |
| Livro, respostas do usuário | Não chegam ao servidor | Aparelho | Enquanto o usuário quiser |

As respostas brutas existem para auditar o `raw_hash` de uma resposta da API;
30 dias cobrem a avaliação (resultado em 22/12) com folga. Depois disso, o
mesmo pedido busca e guarda de novo. A limpeza está em
[`DEPLOY.md`](DEPLOY.md#retenção).

**Consequência:** perder o aparelho perde o livro. A exportação cifrada do
livro (§14) é o caminho para backup e para o contador, e fica para depois.

## Arquivos citados que não estão neste repositório

Os documentos 04 a 06 citam estes arquivos, que não foram versionados aqui:

- `coingecko-endpoints-validados.md`: medições reais da CoinGecko (as marcas `[medido]` dependem dele)
- `03-trilha-consumer-apps.md`
- `Fisco_Sol_Proposta_Integrada_Agente_IA.pdf` (proposta original)
- `ANCORA_VERIFY.md`, `AUDITORIA.md`, `GATEWAY.md` e `DECISOES.md`, do repositório do Circuit Breaker
