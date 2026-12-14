# Perguntas e respostas (#017)

Pacote: `api/internal/questions`. Segue a §9.6 do documento técnico e os
requisitos RF-04, RF-05 e RF-06.

## Hipóteses

Um recebimento (um ativo entra, nada sai) não diz por que o ativo chegou. Cada
recebimento marcado como ambíguo vira uma pergunta, com duas hipóteses e
nenhuma probabilidade inventada:

| Hipótese | Custo unitário do lote |
|---|---|
| `market_value`: o dono pagou pelo ativo ou o recebeu como pagamento | O intervalo de preço de mercado na chegada |
| `no_cost`: airdrop ou presente | Zero |

Enquanto a pergunta está aberta, o custo é a envoltória das duas:
`[0, máximo do mercado]`. O resultado em faixa cobre, então, qualquer resposta.
Responder fixa o custo e estreita a faixa. `dont_know` fica registrado e mantém
a pergunta aberta.

Transferência da própria carteira (RF-12) não é hipótese nesta versão: o custo
dela está na outra carteira, que o ChainTax ainda não lê, e não tem limite
conhecido.

## Fila

Para cada pergunta, o pacote roda o motor de custo (#016) sob cada hipótese e
mede o pior caso:

```text
VOI(q) = W_atual - max(W_market_value, W_no_cost)
```

`W` é a largura do ganho total do ativo da pergunta; os outros ativos não mudam
com a resposta e se cancelam. A fila mostra as perguntas abertas primeiro,
depois as `dont_know` e por fim as respondidas. Dentro de cada grupo, a ordem é
VOI decrescente, com empate resolvido pelo id. Um recebimento sem preço de
mercado não tem VOI, porque a hipótese `market_value` não tem custo para medir,
e vai para o fim do grupo.

Exemplo dos testes, em FIFO: 10 unidades recebidas (mercado de 1 a 1,2), 5
compradas a 2 e 12 vendidas a 3. A faixa do ganho é [20, 32] com a pergunta
aberta, [20, 22] com `market_value` e 32 com `no_cost`. O VOI é 12 − 2 = 10.

## Resposta selada

Pela decisão #002, o livro fica no aparelho. O app manda a resposta e o
`record_hash` do seu último registro para `POST /v1/answers`. A API devolve o
registro selado e não guarda nada:

```json
{ "type": "answer", "id": "ans:<16 dígitos do prev_hash>",
  "payload": { "question_id": "q:<event_id>", "event_id": "<event_id>", "value": "no_cost" } }
```

Uma correção é uma nova resposta ao mesmo evento: a mais recente vale, e a
antiga continua na cadeia. `POST /v1/ledger/verify` confere a cadeia que o
aparelho mandar. O contrato das duas rotas está em [`api-v1.md`](api-v1.md).

## O que falta para o usuário ver as perguntas

`POST /v1/costing` liga as duas partes: o app manda as páginas que já leu de
`GET /v1/wallets/{address}/events` e a cadeia do livro, e recebe o resultado em
faixa por ativo, o total e a fila de perguntas. Cada recebimento (`receipt`) com
`in_totals: true` vira uma pergunta; trocas e pagamentos não, porque o custo
deles está nas pernas da própria operação. O contrato está em
[`api-v1.md`](api-v1.md).

Limites desta etapa, ditos para ninguém confiar no que não está lá:

- **Só vale com o histórico inteiro.** Com páginas faltando, uma venda pode ter
  gasto lotes que não foram lidos e sai `insufficient_lots`, sem ganho; o total
  diz `complete: false`.
- **Taxas de rede não entram no custo.** A taxa em SOL não é tratada como venda.
- **Transferência entre carteiras próprias** continua sem hipótese (acima).
- **A tela de perguntas é do app** (#017).
