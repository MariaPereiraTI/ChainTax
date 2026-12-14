# ChainTax - Documento Técnico de Software

> Exportado do Docs em 2026-12-08 (versão 0.1, rascunho). A versão editável e comentável fica no Docs; este arquivo é a cópia versionada no repositório. Os diagramas estão em Mermaid.
>
> **Nome (2026-12-08):** o produto se chamava Fisco.Sol e passou a se chamar **ChainTax**. Este arquivo só trocou o nome; o resto do conteúdo continua como estava.

> **Atualização de 2026-12-09. Estas decisões substituem o texto abaixo onde houver conflito** (lista completa em [README.md](README.md)):
> - **Moeda: USD.** Leia BRL como USD em RF-07, RF-08, RNF-11, §8.1, §9.2 e §10 (`vs=brl`, `*_brl`). A conversão USD para BRL e a interface em pt-BR deixam de valer.
> - **App mobile (React Native) com o motor em uma API em Go.** Não há motor local, WebAssembly nem interface web. ADR-06 e ADR-08 estão decididos.
> - **Privacidade:** a API recebe o endereço público da carteira, então RNF-03 e a linha "Vazamento de endereço" da §12.1 não valem como escritas. Onde o livro fica (servidor ou aparelho) ainda não foi decidido.
> - O texto fiscal brasileiro (DeCripto, DARF) é contexto de pesquisa, não regra do produto.

2026-12-08 · Kazemiya

Este documento especifica o ChainTax v2, um livro-razão verificável para carteiras Solana, e sua integração com o Solana Circuit Breaker; tudo aqui é proposta, nada foi implementado.

## 1. Controle do documento

Este é o rascunho 0.1 de uma especificação teórica: descreve o que o ChainTax deveria ser, e nada dele foi construído.

| Campo | Valor |
| --- | --- |
| Produto | ChainTax v2, livro-razão verificável para carteiras Solana |
| Versão do documento | 0.1 (rascunho) |
| Data | 2026-12-08 |
| Status | Proposta teórica, sem prazo e sem escopo de MVP |
| Responsável | Kazemiya |
| Público | Quem decide o produto, quem implementa e, depois, o contador que assina regras |
| Insumos | Proposta original em PDF, `04-chaintax-e-integracao.md`, `05-chaintax-visao-expandida.md` e o repositório do Circuit Breaker |

**Convenções de evidência.** Toda afirmação factual leva uma marca, para o leitor saber o quanto pode confiar nela.

| Marca | Significado |
| --- | --- |
| \[medido\] | Chamada real feita por nós, com resultado registrado |
| \[pesquisado\] | Fonte externa lida, não verificada por contador nem por jurista |
| \[hipótese\] | Plausível, ninguém testou |
| \[não medido\] | Sabemos que falta medir |

