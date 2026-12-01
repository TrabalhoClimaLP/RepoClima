# Paondi? mobile

MVP de navegação inspirado no Waze: escolha um destino, calcule o caminho a
partir do GPS e toque em **Iniciar trajeto**. O aplicativo acompanha sua posição,
mostra manobras, distância e tempo restante, recalcula se você sair do caminho e
sobrepõe o radar de chuva ao mapa noturno.

Backend em **Go, somente biblioteca padrão**. Frontend **React + TypeScript +
Vite**, preparado para PWA. Os requisitos originais estão em [MVP.md](MVP.md).

## Rodar no computador

Requisitos: **Go 1.24+** e **Node.js 22.12+** (ou 24 LTS), com npm.
Execute os comandos a partir da raiz deste repositório.

**Terminal 1 — backend:**

```sh
cd backend
go run .
```

A API sobe em `http://127.0.0.1:8080`. Não exige `go get`, dependências externas
ou arquivo `go.sum`.

**Terminal 2 — frontend:**

```sh
cd frontend
npm ci
npm run dev
```

Abra **http://localhost:5173**. Permita o acesso à localização quando usar o GPS.
O Vite encaminha `/api` para o backend; deixe ambos os terminais abertos.

Você também pode usar `make backend` e `make frontend` em terminais separados,
após `make install` na raiz.

### Token Mapbox

O token público informado já está configurado localmente em
`frontend/.env.local`, incluído nesta branch privada por solicitação do
responsável. Para usar outra configuração:

```sh
cp frontend/.env.example frontend/.env.local
```

Edite `VITE_MAPBOX_TOKEN=pk.seu_token_publico` e reinicie o Vite. Use um token
**público**, com as permissões de leitura necessárias ao Mapbox GL JS. Configure
as restrições de URLs para os endereços em que o app vai rodar. O token de um
frontend é visível ao navegador; não use um token secreto `sk.`.

Com token, o componente usa **Mapbox GL JS** e `mapbox://styles/mapbox/dark-v11`.
Sem token, há uma alternativa **MapLibre + OpenFreeMap** com estilo escuro. GPS,
rotas e radar funcionam nos dois renderizadores.

## Trânsito TomTom

A chave fornecida já está configurada em **`backend/.env.local`**, incluído
nesta branch privada por solicitação do responsável. O backend lê esse arquivo ao iniciar, sem substituir variáveis já exportadas
no processo. Em um novo clone, crie o arquivo com:

```dotenv
TOMTOM_API_KEY=sua_chave_tomtom
```

Reinicie `make backend` após alterar a chave. Ela precisa de acesso à **Traffic
API** da TomTom. Nunca coloque essa chave em uma variável `VITE_`: o navegador
consulta o proxy Go, que adiciona a credencial apenas na requisição ao provedor.
A chave não aparece nos endpoints públicos de configuração nem nos erros.

O botão de carro **Trânsito ao vivo** abre os controles. A camada mostra o fluxo
nas vias com cores, e o resumo da rota indica condições nos trechos consultados.
Na condução aparecem avisos de lentidão ou fechamento próximos aos pontos à
frente. O painel permite ocultar a camada, atualizar e ver velocidade atual,
velocidade de fluxo livre, horário da consulta e dados desconhecidos por trecho.
A velocidade de fluxo livre é uma referência do provedor, não um limite de via.

- Raster Flow Tiles: camada transparente, adicionada ao mapa pelo proxy
  `/api/traffic/tiles/{z}/{x}/{y}.png`, com atribuição TomTom visível.
- Flow Segment Data: até seis consultas próximas à geometria da rota, com três
  workers e limite global de seis requisições TomTom simultâneas.
- Cache de um minuto para segmentos e tiles; atualização no navegador a cada
  minuto, enquanto a página estiver visível e conectada.
- Falhas e ausência de cobertura são explícitas; não são convertidas em fluxo livre.
  Dados com confiança baixa ou consulta com mais de dois minutos não geram alertas.
- Os segmentos usam a geometria retornada pela TomTom. Um resultado a mais de
  100 m do ponto consultado é descartado. Vias paralelas ou sentidos opostos
  ainda podem diferir; a API não garante correspondência exata com a via OSRM.

