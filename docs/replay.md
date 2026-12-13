# Replay (#015)

O replay refaz uma página de eventos de uma carteira a partir das respostas
brutas guardadas e compara com o que a página diz. Não usa rede, relógio, chave
nem IA: os mesmos arquivos dão sempre a mesma resposta (RNF-01 e RF-15 do
documento técnico, seção 9.8).

## Como usar

1. Salve a resposta de `GET /v1/wallets/{endereço}/events` como ela veio.
2. Mantenha o diretório de respostas brutas da API (`data/raw`, ou o que
   `CHAINTAX_RAW_STORE_DIR` apontar). O replay só lê dele e nunca o cria.

Dentro de `api/`:

```bash
go run ./cmd/replay -raw data/raw pagina1.json pagina2.json
```

Sem `-raw`, usa `CHAINTAX_RAW_STORE_DIR` e depois `data/raw`, o mesmo lugar onde
a API grava. A saída é uma linha por página e uma linha por achado:

```text
pagina1.json: diverges: 1 transactions, 1 events, 2 prices rebuilt, 0 without price, 0 not rebuilt
  diverges: transaction 1 (4hXN…Y5zA): events[0].amount: the page says "0.2", the stored bodies give "0.1"
```

| Saída | Significa |
|---|---|
| `0` | tudo o que dá para refazer é idêntico |
| `1` | a página diz algo que os corpos guardados não dizem |
| `2` | não foi possível verificar |

Com várias páginas, vale a pior (1 antes de 2 antes de 0). Mesmos códigos do
`verify-ledger` e do `cbctl verify`.

## O que é refeito

- **Cada transação**, do corpo bruto: tipo, eventos, taxa, o que entra nos
  totais, slot, hora do bloco e o `signature`. O mesmo código que a API usa.
- **Cada preço de candle**, do corpo da CoinGecko que a página cita: ponto,
  faixa, distância, valor em dólar e a janela. O replay recusa uma citação que
  não seja a requisição que o serviço faria para aquela hora.
- **O intervalo de datas da página** (`page.from` e `page.to`).
- **Cada corpo contra o seu hash.** Corpo diferente do hash é adulteração (1);
  corpo ausente é falta de verificação (2). Uma edição na página nunca fica
  escondida por um corpo ausente: o 1 vence o 2.

## O que não é refeito

Dizemos o que fica de fora, em vez de afirmar mais do que se verifica:

- **Preço por pools** (`basis: "pools"`): a resposta é `2`, porque os pools e os
  candles deles ainda não são refeitos. Está desligado por padrão.
- **Claim sem preço** (`no_price`): não cita corpo, então só se confere o
  formato (um motivo do contrato e nenhum campo de preço). **Uma página que
  trocou um preço por "sem preço" não é pega por este comando.** Para isso vale
  guardar a saída original no livro (#014) e verificar a cadeia com
  `verify-ledger`.
- **Dependem da busca, não dos dados:** `next_cursor`, os contadores de
  cobertura (`unavailable_count`, `failed_decode_count`,
  `skipped_token_accounts`, `history_complete`) e a ordem das transações. São
  copiados da página.
- **`queried_at` e a moeda do candle** (`/coins/<id>/...`) são palavra do
  claim: o corpo não diz quando foi pedido nem de qual moeda é. Para SOL, SOL
  embrulhado, USDC e USDT o replay confere que a moeda é a do ativo; para os
  outros tokens listados, não há como conferir offline.

## Segurança

- Não escreve nada no diretório de corpos e não o cria: um caminho errado é um
  erro (`2`) e não um diretório vazio novo.
- Uma URL não é uma página: o comando só abre arquivos locais, e não há opção
  que o faça acessar a rede. Foi rodado num namespace sem interface de rede e
  saiu com 0.
- A saída mostra posições, hashes encurtados e caminhos de campo. Nunca um
  corpo, uma chave nem um endereço de carteira por inteiro.
- Recusa um arquivo acima de 16 MiB e uma página com campo desconhecido (de
  outra versão, não dá para comparar byte a byte).

## Pacote do contador (#038b)

`POST /v1/export` monta um ZIP com as páginas como a API serviu (`pages/`), as
respostas brutas que elas citam (`raw/`, nomeadas pelo hash) e as respostas do
usuário (`ledger.jsonl`). Aberto numa pasta, ele se confere com os mesmos
comandos, sem rede e sem chave:

```bash
go run ./cmd/replay -raw <pasta>/raw <pasta>/pages/*.json
go run ./cmd/verify-ledger <pasta>/ledger.jsonl
```

Se uma resposta já não estava guardada, o `manifest.json` diz em `raw_missing`
e o `replay` sai com `2` para o que não consegue refazer: falta de verificação,
nunca um `0` de enfeite. O contrato está em [`api-v1.md`](api-v1.md).
