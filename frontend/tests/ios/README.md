# QA nativo — Safari no iOS Simulator

Responsável: Daniel (@Debzzan). Issues #38–#42; roteiro de busca também cobre #37.

Os testes XCTest controlam o Safari de um iPhone no iOS Simulator do Xcode.
O host SwiftUI só permite iniciar o executor; a aplicação testada é o frontend
web. As fixtures de APIs ficam em um servidor local exclusivo de teste. O mapa
base usa o provedor configurado normalmente e precisa de internet.

Requisitos: macOS, Xcode com runtime iOS instalado, XcodeGen e as dependências
do frontend. Os comandos abaixo partem da raiz do repositório.

1. Selecione um iPhone com `xcrun simctl list devices available` e inicie-o com
   `xcrun simctl boot UDID`. Utilize um simulador de teste, sem dados pessoais.
2. Em um terminal, execute `node frontend/tests/ios/fixture-server.mjs`.
   Esse servidor ocupa a porta 8080; encerre o backend de desenvolvimento antes.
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

Nos testes Playwright, execute também a rotação manual, atualização do GPS
durante exploração, persistência após recarga e recuperação de estado inválido.
Nos testes unitários, valide migração, deduplicação, coordenadas e indisponibilidade
de `localStorage`. O backend é validado com `go vet ./...` e `go test -race ./...`.

Este QA cobre a base integrada disponível na execução. Quando os contratos de
busca e clima dos outros integrantes forem integrados, execute os cenários
novamente com o backend real para validar a entrega conjunta.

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