**A duração e a chegada continuam estimadas pelo OSRM, sem trânsito ao vivo.**
A integração não soma atrasos de segmentos amostrados para inventar um ETA do
trajeto inteiro. Rota, manobras, GPS e clima continuam disponíveis se a TomTom
estiver indisponível ou sem chave.

A integração de trânsito também funciona com o mapa alternativo
**MapLibre + OpenFreeMap**, que dispensa token de mapa. A chave TomTom continua
necessária para os dados de trânsito, independentemente do renderizador.

## Usar

1. Toque em **Para onde vamos?** e digite um endereço/lugar. Com pelo menos três
   caracteres, as sugestões aparecem após 400 ms sem digitar. A lupa busca na
   hora; consultas anteriores são canceladas. No teclado, use as setas e Enter.
   Ao abrir a busca, o app solicita a localização automaticamente e ordena as
   sugestões retornadas por proximidade, sem exigir toque na bússola. Se o GPS
   estiver indisponível ou negado, a busca usa o centro visível do mapa e informa
   essa referência. O cálculo do trajeto solicita uma posição precisa à parte.
2. Escolha um resultado. O app solicita o GPS para calcular a rota e o clima.
   Também é possível escolher o destino tocando no mapa.
3. Confira o caminho, as condições nos pontos consultados e toque em
   **Iniciar trajeto**. O app solicita uma posição recente antes de começar.
4. Mantenha o app aberto. A câmera em terceira pessoa acompanha o carrinho por
   trás, inclinada a 57°, orientada pelo GPS ou pela direção da via. O mapa mantém os prédios em 2D. O carrinho menor fica acima do painel, com mais
   estrada visível à frente; arrastar o mapa suspende o
   acompanhamento até tocar em **Voltar à navegação** ou no botão de localização.
5. A seta indica a próxima manobra. O botão de som ativa instruções por voz,
   quando o navegador oferece síntese de fala em português.
6. **Radar** permite selecionar um quadro das últimas duas horas, ajustar a
   transparência e ocultar/exibir a chuva. **Salvos** e **Recentes** ficam somente
   no navegador deste dispositivo.
7. **Encerrar** desliga o acompanhamento do GPS e volta ao resumo do trajeto.

O botão **Abrir menu** reúne busca, salvos, recentes, radar, trânsito e informações.
O puxador dos painéis inicial e de destino permite recolher/expandir por toque,
teclado ou arrasto vertical. Mesmo recolhido, o painel mantém a busca ou o botão
**Iniciar trajeto** acessível. O mapa permite girar e inclinar com gestos;
interagir manualmente suspende o acompanhamento, retomado em **Minha localização**.

Histórico, lugares salvos, filtros de radar/trânsito e câmera do mapa ficam em
`localStorage`, na chave versionada **`paondi_state_v1`**, com validação de dados.
As listas antigas `repoclima:saved` e `repoclima:recent` são migradas na primeira
gravação. O menu permite **Limpar histórico** e **Restaurar filtros**; os salvos
possuem remoção própria. A câmera restaurada não é usada como posição GPS.
Bloquear o armazenamento não impede o uso da sessão atual.

Brasília é apenas a região inicial do mapa. Ela nunca é usada como se fosse
sua localização: a origem do trajeto sempre vem do GPS. A interface não contém
movimentação simulada nem dados meteorológicos inventados.

### Quando o GPS está fora de uma rua

A origem é ajustada à via dirigível mais próxima com o serviço `nearest` do
OSRM. Se esse segmento estiver isolado e não houver rota, o app tenta a conexão
viária disponível com o ajuste padrão do OSRM. A resposta preserva sua posição
original em `route.origin_access.requested` e informa a entrada na via e sua distância.
O carrinho permanece na posição real do GPS. Uma linha tracejada indica a direção
da entrada, e a navegação mostra “Siga até a via mais próxima”, sem recalcular
continuamente enquanto você ainda está fora da rua. O tracejado é uma indicação
direta, sem ser uma rota de acesso a pé ou de carro; esse acesso não entra no tempo
estimado da rota nas vias.

## Testar no celular com GPS

O celular e o computador devem estar na mesma rede. O Vite mostra um endereço
`Network`, como `http://192.168.1.10:5173`. Esse endereço permite abrir a interface,
mas **GPS e PWA exigem HTTPS em uma origem confiável**. A exceção `localhost`
só vale no próprio dispositivo; HTTP pelo IP da rede não atende a esse requisito.

