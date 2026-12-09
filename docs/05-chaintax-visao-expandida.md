# ChainTax: visao expandida e integracao profunda com o Circuit Breaker

> **NOME (2026-12-08):** o produto se chamava Fisco.Sol e passou a se chamar **ChainTax**. Este arquivo so trocou o nome; o resto do conteudo continua como estava.
>
> **STATUS: EXERCICIO TEORICO (2026-12-08), sem prazo, sem escopo de MVP.** Pedido do Jeiel: esquecer o calendario e pensar o ChainTax o mais longe que a ideia aguenta, inclusive como ele se encaixa no Circuit Breaker. Este documento **substitui** o enquadramento "Lite / corta primeiro / stack" de `04-chaintax-e-integracao.md` (que era uma resposta a prazo) e **mantem** as medicoes e as ideias de la. Nada aqui foi construido.
>
> Marcas: **[medido]** = chamada real nossa; **[pesquisado]** = fonte externa lida, nao verificada por contador nem por jurista; **[hipotese]** = acho plausivel, ninguem testou; **[nao medido]**.

## 1. A tese

O ChainTax nao deve ser "uma calculadora de imposto". Calculadora responde uma pergunta so ("quanto devo?") e depende de regras que mudam e que nao somos nos que decidimos.

**O ChainTax e um livro-razao com prova para carteiras Solana:** cada numero que ele mostra e uma *afirmacao* com evidencia, grau de confianca e, quando a evidencia nao fecha, um intervalo em vez de um ponto. Imposto e uma das "lentes" que se aplica por cima do livro, escolhida e assinada por quem entende (o contador), nao embutida no produto.

Frase de produto: **"Todo numero do seu relatorio vem com a prova de onde saiu, e o app diz exatamente o que ainda falta para ele ficar certo."**

Isso resolve de uma vez os tres medos do usuario brasileiro: errar o numero, ser enganado por um preco ruim e ser exposto.

## 2. O problema real, mais fundo que o PDF

O PDF trata o problema como "ler transacoes e precificar". Na pratica o que machuca e outra coisa:

1. **Continuidade de custo.** **[hipotese]** O brasileiro tipico compra em reais numa corretora nacional, saca USDT/USDC ou SOL para a carteira propria e so entao usa Solana. O custo de aquisicao em reais esta *fora* da cadeia. Sem ele, qualquer relatorio on-chain comeca com "custo desconhecido".
2. **Classificacao ambigua.** Uma entrada de USDC de um endereco desconhecido pode ser compra, pagamento recebido, presente, transferencia de outra carteira propria ou golpe de dust. A cadeia nao diz. Ferramentas que "adivinham" erram em silencio.
3. **Preco ruim parece preco bom.** **[medido]** o "pool de cima" de um token pode ser lixo (pares implausiveis com reserva de bilhoes). Token de cauda longa com pool fino permite inflar custo ou ganho.
4. **Swap e evento, nao so movimento.** **[pesquisado]** troca de cripto por cripto conta como permuta nas fontes lidas; um swap gera dois fatos (saida de um ativo, entrada de outro) e uma taxa, e nao pode ser contado duas vezes.
5. **A Receita vai passar a ver mais.** **[pesquisado, fonte secundaria]** a IN RFB 2.291/2025 institui a DeCripto, no padrao da OCDE, com envio mensal a partir de julho de 2026, em substituicao a IN 1.888/2019; a obrigacao recai sobre empresas que operam com criptoativos no pais. **[hipotese]** isso cria uma necessidade nova: o usuario quer *conciliar* o que as corretoras provavelmente ja informaram com o que so ele sabe (a carteira propria). O ChainTax como "espelho de conciliacao".
6. **Medo de exposicao.** Ligar um endereco publico a um CPF e sensivel. Quase nenhum produto trata privacidade como funcionalidade.

## 3. Principios (invariantes do produto)

