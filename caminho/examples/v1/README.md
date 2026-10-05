# Exemplos da V1

Esta pasta reúne programas pequenos e válidos que demonstram os recursos
disponíveis na primeira versão do Caminho. Os comandos abaixo devem ser
executados a partir do diretório que contém `go.mod`:

```sh
go run ./cmd/caminho examples/v1/calculadora.cam
go run ./cmd/caminho --explicar examples/v1/calculadora.cam
```

`--explicar` envia as explicações para `stderr`; a saída dos programas vai
para `stdout`. Nos exemplos interativos, forneça as entradas na ordem
indicada.

| Arquivo | Finalidade e recursos | Entradas sugeridas | Saída principal |
| --- | --- | --- | --- |
| `calculadora.cam` | Quatro operações, `leia`, decisões e interpolação. | `7`, `5`, `+` | `7 + 5 = 12` |
| `entrada_decisao.cam` | Entrada numérica e decisão por maioridade. | `20` | `Maior de idade` |
| `fatorial.cam` | Rejeita negativos, trata zero e percorre positivos com `para`. | `5` | `5! = 120` |
| `para_interpolacao.cam` | Intervalo crescente e interpolação curta. | nenhuma | `Contagem: 1` até `Contagem: 3` |
| `repita_pare.cam` | Repetição pós-teste e interrupção por `pare`. | nenhuma | `1`, `2`, `3` |
| `soma.cam` | Soma de `1` até um limite positivo. | `5` | `A soma de 1 ate 5 e 15.` |
| `variaveis_tipos.cam` | Tipos explícitos, inferência e atribuição. | nenhuma | Declaração de Ana e sua idade |
| `operadores.cam` | Precedência, agrupamento e associatividade. | nenhuma | `14`, `20` e `5` |
| `operadores_logicos.cam` | `e`, `ou`, `nao` e curto-circuito. | nenhuma | `falso`, `verdadeiro`, `verdadeiro` |
| `interpolacao.cam` | `$nome` e `${expressao}`. | nenhuma | `Ola, Ana` e `Resultado: 5` |
| `contagem_regressiva.cam` | `para` decrescente inclusivo. | nenhuma | `5`, `4`, `3`, `2`, `1` |
| `tabuada.cam` | Entrada numérica, interpolação e `para`. | `7` | Tabuada de 7 de 1 a 10 |
| `fibonacci.cam` | Sete termos começando em `0, 1`, com `enquanto`. | nenhuma | `0`, `1`, `1`, `2`, `3`, `5`, `8` |
| `menu_interativo.cam` | `repita`, decisões e saída por opção. | `1`, depois `s` | Uma saudação e encerramento |
| `lacos_aninhados.cam` | `enquanto` e `para` aninhados; `pare` interno. | nenhuma | Duas voltas, cada uma até o passo 2 |
| `escopos.cam` | Locais de iteração e atualização de variável externa. | nenhuma | `local = 1`, `local = 2`, `total = 2` |
| `identificadores_unicode.cam` | Identificadores `preço` e `pontuação`. | nenhuma | `Preço: 12.5; pontuação: 14` |
| `loop_infinito.cam` | Teste manual de cancelamento cooperativo. | nenhuma | Mensagem repetida |

`fatorial`, `soma` e `tabuada` esperam números inteiros pequenos. O executor
rejeita limites fracionários quando eles chegam ao `para`; essa validação
continua sendo responsabilidade do executor, não dos exemplos. Para
`loop_infinito.cam`, pressione `Ctrl+C`; não o execute em uma validação
automática sem um mecanismo controlado de cancelamento.
