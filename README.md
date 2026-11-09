# RepoClima

Aplicativo desktop do trabalho de LP: **mapa climático associado ao trânsito**.
Interface e lógica em **Go**, usando Fyne. O aplicativo usa serviços online para
buscar lugares, desenhar ruas, calcular rotas e consultar o clima.

Brasília é a região inicial. A busca aceita outras cidades e países.

## Executar no Mac

Requisitos: Go **1.24+**, ambiente gráfico e Command Line Tools do Xcode.
Se necessário, instale as ferramentas da Apple com `xcode-select --install`.

```sh
go mod download
go run ./cmd/repoclima
```

A janela abre diretamente com mapa e dados reais. É necessário ter conexão com
os provedores; falhas são identificadas na interface, sem dados simulados.

Para compilar um executável:

```sh
go build -o bin/repoclima ./cmd/repoclima
./bin/repoclima
```

## Usar

1. Digite um lugar ou endereço na origem ou no destino. Pressione **Enter** ou
   clique na lupa para pesquisar, por exemplo `Parque da Cidade, Brasília`.
2. Escolha o resultado correto na lista. O endereço ajuda a distinguir lugares
   com o mesmo nome. A busca prioriza a região visível, sem limitar os resultados
   a Brasília. Não é necessário digitar coordenadas.
3. Use **Ver trajeto** para consultar o caminho. Ao escolher um resultado com os
   dois locais definidos, o aplicativo também pode traçar a rota automaticamente.
4. Arraste o mapa ou use a rolagem/botões de zoom. O botão de enquadramento volta
   à rota. O clima é consultado para a área visível após o movimento terminar.
5. Veja a camada meteorológica no próprio mapa: cores suaves e símbolos de sol,
   nuvens, chuva ou trovoadas, acompanhados da temperatura. Clique em uma área
   para ver os detalhes na faixa inferior.
6. O painel da direita mostra o clima da região, o horário dos dados e a opção
   de ocultar/exibir a camada. Use a seta circular para atualizar.
7. Clique em um ponto do mapa para usá-lo como origem/destino. Para registrar um
   problema, use **Relatar**; os registros podem ser vistos em **Ocorrências**.

O aplicativo utiliza busca explícita, sem enviar uma requisição por tecla.
Acrescente a cidade à consulta quando houver muitos lugares com o mesmo nome.

## Mapa e clima

O mapa-base usa **dados vetoriais OpenFreeMap/OpenMapTiles/OpenStreetMap**,
renderizados com um estilo próprio em Go: ruas claras, parques suaves, edifícios
sutis, rótulos com redução de colisões e rota azul. Não é uma janela de navegador.

A camada de clima consulta uma grade de **12 posições** da região em uma chamada
Open-Meteo. Ela usa temperatura, precipitação, vento, nebulosidade, código do tempo
e indicação de dia/noite. As cores fazem transições aproximadas entre os dados
dessa grade; símbolos representam as condições na região, sem pontos numerados.
Áreas sem dados não são representadas como céu aberto.

Essa camada é uma **estimativa de modelo meteorológico, não um radar de chuva**.
A resolução varia conforme o modelo, e pontos próximos podem receber o mesmo
resultado. Ao afastar muito o mapa, o aplicativo pede para aproximar em vez de
interpolar o clima de regiões enormes a partir de poucos dados.

O clima ao longo do trajeto é consultado separadamente em até cinco posições,
usadas no resumo do caminho. Não há previsão ajustada ao horário de chegada.
A duração OSRM não inclui congestionamento em tempo real.

Relatos de lentidão, bloqueio e alagamento são locais, válidos por duas horas e
associados ao caminho quando estão a até 300 m da geometria. Proximidade não
confirma a mesma via. Eles ficam na lista de ocorrências; a camada de clima não
usa ícones de alerta para representar condições meteorológicas.

## Próximas funcionalidades