| # | Principio | Consequencia concreta |
|---|---|---|
| P1 | Fato antes de regra | O livro (eventos, lotes, precos) existe sem nenhuma regra fiscal. Regra e camada opcional por cima |
| P2 | Toda afirmacao tem evidencia e confianca | Nenhum numero na tela sem caminho ate o dado bruto |
| P3 | Incerteza e dado | Resultado e intervalo; o produto sabe de onde vem a incerteza e diz |
| P4 | Humano resolve ambiguidade, e a resposta vira evidencia | Nada de "adivinhei"; a pergunta e a resposta ficam registradas e vedadas |
| P5 | Reproduzivel sem rede | Mesmos dados guardados, mesmo resultado, em qualquer maquina |
| P6 | Privacidade por construcao | O que e do usuario fica com o usuario (secao 5.8) |
| P7 | LLM nunca e fonte | No maximo reescreve fatos que ja existem, e um verificador mecanico confere cada numero (secao 6.3) |

## 4. O modelo, camada por camada

```text
 OBSERVACAO        EVENTOS            HIPOTESES          PRECOS            LOTES
 (RPC, extratos)-> (fluxos liquidos)->(classificacao  ->(claims de preco)->(metodo de custo)
                    por transacao      com confianca)      com intervalo       por ativo
                                           |                                      |
                                    FILA DE PERGUNTAS                         RESULTADOS
                                    (usuario responde;                        (intervalos)
                                     resposta = evidencia)                        |
                                                                       LENTES (rule packs)
                                                                       -> RELATORIOS + PACOTE
```

Cada seta e uma funcao pura e deterministica sobre dados com hash. A unica entrada que nao e funcao de dados externos e a resposta do usuario, que tambem entra como registro.

### 4.1 Observacao e eventos: fluxos liquidos, nao parsing de programas

**[pesquisado]** `getTransaction` devolve `preBalances`/`postBalances` (SOL, alinhados por indice com as contas da transacao) e `preTokenBalances`/`postTokenBalances` (por conta de token, com mint e dono); a diferenca entre pre e pos e a variacao liquida. Em transacoes com tabela de enderecos (ALT), alguns enderecos nao estao na lista de contas e precisam ser resolvidos pelos enderecos carregados.

Ideia central: **derivar o evento do que mudou no saldo do dono, e nao de decodificar cada programa** (Jupiter, Raydium, Orca...). A forma do fluxo liquido do endereco dono dentro de uma transacao classifica a maior parte:

| Forma do fluxo do dono na transacao | Evento candidato |
|---|---|
| 1 ativo sai, 1 ativo diferente entra | troca (swap) |
| 1 ativo sai, nada entra, destino externo | pagamento / transferencia de saida |
| 1 ativo entra, nada sai | recebimento (origem ambigua: gera pergunta) |
| so SOL sai, valor pequeno | taxa (ou aluguel de conta; ver abaixo) |
| varios ativos saem e um token de LP entra | deposito em liquidez |
| entrada de token desconhecido de valor irrisorio | suspeita de dust / spam |

Casos que quebram ingenuidade e o livro precisa tratar de forma explicita: **aluguel (rent) ao criar conta** (SOL que sai e fica retido; nao e gasto nem transferencia), **wrap/unwrap de SOL** (wSOL: mesmo ativo mudando de forma, nao e venda), **taxa de transacao falha** (a taxa e cobrada mesmo se falhou), **swap em varios saltos** (so o primeiro e o ultimo ativo importam para o dono), **transferencia entre carteiras proprias** (nao e evento economico; ver 4.6).

Estas formas sao **hipoteses de classificacao**, nao verdades. O ganho de partir de fluxo liquido e que ele cobre protocolos que nunca vimos. O custo e que ele nao entende a *intencao* (4.3).

### 4.2 Preco como afirmacao

Cada preco e um registro:

```text
claim_de_preco = {
  ativo, instante_da_operacao,
  valor_brl (ponto), intervalo_brl [min, max],
  fonte (endpoint + parametros), instante_da_consulta, hash_do_corpo_bruto,
  distancia_ate_o_instante, granularidade,
  liquidez_usada (se pool), nivel_de_prova
}
```

**Niveis de prova:** Comprovado (registro ancorado do Circuit Breaker, secao 7), Referencia (historico CoinGecko com instante e granularidade) e Sem preco (fora do total, com motivo).

**Cadeia para BRL.** **[medido]** `/coins/{id}/market_chart/range` com `vs_currency=brl` responde para SOL e para USDC, com um ponto por 60 min (janelas de 6 h, 1 dia e 5 dias, e a 1 ano atras). **[nao medido]** os endpoints onchain falam em USD, entao a cauda longa precisa de preco em USD por pool vezes USD/BRL do mesmo instante; USDC/BRL historico serve de proxy medido (5,50 em uma amostra). As duas consultas viram dois claims e o intervalo final combina os dois.

