# Decisões do MVP

## Escopo atual

- Interface e lógica em Go, com Fyne e renderização nativa.
- Operação online: busca de locais, mapa, rotas e clima consultados em serviços.
- Brasília como ponto inicial, com busca global por nome/endereço.
- Apresentação no Mac; Windows/Linux permanecem alvos a validar.
- Clima visível como camada por áreas e símbolos meteorológicos no mapa.
- Origem/destino com marcadores próprios; condições meteorológicas sem pontos de alerta.
- Relatos locais de trânsito mantidos em lista, sem poluir a camada de clima.

## Arquitetura

```text
cmd/repoclima
      |
   ui (Fyne) -------- maptiles (MVT, estilo, HTTP/cache)
    / | \
geocoding | weather.AreaClient (grade da região)
          |
       journey
      /   |   \
    rotas clima ocorrências (JSON local)
```

`internal/domain` e `internal/utils` são compartilhados. Os serviços de busca,
rota e clima não dependem da interface. Operações de rede rodam em goroutines;
atualizações visuais passam por `fyne.Do`. Cancelamento e identificadores de
consulta impedem resultados antigos de sobrescrever a busca/rota/região atual.

## Busca

A busca é feita ao pressionar Enter ou clicar na lupa, respeitando as regras do
Nominatim público. Cada cliente serializa as consultas, limita a frequência e
reutiliza resultados por dez minutos. O enquadramento do mapa fornece preferência
geográfica, sem restringir a pesquisa a Brasília ou ao Brasil. O usuário escolhe
um resultado antes de a posição ser usada na rota.

Google Places foi avaliado, mas não adotado: exige configuração de chave e
faturamento, além das regras de exibição sobre mapas Google. A integração atual
não exige credenciais pessoais para a apresentação.

## Mapa

OpenFreeMap fornece tiles MVT, no esquema OpenMapTiles. A biblioteca `orb` decodifica
as geometrias, e `gg` renderiza o estilo próprio em Go. O mapa usa Web Mercator,
com as mesmas transformações para base, rota, áreas meteorológicas e seleção.

Três workers carregam tiles visíveis. Há cache HTTP em disco, revalidação quando
necessária e reaproveitamento de tiles-pai em zoom superior ao máximo da fonte.
O renderer evita colisões de rótulos dentro de cada tile; rótulos entre tiles
podem ter limitações próprias de um renderer simples. Não é uma implementação
completa de MapLibre ou da especificação de estilos Mapbox.

## Clima por área

A região visível é coberta por uma grade 4×3, consultada em um lote Open-Meteo.
Cada célula tem temperatura, precipitação, vento, nebulosidade, código WMO,
dia/noite e horário. A grade é quantizada e reutilizada por cinco minutos;
movimentos do mapa são agrupados antes de gerar uma consulta.

Cores usam transições aproximadas dos valores entre células conhecidas. O código
WMO mais próximo determina a simbologia. Não há criação de precipitação quando
faltam dados, nem indicação de céu aberto em células desconhecidas. A visualização
é uma camada de condições atuais de modelo, sem se apresentar como radar.
Zooms muito afastados pedem aproximação para mostrar a camada regional.

Para o trajeto, até cinco posições são amostradas por distância acumulada. O
resumo usa essa consulta separada e não estima o clima no horário de chegada.

## Trânsito e persistência

OSRM fornece a rota e a duração estimada, sem uma fonte de congestionamento em
tempo real. Relatos locais têm validade de duas horas e proximidade aproximada
de 300 m até a geometria do trajeto; não há identificação exata da via.
O arquivo de ocorrências usa gravação temporária e substituição, preservando os
dados anteriores se houver falha. A leitura da versão antiga exclui registros
simulados sem destruir o arquivo original.

## Pendências do grupo

- Confirmar prazo e critérios acadêmicos na #1; integrantes e responsáveis estão definidos no backlog.
- Validar se é exigido implementar o algoritmo de rotas ou uma fonte externa de trânsito.
- Executar build e testes em Windows/Linux antes de anunciar suporte verificado.

## Próxima evolução aprovada para o backlog

As funcionalidades abaixo estão planejadas nas issues e ainda não fazem parte
do MVP executável. A distribuição está em [Backlog e responsáveis](BACKLOG.md).

- #2: destravar o mapa com paralelismo em Go, workers limitados, deduplicação,
  cancelamento e medições antes/depois. Os três workers atuais são o ponto de
  partida; o trabalho precisa demonstrar onde a execução concorrente melhora o mapa.
- #11: criar estado de navegação independente da UI, com progresso e manobras OSRM.
  No Mac, a posição inicial será informada manualmente no mapa e identificada assim.
- #10: botão “Assumir o volante”, câmera inclinada com carrinho e interface compacta,
  usando o estado da #11 e o mapa otimizado da #2. Base, rota e clima permanecem
  alinhados pela mesma transformação; uma projeção 2.5D atende ao escopo.
- #12: avisos de clima e ocorrências à frente, baseados no progresso da #11 e
  exibidos em uma faixa no modo da #10, com fonte, horário, distância e prioridade.

As antigas issues de exportação Android/iPhone foram substituídas. A validação em
macOS, Windows e Linux continua na #9. Previsão por horário (#4), alternativas de
rota (#5), API de ocorrências (#6–#7) e histórico de busca (#8) completam o backlog.