O [backlog do grupo](docs/BACKLOG.md) prevê melhorias de paralelismo no mapa (#2),
modo **Assumir o volante** com câmera inclinada e carrinho (#10), progresso e
manobras (#11) e avisos de clima/ocorrências à frente (#12). São tarefas planejadas;
o modo de condução ainda não está disponível no MVP.

## Provedores e atribuição

- **Lugares:** Nominatim/OpenStreetMap, com identificação da aplicação, cache de
  consultas e limite de uma requisição por segundo. Busca somente ao enviar.
- **Mapa:** OpenFreeMap, usando o esquema OpenMapTiles e dados OpenStreetMap.
  O desenho é feito em Go. Só são baixados dados para os tiles visíveis; o cache
  HTTP reutiliza dados já carregados. Atribuições ficam visíveis na janela.
- **Rotas:** serviço público OSRM, por HTTP.
- **Clima:** Open-Meteo, condições atuais do modelo com horário explícito.

O MVP não exige chave de API. O Google Places não foi adotado: exige chave e
faturamento e, quando seus resultados são exibidos em mapas, requer um mapa do
Google. Referências: [configuração do Google Places](https://developers.google.com/maps/documentation/places/web-service/get-api-key)
e [políticas de exibição](https://developers.google.com/maps/documentation/places/web-service/policies).

## Estrutura

```text
cmd/repoclima/        Entrada e opções de captura da própria janela
internal/config/     Pontos iniciais de Brasília e caminhos por sistema
internal/domain/     Modelos de lugar, rota, clima, área e ocorrência
internal/geocoding/  Busca online de nomes e endereços
internal/utils/      Coordenadas, projeção, distâncias, formatação e HTTP/JSON
internal/routing/    Cliente OSRM
internal/weather/    Open-Meteo, consultas em lote e grade meteorológica
internal/incidents/  Persistência JSON e expiração dos relatos
internal/journey/    Associação entre rota, clima e ocorrências
internal/maptiles/   Download/cache, leitura MVT e estilo vetorial em Go
internal/ui/         Interface Fyne, mapa e símbolos meteorológicos
docs/                Decisões, backlog e roteiro de apresentação
docs/ci/             Template de CI para macOS, Linux e Windows, aguardando ativação
```

## Verificação

```sh
go vet ./...
go test -race ./...
```

Os testes usam HTTP local e verificam busca/cache, cancelamento, ausência de
clima, interpolação, migração de dados antigos, persistência, geometria, cache de
tiles vetoriais, zoom e seleção. A janela e os serviços reais foram verificados
no macOS/ARM64. O template de CI em `docs/ci/checks.yml` aguarda ativação por uma
credencial com escopo `workflow`, conforme a issue #9. Windows/Linux ainda
precisam de validação de build, testes e execução nos respectivos ambientes.

Para capturar a própria janela após a primeira consulta:

```sh
go run ./cmd/repoclima -capture artifacts/repoclima-online.png
```

No Windows, instale Go e GCC/MinGW via MSYS2 e use
`go build -o bin/repoclima.exe ./cmd/repoclima`.
No Ubuntu/Debian, além do Go, instale `gcc`, `libgl1-mesa-dev`, `xorg-dev`,
`libwayland-dev` e `libxkbcommon-dev`. É necessário ter sessão gráfica.
Veja os [pré-requisitos do Fyne](https://docs.fyne.io/started/quick/).

## Configuração opcional

| Variável | Padrão / finalidade |
| --- | --- |
| `REPOCLIMA_DATA_DIR` | Configuração do usuário/RepoClima; dados dos relatos |
| `REPOCLIMA_GEOCODING_URL` | `https://nominatim.openstreetmap.org` |
| `REPOCLIMA_VECTOR_URL` | TileJSON `https://tiles.openfreemap.org/planet` |
| `REPOCLIMA_TILE_URL` | Template de tiles PNG; quando definido, substitui a fonte vetorial |
| `REPOCLIMA_ROUTING_URL` | `https://router.project-osrm.org` |
| `REPOCLIMA_WEATHER_URL` | `https://api.open-meteo.com` |

Um provedor de mapa alternativo deve ser compatível e ter suas atribuições e
regras de uso respeitadas. O cache é separado por fonte.
Relatos ficam em `incidents.json` na pasta de dados; no Mac, normalmente
`~/Library/Application Support/RepoClima/`. O arquivo da versão anterior é lido
sem transformar simulações antigas em relatos reais. O aplicativo foi pensado
para uma instância por computador, sem sincronização de relatos entre usuários.

- [Project do grupo — Kanban e planejamento](https://github.com/orgs/TrabalhoClimaLP/projects/1/views/2)
- [Decisões e arquitetura](docs/PLANEJAMENTO.md)
- [Backlog, issues e divisão da equipe](docs/BACKLOG.md)
- [Project — tarefas por integrante](https://github.com/orgs/TrabalhoClimaLP/projects/1/views/8)
- [Roteiro de apresentação](docs/APRESENTACAO.md)

Referências: [Nominatim](https://operations.osmfoundation.org/policies/nominatim/),
[OpenFreeMap](https://openfreemap.org/), [OpenMapTiles](https://openmaptiles.org/docs/schema/),
[Open-Meteo](https://open-meteo.com/en/docs) e [OSRM](https://project-osrm.org/docs/v5.24.0/api/).