**Anti-manipulacao (cauda longa).** Escolha de pool por regra deterministica: reserva minima, volume e numero de transacoes coerentes, mediana entre pools do mesmo ativo, descartar pool cujo preco destoa. **[medido]** `is_anomalous` existe por trade e pode entrar como sinal. Se nenhum pool passa: Sem preco. Preferir "nao sei" a um custo que algum pool fino consegue empurrar.

### 4.3 Classificador como conjunto de hipoteses + fila de perguntas

Para cada evento ambiguo o sistema guarda **todas** as hipoteses plausiveis, nao so a mais provavel:

```text
entrada de 500 USDC de endereco X, 2026-03-02
  H1 compra (veio de exchange?)         <- pergunta: "voce sacou de alguma corretora nesse dia?"
  H2 transferencia de carteira propria  <- pergunta: "X e uma carteira sua?"
  H3 pagamento recebido por servico     <- pergunta: "isto foi pagamento por trabalho?"
  H4 presente / outra origem
```

A **fila de perguntas** e ordenada pelo **valor da informacao**: quanto o intervalo do resultado final encolheria se essa pergunta fosse respondida (secao 4.4). Resposta do usuario e um registro com hash, entra na cadeia de evidencia (P4) e dispara recalculo. Perguntas com resposta "nao sei" tambem sao dado: o evento permanece ambiguo, e o intervalo continua largo.

Isso troca "o app errou e eu nao percebi" por "o app me perguntou o que de fato importava".

### 4.4 Orcamento de incerteza

Resultado de uma venda = preco de venda menos custo, e cada termo e um intervalo (precos sao intervalos; custo herda a incerteza dos lotes). **Aritmetica de intervalos** propaga isso de forma deterministica, sem probabilidade inventada.

O relatorio ganha uma tela que nenhum concorrente conhecido tem **[hipotese: nao pesquisei concorrentes]**:

> "Resultado do ano: entre R$ 4.210 e R$ 5.380. 70% dessa faixa vem de 3 operacoes. Responda estas 3 perguntas e a faixa cai para R$ 4.700 a R$ 4.900."

Isto e o que transforma o "Sem preco/Revisar" do PDF de um aviso passivo em um caminho de acao.

### 4.5 A ponte de custo CEX -> carteira

Para fechar a continuidade de custo (problema 1): importar extratos de corretoras (CSV), casar cada saque da corretora com a entrada correspondente na carteira (mesmo valor, janela de tempo, e hash da transacao quando o extrato o traz) e **herdar o custo de aquisicao** do lote da corretora.

- **[nao medido]** formatos de CSV das corretoras brasileiras (nao levantados). Cada uma e um adaptador pequeno com testes de fixture.
- Lista curada e verificavel de enderecos de deposito/saque de corretoras, como dado versionado, para sugerir "esse endereco parece uma corretora" (sempre como hipotese que o usuario confirma).
- Se o casamento e ambiguo (dois saques do mesmo valor no mesmo dia), vira pergunta, nao palpite.

Esse modulo e o que separa "ferramenta de explorador bonita" de "ferramenta que um contador aceita".

### 4.6 Carteiras proprias

O usuario declara que um conjunto de enderecos e dele e **prova a posse assinando uma mensagem** com cada um (sem transacao, sem custo). Transferencias entre elas deixam de ser eventos economicos. Sem prova, o app trata como externo e pergunta. Um endereco declarado sem prova fica marcado "declarado, nao provado" no relatorio.

### 4.7 Lentes: rule packs, nao regra embutida

Regra fiscal vira **pacote de dados versionado**: `{jurisdicao, vigencia, fonte (citacao), parametros, aprovado_por, data_da_aprovacao, assinatura}`. O motor aplica o pacote sobre o livro e produz uma *saida de lente*. Sem pacote ativo, o produto so mostra fatos (o comportamento padrao).

