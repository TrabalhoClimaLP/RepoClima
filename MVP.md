Quero desenvolver um projeto de aplicativo de navegação estilo Waze integrando dados meteorológicos em tempo real ao longo da rota. O projeto é dividido em um Backend em Go (Golang) e um Frontend Web (compatível com PWA para mobile).

Por favor, gere a estrutura completa de arquivos, códigos comentados e instruções de execução para os dois módulos a seguir:

---

### 1. Backend (Go / Golang)
Crie um servidor HTTP em Go utilizando a biblioteca padrão (ou Gin se preferir) que contenha:
- **Endpoint principal:** `POST /api/route-weather` ou `GET /api/v1/route-weather` que receba coordenadas de origem e destino (ou uma lista de pontos).
- **Integração de Rota:** Utilizar a API pública do OSRM (`https://router.project-osrm.org`) para calcular a rota e obter a geometria (polyline) e pontos de passagem.
- **Concorrência (Goroutines & Worker Pool):** O backend deve amostrar os pontos da rota e consultar concorrentemente uma API de clima (ex: OpenWeather ou simulação estruturada) para verificar temperatura, condição e visibilidade de cada trecho sem travar a requisição.
- **Tratamento de Erros:** Estrutura limpa, models bem definidos em JSON e tratamento de timeout.

### 2. Frontend (Web App - React/Vite ou HTML/JS puro com Mapbox GL JS)
Crie uma interface web responsiva otimizada para visualização em celular (estilo painel de navegação escuro/Waze):
- **Mapa Interativo:** Integrar o **Mapbox GL JS** com um estilo de mapa noturno/escuro.
- **Camada de Chuva (Radar ao Vivo):** Integrar a API pública do **RainViewer** (`https://api.rainviewer.com/public/weather-maps.json`) para carregar a camada de *tiles* raster de radar meteorológico (`/256/{z}/{x}/{y}/2/1_1.png`) diretamente por cima do mapa, exibindo a mancha de chuva em tempo real com transparência (`raster-opacity`).
- **Desenho da Rota:** Consumir o endpoint do backend em Go para desenhar a linha da rota no mapa do Mapbox.

---

Por favor, forneça:
1. A árvore de diretórios do projeto (separando `backend/` e `frontend/`).
2. O código completo do `main.go` do backend com o worker pool concorrente.
3. O código do componente do mapa no frontend com a integração do Mapbox e RainViewer.
4. Um breve guia de como rodar localmente e testar no celular.
