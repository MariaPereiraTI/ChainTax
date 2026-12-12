# Pacote de evidência do Circuit Breaker (#020, fluxo A)

Pacote: `api/internal/bundle`. Comando: `api/cmd/verify-bundle`. Segue a §11.2
e a §11.4 do documento técnico e o RF-18.

O verificador é do ChainTax e não importa código do Circuit Breaker. Se os dois
verificadores discordarem sobre o mesmo pacote, isso é um achado de segurança
(documento 05).

## O formato

É o arquivo que o `cbctl export` do Circuit Breaker grava (documentado em
`docs/EXPORT.md` do repositório dele, formato `cb-evidence/1`). O ChainTax o lê
sem importar código do Circuit Breaker. Cada operação é uma decisão aprovada que
virou transferência:

| Campo | O que é |
|---|---|
| `decision` | O registro da decisão (veredito, ativo, preço e a chamada bruta que o originou) |
| `decision_anchor` | O registro `anc_<id>`: o Memo que fixa o hash da decisão na devnet |
| `execution` | O registro `exe_<id>`: a transferência, com a assinatura |
| `execution_anchor` | A âncora da execução, ou `null` enquanto não houver |
| `quote_call` | A chamada bruta da CoinGecko: endpoint, parâmetros, status, corpo em base64 e `body_sha256` |

O arquivo também traz `gateway_pubkey` e `skipped` (as decisões que o exportador
deixou de fora, com o motivo). O verificador devolve `skipped` como veio.

## O que é conferido

Cada operação recebe o seu resultado. A ordem é fixa, e a primeira falha é o motivo.

| Checagem | Falha | Resultado |
|---|---|---|
| Formato `cb-evidence/1` e `schema_version` 1 | `unsupported_format` | Não foi possível verificar (saída 2) |
| Registros legíveis, com assinatura de transferência e status `CONFIRMED` ou `FAILED` | `unsupported_format` | Não confere (saída 1) |
| `hash` de cada registro igual ao SHA-256 da forma canônica (JCS) sem o campo `hash` | `hash_mismatch` | Não confere |
| A âncora tem o id `anc_<id>`, cita o id e o hash da decisão e o Memo `scb1:<hash>:<id>` | `anchor_mismatch` | Não confere |
| A execução tem o id `exe_<id>` e cita o id e o hash desta decisão | `broken_chain` | Não confere |
| A âncora da execução, se houver, cita a execução | `anchor_mismatch` | Não confere |
| A decisão é `APPROVE` | `not_approved` | Não confere |
| A chamada citada pela decisão é a do pacote, o corpo bate com `body_sha256` | `raw_mismatch` | Não confere |
| A chamada é `/simple/token_price/solana`, status 200, e o corpo traz, para o mint da mainnet, o preço que a decisão usou | `price_mismatch` | Não confere |
| `gateway_pubkey` e o signatário de cada âncora são a chave **em que você confia** | `untrusted_signer` | Não confere |
| Uma chave de gateway confiável foi informada | `no_trusted_gateway` | Não foi possível verificar (saída 2) |
| Com `-online`: a transação da âncora existe, deu certo, foi assinada por essa chave, tem esse Memo e está no slot registrado | `anchor_not_on_chain` (`anchor_unreachable` se o RPC falhar) | Não confere (ou saída 2) |

**Nível de prova:** o preço da transferência só vira `proven` quando a operação
confere **online**, a transferência está `CONFIRMED` e a assinatura dela está no
histórico da carteira. Todo o resto fica `reference`, e a operação aparece com o
motivo: nunca some.

**Por que offline não basta.** Os registros do Circuit Breaker não carregam
assinatura própria: quem assina é a **transação** do Memo. Offline, os registros
só provam que concordam entre si (o hash, a âncora que cita a decisão, o preço
que sai do corpo bruto). Quem pode escrever o banco do gateway refaz o hash e a
âncora juntos, e offline isso passa. Só a transação na rede liga o hash à chave
do gateway, e por isso só ela dá o nível `proven`.

**A chave do gateway vem de fora do pacote.** O arquivo traz o próprio
`gateway_pubkey` e cada âncora traz o seu `signer`, então confiar neles deixaria
qualquer um montar um pacote consistente com uma chave sua e vê-lo passar. O
verificador exige a chave em que você confia (`-gateway` ou
`CHAINTAX_GATEWAY_PUBKEY`): outra chave dá `untrusted_signer` (saída 1), e sem
chave nada é verificado (`no_trusted_gateway`, saída 2). O `-online` procura a
transação com **essa** chave, não com a do arquivo.

## Uso

Dentro de `api/`:

```bash
go run ./cmd/verify-bundle -gateway <chave pública do gateway> <pacote.json>
CHAINTAX_ANCHOR_RPC_URL=<RPC da devnet> go run ./cmd/verify-bundle -online -gateway <chave pública> <pacote.json>
```

Imprime um relatório em JSON (`results`, um por operação, e `skipped`) e sai com
0 se todas conferem, 1 se alguma não confere (isso vence o 2) e 2 se alguma não
pôde ser verificada ou o arquivo não tem operação, como o `cbctl verify`. A URL
do RPC nunca é impressa.

## Dado real

`api/internal/bundle/testdata/real_bundle.json` é o `cbctl export` rodado no
banco de amostras do Circuit Breaker (`samples/evidence.db`, uma execução real de
2026-12-09 na devnet): uma decisão aprovada de 0,002 SOL com preço de US$ 61,11, a
âncora e a transferência. Os testes conferem o hash desses registros contra o
hash que o Circuit Breaker gravou, o que mostra que as duas canonizações
coincidem. Em 12/12 o mesmo pacote foi verificado com `-online` contra a devnet
pública: a transação da âncora foi encontrada, assinada pela chave do gateway,
com o Memo e o slot registrados.

As outras cinco decisões da amostra são recusas (`BLOCK`), e o exportador as
lista em `skipped`.

## Limites

- **A transferência não é buscada na rede.** O casamento é pela assinatura: ela
  precisa estar no histórico da carteira que o ChainTax leu. A carteira da demo
  precisa ser a que recebe a transferência, na rede em que o Circuit Breaker a
  enviou (devnet).
- **Só o preço do ativo transferido.** A decisão traz também o segundo preço e as
  velas do disjuntor; o ChainTax não as verifica. `cbctl verify` as verifica.
- **A chamada precisa ser do `/simple/token_price/solana`.** Outro endpoint dá
  `price_mismatch`.

## O que ainda não está ligado

A API não lê pacotes, e o nível `proven` está fora do contrato v1. Ligar o
verificador ao app é o próximo passo, depois que o formato estiver fechado.