Exemplo, so para ilustrar o formato, **[pesquisado em fontes secundarias, nao verificado por contador, nao e conselho]**: vendas mensais totais de criptoativos ate R$ 35 mil seriam isentas; acima disso o ganho seria tributado a 15% (faixas maiores para ganhos acima de R$ 5 milhoes), com DARF codigo 4600 no ultimo dia util do mes seguinte; a MP 1.303/2025, que mirava essa isencao, teria caducado em outubro de 2025. As fontes divergem sobre exterior e day trade, e nao encontrei nada confiavel sobre carteira propria. **Nada disso entra no produto sem um pacote assinado por contador** (regra ja registrada em `03-trilha-consumer-apps.md`).

Ganhos de projetar assim: o contador pode corrigir uma regra sem tocar no motor; a mudanca de lei vira novo pacote com nova vigencia; o relatorio diz **qual pacote** produziu cada numero; e a responsabilidade fica no signatario do pacote, nao em texto do produto.

**Cenarios.** O mesmo livro roda sob metodos de custo diferentes (custo medio, FIFO, escolha de lote) para mostrar sensibilidade ("o metodo muda o resultado em R$ X"), sempre como comparacao de fatos, nunca como recomendacao.

### 4.8 Privacidade por construcao

**[hipotese de desenho]** Go compila para WebAssembly; o motor deterministico pode rodar **no navegador do usuario**, com o historico e os extratos nunca saindo da maquina. O servidor vira um **proxy de preco sem estado**: guarda a chave da CoinGecko e responde "preco de X na hora H", e o cache e por `(ativo, hora)`, o que nao identifica ninguem e ainda economiza cota. O relatorio e entregue por arquivo/pacote, nao por conta de usuario.

Trade-offs a decidir: perda de historico entre sessoes (mitigada por exportar/importar o livro cifrado), desempenho para carteiras grandes no navegador, e como o usuario compartilha com o contador (pacote cifrado). Em compensacao, "nao guardamos seus dados" deixa de ser promessa e vira arquitetura.

### 4.9 Corretude: mais de um jeito de errar, mais de um jeito de pegar

- **Propriedades do livro** (testes de propriedade): conservacao de quantidade (nada aparece nem some), lote nunca negativo, soma dos resultados realizados mais a variacao nao realizada igual a variacao patrimonial, swap nunca conta duas vezes.
- **Dois motores independentes** para custo/resultado (um no produto e outro minimo, em outra linguagem ou planilha) e comparacao sobre milhares de carteiras sinteticas. Divergencia e bug de um dos dois.
- **Replay**: `chaintax replay` recalcula tudo a partir dos dados guardados, sem rede, e acusa qualquer diferenca (P5).
- **Tudo sintetico e rotulado**: fixtures conferidas a mao, sem apresentar dado de teste como real.

## 5. Experiencia

### 5.1 A primeira tela responde cinco perguntas, nesta ordem
1. O que aconteceu na minha carteira? (linha do tempo por mes, nao tabela crua)
2. Quanto valia, em reais, na hora? (com selo de prova por operacao)
3. Qual o meu resultado? (faixa, e quanto dela esta resolvida)
4. O que falta para ficar certo? (fila de perguntas, com o ganho de cada resposta)
5. Posso confiar? (cobertura e confianca do relatorio inteiro)

### 5.2 "Por que este numero?"
Todo valor abre uma cadeia: resultado -> lote -> operacao -> preco -> resposta bruta da CoinGecko -> hash. Para o contador, e o que faz o relatorio ser aceito.

### 5.3 Modo contador
Um contador atende varios clientes. Area de trabalho multi-cliente, assinatura de pacotes de regra, comentarios por operacao e o mesmo pacote verificavel que o cliente gerou. **[hipotese]** o contador e o usuario mais valioso: um contador traz dezenas de clientes e decide a ferramenta. Vale perguntar a um antes de desenhar.

### 5.4 Texto em linguagem simples, sem alucinar
O texto do relatorio sai de **modelos de frase** preenchidos com fatos ("Voce vendeu {qtd} {ativo} por R$ {valor}, preco de referencia horario, {distancia} do instante"). Se um dia entrar LLM para deixar o texto mais natural, vale o verificador da secao 6.3.

## 6. Tecnicas reutilizaveis (valem para os dois projetos)

### 6.1 Evidencia em formato comum
JSON canonico (RFC 8785), SHA-256, `schema_version`, ids, `prev_hash`, ancora Memo `scb1:<hash>:<id>`. O ChainTax usa o mesmo formato para o que ele mesmo produz: **respostas do usuario, snapshots de posicao e relatorios**.