**Convenções de requisito.** O verbo *deve* indica requisito obrigatório, *deveria* indica desejável, e a prioridade segue MoSCoW (Must, Should, Could, Won't). Cada requisito tem um identificador estável (RF-nn, RNF-nn) usado na rastreabilidade da seção 17.

## 2. Visão, escopo e partes interessadas

O ChainTax é um livro-razão para carteiras Solana em que cada número é uma afirmação com evidência, grau de confiança e, quando a evidência não fecha, um intervalo. Imposto é uma lente opcional aplicada por cima do livro, definida por pacotes de regra assinados por contador.

### 2.1 Problema

Quem opera em Solana a partir do Brasil enfrenta seis problemas que as ferramentas de "calculadora" resolvem mal:

1. **Custo de aquisição fora da cadeia.** \[hipótese\] O custo em reais costuma estar numa corretora nacional, e o relatório on-chain começa com "custo desconhecido".
2. **Classificação ambígua.** Uma entrada de USDC pode ser compra, pagamento, presente, transferência própria ou *dust*, e a cadeia não diz qual.
3. **Preço ruim parece bom.** \[medido\] O pool de maior liquidez aparente de um token pode ser lixo; em cauda longa, um pool fino empurra custo e ganho.
4. **Swap é evento, não só movimento.** \[pesquisado\] Troca de cripto por cripto conta como permuta nas fontes lidas, e não pode ser contada duas vezes.
5. **Fiscalização mais ampla.** \[pesquisado, fonte secundária\] A IN RFB 2.291/2025 institui a DeCripto; o usuário passa a querer conciliar o que as corretoras informam com o que só ele sabe.
6. **Medo de exposição.** Ligar um endereço público a um CPF é sensível.

### 2.2 Objetivos

- **O1.** Mostrar cada valor em reais com o caminho completo até o dado bruto (resultado, lote, operação, preço, resposta da fonte, hash).
- **O2.** Representar a incerteza como intervalo e dizer de onde ela vem.
- **O3.** Transformar ambiguidade em pergunta ao usuário, e a resposta em evidência selada.
- **O4.** Recalcular tudo offline, a partir dos dados guardados, com resultado idêntico.
- **O5.** Manter os dados do usuário na máquina dele.
- **O6.** Consumir e emitir evidência no mesmo formato do Circuit Breaker, sem compartilhar código.

### 2.3 Fora do escopo

- Aconselhamento fiscal ou de investimento; o produto entrega fatos e faixas.
- Regra tributária embutida no motor; regra só existe como pacote assinado por contador.
- Movimentação de fundos; o ChainTax é somente leitura sobre a cadeia.
- Texto livre gerado por modelo de linguagem como fonte de qualquer número.
- DeFi, NFT, staking e empréstimo além do evento genérico "não classificado", que nunca entra em totais.

### 2.4 Partes interessadas

| Parte | Interesse | Observação |
| --- | --- | --- |
| Pessoa física operadora | Entender o resultado em reais e o que falta para fechá-lo | Primeiro usuário ainda em aberto (QA-01) |
| Contador | Aceitar o relatório e assinar pacotes de regra | \[hipótese\] É o usuário mais valioso; validar em entrevista |
| Time ou DAO com agentes | Razão por agente (centro de custo) | Depende da integração com o Circuit Breaker |
| Circuit Breaker | Fonte de evidência Comprovada e consumidor de snapshots | Produto separado, repositório separado |
| Mantenedores | Manter motor, adaptadores e pacotes | Kazemiya |

## 3. Glossário

Os termos abaixo têm um único sentido em todo o documento.

| Termo | Definição |
| --- | --- |
| Livro (ledger) | Conjunto de eventos, lotes, preços e respostas do usuário, sem nenhuma regra fiscal aplicada |
| Evento | Fato econômico derivado do fluxo líquido de uma transação para um endereço dono (troca, recebimento, pagamento, taxa) |
| Fluxo líquido | Diferença entre saldo pré e pós-transação de SOL e de tokens para o dono |
| Hipótese de classificação | Interpretação plausível de um evento ambíguo; o sistema guarda todas as plausíveis |
| Claim de preço | Registro de um preço com valor, intervalo, fonte, hash da resposta bruta e nível de prova |
| Nível de prova | Comprovado, Referência ou Sem preço (seção 9.2) |
| Lote | Quantidade adquirida de um ativo com custo e data, consumida por vendas segundo um método de custo |
| Lente | Aplicação de um pacote de regra sobre o livro, produzindo saída fiscal |
| Pacote de regra (rule pack) | Dado versionado com jurisdição, vigência, citação, parâmetros e assinatura de quem aprovou |
| Fila de perguntas | Lista de ambiguidades ordenada pelo quanto cada resposta reduz a incerteza |
| Valor da informação | Encolhimento esperado do intervalo do resultado se uma pergunta for respondida |
| Replay | Recálculo completo a partir dos dados guardados, sem rede |
| Pacote de evidência | Arquivo exportado pelo Circuit Breaker com decisão, âncora, resposta bruta e execução |
| Âncora | Transação Memo na Solana com o texto `scb1:<hash>:<id>`, que liga um registro à cadeia |
| JCS | JSON Canonicalization Scheme (RFC 8785), forma canônica usada antes do hash |
| Snapshot fiscal | Posição do mês publicada pelo ChainTax e assinada com ed25519, consumida pela política do Circuit Breaker |
| Circuit Breaker | Gateway que autentica agentes, decide APPROVE ou BLOCK por política determinística e ancora a evidência na Solana |
| DeCripto | Declaração de criptoativos da Receita Federal (IN RFB 2.291/2025) \[pesquisado\] |
| ALT | Address Lookup Table, tabela que permite a uma transação Solana referenciar mais contas |
| MoSCoW | Priorização em Must, Should, Could e Won't |

## 4. Contexto do sistema

O ChainTax é somente leitura sobre a cadeia: consome histórico, preço e extratos, e só troca evidência assinada com o Circuit Breaker.

```mermaid
flowchart LR
  U[Usuário<br/>responde e lê o relatório] <-->|perguntas| F
  A[Contador<br/>audita e assina regras] <-->|pacote| F
  X[Corretoras<br/>extratos em CSV] -->|CSV| F
  F["ChainTax<br/>livro-razão verificável<br/>eventos e lotes<br/>preço com nível de prova<br/>resultado em intervalo<br/>replay offline"]
  F -->|lê| R[RPC da Solana<br/>histórico e saldos]
  F -->|preço| G[CoinGecko<br/>preço histórico em BRL]
  F <-->|"pacote / snapshot"| C[Circuit Breaker<br/>outro produto, outro repositório]
  AG[Agentes de IA<br/>operam atrás do guardrail] -->|pedem ações| C
```

*Contexto do sistema (C4, nível 1): o ChainTax ao centro e 7 sistemas externos. O Circuit Breaker é outro produto.*

O diagrama mostra o sistema no nível de contexto (C4, nível 1): o ChainTax ao centro, as pessoas e fontes que o alimentam à esquerda e à direita, e o Circuit Breaker em outra cor por ser outro produto.

| Sistema externo | O que entrega ou recebe | Confiança |
| --- | --- | --- |
| RPC da Solana | Transações e saldos pré e pós | Corpo bruto guardado com hash; não confiável por si |
| CoinGecko | Preço histórico em BRL e por pool | Resposta bruta guardada com hash; vira Referência |
| Corretoras | Extratos CSV que o usuário fornece | Arquivo do usuário; casamento ambíguo vira pergunta |
| Circuit Breaker | Pacote de evidência (entra) e snapshot fiscal (sai) | Só aceito depois de verificado; nunca afrouxa um veredito |
| Contador | Pacote do relatório (sai) e pacote de regra assinado (entra) | Assinatura conferida contra chave pública conhecida |

## 5. Requisitos funcionais

São 25 requisitos: 14 Must formam o núcleo do livro verificável, 5 Should ampliam o uso com contador, corretoras e Circuit Breaker, 4 Could cobrem a integração avançada e 2 Won't fixam o que o produto nunca faz. Cada critério de aceite deve virar teste na seção 13.

| ID | Requisito | Prioridade | Critério de aceite |
| --- | --- | --- | --- |
| RF-01 | Ingerir o histórico de um endereço por RPC, guardando cada resposta bruta com hash | Must | Dado um endereço, todas as transações retornadas ficam guardadas com saldos pré e pós e hash da resposta; reimportar não duplica |
| RF-02 | Derivar eventos a partir do fluxo líquido do dono | Must | Para toda transação, a soma dos eventos por ativo é igual à variação de saldo do dono; um swap gera um evento de saída e um de entrada, nunca mais |
| RF-03 | Tratar casos especiais: aluguel de conta, wrap e unwrap de SOL, taxa de transação falha, swap em vários saltos | Must | Cada caso tem fixture que o classifica sem gerar ganho ou perda indevidos |
| RF-04 | Guardar todas as hipóteses plausíveis de um evento ambíguo | Must | Um evento sem evidência suficiente permanece com mais de uma hipótese e fora dos totais classificados |
| RF-05 | Gerar fila de perguntas ordenada pelo valor da informação | Must | A ordem da fila é reproduzível e a primeira pergunta é a de maior encolhimento esperado do intervalo |
| RF-06 | Registrar a resposta do usuário como evidência selada | Must | A resposta tem hash, instante e referência ao evento, entra na cadeia de evidência e dispara recálculo |
| RF-07 | Representar cada preço como claim com nível de prova Comprovado, Referência ou Sem preço | Must | Nenhum valor em reais aparece sem claim; Sem preço fica fora do total com o motivo registrado |
| RF-08 | Obter preço em BRL: histórico BRL direto quando existir, USD do pool vezes USD/BRL do mesmo instante para cauda longa | Must | O claim lista as duas consultas, seus hashes e o intervalo combinado |
| RF-09 | Escolher pool por regra determinística com liquidez mínima, mediana entre pools e descarte de pool destoante | Must | Para o mesmo dado, a mesma escolha; se nenhum pool passa, o resultado é Sem preço |
| RF-10 | Manter lotes e aplicar método de custo (custo médio e FIFO) | Must | Lote nunca fica negativo; quantidade conservada em todas as operações |
| RF-11 | Calcular o resultado como intervalo por aritmética de intervalos | Must | Todo resultado exibe mínimo, máximo e as operações que mais contribuem para a largura |
| RF-12 | Declarar carteiras próprias com prova de posse por assinatura de mensagem | Should | Transferência entre carteiras provadas não gera evento econômico; sem prova fica "declarado, não provado" |
| RF-13 | Importar extratos CSV de corretoras e casar saques com entradas na carteira | Should | Casamento inequívoco herda o custo do lote; ambíguo vira pergunta |
| RF-14 | Aplicar lentes por pacote de regra assinado | Should | Sem pacote ativo o produto só mostra fatos; cada número fiscal cita o pacote e a versão |
| RF-15 | Recalcular tudo offline (replay) a partir dos dados guardados | Must | O replay produz saída byte a byte igual e acusa qualquer divergência |
| RF-16 | Responder "por que este número?" com a cadeia até a resposta bruta | Must | De qualquer valor se chega, por links, ao hash da resposta da fonte |
| RF-17 | Gerar pacote para o contador, verificável sem o app | Should | Um verificador independente valida hashes e referências do pacote |
| RF-18 | Verificar pacote de evidência do Circuit Breaker e casar por assinatura de transação (fluxo A) | Should | Pacote válido eleva o preço a Comprovado; pacote adulterado aparece como "não confere" sem sumir |
| RF-19 | Publicar snapshot fiscal assinado com a posição do mês (fluxo B) | Could | O snapshot traz valor, faixa de incerteza, validade e assinatura ed25519 |
| RF-20 | Simular o impacto de uma operação antes da execução (fluxo C) | Could | A simulação não grava nada e devolve o resultado com hash |
| RF-21 | Mostrar razão por agente (fluxo D) | Could | Cada decisão do Circuit Breaker é atribuída ao id do agente e o total fecha com o livro |
| RF-22 | Expor API ou servidor MCP somente leitura (fluxo F) | Could | Nenhuma chamada altera o livro; toda resposta cita o nível de prova |
| RF-23 | Colocar dust e tokens desconhecidos em quarentena, fora dos totais | Must | Token sem preço confiável nunca vira ganho; a quarentena é listada no relatório |
| RF-24 | Usar modelo de linguagem como fonte de qualquer número ou classificação | Won't | Fora de escopo: texto gerado só reescreve fatos e passa pelo verificador de números (seção 9.7) |
| RF-25 | Mover fundos ou assinar transações em nome do usuário | Won't | Fora de escopo: o ChainTax é somente leitura sobre a cadeia |

## 6. Requisitos não funcionais e restrições

Os requisitos que mais pesam são determinismo, privacidade e falha fechada, porque o produto vive de o usuário e o contador poderem confiar em cada número. Desempenho fica sem meta numérica até haver medição.

| ID | Categoria | Requisito | Verificação |
| --- | --- | --- | --- |
| RNF-01 | Reprodutibilidade | O mesmo conjunto de dados guardados produz a mesma saída em qualquer máquina, sem rede | `chaintax replay` compara a saída com a anterior, byte a byte |
| RNF-02 | Determinismo | O motor não usa relógio, aleatoriedade, rede nem ponto flutuante; a aritmética é decimal exata | Teste que executa o motor duas vezes e em máquinas diferentes e compara |
| RNF-03 | Privacidade | Histórico, extratos e respostas do usuário não saem da máquina; o servidor é proxy de preço sem estado | Inspeção do tráfego: nenhuma requisição carrega endereço ou extrato |
| RNF-04 | Segredos | Chaves e URLs com credencial usam um tipo `Secret` que imprime `[redacted]`; arquivos de estado com modo 0600; varredura de segredos no CI | Testes de não vazamento em logs e erros; scanner com autoteste |
| RNF-05 | Falha fechada | Dado ausente, velho, inconsistente ou de pool suspeito resulta em Sem preço ou em pergunta, nunca em valor presumido | Cenários de falha por fonte, cada um com resultado esperado |
| RNF-06 | Integridade | Todo registro é serializado em JCS (RFC 8785), selado com SHA-256 e encadeado por `prev_hash` | Adulteração de um campo quebra o hash e é acusada pelo verificador |
| RNF-07 | Interoperabilidade | O formato de evidência é uma especificação; o ChainTax tem verificador próprio, sem importar código do Circuit Breaker | Mesmos vetores de teste aceitos pelos dois verificadores |
| RNF-08 | Observabilidade | Logs estruturados sem dado pessoal, sem endereço completo e sem segredo | Revisão automática de campos de log |
| RNF-09 | Cobertura | O relatório declara o período realmente coberto pelo RPC usado | Teste com RPC que perdeu histórico antigo |
| RNF-10 | Cota externa | Chamadas de preço respeitam a cota da CoinGecko, com cache por (ativo, hora) | Teste de cache e de limite de taxa |
| RNF-11 | Localização | Interface em português do Brasil; instantes guardados em UTC e exibidos no horário de Brasília | Teste de virada de mês em fusos diferentes |
| RNF-12 | Testabilidade | Testes de propriedade, dois motores independentes de custo e testes de mutação nos verificadores | Relatório de mutação com sobreviventes explicados |
| RNF-13 | Desempenho | \[não medido\] Meta definida depois de medir uma carteira grande sintética no navegador (H4) | A definir |

### 6.1 Restrições

- **Fonte de preço.** CoinGecko. \[medido\] BRL histórico funciona com um ponto por hora; os endpoints onchain respondem em USD.
- **Leitura da cadeia.** RPC da Solana. \[pesquisado\] `getTransaction` traz saldos pré e pós por conta e por token; transações com ALT exigem resolver os endereços carregados.
- **Regra fiscal.** Nenhuma regra tributária no código; só pacote assinado por contador.
- **Linguagem.** Proposta: Go, por compilar para WebAssembly e manter o motor único no servidor e no navegador. \[hipótese\] A decisão final fica no ADR-08.
- **Repositórios.** Um repositório e um README por produto; o ChainTax e o Circuit Breaker não compartilham código.
- **Demonstração.** \[não medido\] A leitura de histórico na devnet ainda não foi testada (H8).

## 7. Arquitetura

A arquitetura separa um núcleo determinístico que roda na máquina do usuário das três bordas com rede, e grava tudo num livro de só anexar.

```mermaid
flowchart TB
  U[Usuário e contador<br/>perguntas e relatório] <--> I
  I["Interface local<br/>CLI e web em WebAssembly"] <-->|chama| M
  X[Corretoras<br/>extratos em CSV] -->|CSV| M
  C[Circuit Breaker<br/>pacote e snapshot] <-->|"pacote / snapshot"| M
  M["Motor ChainTax<br/>Go, determinístico<br/>eventos, preço, lotes,<br/>intervalos, lentes, replay"] <-->|grava e lê| L["Livro local<br/>só de anexar, com hash"]
  M -->|lê| R[RPC da Solana<br/>histórico e saldos]
  M -->|preço| P["Proxy de preço<br/>servidor sem estado"]
  P -->|consulta| G[CoinGecko<br/>preço histórico]
```

*Containers (C4, nível 2): Interface local, Motor ChainTax e Livro local ficam na máquina do usuário; o Proxy de preço é o único servidor; os demais são externos.*

O diagrama mostra os containers (C4, nível 2). O Motor ChainTax é uma biblioteca Go; a mesma biblioteca roda na CLI e, compilada para WebAssembly, na interface web. O único componente de servidor é o proxy de preço, que não recebe endereço nem extrato.

### 7.1 Princípios

- O núcleo (C2 a C6 e C8) é feito de funções puras sobre dados com hash, sem relógio, aleatoriedade, rede nem ponto flutuante.
- A rede só existe nas bordas: C1 (RPC), C13 (proxy de preço) e C12 (ponte com o Circuit Breaker).
- Toda borda guarda a resposta bruta com hash antes de qualquer interpretação.
- Todo resultado passa pelo livro (C7); nada o edita, e correção é um registro novo.
- O ChainTax não importa código do Circuit Breaker; os dois falam por arquivo, HTTP e assinatura.

### 7.2 Componentes do motor

| ID | Componente | Responsabilidade | Container |
| --- | --- | --- | --- |
| C1 | Ingestor | Busca transações por RPC, resolve ALT e guarda o corpo bruto com hash | Motor ChainTax |
| C2 | Derivador de eventos | Converte fluxo líquido em eventos; trata rent, wSOL, taxa e multi-hop; manda dust para quarentena | Motor ChainTax |
| C3 | Classificador | Mantém hipóteses, gera a fila de perguntas por valor da informação e registra as respostas | Motor ChainTax |
| C4 | Resolvedor de preço | Produz claims com nível de prova, escolhe pool e converte para BRL | Motor ChainTax |
| C5 | Motor de custo | Lotes, FIFO, custo médio e aritmética de intervalos | Motor ChainTax |
| C6 | Lentes | Aplica um pacote de regra assinado sobre o livro | Motor ChainTax |
| C7 | Livro | Armazena registros em JCS, com SHA-256 e `prev_hash`, só de anexar | Livro local |
| C8 | Replay e verificadores | Replay offline; verifica cadeia, corpos brutos e pacotes | Motor ChainTax |
| C9 | Importador de corretoras | Um adaptador de CSV por corretora e casamento de saques com entradas | Motor ChainTax |
| C10 | Relatório | Relatório com faixa e "por que este número"; pacote do contador | Interface local |
| C11 | Carteiras | Declaração de carteiras e prova de posse por assinatura | Motor ChainTax |
| C12 | Ponte com o Circuit Breaker | Verifica pacotes, emite snapshots e responde à prévia de impacto | Motor ChainTax |
| C13 | Proxy de preço | Guarda a chave da CoinGecko, aplica cache e rate limit | Proxy de preço |
| C14 | API somente leitura | `position`, `cost_basis` e `impact_preview` (opcional) | Interface local |

### 7.3 Fluxo de dados

1. O Ingestor traz as transações e grava o corpo bruto no livro.
2. O Derivador gera eventos pelo fluxo líquido e o Classificador anexa as hipóteses.
3. Cada pergunta aberta aparece na fila; a resposta do usuário entra no livro como registro selado.
4. O Resolvedor de preço anexa um claim a cada evento que precisa de valor.
5. O Motor de custo forma os lotes e calcula o resultado como intervalo.
6. Se houver pacote de regra ativo, a Lente produz a saída fiscal; sem pacote, o relatório mostra só fatos.
7. O Relatório e o pacote do contador citam, para cada número, a cadeia até o dado bruto.

## 8. Modelo de dados

O livro é só de anexar: nenhum registro é editado, uma correção é um registro novo que aponta para o anterior. Quantidades e valores são textos decimais exatos (nunca números de ponto flutuante), com a mesma gramática estrita já usada no Circuit Breaker para preços.

### 8.1 Entidades

| Entidade | Campos principais | Observação |
| --- | --- | --- |
| Wallet | `address`, `ownership` (provada, declarada), `proof_signature` | Prova de posse por assinatura de mensagem (RF-12) |
| RawTx | `signature`, `slot`, `block_time`, `raw_hash`, corpo bruto | Resposta do RPC guardada inteira; o URL do RPC nunca é gravado |
| Event | `id`, `tx_signature`, `owner`, `kind`, `asset`, `amount`, `direction`, `status` | `kind`: swap, receipt, payment, fee, rent, wrap, lp, unclassified |
| Hypothesis | `id`, `event_id`, `kind`, `state` (plausível, confirmada, rejeitada) | Sem probabilidade numérica inventada |
| Question | `id`, `event_id`, `template`, `voi_interval_shrink`, `state` | `state`: aberta, respondida, não sei |
| Answer | `id`, `question_id`, `value`, `at`, `record_hash`, `prev_hash` | Evidência selada pelo usuário |
| PriceClaim | `asset`, `at`, `point_brl`, `lo_brl`, `hi_brl`, `source`, `queried_at`, `raw_hash`, `distance`, `granularity`, `pool_liquidity`, `proof_level` | `proof_level`: comprovado, referência, sem preço |
| Lot | `id`, `asset`, `qty`, `unit_cost_lo`, `unit_cost_hi`, `origin`, `acquired_at` | `origin`: evento on-chain ou importação de corretora |
| Realization | `sale_event`, `lots_consumed[]`, `gain_lo`, `gain_hi`, `method` | Resultado como intervalo |
| CexImport | `source_name`, `file_hash`, `rows`, `matches[]` | O arquivo original fica guardado pelo hash |
| RulePack | `id`, `jurisdiction`, `valid_from`, `valid_to`, `citation`, `params`, `approved_by`, `approved_at`, `signature` | Dado versionado, nunca código |
| LensOutput | `rulepack_id`, `rulepack_version`, `period`, `values`, `interval` | Cita o pacote que produziu cada número |
| Snapshot | `period`, `sales_brl_lo`, `sales_brl_hi`, `issued_at`, `expires_at`, `pubkey`, `signature` | Consumido pelo Circuit Breaker (fluxo B) |
| Bundle | `decision`, `anchor`, `quote_raw`, `execution`, `gateway_pubkey` | Pacote do Circuit Breaker (fluxo A) |

### 8.2 Registro de evidência

Todo registro produzido pelo ChainTax (resposta do usuário, claim de preço, snapshot, relatório) usa o mesmo envelope. O hash cobre o envelope sem o campo `record_hash`, serializado em JCS. Os valores abaixo são ilustrativos.

```json
{
  "schema_version": "chaintax/1",
  "type": "answer",
  "id": "ans_0001",
  "prev_hash": "<hash64 do registro anterior>",
  "created_at": "2026-12-08T12:00:00Z",
  "payload": {
    "question_id": "q_0007",
    "event_id": "ev_0042",
    "value": "own_wallet"
  },
  "record_hash": "<sha256 em 64 caracteres hexadecimais>"
}
```

### 8.3 Invariantes

- Para cada transação e cada ativo, a soma dos eventos do dono é igual à variação de saldo (conservação).
- A quantidade de um lote nunca fica negativa.
- Um evento "não classificado" nunca entra em total.
- Um valor em reais sem PriceClaim não existe; a ausência vira Sem preço.
- Todo registro tem `prev_hash` igual ao `record_hash` do anterior da mesma cadeia.

## 9. Algoritmos centrais

Todos os algoritmos são funções puras sobre dados com hash; os limiares citados são parâmetros nomeados cujos valores ainda precisam ser calibrados \[não medido\].

### 9.1 Eventos por fluxo líquido

[pesquisado] `getTransaction` devolve `preBalances` e `postBalances` (SOL, alinhados às contas da transação) e `preTokenBalances` e `postTokenBalances` (por conta de token, com mint e dono). O evento sai da diferença entre pré e pós do dono, sem decodificar o programa chamado.

```text
derive_events(tx, owner):
  contas = tx.contas + enderecos_carregados(tx.alt)      # resolve ALT
  fluxo = {}
  para cada conta que pertence a owner:
    fluxo[SOL]   += post_lamports - pre_lamports
    fluxo[mint]  += post_token    - pre_token
  descontar de fluxo[SOL]: taxa da tx (cobrada mesmo se falhou)
  separar aluguel (rent) de contas criadas ou fechadas
  tratar wSOL: wrap e unwrap sao mudanca de forma, nao venda
  classificar pela forma do fluxo (tabela abaixo)
  devolver eventos, cada um com a lista de hipoteses plausiveis
```

| Forma do fluxo do dono | Evento candidato |
| --- | --- |
| Um ativo sai, outro ativo diferente entra | Troca (swap) |
| Um ativo sai, nada entra, destino externo | Pagamento ou transferência de saída |
| Um ativo entra, nada sai | Recebimento (origem ambígua, gera pergunta) |
| Só SOL sai, valor pequeno | Taxa ou aluguel de conta |
| Vários ativos saem e um token de liquidez entra | Depósito em liquidez |
| Entrada de token desconhecido de valor irrisório | Suspeita de dust, vai para quarentena |

Em swap com vários saltos só o primeiro e o último ativo importam para o dono. Transferência entre carteiras provadas (RF-12) não gera evento econômico.

### 9.2 Claims de preço e níveis de prova

| Nível | Condição | Entra no total |
| --- | --- | --- |
| Comprovado | O preço vem de pacote do Circuit Breaker que o verificador do ChainTax validou (hash, resposta bruta, Memo na rede) | Sim |
| Referência | Histórico da CoinGecko com instante, granularidade e distância até a operação registrados | Sim, com intervalo |
| Sem preço | Nenhuma fonte aceitável, ou todos os pools reprovados | Não, com o motivo |

O caminho para reais tem duas formas. \[medido\] Para ativos com cotação direta, `/coins/{id}/market_chart/range` com `vs_currency=brl` responde com um ponto por 60 minutos, inclusive um ano atrás. \[não medido\] Para cauda longa, o preço onchain vem em USD e é multiplicado pelo USD/BRL do mesmo instante, usando o par USDC/BRL como proxy (medido em uma amostra). As duas consultas viram dois claims, e o intervalo final combina os dois.

### 9.3 Escolha de pool

```text
escolher_pool(ativo, instante):
  candidatos = pools do ativo com dados no instante
  descartar se: reserva < RESERVA_MIN, volume ou n_trades incoerentes,
                trade marcado is_anomalous, preco destoa da mediana
  se nenhum sobra: devolver SEM_PRECO(motivo)
  preco = mediana dos precos dos sobreviventes
  intervalo = [min, max] dos sobreviventes, alargado pela distância temporal
  devolver claim(preco, intervalo, pools usados, hashes)
```

[medido] O pool de topo de um token pode ser lixo, `is_anomalous` existe por trade, e o SOL difere entre 1,0% e 1,2% entre o endpoint simples e o onchain. Esses fatos justificam usar mediana e intervalo, e preferir "não sei" a um custo que um pool fino consiga empurrar.

### 9.4 Aritmética de intervalos

Cada termo é um intervalo fechado de números decimais exatos, e as operações propagam a incerteza de forma determinística, sem probabilidade.

```latex
[a,b] - [c,d] = [a-d,\; b-c] \qquad [a,b]\cdot[c,d] = [ac,\; bd] \quad (a,c \ge 0)
```

```latex
\text{resultado} = \sum_{v \in \text{vendas}} \left( q_v \cdot P_v - \sum_{l \in \text{lotes}(v)} q_{v,l} \cdot C_l \right)
```

Aqui `P_v` é o intervalo de preço da venda e `C_l` o intervalo de custo unitário do lote. A largura do resultado é somada por operação, e o relatório lista as que mais contribuem.

### 9.5 Lotes e método de custo

Cada compra cria um lote. Uma venda consome lotes na ordem do método (FIFO) ou pela média ponderada (custo médio). A ordem depende só de datas on-chain exatas, então não carrega incerteza; só o custo carrega. O mesmo livro roda nos dois métodos para mostrar a sensibilidade, como comparação de fatos e nunca como recomendação.

### 9.6 Fila de perguntas e valor da informação

Para cada pergunta aberta, o sistema recalcula o resultado sob cada hipótese plausível e mede o pior caso de encolhimento do intervalo.

```latex
\text{VOI}(q) = W_{\text{atual}} - \max_{h \in H(q)} W_h
```

`W` é a largura do intervalo do resultado e `H(q)` o conjunto de hipóteses plausíveis da pergunta. A fila ordena por VOI decrescente e desempata pelo id, para ser reproduzível. Uma resposta "não sei" é registrada e mantém a hipótese aberta.

### 9.7 Verificador mecânico de números

Se um dia houver texto gerado por modelo, uma etapa determinística extrai cada número e cada identificador do texto e exige que cada um seja igual a um fato citado por id. Texto com número sem origem é descartado. A mesma técnica serve ao Analyst do Circuit Breaker.

### 9.8 Replay

```text
chaintax replay <livro>:
  1. verificar a cadeia: recomputar cada record_hash e prev_hash
  2. verificar cada corpo bruto contra seu raw_hash
  3. refazer eventos, claims, lotes e resultados a partir dos corpos brutos
  4. comparar byte a byte com a saida guardada
  5. sair com 0 (identico), 1 (diverge) ou 2 (nao foi possivel verificar)
```

Os códigos de saída seguem o `cbctl verify` do Circuit Breaker.

## 10. Interfaces

O produto tem três interfaces: a linha de comando `chaintax` para uso local e testes, um proxy de preço HTTP sem estado e os formatos de arquivo trocados com o contador e com o Circuit Breaker. Os nomes abaixo são propostas.

### 10.1 Linha de comando

| Comando | Função | Saída |
| --- | --- | --- |
| `chaintax init` | Cria o livro local (arquivo com modo 0600) | Código 0 |
| `chaintax wallet add <endereço> [--prove]` | Declara uma carteira; com `--prove`, assina uma mensagem como prova de posse | Código 0 |
| `chaintax ingest <endereço>` | Importa o histórico por RPC e guarda os corpos brutos | Resumo de cobertura |
| `chaintax import-cex <arquivo.csv> --source <nome>` | Importa extrato de corretora e propõe casamentos | Lista de casamentos e de pendentes |
| `chaintax questions` | Lista a fila de perguntas por valor da informação | Tabela |
| `chaintax answer <id> <valor>` | Registra a resposta como evidência selada | Código 0 |
| `chaintax report [--lens <pacote>]` | Gera o relatório com faixa, cobertura e perguntas pendentes | Arquivo |
| `chaintax explain <valor-ou-id>` | Mostra a cadeia até a resposta bruta | Texto ou JSON |
| `chaintax replay` | Recalcula tudo offline e compara com a saída guardada | Código 0, 1 ou 2 |
| `chaintax verify-bundle <arquivo>` | Verifica um pacote de evidência do Circuit Breaker | Código 0, 1 ou 2 |
| `chaintax export --accountant` | Gera o pacote para o contador | Arquivo |
| `chaintax rulepack verify <arquivo>` | Confere assinatura, vigência e citação de um pacote de regra | Código 0 ou 1 |
| `chaintax snapshot --period <AAAA-MM>` | Emite o snapshot fiscal assinado (fluxo B) | JSON |

Os códigos de saída de `replay` e `verify-bundle` são 0 (confere), 1 (não confere) e 2 (não foi possível verificar), iguais aos do `cbctl verify`. A chave do RPC e o caminho da chave de assinatura vêm de variáveis de ambiente, nunca de argumentos de linha de comando, e nenhuma saída imprime o URL do RPC nem a chave privada.

### 10.2 Proxy de preço HTTP

Servidor sem estado que guarda a chave da CoinGecko e responde preço por ativo e hora. Ele nunca recebe endereço de carteira nem extrato.

| Método e caminho | Entrada | Resposta |
| --- | --- | --- |
| `GET /v1/price` | `asset`, `at` (instante UTC arredondado à hora), `vs=brl` | Claim de preço com `raw_hash`, intervalo e fonte |
| `GET /v1/health` | Nenhuma | Estado do serviço, sem detalhes internos |

Erros seguem o princípio de falha fechada: 404 e `no_price` com o motivo quando nenhuma fonte é aceitável, e 429 com `Retry-After` quando a cota se esgota. O cache é por `(ativo, hora)`, o que não identifica ninguém.

### 10.3 Formatos de arquivo

| Arquivo | Conteúdo | Formato |
| --- | --- | --- |
| Livro | Registros encadeados e corpos brutos | Arquivo local; exportação cifrada para backup ou para o contador |
| Pacote do contador | Relatório, claims, respostas, corpos brutos referenciados, pacotes de regra usados | Arquivo único verificável por `verify-bundle` |
| Pacote de regra | Parâmetros, vigência, citação e assinatura | JSON com envelope da seção 8.2 |
| Snapshot fiscal | Posição do mês e validade | JSON com assinatura ed25519 |

Exemplo ilustrativo de snapshot (valores fictícios):

```json
{
  "schema_version": "chaintax-snapshot/1",
  "period": "2026-12",
  "sales_brl_lo": "0.00",
  "sales_brl_hi": "0.00",
  "issued_at": "2026-12-08T12:00:00Z",
  "expires_at": "2026-12-08T13:00:00Z",
  "pubkey": "<chave pública ed25519>",
  "signature": "<assinatura sobre o JCS dos campos acima>"
}
```

### 10.4 API ou servidor MCP somente leitura (opcional)

Três operações: `position` (posição de um ativo), `cost_basis` (custo de um ativo) e `impact_preview` (simulação sem gravar). Nenhuma altera o livro, e toda resposta cita o nível de prova dos números devolvidos.

## 11. Integração com o Circuit Breaker

A integração usa só arquivo, HTTP e assinatura, sem código compartilhado; do lado do Circuit Breaker existem hoje a âncora e a verificação, e todo o resto desta seção é proposta.

### 11.1 Estado de cada lado

| Capacidade | Onde | Estado |
| --- | --- | --- |
| Âncora Memo e `cbctl verify` | Circuit Breaker | Existe e foi verificada de ponta a ponta na devnet; está no ramo `feature/t2-4-ancora-verify`, ainda sem commit |
| Executor que assina a transferência e registra a assinatura (T5) | Circuit Breaker | Não existe |
| Exportação do pacote de evidência (`cbctl export`) | Circuit Breaker | Proposto |
| Veredito REVIEW (T3.6) | Circuit Breaker | Pendente |
| Regra `fiscal_context` na política | Circuit Breaker | Proposto |
| Verificador de pacote e emissão de snapshot | ChainTax | Proposto |

### 11.2 Fluxo A: o Circuit Breaker prova, o ChainTax consome

```mermaid
sequenceDiagram
  participant AG as Agente de IA
  participant CB as Circuit Breaker
  participant SOL as Solana
  participant FI as ChainTax
  AG->>CB: 1. pede a transferência
  CB->>SOL: 2. grava a âncora Memo
  CB-->>SOL: 3. envia a transferência (proposto)
  CB-->>FI: 4. pacote em arquivo (proposto)
  FI-->>SOL: 5. confere a âncora (proposto)
  SOL-->>FI: 6. devolve a transação
  Note over FI: 7. casa por assinatura e<br/>eleva o preço a Comprovado
```

*Fluxo A. Seta contínua: já existe no Circuit Breaker. Setas tracejadas: propostas, ainda não existem (o passo 6 é a resposta da rede ao passo 5).*

O pacote exportado tem decisão, âncora, resposta bruta da CoinGecko, registro de execução e chave pública do gateway. O ChainTax verifica por conta própria (hash, corpo bruto e Memo na rede) e casa pela assinatura da transferência com o histórico da carteira. Quem bate sobe a Comprovado; quem não bate fica Referência, sem esconder o pacote que não conferiu. Subproduto: a conciliação entre o valor decidido e o realizado na cadeia.

### 11.3 Fluxo B: o ChainTax alimenta a política do Circuit Breaker

```mermaid
sequenceDiagram
  participant FI as ChainTax
  participant CB as Circuit Breaker
  participant AG as Agente de IA
  FI-->>CB: 1. snapshot assinado do mês (proposto)
  AG->>CB: 2. pede a transferência
  Note over CB: 3. a política fiscal_context confere:<br/>dentro do limite: segue o motor<br/>cruza o limite do usuário: REVIEW<br/>snapshot ausente, velho ou inválido: BLOCK
  CB->>AG: 4. veredito e evidência com o snapshot
```

*Fluxo B. O snapshot do ChainTax só pode apertar o veredito, nunca afrouxar. A regra `fiscal_context` e o veredito REVIEW são propostas.*

O usuário escolhe um limite dele, por exemplo um teto mensal de saída em reais. O Circuit Breaker trata o snapshot como mais uma entrada externa, como trata a resposta da CoinGecko: guarda corpo, hash e assinatura dentro da evidência da decisão, e o replay usa o snapshot guardado sem consultar o ChainTax. O limite é do usuário e o produto não afirma que ele corresponda a nenhuma regra fiscal. Como o Circuit Breaker hoje só faz transferências, a primeira versão usa um limite de saída para fora das carteiras próprias (R8).

### 11.4 Contrato entre os dois

| Objeto | Campos mínimos | Quem produz |
| --- | --- | --- |
| Pacote de evidência | `decision`, `anchor`, `quote_raw`, `execution` (com a assinatura da transferência), `gateway_pubkey` | Circuit Breaker |
| Snapshot fiscal | `period`, `sales_brl_lo`, `sales_brl_hi`, `issued_at`, `expires_at`, `pubkey`, `signature` | ChainTax |

| Condição | Resultado no ChainTax | Resultado no Circuit Breaker |
| --- | --- | --- |
| Hash do pacote não bate | "pacote não confere"; preço fica Referência | Não se aplica |
| Pacote sem registro de execução | Não casa; preço fica Referência | Não se aplica |
| Snapshot ausente | Não se aplica | BLOCK |
| Snapshot expirado | Não se aplica | BLOCK |
| Assinatura do snapshot inválida | Não se aplica | BLOCK |
| Posição dentro do limite | Não se aplica | A decisão do motor segue sem mudança |
| Posição cruza o limite | Não se aplica | REVIEW (BLOCK se o usuário configurar) |

### 11.5 Demais fluxos

| Fluxo | O que faz | Depende de |
| --- | --- | --- |
| C. Prévia de impacto | Antes de executar, o Circuit Breaker pergunta ao ChainTax o que muda; a resposta entra na decisão como `fiscal_preview` com hash e depois é comparada ao realizado | Fluxo B e executor (T5) |
| D. Contabilidade por agente | Cada decisão carrega o id do agente e o ChainTax mostra um razão por agente | Fluxo A |
| E. Reserva automática | O ChainTax calcula o valor a separar e o agente pede a transferência para a carteira de reserva pelo Circuit Breaker, com destino único permitido; o ChainTax continua somente leitura | Fluxo A e executor (T5) |
| F. ChainTax como ferramenta | API ou servidor MCP somente leitura para outros agentes | RF-22 |

## 12. Segurança e privacidade

A regra que atravessa o desenho é que **dado externo só pode aumentar a cautela, nunca diminuí-la**: um snapshot, um pacote ou um texto gerado pode levar o sistema a pedir revisão ou recusar, mas nunca a aceitar o que o motor recusaria.

### 12.1 Modelo de ameaças

| Ameaça | Vetor | Controle | Req. |
| --- | --- | --- | --- |
| Pacote do Circuit Breaker forjado ou editado | Alterar valor, hash ou resposta bruta | O verificador do ChainTax reprova (hash, corpo bruto, Memo, assinante); a operação aparece como "pacote não confere" e não some | RF-18 |
| Pacote real de outra carteira | Reaproveitar pacote legítimo | Não casa por assinatura de transação com o histórico; ignorado | RF-18 |
| Snapshot fiscal forjado | Inventar posição para afrouxar o limite | Assinatura ed25519 não bate com a chave pública configurada no Circuit Breaker; resulta em BLOCK | RF-19 |
| Snapshot real, mas velho | Repetir um snapshot antigo | Validade e idade máxima na política; dado velho resulta em BLOCK | RF-19 |
| ChainTax comprometido | Enviar limite frouxo | O snapshot só pode apertar (REVIEW ou BLOCK), nunca afrouxar o veredito do motor | RF-19 |
| Circuit Breaker comprometido | Enviar preço falso como Comprovado | O ChainTax reconfere o preço contra a resposta bruta e a fonte; divergência rebaixa para Referência com aviso | RF-07 |
| Pool manipulado | Inflar custo ou ganho com pool fino | Liquidez mínima, mediana, `is_anomalous`; sem pool aceitável, Sem preço | RF-09 |
| Token falso ou envenenamento de endereço | Enviar dust com preço inflado | Quarentena fora dos totais | RF-23 |
| Pacote de regra falso | Trocar parâmetros fiscais | Assinatura do contador conferida contra chave pública conhecida; sem assinatura válida, a lente não roda | RF-14 |
| Adulteração do livro local | Editar um registro | Cadeia de hashes e replay acusam; o livro é só de anexar | RNF-01, RNF-06 |
| Vazamento de endereço | Enviar a carteira a um servidor | Motor local e proxy de preço sem estado; nenhuma requisição carrega endereço | RNF-03 |
| Vazamento por link externo | Abrir explorador com o endereço | Links externos só por clique explícito | RNF-03 |
| Segredo em log ou erro | Chave ou URL do RPC impresso | Tipo `Secret`, varredura de segredos no CI, testes de não vazamento | RNF-04 |
| Redirecionamento malicioso | Resposta HTTP que redireciona a outro host | Clientes HTTP recusam redirecionamentos e usam host fixo | RNF-04 |
| Texto gerado com número inventado | Modelo de linguagem escreve valor sem origem | Verificador mecânico de números; o modelo nunca é fonte | RF-24 |

### 12.2 Chaves e segredos

- A chave de assinatura do snapshot é ed25519, fica em arquivo com modo 0600 e o programa recusa iniciar se as permissões forem mais abertas, como já faz o Circuit Breaker com a chave do gateway.
- A chave pública correspondente é configurada no Circuit Breaker; a chave privada nunca sai do ChainTax.
- A chave da CoinGecko e o URL do RPC existem só como `Secret` e em variáveis de ambiente; arquivos `.env` não entram no controle de versão.
- A rotação de chaves é uma questão em aberto (QA-06).

### 12.3 Limite conhecido da verificação offline

Um registro e sua âncora forjados em conjunto por quem possui a chave do gateway passam na verificação offline e falham na online, quando o verificador consulta a transação Memo na rede. O mesmo limite vale para o verificador do ChainTax, e o relatório indica se um preço foi verificado offline ou online.

## 13. Estratégia de testes e qualidade

O produto afirma números, então a estratégia gira em torno de três perguntas: o livro conserva quantidades, dois motores independentes concordam, e uma adulteração é sempre pega.

| Nível | O que cobre | Técnica |
| --- | --- | --- |
| Unitário | Gramática de preço, aritmética de intervalos, seleção de pool, `Secret` | Casos de tabela e fixtures conferidas à mão |
| Propriedade | Conservação de quantidade, lote nunca negativo, swap sem contagem dupla, soma dos resultados realizados mais variação não realizada igual à variação patrimonial | Geração de carteiras sintéticas aleatórias com semente fixa |
| Dois motores | Custo e resultado calculados por dois programas independentes, um deles mínimo e em outra linguagem ou planilha | Comparação sobre muitas carteiras sintéticas; divergência é bug de um dos dois |
| Fixtures de cadeia | Transações reais ou sintéticas com resposta bruta guardada: rent, wSOL, multi-hop, ALT, taxa de transação falha | Respostas gravadas, sem rede nos testes |
| Replay | Saída idêntica byte a byte; adulteração acusada | `chaintax replay` em todo teste de integração |
| Adversarial | Pool manipulado, dust, snapshot forjado ou velho, pacote adulterado | Um cenário por linha da tabela 12.1, com resultado esperado |
| Mutação | Verificadores e seleção de pool | Mutantes de código; cada sobrevivente é morto por novo teste ou explicado como equivalente |
| Integração com o Circuit Breaker | Pacote real, verificação online na devnet, snapshot aceito e recusado | Teste com etiqueta `integration`, fora do `make check` padrão |
| Segurança | Não vazamento de chave e URL, permissões 0600, recusa de redirecionamento | Varredura de segredos com autoteste; testes de erro e de log |

### 13.1 Critérios de qualidade

- Nenhum requisito Must sem teste que o cubra (seção 17).
- Todo dado de teste é rotulado como sintético ou como real, e dado sintético nunca é apresentado como real.
- Relatório de mutação sem sobrevivente não explicado nos verificadores.
- Testes de integração não mudam o resultado da suíte unitária quando a rede cai.

### 13.2 O que ainda não foi medido

- A taxa de eventos "não classificados" sobre carteiras reais (H2).
- A largura típica do intervalo (H3).
- O custo por carteira das chamadas da CoinGecko, incluindo Wallet Trades e PnL (H7).

## 14. Implantação, operação e evolução

A implantação depende de uma decisão ainda aberta (QA-02): motor local no navegador ou conta no servidor. A tabela mostra o que muda em cada modo.

| Aspecto | Local-first (recomendado) | Servidor com conta |
| --- | --- | --- |
| Onde roda o motor | No navegador do usuário, compilado para WebAssembly | No servidor |
| O que o servidor guarda | Nada do usuário; só a chave da CoinGecko e o cache por (ativo, hora) | Histórico, extratos e respostas |
| Backup | Exportação cifrada do livro, a cargo do usuário | Backup do servidor |
| Compartilhar com o contador | Pacote cifrado entregue por arquivo | Acesso por conta |
| Risco principal | Perda do livro; desempenho em carteira grande (H4, \[não medido\]) | Concentra dados sensíveis e vínculo endereço e CPF |

### 14.1 Operação do proxy de preço

- Um único serviço sem estado; segredos só por variáveis de ambiente, nunca em argumento nem em arquivo versionado.
- Rate limit por cliente e cache por (ativo, hora) para respeitar a cota da CoinGecko.
- Logs estruturados com identificador de requisição, ativo, hora e resultado, sem endereço e sem segredo.
- Saúde em `GET /v1/health`, sem detalhes internos.

### 14.2 Observabilidade

| Sinal | Para que serve |
| --- | --- |
| Taxa de Sem preço por ativo | Mostrar onde a cauda longa não tem fonte |
| Largura média do intervalo do resultado | Medir se o intervalo é honesto sem ser inútil (H3) |
| Fração de eventos não classificados | Medir a cobertura do classificador (H2) |
| Tempo de replay | Acompanhar o desempenho do motor (RNF-13) |
| Divergência entre os dois motores | Detectar bug de custo |
| Calibração da prévia de impacto | Comparar o estimado com o realizado (fluxo C) |

### 14.3 Versionamento e evolução

- Todo formato carrega `schema_version`; mudança incompatível cria uma versão nova e o replay lê as anteriores.
- O livro é só de anexar; migração é um registro novo, nunca reescrita de histórico.
- Pacotes de regra têm vigência; lei nova é pacote novo, e o relatório cita qual pacote produziu cada número.
- Código em gitflow, com ramos `main`, `develop`, `feature/*` e `release/*`; mensagens de commit e de pull request em inglês.
- Mudança na especificação de evidência compartilhada com o Circuit Breaker exige atualizar os dois verificadores e os vetores de teste antes de qualquer lançamento.

## 15. Decisões de arquitetura (ADR)

Nove decisões são propostas e duas estão em aberto e dependem do Kazemiya (ADR-06 e ADR-08); o status é uma lista que quem decide pode mudar.

| ID | Decisão | Contexto | Consequência | Status |
| --- | --- | --- | --- | --- |
| ADR-01 | Livro-razão com lentes, não calculadora | Regra fiscal muda e não é nossa para decidir | O padrão do produto mostra só fatos; imposto é camada opcional | Proposta |
| ADR-02 | Eventos por fluxo líquido, não por decodificação de programa | Muitos protocolos, novos a cada mês | Cobre protocolos desconhecidos; não entende intenção, que vira pergunta | Proposta |
| ADR-03 | Conjunto de hipóteses e fila de perguntas | "Tenho certeza" errado é pior que "não sei" | Mais registros e interface de perguntas; resposta vira evidência | Proposta |
| ADR-04 | Resultado como intervalo | Preço de cauda longa é incerto | Relatório mostra faixa e fonte da incerteza; exige aritmética de intervalos | Proposta |
| ADR-05 | Regra fiscal como pacote assinado por contador | Responsabilidade não pode ser do produto | O contador corrige regra sem tocar no motor; sem assinatura a lente não roda | Proposta |
| ADR-06 | Motor local-first em WebAssembly | Privacidade como arquitetura | Perde histórico entre sessões sem exportação; desempenho não medido (H4) | Em aberto |
| ADR-07 | Formato de evidência comum: JCS, SHA-256, encadeamento e âncora Memo, com verificadores independentes | Provar o que o agente fez e o que isso significa em reais | O formato é uma especificação; mudança exige atualizar dois verificadores | Proposta |
| ADR-08 | Go como linguagem do motor | Compila para WebAssembly e o Circuit Breaker já usa Go | Um motor único no navegador e no servidor; a decisão é do Kazemiya | Em aberto |
| ADR-09 | Dado externo só aumenta a cautela | Snapshots, pacotes e textos podem ser forjados | Nenhuma entrada externa afrouxa um veredito do motor | Proposta |
| ADR-10 | Aritmética decimal exata, sem ponto flutuante | Resultado reproduzível byte a byte | Mais código de aritmética; mesma gramática de preço do Circuit Breaker | Proposta |
| ADR-11 | Modelo de linguagem nunca é fonte de número | Alucinação em contexto fiscal | Texto gerado, se existir, passa pelo verificador mecânico | Proposta |

## 16. Riscos, hipóteses e questões em aberto

Oito hipóteses sustentam o desenho e nenhuma foi validada; cada uma tem um jeito barato de testar antes de construir.

### 16.1 Hipóteses a validar

| ID | Hipótese | Como validar |
| --- | --- | --- |
| H1 | A dor número 1 é a continuidade de custo entre corretora e carteira | Entrevistar de 3 a 5 usuários e 1 a 2 contadores; levantar formatos de extrato |
| H2 | O fluxo líquido por transação classifica a maioria das operações Solana | Rodar, somente leitura, sobre carteiras reais e medir a fração em "não classificado" |
| H3 | Um ponto por hora basta e o intervalo é honesto sem ser inútil | Medir a largura típica do intervalo em carteiras reais |
| H4 | O motor em WebAssembly é viável em desempenho e tamanho | Compilar o motor e medir com uma carteira grande sintética |
| H5 | O contador é o melhor primeiro usuário | Entrevistas |
| H6 | Uma regra `fiscal_context` útil cabe na política do Circuit Breaker sem inchar o motor | Prototipar apenas na política, com snapshot fictício rotulado |
| H7 | Wallet Trades e PnL da CoinGecko ajudam frente ao RPC | \[não medido\] Testar com a chave quando houver carteira de exemplo |
| H8 | A leitura de histórico na devnet funciona para um modo de demonstração | \[não medido\] Testar |

### 16.2 Riscos

| ID | Risco | Mitigação |
| --- | --- | --- |
| R1 | Classificador com excesso de confiança | Manter o conjunto de hipóteses e só promover quando a evidência fecha |
| R2 | RPC público sem histórico antigo \[não medido\] | Indexador ou RPC com arquivo completo; o relatório declara a cobertura real |
| R3 | Regra fiscal divergente entre fontes | Pacote assinado por contador; nada embutido no código |
| R4 | Escopo sem fim (DeFi, NFT, staking, empréstimo) | Evento genérico "não classificado" que nunca entra em total |
| R5 | Fuso e instante mudam o mês de uma operação | Guardar UTC e o instante do bloco; a regra de dia fiscal fica no pacote |
| R6 | Formatos de extrato das corretoras desconhecidos \[não medido\] | Um adaptador pequeno por corretora, com fixtures; levantar na entrevista H1 |
| R7 | Divisão de atenção entre dois produtos no mesmo time | Repositórios separados e contrato por arquivo e HTTP, para cada um se completar sozinho |
| R8 | O Circuit Breaker hoje faz apenas transferências, não vendas | O fluxo B começa com limite de saída para fora das carteiras próprias |

### 16.3 Questões em aberto

| ID | Questão | Quem decide |
| --- | --- | --- |
| QA-01 | Primeiro usuário: pessoa física ou contador | Kazemiya |
| QA-02 | Motor local-first no navegador ou conta no servidor (ADR-06) | Kazemiya |
| QA-03 | Quais fluxos da integração são essenciais; a sugestão é A e B | Kazemiya |
| QA-04 | Nome do produto: decidido em 2026-12-08, passa de Fisco.Sol para ChainTax | Decidido |
| QA-05 | Linguagem do motor (ADR-08) | Kazemiya |
| QA-06 | Rotação da chave de assinatura do snapshot e como o Circuit Breaker aceita mais de uma chave pública | Kazemiya |
| QA-07 | Quem assina os primeiros pacotes de regra, e com que processo | Contador a definir |

## 17. Rastreabilidade

Toda linha liga um requisito ao componente da seção 7 que o implementa e ao nível de teste da seção 13 que o cobre; um requisito Must sem linha preenchida bloqueia o lançamento.

### 17.1 Requisitos funcionais

| Requisito | Componente | Teste |
| --- | --- | --- |
| RF-01 | C1 Ingestor, C7 Livro | Fixture de cadeia; importar duas vezes não duplica |
| RF-02 | C2 Derivador de eventos | Propriedade de conservação |
| RF-03 | C2 Derivador de eventos | Fixtures de rent, wSOL, taxa falha e multi-hop |
| RF-04 | C3 Classificador | Unitário e propriedade |
| RF-05 | C3 Classificador, C5 Motor de custo | Unitário de VOI; ordem reproduzível |
| RF-06 | C3 Classificador, C7 Livro | Unitário e replay |
| RF-07 | C4 Resolvedor de preço | Unitário e adversarial |
| RF-08 | C4 Resolvedor de preço, C13 Proxy de preço | Respostas gravadas, sem rede |
| RF-09 | C4 Resolvedor de preço | Adversarial e mutação |
| RF-10 | C5 Motor de custo | Propriedade e dois motores |
| RF-11 | C5 Motor de custo | Unitário de intervalos e propriedade |
| RF-12 | C11 Carteiras | Unitário de assinatura |
| RF-13 | C9 Importador de corretoras | Fixtures de CSV |
| RF-14 | C6 Lentes | Unitário e adversarial |
| RF-15 | C8 Replay e verificadores | Replay e adversarial |
| RF-16 | C10 Relatório, C7 Livro | Integração |
| RF-17 | C10 Relatório, C8 Replay e verificadores | Integração |
| RF-18 | C12 Ponte com o Circuit Breaker | Integração e adversarial |
| RF-19 | C12 Ponte com o Circuit Breaker | Integração |
| RF-20 | C12 Ponte com o Circuit Breaker, C5 Motor de custo | Unitário |
| RF-21 | C12 Ponte com o Circuit Breaker, C10 Relatório | Integração |
| RF-22 | C14 API somente leitura | Teste de que nenhuma chamada altera o livro |
| RF-23 | C2 Derivador de eventos, C4 Resolvedor de preço | Adversarial |
| RF-24 | C10 Relatório | Verificador mecânico de números; teste de ausência |
| RF-25 | Todos | Teste de ausência: nenhum código assina ou envia transação |

### 17.2 Requisitos não funcionais

| Requisito | Onde é garantido | Teste |
| --- | --- | --- |
| RNF-01 | C8 Replay e verificadores | Replay byte a byte |
| RNF-02 | C2, C4, C5 (motor determinístico) | Execução repetida em máquinas diferentes |
| RNF-03 | C13 Proxy de preço e arquitetura local-first | Inspeção de tráfego |
| RNF-04 | Tipo `Secret`, pipeline de CI | Varredura de segredos com autoteste |
| RNF-05 | C4, C3 | Cenários de falha por fonte |
| RNF-06 | C7 Livro, C8 Replay e verificadores | Adulteração de campo acusada |
| RNF-07 | C8, C12 | Vetores de teste comuns aos dois verificadores |
| RNF-08 | Todos | Revisão automática de campos de log |
| RNF-09 | C1 Ingestor, C10 Relatório | RPC com histórico perdido |
| RNF-10 | C13 Proxy de preço | Cache e limite de taxa |
| RNF-11 | C10 Relatório | Virada de mês em fusos diferentes |
| RNF-12 | Processo de teste | Relatório de mutação |
| RNF-13 | C5, C2 | \[não medido\] A definir após H4 |

## 18. Referências e fontes

As fontes fiscais abaixo foram encontradas por busca em 2026-12-08, são todas secundárias para efeito tributário e não foram verificadas por contador; datas de transição da DeCripto devem ser confirmadas no texto da IN.

### 18.1 Documentos internos

| Documento | Uso neste texto |
| --- | --- |
| `Fisco_Sol_Proposta_Integrada_Agente_IA.pdf` | Proposta original, publicada com o nome Fisco.Sol |
| `04-chaintax-e-integracao.md` | Primeira versão da proposta v2, parcialmente superada |
| `05-chaintax-visao-expandida.md` | Visão teórica, princípios, fluxos de integração e hipóteses |
| `coingecko-endpoints-validados.md` | Medições da CoinGecko (BRL histórico, onchain, `is_anomalous`) |
| `ANCORA_VERIFY.md`, `AUDITORIA.md`, `GATEWAY.md`, `DECISOES.md` do Circuit Breaker | Formato de âncora e verificação, padrões de segurança e decisões |

### 18.2 Fontes externas

- DeCripto e IN RFB 2.291/2025: [Mattos Filho](https://www.mattosfilho.com.br/unico/decripto-receita-federal-ocde/), [Contábeis](https://www.contabeis.com.br/noticias/77870/decripto-nova-declaracao-de-criptoativos-da-receita-federal/) e o [manual do leiaute da DeCripto, Receita Federal](https://www.gov.br/receitafederal/pt-br/centrais-de-conteudo/publicacoes/manuais/manual-orientacao-leiaute-criptoativos/manual-de-orientacao-do-leiaute-da-decripto-v1.pdf).
- Isenção mensal, alíquotas e DARF: [iDinheiro](https://www.idinheiro.com.br/investimentos/criptomoedas/imposto-sobre-criptomoedas/), [Serasa](https://www.serasa.com.br/limpa-nome-online/blog/saiba-sobre-imposto-de-renda-em-criptomoedas/) e [Migalhas](https://www.migalhas.com.br/depeso/427361/criptomoedas-e-a-reforma-tributaria-o-que-muda). As fontes divergem sobre exterior e day trade, e não há nada confiável sobre carteira própria.
- Saldos pré e pós em transações Solana: [getTransaction](https://solana.com/developers/docs/rpc/http/gettransaction), [estruturas JSON](https://solana.com/docs/rpc/json-structures) e [guia da Helius](https://www.helius.dev/docs/rpc/guides/gettransaction). Os campos exatos de `uiTokenAmount` devem ser conferidos no esquema antes de implementar.
- JSON Canonicalization Scheme: RFC 8785.

Nenhum valor tributário deste documento é regra do produto nem aconselhamento fiscal.
