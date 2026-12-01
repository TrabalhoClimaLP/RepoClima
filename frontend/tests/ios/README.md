# QA nativo — Safari no iOS Simulator

Responsável: Daniel (@Debzzan). Issues #38–#42; roteiro de busca também cobre #37.

Os testes XCTest controlam o Safari de um iPhone no iOS Simulator do Xcode.
O host SwiftUI só permite iniciar o executor; a aplicação testada é o frontend
web. O QA de integração usa o backend real e os serviços online. Para verificar
a interface com respostas determinísticas, há também um servidor de fixtures
exclusivo de teste. O mapa base precisa de internet nos dois modos.

Requisitos: macOS, Xcode com runtime iOS instalado, XcodeGen e as dependências
do frontend. Os comandos abaixo partem da raiz do repositório.

1. Selecione um iPhone com `xcrun simctl list devices available` e inicie-o com
   `xcrun simctl boot UDID`. Utilize um simulador de teste, sem dados pessoais.
2. Em um terminal, execute `make backend` para testar as integrações reais.
   Para testar apenas a interface com fixtures, execute
   `node frontend/tests/ios/fixture-server.mjs` em vez do backend. Os dois usam
   a porta 8080 e não podem rodar juntos.
3. Em outro terminal, execute `npm --prefix frontend run dev`.
4. Execute `sh frontend/tests/ios/run.sh UDID`.

O runner atualiza uma posição fixa em Brasília a cada dois segundos exclusivamente
no simulador, mantendo `watchPosition` ativo durante os gestos.
Na primeira execução, permita a localização do site no Safari. O teste lida com
o diálogo de permissão quando disponível. O diretório temporário impresso no
terminal contém o `.xcresult`, com screenshots mantidas como evidência.
Abra o resultado no Xcode para inspecionar as etapas. Ao terminar, encerre os
dois servidores e desligue o simulador com `xcrun simctl shutdown UDID`.

## Cenários

- Abrir o menu lateral e acessar a busca.
- Digitar com o teclado nativo e receber sugestões automaticamente.
- Selecionar um destino e obter a posição configurada no simulador.
- Recolher e expandir o painel de destino, mantendo a ação principal.
- Iniciar a navegação, arrastar o mapa e retomar pelo botão de localização.
- Encerrar, limpar o histórico e restaurar os filtros pelo menu.
- Abrir compromissos e focar o campo de destino com o teclado nativo.

Nos testes Playwright, execute também a rotação manual, atualização do GPS
durante exploração, persistência após recarga e recuperação de estado inválido.
Nos testes unitários, valide migração, deduplicação, coordenadas e indisponibilidade
de `localStorage`. O backend é validado com `go vet ./...` e `go test -race ./...`.

Este QA cobre a base integrada disponível na execução. Repita os cenários com
o backend real após integrar mudanças nos contratos de busca e clima.

## Integração validada em 01/12/2026

Base: `origin/mvp-mobile` em `c17a5ab`, que integra as entregas da equipe até
o PR #56, mais a correção do campo de destino dos compromissos deste QA.

- `make check`: Go vet, Go com `-race`, **37 testes Vitest** e build PWA aprovados.
  `make build` também gerou o executável Go e o frontend de produção.
- Playwright: **19 cenários aprovados**, cobrindo navegação, permissão GPS,
  radar, trânsito, atualização do clima, autocomplete, pinos dos resultados,
  persistência, menu, painéis, rotação e retomada do acompanhamento.
- A integração de compromissos havia reintroduzido fonte de **14 px** na busca
  de destino. O teste de regressão reproduziu o problema antes da correção e
  agora confirma **16 px** nos três campos do formulário e a seleção do destino.
- Safari nativo, **iPhone 18 Pro / iOS 27.2**: **1 teste aprovado, 0 falhas**,
  com o backend real em Go e os provedores online. O GPS usa apenas uma posição
  fixa no simulador. **7 capturas** registram início, teclado/autocomplete,
  painel recolhido, exploração do mapa, centralização, menu e teclado da agenda.
- A busca nativa usa o nome completo `Parque da Cidade`, pois `Parque` passou
  a consultar a categoria de parques. O roteiro aceita os nomes devolvidos
  pelo provedor para esse lugar e não depende de uma lista fixa de marcas.
- Smoke da API real: saúde, compromissos e notificações responderam; `mercado`
  na Asa Sul retornou seis locais, incluindo Comper, Oba, Big Box e Pão de Açúcar;
  o radar retornou **13 quadros**; o trânsito estava disponível. Uma rota de
  **1.888,2 m** retornou três pontos de clima, sem falha parcial. A mesma rota
  com `avoid_rain: true` foi avaliada sem pontos de chuva nem vias fechadas.
- Nesta consulta, o clima veio da **MET Norway**, com consenso `single`.
  Isso valida a resposta com uma fonte disponível; consenso entre duas fontes
  e falhas parciais também são cobertos pelos testes Go.
- Evidências locais, ignoradas pelo Git:
  `artifacts/qa-daniel-integracao-2026-12-01/api-smoke.json`,
  `ios-summary.json` e `ios/` (capturas e manifesto). O `.xcresult` completo
  fica no caminho temporário impresso pelo runner.

Para o teste manual final, abra `http://localhost:5173` com `make backend` e
`make frontend` ativos. Permita o GPS, busque um destino, confira os pinos,
inicie o trajeto, explore o mapa e retome a centralização. Confira também os
filtros, salvos e compromissos. No celular físico, siga a configuração HTTPS
do README principal para usar GPS e PWA.

## Execução validada em 24/11/2026

- iPhone 18 Pro, iOS Simulator 27.2, Safari nativo: **1 teste aprovado, 0 falhas**.
- **6 capturas** no resultado XCTest: início, busca, painel recolhido, mapa
  explorado, centralização retomada e menu após encerrar o trajeto.
- Playwright: **17 cenários aprovados**, incluindo busca com GPS antes da
  bússola, fallback com permissão negada e menu em viewport de 402 × 714.
- Vitest: **28 testes aprovados**; Go vet, Go com `-race` e build de produção
  também aprovados.
- As evidências locais exportadas ficam em `artifacts/qa-daniel-ios/`, ignorado
  pelo Git. O roteiro acima permite gerar novas evidências no computador do grupo.
- Verificação adicional da busca real: `mercado` representa a categoria de
  supermercados da TomTom, não uma palavra obrigatória no nome do estabelecimento.
  A posição de teste na Asa Sul é (-15.813, -47.9005). O teste digita sem lupa
  nem bússola e espera redes da categoria na lista: **1 teste aprovado, 0 falhas**.
  A API retornou Comper (340 m), Oba (350 m), Big Box 508 Sul (730 m) e Pão de
  Açúcar (770 m). As distâncias são em linha reta a partir da posição simulada.
  As evidências locais são `artifacts/qa-daniel-ios/category-suggestions.json`,
  `category-summary.json` e `08-category-supermarkets-asa-sul.png` no mesmo diretório.
- O proxy regional possui testes HTTP para região, ordenação, normalização,
  deduplicação, cache compartilhado entre prefixos, entrada inválida, credencial
  não configurada, falha, cancelamento e distinção entre categoria e nome/endereço.