### 6.2 Dois verificadores independentes
O Circuit Breaker ja tem `cbctl verify`. O ChainTax ter o **seu proprio** verificador do mesmo formato (sem importar codigo do outro) e a melhor prova de que o formato e uma **especificacao** e nao um acidente de implementacao. Divergencia entre os dois verificadores e achado de seguranca.

### 6.3 Verificador mecanico de numeros
Se um LLM escrever texto, uma etapa deterministica extrai todo numero e todo identificador do texto e exige que cada um case com um fato citado por id. Texto com numero sem origem e descartado. Isso serve ao ChainTax e ao Analyst do Circuit Breaker (T6.2): e a forma mecanica da frase do listing "cada numero rastreavel ate o dado".

## 7. Integracao com o Circuit Breaker (versao profunda)

**Principio de separacao mantido:** repositorios e READMEs separados, nenhum codigo de produto compartilhado, cada um completo sozinho. O que une e uma **especificacao de evidencia** (secao 6.1) e contratos de arquivo/HTTP. Nenhum confia no outro sem verificar.

```text
              (execucao e prova)                          (contabilidade e prova)
 AGENTE --> CIRCUIT BREAKER --decisao+ancora+execucao--> PACOTE ---------> CHAINTAX
              ^   | gravam na Solana (Memo)                                 |   |
              |   v                                                         |   v
              |  SOLANA <------- le historico da carteira (RPC) ------------+  LIVRO
              |                                                              |
              +------ snapshot assinado de posicao fiscal (opcional) --------+
```

### 7.1 Fluxo A: Circuit Breaker prova, ChainTax consome (Comprovado)
O Circuit Breaker exporta um pacote por operacao: registro `decision`, registro `anchor`, resposta bruta da CoinGecko, registro de **execucao** com a assinatura da transferencia e a chave publica do gateway. O ChainTax verifica por conta propria (hash, corpo bruto, Memo na rede) e casa pela assinatura com o historico da carteira. Quem bate sobe para **Comprovado**; quem nao bate fica Referencia, sem esconder o pacote que nao conferiu.

Subproduto valioso: **conciliacao decidido x realizado**. A decisao registrou valor e preco esperados; a cadeia mostra o que de fato saiu. O ChainTax mostra a diferenca por operacao.

### 7.2 Fluxo B: ChainTax alimenta a politica do Circuit Breaker (guardrail com contexto fiscal)
O usuario escolhe um limite *dele* (por exemplo, "nao quero que meu agente venda mais que R$ X por mes sem me perguntar"). O ChainTax publica um **snapshot assinado** da posicao do mes (vendas acumuladas em BRL, com a faixa de incerteza). O Circuit Breaker trata esse snapshot como mais uma entrada externa, como trata a resposta da CoinGecko: guarda o corpo, o hash e a assinatura **dentro da evidencia da decisao**. A regra `fiscal_context` da politica leva a **REVIEW** (ou BLOCK) quando a operacao cruzaria o limite do usuario.

Por que isto e forte:
- Da substancia ao veredito **REVIEW** do Circuit Breaker (hoje a T3.6, sem motivo concreto).
- A decisao continua **reproduzivel**: o replay usa o snapshot guardado, sem consultar o ChainTax.
- **Falha fechada**: snapshot ausente, velho ou com assinatura que nao bate com a chave publica configurada vira motivo de recusa, igual ao dado de preco velho.
- O limite e do usuario; o produto nao afirma que ele corresponde a nenhuma regra fiscal.
- **[dependencia]** exige que o Circuit Breaker lide com *vendas* (swap), nao so transferencias. O MVP atual so faz transferencias. Para transferencias, o analogo e um limite de saida para fora das carteiras proprias.

### 7.3 Fluxo C: previa de impacto e "estimado x realizado"
Antes de executar, o Circuit Breaker pergunta ao ChainTax "se este agente fizer esta operacao, o que muda?" (simulacao sobre os lotes, sem gravar nada). A resposta entra na decisao como `fiscal_preview`, com hash. Depois da execucao, o ChainTax compara previa e realizado. Com o tempo isso vira **medida de calibracao**: o quanto a previa do sistema acerta. Rara honestidade num produto: ele mostra o proprio erro.

