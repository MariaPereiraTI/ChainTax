# ChainTax v2 e integracao com o Circuit Breaker

> **NOME (2026-12-08):** o produto se chamava Fisco.Sol e passou a se chamar **ChainTax**. Este arquivo so trocou o nome; o resto do conteudo continua como estava.
>
> **PARCIALMENTE SUPERADO (2026-12-08, mais tarde):** o Jeiel pediu para esquecer o prazo e pensar o ChainTax de forma teorica. O enquadramento "Lite / corta primeiro / stack / cronograma" abaixo era resposta a prazo e nao vale mais como plano; as medicoes e as ideias de nivel de prova, intervalo, cauda longa e replay continuam e foram aprofundadas em [05-chaintax-visao-expandida.md](05-chaintax-visao-expandida.md).
>
> **STATUS ORIGINAL: PROPOSTA para decisao do Jeiel (2026-12-08).** Nada aqui foi construido. Parte de `Fisco_Sol_Proposta_Integrada_Agente_IA.pdf` (v1.1) e de `03-trilha-consumer-apps.md`. Fatos medidos hoje estao marcados **[medido]**; palpites de esforco estao marcados **[estimativa]**; o que ninguem testou esta marcado **[nao medido]**.

## 0. O que esta em jogo (leia primeiro)

A decisao de 2026-12-07 deixou o ChainTax em **backlog**: time de 2 pessoas, Seeker em 1o lugar, Circuit Breaker em 2o, e a regra "um repositorio por projeto, nada de codigo de produto compartilhado". Esta proposta nao muda a regra; ela muda a pergunta: **existe uma versao do ChainTax pequena o bastante para caber e forte o bastante para valer a trilha?**

Situacao em 8 dez: congelamento de features em 12 dez e submissao em 15 dez 20:59. Do Circuit Breaker ja existem evidencia, cliente Coingecko, politica, gateway, ancora Memo e `verify`; faltam executor (T5), breaker (T4), auditor (T6.1), agente LLM (T6.2/T6.3, P0 da trilha), README e video. O estado da Seeker nao foi reavaliado aqui.

Por isso a recomendacao e **ChainTax Lite** (secao 5), com corte claro: se qualquer marco do Circuit Breaker ou da Seeker atrasar, o ChainTax e o primeiro a sair.

## 1. Tres problemas da v1.1 que a v2 corrige

1. **O agente e herdado do Guardiao.** O PDF reaproveita o Guardiao de preco, que foi substituido pelo Circuit Breaker. Dois projetos do mesmo time com "agente que confere preco da Coingecko" parecem o mesmo projeto em duas trilhas, e `README.md` diz que um projeto nunca vai em duas. **Proposta: o ChainTax Lite nao tem agente LLM.** A explicacao em linguagem simples sai de texto deterministico. A trilha AI Agents fica inteira com o Circuit Breaker.
2. **Falta o que torna o ChainTax diferente de qualquer ferramenta de imposto.** Todas dizem "preco no momento". Nenhuma diz **quanto voce pode confiar naquele preco**. Isso e a ideia central da v2 (secao 2).
3. **O PDF nao fala da cauda longa**, que e o nome do hackathon. Preco historico de BTC e SOL qualquer um tem; o dificil e o token pequeno sem cadastro de moeda. E onde a Coingecko onchain e o nucleo do produto.

## 2. ChainTax v2: o que sobe de nivel

### 2.1 Nivel de prova em cada preco

Cada operacao carrega de onde veio o preco e o quanto ele vale:

| Nivel | Origem do preco | Como aparece |
|---|---|---|
| **Comprovado** | Registro de decisao do Circuit Breaker, com hash ancorado na Solana (secao 3, ponto I1) | selo "comprovado", link para a transacao do Memo |
| **Referencia** | Historico Coingecko (moeda ou onchain) com instante e granularidade registrados | "referencia horaria", com a distancia ate o instante da operacao |
| **Sem preco** | Nada confiavel | fora do total, com motivo (nunca valor inventado) |

