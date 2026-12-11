# Livro-razão encadeado (#014)

Pacotes: `api/internal/ledger` (envelope, cadeia, verificador e armazenamento) e
`api/internal/jcs` (forma canônica RFC 8785). Onde o livro fica, servidor ou
aparelho, e por quanto tempo, é a decisão da #002. O pacote não depende dela:
o armazenamento é a interface `Store`. Nenhuma rota da API grava no livro ainda.

## Envelope

Todo registro usa o envelope da seção 8.2 do documento técnico:

```json
{
  "schema_version": "chaintax/1",
  "type": "answer",
  "id": "ans_0001",
  "prev_hash": "0000000000000000000000000000000000000000000000000000000000000000",
  "created_at": "2026-12-08T12:00:00Z",
  "payload": { "question_id": "q_0007", "event_id": "ev_0042", "value": "own_wallet" },
  "record_hash": "<sha256 em 64 caracteres hexadecimais>"
}
```

- `record_hash` é o SHA-256 da forma RFC 8785 do envelope **sem** `record_hash`.
- `prev_hash` é o `record_hash` do registro anterior. O primeiro registro usa
  64 zeros (`GenesisHash`): o documento técnico não fixava esse valor.
- `created_at` é RFC 3339 em UTC com precisão de segundo e vem de quem grava. O
  pacote nunca lê o relógio, então selar é determinístico.
- `payload` é sempre um objeto JSON. `type` e `id` usam letras, dígitos e
  `_ . : -`, até 128 caracteres. Um `id` não se repete na cadeia.

## Forma canônica sem ponto flutuante

A RFC 8785 escreve números como o ECMAScript formata um double. O projeto não
usa ponto flutuante e todo valor de dinheiro viaja como texto decimal, então o
`jcs` só aceita inteiros de até 2^53 − 1 em módulo, cuja forma canônica são os
próprios dígitos. Número com fração, expoente ou maior que isso é recusado
(`ErrUnsupportedNumber`): o valor precisa ir como string. Chave repetida e
UTF-8 inválido também são recusados.

## O que o verificador acusa

`Verify` percorre a cadeia desde o primeiro registro e devolve o índice do
primeiro problema:

| Adulteração | Erro |
|---|---|
| Campo editado (payload ou envelope) | `ErrHashMismatch` |
| Campo editado com o hash recalculado | `ErrBrokenChain` no registro seguinte |
| Registro removido, inserido ou fora de ordem | `ErrBrokenChain` |
| Registro repetido | `ErrDuplicateID` |
| Envelope fora do formato | `ErrInvalidRecord` |

`Open` verifica a cadeia inteira antes de aceitar um registro novo: um livro
adulterado não abre.

**Limite:** cortar os registros mais novos deixa uma cadeia menor e ainda
válida. Para pegar isso, guarde `Head()` fora do livro (uma âncora) e compare.

## Verificar um arquivo

Dentro de `api/`:

```bash
go run ./cmd/verify-ledger <arquivo do livro>
```

Sai com 0 quando a cadeia confere, 1 quando não confere e 2 quando não foi
possível verificar (arquivo ausente, ilegível ou com a última linha
incompleta), como o `cbctl verify` e a seção 10.1 do documento técnico. Imprime
posição, `id` e hash; nunca o `payload`. Não cria nem altera o arquivo.

## Arquivo

`FileStore` grava um registro por linha, na forma canônica, só anexando, com
`fsync` a cada registro. O arquivo nasce com modo 0600 e é recusado se tiver
permissão para grupo ou outros. No Windows não há bits de permissão Unix e a
verificação não se aplica. Uma última linha sem quebra (escrita interrompida),
linha vazia, campo desconhecido ou linha acima de 1 MiB impedem a abertura.
