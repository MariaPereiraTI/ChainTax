# Spike do RPC: contas de token (#011)

Medido em 11/12/2026 no RPC público da mainnet-beta, só com leitura. Sem URL
privada, chave ou endereço completo neste arquivo.

## Pergunta 1: um recebimento de token aparece no histórico da carteira?

Amostra: 5 transações recentes de USDC em que uma conta de token **que já
existia** recebeu saldo e o dono dela **não** está em `accountKeys`.

| Medida | Resultado |
|---|---|
| A assinatura aparece em `getSignaturesForAddress(dono)` | **0 de 5** |
| A janela consultada cobre o slot da transação | 4 de 5 |

**Conclusão:** a lacuna existe. Uma transferência para uma conta de token já
aberta só cita a conta de token, não a carteira. Sem ler o histórico das contas
de token, esses recebimentos somem da página.

## Pergunta 2: o mesmo `before` serve para várias contas?

`getSignaturesForAddress(contaDeToken, {before: X})`, com `X` uma assinatura
que **não** é do histórico da conta de token:

| Medida | Resultado |
|---|---|
| Entradas devolvidas com slot igual ou maior que o de `X` | sim |
| Entradas mais antigas que `X`, na ordem esperada | não |
| `before` com assinatura desconhecida | erro `-32602` |

**Conclusão:** `before` só funciona com uma assinatura do próprio histórico do
endereço. Um cursor com uma única assinatura não pagina várias contas. Cada
conta precisa da sua âncora.

## Decisão

- A página junta o histórico da carteira com o das suas contas de token
  (`getTokenAccountsByOwner`, programas Token e Token-2022).
- O cursor guarda uma âncora por endereço, o slot da fronteira e as
  assinaturas já devolvidas nesse slot, para não repetir uma transação que
  aparece em mais de um histórico.
- No máximo 16 contas de token por consulta: cada uma custa uma chamada por
  página num RPC com limite. As que passam disso são contadas em
  `page.skipped_token_accounts`, e a página diz `history_complete: false`.
- Contas de token já fechadas não voltam em `getTokenAccountsByOwner`. O que
  passou só por elas continua fora: limitação documentada no contrato.

## Verificação na carteira real

Uma carteira da amostra, com 16 transações no próprio histórico e 1 conta de
token, lida de ponta a ponta pela API local:

| | Antes (só a carteira) | Com contas de token |
|---|---|---|
| Transações | 16 | 124 |
| Duplicadas | 0 | 0 |
| Ordem do mais novo para o mais antigo | sim | sim |
| Recebimento de 10,85 USDC da amostra | ausente | `receipt`, `in 10.850000 USDC` |