Cada preco guarda: endpoint, parametros, instante da consulta, hash SHA-256 do corpo bruto e a granularidade. O CSV leva essas colunas.

### 2.2 Resultado como intervalo quando o dado e grosso

**[medido]** `/coins/{id}/market_chart/range` com `vs_currency=brl` respondeu HTTP 200 em ~0,4 s para SOL e para USDC, com um ponto por **60 min** em janelas de 6 h, 1 dia e 5 dias, e tambem para 1 ano atras. Ou seja: a Coingecko nao da o preco "do segundo da operacao"; da um ponto por hora.

Em vez de fingir precisao, o ChainTax mostra o resultado de uma venda **entre dois valores** (pontos vizinhos, ou minimo e maximo do candle quando houver OHLCV) e usa o ponto mais proximo no calculo principal, dizendo a distancia. Quando houver preco Comprovado, o intervalo some. O contador ve a incerteza em vez de uma falsa exatidao. O calculo continua deterministico.

### 2.3 Cauda longa de verdade

Token sem cadastro de moeda: preco por pool (OHLCV do pool ou do token). **[medido, ver `coingecko-endpoints-validados.md`]** o "pool de cima" da lista pode ser lixo (pares implausiveis com reserva de bilhoes), e `is_anomalous` existe por trade. A v2 escolhe o pool por regra deterministica (reserva, volume e numero de transacoes coerentes entre pools do mesmo ativo) e marca "Referencia de pool" com a liquidez usada. Se nenhum pool passa, "Sem preco". Essa e a parte que mostra o dado da Coingecko como nucleo, e o criterio de pool e codigo que a gente ja precisa escrever para o auditor do Circuit Breaker.

### 2.4 Relatorio que se reproduz sem rede

`chaintax replay relatorio.json` recalcula todos os totais **so com as respostas brutas guardadas**, sem chamar a Coingecko e sem LLM, e acusa qualquer numero diferente. E o mesmo principio do `verify` do Circuit Breaker, aplicado ao relatorio. E a resposta honesta para "como eu sei que o numero esta certo?".

### 2.5 Duas fontes, divergencia visivel

**[medido antes]** o preco de SOL difere ~1,0 a 1,2% entre `/simple/token_price/solana` e o onchain. Para operacoes grandes, o ChainTax consulta as duas fontes e mostra a divergencia quando passa de um limite da politica. Sem acusar erro: so mostra.

### 2.6 BRL: a cadeia tem que ser explicita

**[nao medido]** os endpoints onchain devolvem USD. A conta em BRL e preco em USD vezes a cotacao USD/BRL do mesmo instante. **[medido]** USDC/BRL historico responde e pode servir de proxy (5,50 em uma amostra de 30 dias atras). A v2 registra as duas consultas e usa a mesma regra de intervalo para o cambio. Nao ha aliquota, isencao nem prazo no produto (regra do `03-trilha-consumer-apps.md`): o relatorio exporta fatos.

### 2.7 Pacote do contador

Um unico zip: CSV, metodologia, respostas brutas com hashes, `chaintax replay` para conferir e, para operacoes Comprovadas, os registros do Circuit Breaker. Entregavel de verdade, diferente de uma tela bonita.

## 3. Integracao com o Circuit Breaker

**Principio:** dois produtos que funcionam sozinhos. Cada um tem repositorio e README proprios, nenhum codigo de produto compartilhado. Falam por **arquivos JSON** com contrato escrito. Sem o outro, cada um continua completo; com o outro, ganham.

### I1. Pacote de evidencia: CB prova, ChainTax consome (o nucleo)

Historia real: um agente tesoureiro (de uma pessoa, de um time ou de uma DAO) paga e movimenta fundos **so atraves do Circuit Breaker**. No fim do mes, o dono cola o endereco no ChainTax:

- Operacoes que passaram pelo Circuit Breaker entram como **Comprovado**: o preco ja foi gravado no momento da decisao, com a resposta bruta da Coingecko e hash ancorado na Solana.
- O resto da carteira entra como **Referencia**.

Contrato:

- O Circuit Breaker ganha `cbctl export --since <data>`, que grava um `evidence-bundle.json` com: registro `decision`, registro `anchor` (`anc_<id>`), chamada bruta da Coingecko, registro de execucao com a **assinatura da transferencia** (o executor da T5 ja precisa gravar isso) e a chave publica do gateway.
- O ChainTax abre o pacote e **verifica por conta propria**: hash do registro, hash do corpo bruto, Memo na rede (`getTransaction`, comparar texto e assinante). Reimplementar isso no ChainTax sao algumas centenas de linhas; a canonizacao JSON e generica e pode ser copiada (regra do README).
- O casamento e pela assinatura da transacao: se a assinatura do pacote aparece no historico da carteira, a operacao sobe de Referencia para Comprovado. Se o pacote nao bate, o ChainTax **nao rebaixa nem esconde**: mostra "pacote nao confere" e mantem Referencia.

O que o juiz ve: pagamento de agente feito, ancorado, e depois precificado em reais com selo verificavel por um terceiro. Isso e "uso real" no sentido forte: a saida de um produto e a entrada auditavel do outro.

### I2. Reserva: ChainTax calcula, agente pede, Circuit Breaker autoriza

Fluxo:

1. O usuario define no ChainTax uma regra sua, por exemplo "separar X% de cada resultado realizado positivo" (percentual **escolhido por ele**; o produto nao afirma que e o imposto devido).
2. `GET /v1/provision?address=...&month=...` devolve o valor da reserva calculado pelo motor deterministico, com os ids das operacoes que o originam e a cadeia de precos.
3. Um **agente de referencia** (script pequeno no repositorio do Circuit Breaker) le esse valor e pede a transferencia para a **carteira de reserva** pelo gateway, como qualquer agente.
4. A politica do Circuit Breaker so permite esse destino, com limite em USD e preco fresco: se a Coingecko estiver ruim, o breaker abre e a reserva **nao sai**, e isso aparece na evidencia.
5. Na proxima leitura, o ChainTax ve a transferencia de reserva como operacao **Comprovada**.

O ChainTax continua somente leitura (principio da v1.1 preservado): quem move fundos e o agente atras do Circuit Breaker. O Circuit Breaker ganha um cliente real, nao um `curl` de demo.

### I3 (so se sobrar tempo): selo do relatorio

O hash do relatorio do ChainTax entra como registro no Circuit Breaker e e ancorado, para "este relatorio existia em tal slot". Nao recomendo planejar isto.

### O que muda em cada lado

| Lado | Trabalho novo | Quando |
|---|---|---|
| Circuit Breaker | registro de execucao com assinatura (parte da T5), `cbctl export`, destino de reserva na politica de exemplo, agente de referencia | T5 ja e P0; o resto e pequeno **[estimativa: poucas horas]** |
| ChainTax | verificador do pacote, camada de nivel de prova, `/v1/provision` | so se o ChainTax existir |

## 4. Demo integrada (para o video de cada projeto)

Cada projeto tem o proprio video de 3 min, que funciona sozinho. A integracao e um trecho de ~25 s em cada um e uma secao "Usado em conjunto" no README:

1. No Circuit Breaker: o agente de reserva pede a transferencia; uma passa, uma e barrada com o breaker aberto (dado de preco degradado, rotulado FALHA INJETADA).
2. Corte para o ChainTax: a mesma carteira, a operacao que passou aparece **Comprovada** com link para o Memo; as outras, **Referencia**.
3. `chaintax replay` e `cbctl verify` lado a lado dando o mesmo veredito.