### 7.4 Fluxo D: contabilidade por agente
Toda decisao do Circuit Breaker carrega o id do agente. O ChainTax mostra um **razao por agente**: quanto cada agente movimentou, custou em taxas, gerou de resultado e quanto de cada numero e Comprovado. Para um time ou DAO que opera varios agentes, o contador finalmente enxerga "centro de custo = agente". Pelo que pesquisei **[hipotese]**, contabilidade de tesouraria operada por agentes e um nicho quase vazio, e e onde a combinacao dos dois produtos e dificil de copiar.

### 7.5 Fluxo E: reserva automatica
O usuario define no ChainTax "separar X% de cada resultado realizado positivo" (percentual dele). O ChainTax calcula e expoe o valor com os ids de origem. Um agente de referencia pede a transferencia para a carteira de reserva *pelo Circuit Breaker*: destino unico permitido, limite, preco fresco, breaker. O ChainTax continua somente leitura; quem move fundos e o agente atras do guardrail. A transferencia de reserva reaparece no ChainTax como Comprovada.

### 7.6 Fluxo F: ChainTax como ferramenta para outros agentes (opcional)
API ou servidor MCP somente leitura: `posicao`, `custo_de_um_ativo`, `previa_de_impacto`. Qualquer agente (inclusive o Analyst do Circuit Breaker) consulta antes de agir. Fica opcional e fora do caminho critico de ambos.

### 7.7 Modelo de ameaca da integracao

| Ataque | O que acontece |
|---|---|
| Pacote forjado ou editado | O verificador do ChainTax reprova (hash, Memo, assinante); sem rebaixar nem sumir com a operacao: aparece "pacote nao confere" |
| Pacote real de outra carteira | Nao casa por assinatura de transacao com o historico; ignorado |
| Snapshot do ChainTax forjado | Assinatura ed25519 nao bate com a chave publica configurada no Circuit Breaker; BLOCK |
| Snapshot real mas velho (replay) | Idade maxima na politica; BLOCK por dado velho |
| ChainTax comprometido manda limite frouxo | O snapshot so pode **apertar** (levar a REVIEW/BLOCK), nunca afrouxar o veredito do motor; mesma regra que ja vale para o LLM |
| Circuit Breaker comprometido manda preco falso como Comprovado | A resposta bruta da CoinGecko esta no pacote; o ChainTax reconfere o preco contra ela e contra a fonte; divergencia rebaixa para Referencia com aviso |
| Vazamento de endereco para o servidor | Evitado pela arquitetura local-first (4.8) |

Regra que atravessa tudo: **o dado externo so pode aumentar a cautela, nunca diminuir**.

## 8. O que torna isto mais que "mais um app de imposto cripto"

1. **Prova no lugar de promessa:** niveis de prova por preco, replay, pacote verificavel pelo contador.
2. **Honestidade quantificada:** intervalos e fila de perguntas ordenada pelo que mais reduz a incerteza.
3. **Cauda longa tratada a serio** (o nome do hackathon): escolha de pool resistente a manipulacao, "sem preco" como resposta valida.
4. **Privacidade como arquitetura**, nao como texto.
5. **Regra fiscal como dado assinado**, nao como opiniao embutida.
6. **Integracao de duas pontas** com um sistema de execucao: o ChainTax nao so le o passado, ele pode apertar o futuro de forma auditavel.

Observacao: nao pesquisei concorrentes. As frases acima sobre "ninguem tem" sao **[hipotese]** ate eu olhar as ferramentas existentes.

## 9. Armadilhas teoricas

- **Excesso de confianca do classificador:** pior que "nao sei" e "tenho certeza" errado. Manter conjunto de hipoteses e so promover quando a evidencia fecha.
- **Spam e envenenamento de endereco:** token falso com preco falso nao pode virar "ganho". Dust e tokens desconhecidos entram em quarentena, fora dos totais.
- **Pool manipulado:** custo inflado por pool fino (4.2). Mediana, liquidez minima, `is_anomalous`.
- **Retencao do RPC:** nos publicos o historico antigo pode faltar. **[nao medido]** precisa de indexador ou RPC arquivistico, e o relatorio deve dizer a cobertura real.
- **Fuso e instante:** operacao a 23h59 do ultimo dia do mes em fuso diferente muda o mes. Guardar sempre UTC e o instante do bloco, exibir em horario de Brasilia, e deixar a regra de "dia fiscal" no pacote.
- **Vazamento por link:** abrir o explorador com o endereco do usuario avisa terceiros. Links externos so por clique explicito.
- **Escopo infinito:** DeFi, NFT, staking e emprestimo sao um poco. O livro tem de nascer com evento generico "nao classificado" que nunca entra em total.
- **Responsabilidade:** o produto entrega fatos e faixas; qualquer numero fiscal vem de pacote assinado.