Uma opção de desenvolvimento é usar um certificado local com
[mkcert](https://github.com/FiloSottile/mkcert):

```sh
# Instale o mkcert pelo gerenciador de pacotes do seu sistema.
mkcert -install
mkdir -p frontend/.certs

# Substitua 192.168.1.10 pelo IP local do computador.
mkcert -cert-file frontend/.certs/dev-cert.pem \
       -key-file frontend/.certs/dev-key.pem \
       localhost 127.0.0.1 ::1 192.168.1.10
```

Instale e confie no certificado raiz `rootCA.pem` **no seu próprio celular**,
seguindo as instruções do mkcert e do sistema. O caminho é obtido por
`mkcert -CAROOT`. Nunca compartilhe `rootCA-key.pem`. Reinicie `npm run dev`; o
Vite detecta os dois arquivos e passa a servir HTTPS. Abra
`https://IP_DO_COMPUTADOR:5173` no celular. Não basta ignorar um aviso de
certificado: a origem precisa ser reconhecida como segura para o GPS.

A API continua acessível apenas em `127.0.0.1:8080`, por trás do proxy HTTPS do
Vite. Não é necessário expor sua porta à rede. Outra opção é hospedar o build e
a API na mesma origem HTTPS. Não há deploy automático neste projeto.

**Instalar como PWA:** faça o build (`npm run build` em `frontend/`) e sirva-o pelo
backend em HTTPS com um proxy reverso. Use “Adicionar à tela inicial” no navegador.
O service worker é gerado no build de produção, não no servidor de desenvolvimento.
Somente a interface é armazenada offline; mapa, radar e novas rotas precisam de
internet. O acompanhamento exige que o app esteja em primeiro plano e o GPS
continue autorizado. A PWA não promete rastreamento em segundo plano.

## Estrutura

```text
.
├── MVP.md
├── Makefile
├── README.md
├── backend/
│   ├── .env.example
│   ├── go.mod
│   ├── main.go                  # HTTP, OSRM, worker pool, clima, busca e radar
│   ├── main_test.go             # Concorrência, cancelamento e contratos HTTP
│   ├── traffic.go               # TomTom, cache e proxy de tiles
│   ├── traffic_test.go          # Cobertura, cancelamento, cache e credenciais
│   ├── route_weather.go         # Densidade por distância e Open-Meteo em lote
│   ├── weather_consensus.go     # Regra da chuva (radar + Open-Meteo) e reserva MET Norway
│   ├── weather_radar.go         # Chuva e intensidade pela cor do radar RainViewer
│   ├── route_weather_test.go
│   └── env.go                   # Leitura da configuração local
└── frontend/
    ├── .env.example
    ├── .env.local               # Configuração incluída nesta branch privada
    ├── index.html
    ├── package.json
    ├── package-lock.json
    ├── tsconfig.json
    ├── vite.config.ts           # Proxy, certificado opcional e PWA
    ├── playwright.config.ts
    ├── vitest.config.ts
    ├── public/                 # Ícones instaláveis
    ├── src/
    │   ├── main.tsx
    │   ├── App.tsx              # Destino, GPS, navegação e painéis mobile
    │   ├── styles.css
    │   ├── types.ts
    │   ├── vite-env.d.ts
    │   ├── components/
    │   │   ├── NavigationMap.tsx # Mapbox/MapLibre, rota e raster RainViewer
    │   │   ├── DestinationSearch.tsx
    │   │   ├── WeatherIcon.tsx
    │   │   ├── RainAtmosphere.tsx
    │   │   ├── TrafficPanel.tsx
    │   │   └── Modal.tsx
    │   └── lib/
    │       ├── api.ts
    │       ├── navigation.ts    # Projeção GPS na rota e próximas manobras
    │       ├── navigation.test.ts
    │       ├── mapPresentation.ts # Câmera em terceira pessoa e chuva local
    │       ├── mapPresentation.test.ts
    │       ├── traffic.ts        # Qualidade dos dados e avisos à frente
    │       ├── traffic.test.ts
    │       ├── radarMask.ts       # Recorte geográfico e intensidade do radar
    │       ├── radarMask.test.ts
    │       ├── useRouteWeather.ts  # Atualização periódica dos pontos
    │       ├── useTraffic.ts     # Atualização periódica e cancelamento
    │       └── storage.ts
    └── tests/
        ├── navigation.spec.ts
        └── fixtures/            # Rota e tile transparente usados nos testes
```

## API

### `POST /api/route-weather`

Origem/destino usam objetos `lat`/`lon`. A geometria retornada é uma
**LineString GeoJSON**, com pares `[longitude, latitude]`, pronta para o mapa.
O código completo do servidor e do worker pool está em `backend/main.go`.

```sh
curl -sS http://127.0.0.1:8080/api/route-weather \
  -H 'Content-Type: application/json' \
  -d '{
    "origin": {"lat": -15.7939, "lon": -47.8828},
    "destination": {"lat": -15.8032, "lon": -47.9084},
    "samples": 5
  }'
```

Alternativamente, envie `{"points":[{"lat":...,"lon":...}, ...]}` com **2 a 25
pontos**. Não misture `points` com `origin`/`destination`. `samples` é opcional,
entre 2 e 16. A densidade automática segue as faixas de distância acima. `samples` pode
   aumentar a quantidade em trajetos curtos, sem reduzir a densidade automática.

A resposta tem `route` (geometria, distância em metros, duração em segundos e
manobras), `weather` (posição, distância acumulada e dados ou erro em cada
amostra), `traffic` (status e segmentos TomTom), `partial` e `generated_at`. Condições incluem temperatura, código WMO,
precipitação por intervalo, visibilidade e timestamps. Se o provedor de clima
falhar, a rota permanece disponível e `weather: null` marca o trecho desconhecido.

### Contrato de chuva

Vale para `GET /api/weather`, `POST /api/route-weather` e
`POST /api/weather/route`. Quem consome clima deve usar estes campos e não
reinterpretar o código WMO.

| Campo | Significado |
| --- | --- |
| `raining` | `true` somente com chuva ativa: `precipitation_mm >= 0.1` no intervalo e código que não seja de neve. É o campo que decide se há chuva. |
| `precipitation_mm` | Precipitação acumulada nos `interval_s` segundos anteriores a `at`. |
| `code` | Código WMO bruto do provedor. Sozinho, nunca indica chuva: `61` com `0 mm` tem `raining: false`. |
| `condition` | Texto coerente com `raining`: código de chuva sem precipitação vira "Nublado"; precipitação com código seco vira "Chuva". "Trovoadas" e "Neve" seguem o código. |
| `at` | Horário do dado no provedor. |
| `rain_sources` | Fontes que decidiram a chuva: a previsão usada (`"Open-Meteo"` ou, na falta dela, `"MET Norway"`) e `"RainViewer"` quando há radar no ponto. |
| `rain_consensus` | `agree` (radar e previsão concordam), `disagree` (divergem; vale o radar) ou `single` (sem radar; vale a previsão). |

#### Consenso entre as fontes

O backend consulta em paralelo, para cada lote de pontos, a previsão
Open-Meteo, a previsão MET Norway e o radar RainViewer, que é observação.
O resultado consolidado fica em cache. A regra é determinística:

| Situação | `raining` | `rain_consensus` |
| --- | --- | --- |
| Radar mostra chuva e a previsão também | `true` | `agree` |
| Radar mostra chuva e a previsão não | `true` | `disagree` |
| Radar sem chuva e a previsão também | `false` | `agree` |
| Radar sem chuva e a previsão com chuva | `false` (vira "Nublado") | `disagree` |
| Sem radar no ponto | o que a previsão indica | `single` |
| Nenhuma previsão respondeu | `weather: null` | — |

- **Radar decide a chuva:** lê a cor do pixel no ponto, na mesma imagem
  suavizada que o mapa mostra (`…/256/7/{x}/{y}/2/1_1.png`), no quadro mais
  recente e com até 30 minutos. A partir do bege claro da escala Universal Blue
  (cerca de 10 dBZ) é chuva; os cinzas abaixo disso são eco fraco e deixam o
  céu "Nublado".
- **Intensidade pelo radar:** garoa (código 51), chuva (63), chuva forte (65)
  e tempestade (95), conforme a cor. Trovoada prevista pelo modelo (código 95
  ou mais) é mantida, porque o radar não vê raios. `precipitation_mm` fica com
  o maior valor entre o modelo e a estimativa do radar para o intervalo.
- **Open-Meteo dá o resto:** temperatura, céu, visibilidade e, quando não há
  radar no ponto, também a chuva (precipitação dos últimos 15 minutos, limiar
  de 0,1 mm). Radar seco com previsão de chuva vira "Nublado" com `0 mm`.
- **MET Norway é só reserva:** atualiza de hora em hora, então não vota. Só é
  usado quando a Open-Meteo falha ou tem dado com mais de 30 minutos; aí
  `source` é `"MET Norway"`, `interval_s` é `3600`, `code` é aproximado a
  partir do símbolo do MET e `visibility_m` é `null`.
- Sem nenhuma previsão o radar não gera dado, pois não informa temperatura.
- A previsão do MET Norway fica em cache por 3 horas por célula de 0,01°
  (cerca de 1 km), como exigem os [termos de uso](https://api.met.no/doc/TermsOfService).
  `MET_URL=off` desliga a reserva e `RADAR_URL=off` desliga o radar.

Dados ausentes:

- Ponto sem dados vem como `"weather": null` com `error`, e `partial: true` na
  resposta. Isso significa **desconhecido**: não é chuva nem tempo seco.
- Resposta do provedor sem precipitação, código, temperatura ou unidades
  esperadas é descartada inteira e vira `weather: null`. Nenhum campo é
  preenchido com zero.
- Dado com `at` há mais de 30 minutos é descartado pelo backend antes do
  consenso e também é tratado como desconhecido pelo frontend (`rainState` em `frontend/src/lib/rain.ts`).

No frontend, `frontend/src/lib/rain.ts` é o único lugar que decide o que é
chuva: `rainState` devolve `rain`, `dry` ou `unknown`, e `hazard` separa
`storm`, `rain` e `low_visibility` para os avisos. "Sem chuva nos pontos
consultados" só aparece quando todos os pontos são conhecidos.

Radar (`GET /api/radar`): os quadros de `radar.past` são histórico, do mais
antigo ao mais recente. As gotas animadas só aparecem para o último quadro e
enquanto ele tiver até 30 minutos; quadros anteriores mostram apenas a mancha,
com o horário. Eco abaixo de 10 dBZ (os cinzas da escala) não gera gotas; a
partir do bege claro (garoa), o mesmo limite que o backend usa para dizer que chove.

Outros endpoints:

| Endpoint | Finalidade |
| --- | --- |
| `GET /api/health` | Saúde do servidor |
| `GET /api/places?q=...&lat=...&lon=...` | Busca explícita Nominatim |
| `GET /api/places/suggest?q=...&lat=...&lon=...` | Categorias próximas e autocomplete TomTom; `mode=search` faz busca explícita |
| `GET /api/weather?lat=...&lon=...` | Clima atual na região visível do mapa |
| `POST /api/weather/route` | Atualiza até 100 pontos por lote, preservando posição e distância |
| `GET /api/radar` | Manifesto RainViewer com cache no backend |
| `GET /api/traffic/status` | Disponibilidade da configuração, sem chave |
| `POST /api/traffic/route` | Trânsito em até seis amostras `{samples:[{position:{lat,lon},distance_m}]}` |
| `GET /api/traffic/tiles/{z}/{x}/{y}.png` | Proxy de tiles transparentes TomTom |

Erros seguem `{"error":{"code":"...","message":"..."}}`. Coordenadas
inválidas geram 400, Content-Type incorreto 415, falha de provedor 502 e timeout
geral 504. Requisições são limitadas em tamanho e herdam cancelamento.

### Concorrência e limites

- A rota é amostrada por **distância acumulada** da geometria, mantendo os extremos.
- **Quatro goroutines** por consulta processam lotes de até 25 amostras; cada uma escreve em
  um índice diferente do resultado, preservando a ordem sem data race.
- Um semáforo global permite até **oito consultas de clima simultâneas**, inclusive
  entre usuários. Cada lote tem limite de oito segundos e cache de um minuto.
- A requisição completa tem prazo de 35 segundos. Clientes HTTP têm timeout,
  tamanho máximo de resposta e identificação `User-Agent`.
- O endpoint Nominatim existente continua disponível para buscas explícitas de
  endereços e a integração de POIs do grupo, com no máximo uma requisição por
  segundo e cache de dez minutos. Sua
  [política pública](https://operations.osmfoundation.org/policies/nominatim/)
  não permite autocomplete; nenhuma consulta automática usa esse provedor.
- O autocomplete usa [TomTom Search](https://docs.tomtom.com/search-api/documentation/search-service/nearby-search),
  via proxy Go, com cache de dez minutos, limite de uma consulta por segundo e
  espera cancelável. `mercado`, `supermercado` e seus prefixos buscam a categoria
  **supermercados/hipermercados** num raio de 5 km; `mercearia` usa a categoria
  correspondente. Assim Pão de Açúcar, Big Box, Oba e outras redes podem aparecer
  sem conter a palavra digitada no nome. O backend confere categoria e distância,
  descarta rótulos de blocos indevidamente classificados e ordena por proximidade.
- Nomes e endereços específicos usam a busca preditiva num raio de 15 km. A lupa
  usa `mode=search`: mantém a categoria local para termos genéricos e permite
  procurar destinos mais distantes quando o texto é um nome/endereço específico.
  As distâncias nas sugestões são em linha reta; o trajeto é calculado após selecionar.
- A Search API usa `TOMTOM_API_KEY` exclusivamente no backend. A chave precisa
  permitir **Search API**, além de Traffic API quando o trânsito estiver ativo.
  `TOMTOM_SEARCH_URL` configura a base desse serviço. Sem chave ou com falha de
  busca, o app informa a indisponibilidade e mantém a escolha do destino no mapa.
- RainViewer tem cache de manifesto de três minutos; os tiles são carregados
  diretamente pelo mapa, para a área visível. Não há pré-carregamento de animações.

## Radar, clima e limites do MVP

O frontend usa `host` e `path` retornados pelo RainViewer para criar uma fonte
raster com URL `{host}{path}/256/{z}/{x}/{y}/2/1_1.png`, `tileSize: 256`,
`maxzoom: 7` e `raster-opacity` ajustável. O mapa amplia os tiles existentes
quando a câmera está no nível da rua; não solicita zooms inexistentes ao provedor.
A camada fica abaixo da linha da rota e dos marcadores.

A animação de gotas usa **somente os pixels do quadro RainViewer selecionado**.
Cada gota é recortada pela mancha de radar na posição geográfica que ocupa na
câmera atual: mover, girar, inclinar e aproximar o mapa mantém o alinhamento.
Ela não usa o GPS nem as condições Open-Meteo para ativar chuva na tela inteira.
Sem pixels de precipitação, sem dados carregados, com o radar oculto ou com um
quadro histórico ou atrasado, não há gotas. A densidade, o tamanho e a transparência variam de forma sutil conforme a
escala Universal Blue do radar; isso é uma representação visual, não conversão
para mm/h. A preferência por movimento reduzido desativa a animação.

Ao tocar em **Iniciar trajeto**, o radar fica oculto por padrão para manter a
navegação limpa. É possível reativá-lo manualmente. Ao encerrar, a preferência
anterior é restaurada. Os pontos de clima do trajeto são independentes dessa
camada e continuam visíveis, com chuva, tempo sem chuva ou ausência de dados.
Toque em um ponto para ver condição, temperatura, precipitação e horário.

A densidade é escolhida para o trajeto inteiro e inclui origem/destino:

| Tamanho do trajeto | Espaçamento dos pontos |
| --- | --- |
| Até 25 km | 1 km (10 km resultam em 11 pontos) |
| Acima de 25 km e até 100 km | 2,5 km |
| Acima de 100 km | 10 km |

Os pontos são consultados novamente a cada minuto enquanto a página estiver
visível e conectada, ao retornar ao app e pelo botão de atualização do resumo.
O servidor consulta lotes de até 25 coordenadas em paralelo, com cache de um
minuto; a resposta mantém dados ausentes explícitos. Isso atualiza as consultas,
mas **não torna instantâneo o modelo**: os horários do provedor podem mudar em
intervalos maiores. O mapa não recalcula nem muda de câmera ao atualizar os pontos.

A API pública atual oferece **duas horas de radar passado**, em intervalos de
aproximadamente dez minutos, sem nowcast futuro. “Mais recente” refere-se ao
horário do quadro, não a uma observação instantânea. Há aviso de quadro atrasado.
A cobertura depende dos radares regionais; tiles transparentes não confirmam
céu limpo. Atribuições RainViewer e dos provedores do mapa ficam visíveis.
Veja a [documentação](https://www.rainviewer.com/api/weather-maps-api.html) e as
[mudanças da API](https://www.rainviewer.com/api/transition-faq.html).

Os dados Open-Meteo são **condições atuais de modelo**, não radar. Visibilidade
vem do horário mais próximo da série horária e preserva seu próprio timestamp.
Não há previsão ajustada à chegada, inferência de alagamentos ou garantia de via
segura. Duração OSRM não inclui trânsito em tempo real. Rotas alternativas,
contas, relatos compartilhados e navegação em segundo plano ficam fora deste MVP.

## Build e verificações

```sh
# Na raiz:
make check
make build

# Servir o build e a API juntos, a partir de backend/:
cd backend
./bin/repoclima
# Abra http://localhost:8080
```

Para os testes de navegador, com os servidores de desenvolvimento ligados:

```sh
cd frontend
npx playwright install chromium
npm run test:e2e
```

Se você já tiver Chromium instalado, use
`CHROMIUM_PATH=/caminho/para/Chromium npm run test:e2e`.
Os testes de navegador substituem provedores e GPS por fixtures exclusivamente
no ambiente de testes. O aplicativo em execução consulta serviços reais.

O QA nativo em **Safari no iOS Simulator** tem instruções em
[frontend/tests/ios/README.md](frontend/tests/ios/README.md). Ele cobre teclado,
painel recolhível, gesto no mapa, retomada da localização e menu em um dispositivo
simulado pelo Xcode, além da emulação mobile dos testes Playwright.

## Configuração do backend

O backend lê `backend/.env.local` quando executado de `backend/`. Variáveis
exportadas no processo têm prioridade. O arquivo `.env.example` é apenas um
modelo. `backend/.env.local` e `frontend/.env.local` são versionados nesta
branch privada; outros arquivos de ambiente permanecem ignorados pelo Git.

| Variável | Padrão |
| --- | --- |
| `ADDR` | `127.0.0.1:8080` |
| `WEB_DIR` | `../frontend/dist` |
| `OSRM_URL` | `https://router.project-osrm.org` |
| `WEATHER_URL` | `https://api.open-meteo.com` |
| `GEOCODING_URL` | `https://nominatim.openstreetmap.org` |
| `TOMTOM_SEARCH_URL` | `https://api.tomtom.com` |
| `RADAR_URL` | `https://api.rainviewer.com/public/weather-maps.json` |
| `TOMTOM_API_KEY` | Vazio; usada por Search API e Traffic API no backend |
| `TOMTOM_URL` | `https://api.tomtom.com` |
| `ALLOWED_ORIGIN` | Vazio; acesso pela mesma origem ou proxy Vite |

Para mudar a porta: `go run . -addr 127.0.0.1:9090` (ajuste também o proxy Vite).
Se houver erro de porta ocupada, encerre a instância antiga antes de reiniciar.
Se rodar na pasta errada, use `make backend`/`make frontend` a partir da raiz.

Referências: [OSRM](https://project-osrm.org/docs/v5.24.0/api/),
[Open-Meteo](https://open-meteo.com/en/docs),
[MET Norway Locationforecast](https://api.met.no/weatherapi/locationforecast/2.0/documentation) (dados sob CC BY 4.0),
[Mapbox GL JS](https://docs.mapbox.com/mapbox-gl-js/),
[Nominatim](https://operations.osmfoundation.org/policies/nominatim/).

Documentação do trânsito: [Raster Flow Tiles](https://docs.tomtom.com/traffic-api/documentation/tomtom-maps/v1/traffic-flow/raster-flow-tiles),
[Flow Segment Data](https://docs.tomtom.com/traffic-api/documentation/tomtom-maps/v1/traffic-flow/flow-segment-data).
Mapa sem token: [OpenFreeMap](https://openfreemap.org/).