Rotulo obrigatorio: a execucao e na **devnet** e a valoracao com preco de **mainnet**, como ja fazemos no Circuit Breaker. O ChainTax precisa de um modo "demo devnet" que leia o historico da carteira de devnet e mostre essa faixa em todas as telas. **[nao medido]** ainda nao testei ler historico de devnet por RPC para o ChainTax.

## 5. ChainTax Lite: escopo recomendado

| Entra (P0) | Fica de fora |
|---|---|
| Endereco Solana, historico por RPC/indexador, so SOL e USDC mais um token de cauda longa | agente LLM (fica so no Circuit Breaker) |
| Preco em BRL com nivel de prova e distancia ate o instante | DeFi complexo, NFT, outras redes |
| Custo medio e resultado por venda, **como intervalo** quando o dado e grosso | PDF, resumo semanal |
| Pacote do contador + `chaintax replay` | I3 |
| I1 (pacote de evidencia) | |
| I2 (reserva) so se I1 estiver fechado | |

**Stack: Go, binario unico, paginas HTML no servidor, em PT-BR**, em vez de Next.js + Node do PDF. Motivo: o cliente Coingecko, o JSON canonico e o padrao de testes ja existem e foram medidos no Circuit Breaker (copiar codigo generico e permitido); um binario unico e mais facil de o juiz rodar do zero; e dois ecossistemas custam tempo que nao temos. Contra: a interface e mais simples. Para a lente da trilha ("alguem novo em cripto usa sem ajuda?"), uma tela limpa vence um dashboard de dez abas, entao aceito o custo. O link "ao vivo" exige hospedar o binario; **[nao medido]** onde.

**Esforco:** o `03-trilha-consumer-apps.md` estimava 5 pessoa-dias para o ChainTax. Reaproveitar o que existe reduz isso, mas nao sei quanto, e video, README e teste como juiz somam ~1 dia por projeto (`README.md`, secao 1.3). **Nao vou prometer numero antes de validar a fonte do historico da carteira (dia 1 do plano).**

## 6. Cortes e ordem

1. Se a Seeker ou o Circuit Breaker atrasarem um marco, o ChainTax sai primeiro, sem discussao.
2. Dentro do ChainTax: I2, depois o token de cauda longa, depois o intervalo (cai para "ponto mais proximo + distancia"), depois o pacote do contador. **O que nao corta:** nivel de prova, "Sem preco" honesto, `chaintax replay` e I1, porque sao a razao de o ChainTax existir ao lado do Circuit Breaker.
3. Se em 10 dez o historico da carteira nao estiver chegando por RPC, o ChainTax morre ali, sem arrastar nada.

## 7. O que ainda nao sabemos

- **[nao medido]** Wallet Trades e Wallet PnL da Coingecko (o listing cita; cobertura, plano e formato nao verificados). O plano nao depende deles: o historico vem por RPC e a Coingecko so precifica.
- **[nao medido]** Profundidade historica dos endpoints onchain (so o de moedas foi testado, com BTC desde 2018, e SOL/BRL a 1 ano).
- **[nao medido]** Quantas chamadas uma carteira de algumas centenas de operacoes custa na cota de 500 req/min compartilhada com o Circuit Breaker.
- **[nao medido]** Leitura de historico de carteira na devnet.
- Regras fiscais brasileiras: nao verificadas e fora do produto.

## 8. Decisoes que dependem do Jeiel

| # | Decisao | Minha recomendacao |
|---|---|---|
| D7 | Ressuscitar o ChainTax em versao Lite, sabendo que ele corta primeiro? | Sim, **somente** se a Seeker e o Circuit Breaker estiverem nos marcos de 10 dez; senao, nao |
| D8 | ChainTax sem agente LLM, para a trilha AI Agents ficar so com o Circuit Breaker? | Sim |
| D9 | Stack Go em vez de Next.js/Node? | Sim |
| D10 | O contrato de integracao (pacote de evidencia + `/v1/provision`) entra no escopo do Circuit Breaker ja? | O registro de execucao com assinatura, sim (e T5); `cbctl export` e o agente de referencia so depois de D7 |
