# Roteiro de apresentação

## Preparação no Mac

1. Verifique a internet e execute `go test -race ./...`.
2. Compile com `go build -o bin/repoclima ./cmd/repoclima`.
3. Abra `./bin/repoclima`. O aplicativo inicia com serviços reais em Brasília.

A apresentação depende da disponibilidade da busca, mapa, rotas e clima.
Caso um serviço falhe, a interface identifica a indisponibilidade; não há cenário
alternativo com dados simulados.

## Fluxo sugerido

1. Mostre a rota inicial Rodoviária → Praça dos Três Poderes.
2. No destino, pesquise `Parque da Cidade, Brasília`, pressionando Enter ou a lupa.
   Selecione o resultado e mostre a nova rota.
3. Explique as cores e símbolos de sol, nuvens e precipitação sobre o próprio mapa.
   Eles são condições do modelo meteorológico, não alertas cadastrados manualmente.
4. Mova o mapa, altere o zoom e aguarde a atualização da região consultada.
5. Clique numa área para ver temperatura, precipitação, vento e horário.
6. Desative e reative **Clima no mapa** para comparar a camada com a base cartográfica.
7. Opcionalmente, clique perto da rota, use **Relatar** e abra **Ocorrências** para
   demonstrar a associação de relatos locais ao deslocamento.
8. Pesquise uma origem e um destino em outra cidade, selecionando os resultados
   correspondentes, para mostrar que o núcleo não depende de Brasília.

## Código para explicar

- `geocoding`: busca por nomes/endereço com limite de frequência e cache.
- `maptiles`: dados vetoriais reais, estilo próprio e cache HTTP.
- `weather`: grade de condições atuais e interpolação entre células conhecidas.
- `journey`: clima e ocorrências associados ao trajeto.
- `utils`: projeção geográfica, distâncias, amostragem e formatação.
- `ui`: janela, mapa e símbolos em Go, sem navegador embutido.

## Limitações

A camada meteorológica tem a resolução dos modelos de origem e não é um radar.
O trânsito é representado por relatos locais; não há medição automática de
congestionamento ou recálculo para evitar condições ruins. A duração do percurso
não inclui trânsito em tempo real. A execução foi validada localmente no Mac;
Windows/Linux ainda precisam de validação nos respectivos ambientes.