## 10. Hipoteses a validar (e como)

| # | Hipotese | Como validar |
|---|---|---|
| H1 | A dor n. 1 e a continuidade de custo CEX -> carteira | Conversar com 3 a 5 usuarios e 1 a 2 contadores; levantar formatos de extrato das corretoras |
| H2 | Fluxo liquido por transacao classifica a maioria das operacoes Solana | Rodar sobre algumas carteiras reais (so leitura) e medir quantos eventos caem em "nao classificado" |
| H3 | Um ponto por hora basta para a maioria das vendas; o intervalo e honesto sem ser inutil | Medir a largura tipica do intervalo em carteiras reais |
| H4 | Motor local em WASM e viavel (desempenho e tamanho) | Compilar o motor e medir com uma carteira grande sintetica |
| H5 | O contador e o melhor primeiro usuario | Entrevistas |
| H6 | Uma regra `fiscal_context` util cabe na politica do Circuit Breaker sem inchar o motor | Prototipar so na politica, com snapshot de mentira rotulado |
| H7 | Wallet Trades/PnL da CoinGecko ajudam ou atrapalham frente ao RPC | **[nao medido]** testar com a chave quando houver carteira de exemplo |
| H8 | Leitura de historico na devnet funciona para um modo demo | **[nao medido]** |

## 11. Escolhas que ficam com o Jeiel

1. **Primeiro usuario:** pessoa fisica ou contador (muda a interface e o que e prioridade).
2. **Local-first ou servidor:** privacidade forte e arquitetura mais incomum, ou conta de usuario e historico no servidor.
3. **O que da integracao e essencial:** minha sugestao e A (Comprovado) e B (guardrail com contexto fiscal); C, D e E sao desdobramentos; F e opcional.
4. **Nome (decidido em 2026-12-08).** O produto, antes Fisco.Sol, passa a se chamar ChainTax. O nome diz o uso que o usuario procura; a promessa continua sendo o livro-razao com prova, e o numero fiscal so sai de uma lente assinada.
5. **Mensagem unica para os dois produtos:** "o Circuit Breaker prova o que o agente fez; o ChainTax prova o que isso significa em reais".

## Fontes (pesquisa de 2026-12-08, todas secundarias para efeito fiscal)

- DeCripto e IN RFB 2.291/2025: [Mattos Filho](https://www.mattosfilho.com.br/unico/decripto-receita-federal-ocde/), [Contabeis](https://www.contabeis.com.br/noticias/77870/decripto-nova-declaracao-de-criptoativos-da-receita-federal/), [manual do leiaute da DeCripto (Receita Federal)](https://www.gov.br/receitafederal/pt-br/centrais-de-conteudo/publicacoes/manuais/manual-orientacao-leiaute-criptoativos/manual-de-orientacao-do-leiaute-da-decripto-v1.pdf). Datas de transicao: confirmar no texto da IN.
- Isencao de R$ 35 mil, aliquotas e DARF: [iDinheiro](https://www.idinheiro.com.br/investimentos/criptomoedas/imposto-sobre-criptomoedas/), [Serasa](https://www.serasa.com.br/limpa-nome-online/blog/saiba-sobre-imposto-de-renda-em-criptomoedas/), [Migalhas](https://www.migalhas.com.br/depeso/427361/criptomoedas-e-a-reforma-tributaria-o-que-muda). As fontes divergem em exterior e day trade; nada confirmado sobre carteira propria.
- Saldos pre/pos em transacoes Solana: [Solana RPC getTransaction](https://solana.com/developers/docs/rpc/http/gettransaction), [estruturas JSON](https://solana.com/docs/rpc/json-structures), [Helius](https://www.helius.dev/docs/rpc/guides/gettransaction). Campos exatos de `uiTokenAmount` a conferir no esquema antes de implementar.
