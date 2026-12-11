# Publicar a API ChainTax

A API é um binário Go sem dependências externas. A imagem é multi-stage,
roda como usuário sem privilégio e já traz os certificados CA necessários
para falar com o RPC por HTTPS.

## Rotas

| Rota | Método | Resposta |
| --- | --- | --- |
| `/v1/health` | `GET` | `{"status":"ok"}` |
| `/healthz` | `GET` | O mesmo corpo, para o healthcheck do host. |
| `/v1/wallets/{address}/events` | `GET` | transações classificadas, página e `next_cursor`; aceita `limit` (1 a 20) e `cursor` |

Erros seguem `{"error":{"code":"...","message":"..."}}`. Códigos do contrato:
`invalid_address`, `invalid_cursor`, `invalid_limit` (400), `rate_limited` (429),
`upstream_unavailable` (502, inclusive quando o RPC estoura o tempo) e `internal`
(500). Rota ou método desconhecido usa `not_found` e `method_not_allowed`; nenhum
deles aparece numa consulta válida.

## Variáveis de ambiente

| Variável | Obrigatória | Padrão | Descrição |
| --- | --- | --- | --- |
| `CHAINTAX_SOLANA_RPC_URL` | sim | — | URL HTTPS do RPC. Segredo: nunca vai para log, resposta ou commit. O nome curto `SOLANA_RPC_URL` (usado no `.env.example`) também é aceito quando este estiver vazio. |
| `PORT` | não | `8080` | Porta HTTP do contêiner. |
| `CHAINTAX_RATE_LIMIT_PER_MINUTE` | não | `30` | Limite por IP. `0` desliga. |
| `CHAINTAX_TRUSTED_PROXY_HEADER` | não | vazio | Header encaminhado (`X-Forwarded-For`, `X-Real-IP`) que o host documenta. Vazio usa o IP da conexão. |
| `CHAINTAX_RAW_STORE_DIR` | não | `/var/lib/chaintax/raw` | Onde ficam os bytes brutos por SHA-256. Precisa ser gravável. |
| `COINGECKO_API_KEY` | para ter preço | — | Chave Pro da CoinGecko. Sem ela todo ativo suportado sai `source_unavailable`. Segredo: nunca logada nem versionada. |

O host deve **sobrescrever** o header encaminhado ou **anexar** o IP real ao fim. A API usa o último valor, então um primeiro valor forjado pelo cliente não abre uma nova cota. Não configure `CHAINTAX_TRUSTED_PROXY_HEADER` se o host apenas repassa o header do cliente sem escrevê-lo.

## Construir e rodar

Na raiz do repositório:

```bash
docker build -t chaintax-api:local .
docker run --rm -p 8080:8080 \
  -e CHAINTAX_SOLANA_RPC_URL \
  -e COINGECKO_API_KEY \
  -v chaintax-raw:/var/lib/chaintax/raw \
  chaintax-api:local
```

Testar:

```bash
curl -s http://localhost:8080/healthz
curl -s "http://localhost:8080/v1/wallets/<endereço>/events"
```

O volume `chaintax-raw` preserva as respostas entre reinícios. Sem volume a
consulta continua funcionando, mas a prova crua se perde a cada deploy.

## Limite de requisições

O limite é uma janela fixa de um minuto por IP. Ao estourar, a API responde
`429` com `Retry-After` em segundos. Um proxy reverso pode impor um limite
menor; mantenha os dois coerentes.

## Atualizar e reverter

1. Construa e publique uma imagem com tag imutável: `chaintax-api:2026-12-13`.
2. Troque a tag em produção e reinicie; o `Shutdown` gracioso espera até 10 s.
3. Para reverter, suba de novo a tag anterior. O formato do banco não muda:
   os arquivos são nomeados pelo SHA-256 do conteúdo, então versões antigas os
   leem sem migração.

## Escolha do host (pendente)

Requisitos: HTTPS, segredos por variável de ambiente, filesystem gravável para
`/var/lib/chaintax/raw` e, de preferência, hibernação. Nenhum host foi escolhido
ainda; esta seção deve ser atualizada quando a decisão for tomada.

## Nunca versionar

`.env` e `.env.*` estão no `.gitignore` e no `.dockerignore`. O `.env.example`
pode ficar no repositório, sem valores reais. Logs não contêm endereço completo,
URL do RPC nem chave.
