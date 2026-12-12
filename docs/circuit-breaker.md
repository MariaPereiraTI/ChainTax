# Pacote de evidência do Circuit Breaker (#020, fluxo A)

Pacote: `api/internal/bundle`. Comando: `api/cmd/verify-bundle`. Segue a §11.2
e a §11.4 do documento técnico e o RF-18.

O verificador é do ChainTax e não importa código do Circuit Breaker. Se os dois
verificadores discordarem sobre o mesmo pacote, isso é um achado de segurança
(documento 05).

## O que é conferido

| Checagem | Falha | Resultado |
|---|---|---|
| Versão do formato | `unsupported_format` | Não foi possível verificar (saída 2) |
| `record_hash` de decisão, âncora e execução (JCS + SHA-256) | `hash_mismatch` | Não confere (saída 1) |
| Encadeamento: âncora aponta para a decisão, execução para a âncora | `broken_chain` | Não confere |
| Memo da âncora igual a `scb1:<record_hash da decisão>:<id da decisão>` | `anchor_mismatch` | Não confere |
| SHA-256 da resposta bruta da CoinGecko igual ao que a decisão registrou | `raw_mismatch` | Não confere |
| Preço da decisão igual ao preço dentro da resposta bruta | `price_mismatch` | Não confere |
| O pacote diz ter sido assinado pelo gateway **em que você confia** (chave dada de fora, não a que o pacote traz) | `untrusted_signer` | Não confere |
| Assinatura ed25519 do gateway em cada registro | `bad_signature` | Não confere |
| Uma chave de gateway confiável foi informada | `no_trusted_gateway` | Não foi possível verificar (saída 2) |
| Com `-online`: âncora numa transação com sucesso, assinada pelo gateway, com esse Memo | `anchor_not_on_chain` (`anchor_unreachable` se o RPC falhar) | Não confere (ou saída 2) |

**Nível de prova:** o preço da transferência só vira `proven` quando o pacote
confere e a assinatura da transferência (registro de execução) está no
histórico da carteira. Todo o resto fica `reference`, e o pacote aparece com o
motivo: nunca some. Um pacote sem registro de execução não casa com nada
(§11.4).

**A chave do gateway vem de fora do pacote.** O pacote traz o próprio
`gateway_pubkey`, então confiar nele deixaria qualquer um assinar um pacote
consistente com uma chave sua e vê-lo passar. Por isso o verificador exige a
chave em que você confia (`-gateway` ou `CHAINTAX_GATEWAY_PUBKEY`): um pacote
assinado por outra chave não confere (`untrusted_signer`, saída 1), e sem chave
nada é verificado (`no_trusted_gateway`, saída 2).

**Limite da verificação offline:** um registro e uma âncora forjados juntos por
quem tem a **chave privada** do gateway passam offline. Só a checagem `-online`,
que busca a transação do Memo na rede e exige que o gateway confiável a tenha
assinado, estreita esse caso. O resultado diz se a verificação foi online.

## Uso

Dentro de `api/`:

```bash
go run ./cmd/verify-bundle -gateway <chave pública do gateway> <pacote.json>
CHAINTAX_ANCHOR_RPC_URL=<RPC da devnet> go run ./cmd/verify-bundle -online -gateway <chave pública> <pacote.json>
```

Imprime o resultado em JSON e sai com 0 (confere), 1 (não confere) ou 2 (não
foi possível verificar), como o `cbctl verify`. A URL do RPC nunca é impressa.

## Suposições sobre o formato (para revisar com o Circuit Breaker)

O `cbctl export` ainda não existe e o repositório não tem um pacote real. Tudo
abaixo é suposição, e todas ficam em
[`api/internal/bundle/format.go`](../api/internal/bundle/format.go). O pacote
sintético que passa por todas as checagens está em
[`api/internal/bundle/testdata/synthetic_bundle.json`](../api/internal/bundle/testdata/synthetic_bundle.json).

| Id | Suposição | Base nos documentos |
|---|---|---|
| A1 | Campo `format` com o valor `scb-evidence/1` | Nenhuma; precisa ser definido |
| A2 | `gateway_pubkey` é uma chave ed25519 em base58 | §11.4 cita o campo; a chave do snapshot é ed25519 (§12) |
| A3 | `quote_raw` são os bytes exatos da resposta da CoinGecko, em base64 | §11.4 cita `quote_raw`; o formato de transporte não é dito |
| A4 | `signatures` mapeia o id de cada registro para a assinatura ed25519 do gateway sobre o texto do `record_hash` | §12 fala em conferir o "assinante"; o que é assinado não é dito |
| A5 | O payload da decisão tem `asset`, `coin`, `price_usd` (texto decimal) e `quote_raw_sha256` | Nenhuma; nomes propostos |
| A6 | Decisão, âncora e execução formam uma cadeia por `prev_hash`; a âncora tem `memo`, `tx_signature` e `network`; a execução tem `decision_id` e `tx_signature` (a transferência) | Mesmo envelope e encadeamento (documento 05); âncora `anc_<id>` (documento 04) |
| A7 | A resposta bruta é a de `/simple/price`: `{"<coin>":{"usd":<número>}}` | Nenhuma; o endpoint usado pelo Circuit Breaker não é dito |
| A8 | Os registros usam o envelope da §8.2, com o `schema_version` do Circuit Breaker | Documento 05: mesmo formato nos dois produtos |

Quando houver um pacote real, troque as suposições em `format.go`, regenere o
exemplo com `CHAINTAX_UPDATE_FIXTURES=1 go test ./internal/bundle` e grave o
pacote real em `testdata/`.

## O que ainda não está ligado

A API não lê pacotes, e o nível `proven` está fora do contrato v1. Ligar o
verificador ao app é o próximo passo, depois que o formato estiver fechado.
