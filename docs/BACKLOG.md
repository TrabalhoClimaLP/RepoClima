# Backlog de evolução do RepoClima

Revisado em 09/11/2026 após a atualização das funcionalidades e a distribuição
entre os cinco integrantes. O GitHub Project é a referência para o andamento.

## Base disponível

O MVP online já inclui busca por nome/endereço, mapa vetorial em Go/Fyne, rota
OSRM, camada meteorológica por áreas e relatos locais. A base está na branch
[`feat/mvp-online-issue-3`](https://github.com/TrabalhoClimaLP/RepoClima/tree/feat/mvp-online-issue-3),
com o [PR #13](https://github.com/TrabalhoClimaLP/RepoClima/pull/13) aguardando revisão e integração em `main`.
Os colegas podem partir dessa branch enquanto a integração estiver pendente.

A [#3](https://github.com/TrabalhoClimaLP/RepoClima/issues/3) está atribuída a **Debzzan**, em **In progress**. Build, `go vet`,
testes com `-race` e a janela online foram verificados anteriormente em um clone
limpo no Mac. Esta revisão altera o planejamento; não implementa o modo de condução.

As antigas propostas de exportação para Android/iPhone foram substituídas nas
issues #10–#12 por funcionalidades de condução. A interface compacta será parte
do aplicativo em Go; o alvo inicial de demonstração continua sendo o Mac.

## Project

As 12 issues e o PR #13 estão no [Project do grupo](https://github.com/orgs/TrabalhoClimaLP/projects/1). Prioridade,
Frente, Esforço e responsáveis estão preenchidos.

- [Kanban](https://github.com/orgs/TrabalhoClimaLP/projects/1/views/2): Backlog → Ready → In progress → In review → Done.
- [Backlog](https://github.com/orgs/TrabalhoClimaLP/projects/1/views/3): tarefas planejadas e prontas para começar.
- [Prioridades](https://github.com/orgs/TrabalhoClimaLP/projects/1/views/4): agrupamento de P0 a P3.
- [Por frente](https://github.com/orgs/TrabalhoClimaLP/projects/1/views/5): organização, mapa/UX, clima/rotas, trânsito/API, qualidade e condução.
- [Condução](https://github.com/orgs/TrabalhoClimaLP/projects/1/views/6): câmera, estado de navegação e avisos à frente.
- [Em revisão](https://github.com/orgs/TrabalhoClimaLP/projects/1/views/7): entregas aguardando revisão.
- [Equipe](https://github.com/orgs/TrabalhoClimaLP/projects/1/views/8): issues agrupadas por responsável e ordenadas por prioridade.

Estado desta revisão: #1 em **Ready**, #3 em **In progress**, PR #13 em
**In review** e as demais dez issues em **Backlog**. Atribuição indica
responsabilidade; cada pessoa deve mover a tarefa ao começar.

## Distribuição do grupo

| Integrante | GitHub | Issues | Responsabilidade |
| --- | --- | --- | --- |
| Daniel | [Debzzan](https://github.com/Debzzan) | [#3](https://github.com/TrabalhoClimaLP/RepoClima/issues/3), [#8](https://github.com/TrabalhoClimaLP/RepoClima/issues/8), [#10](https://github.com/TrabalhoClimaLP/RepoClima/issues/10) | Integração, busca e interface de condução |
| Davi Dias | [DaviDias21](https://github.com/DaviDias21) | [#2](https://github.com/TrabalhoClimaLP/RepoClima/issues/2), [#9](https://github.com/TrabalhoClimaLP/RepoClima/issues/9) | Paralelismo, desempenho e qualidade |
| João Borges | [joaopedroborges2005](https://github.com/joaopedroborges2005) | [#5](https://github.com/TrabalhoClimaLP/RepoClima/issues/5), [#11](https://github.com/TrabalhoClimaLP/RepoClima/issues/11) | Rotas e estado de navegação |
| Tarsila Marques | [Tarsila07](https://github.com/Tarsila07) | [#1](https://github.com/TrabalhoClimaLP/RepoClima/issues/1), [#4](https://github.com/TrabalhoClimaLP/RepoClima/issues/4), [#12](https://github.com/TrabalhoClimaLP/RepoClima/issues/12) | Critérios acadêmicos, previsão e avisos |
| Renato | [v8c](https://github.com/v8c) | [#6](https://github.com/TrabalhoClimaLP/RepoClima/issues/6), [#7](https://github.com/TrabalhoClimaLP/RepoClima/issues/7) | API e integração de ocorrências |

A divisão considera afinidade entre tarefas e esforço: o número de issues por
pessoa não representa, sozinho, a carga de trabalho.

## Escopos e dependências

- **P0:** entrega da base, critérios acadêmicos e correção do gargalo do mapa.
- **P1:** próxima rodada de funcionalidades e validação.
- **P2:** expansões de rotas e ocorrências, conforme o prazo.
- **P3:** reservado para investigações futuras; nenhuma issue atual usa essa prioridade.

| Issue | Responsável | Prioridade | Frente | Esforço | Depende de |
| --- | --- | --- | --- | --- | --- |
| [#1 — Confirmar critérios da disciplina e organizar a entrega do MVP](https://github.com/TrabalhoClimaLP/RepoClima/issues/1) | [Tarsila07](https://github.com/Tarsila07) | P0 | Organização | Pequeno | — |
| [#2 — Destravar o mapa com paralelismo em Go e processamento limitado por workers](https://github.com/TrabalhoClimaLP/RepoClima/issues/2) | [DaviDias21](https://github.com/DaviDias21) | P0 | Mapa e UX | Grande | [#3](https://github.com/TrabalhoClimaLP/RepoClima/issues/3) |
| [#3 — Publicar a base atual do MVP e preparar o repositório para contribuições](https://github.com/TrabalhoClimaLP/RepoClima/issues/3) | [Debzzan](https://github.com/Debzzan) | P0 | Organização | Pequeno | — |
| [#4 — Consultar previsão do tempo no trajeto conforme o horário de saída](https://github.com/TrabalhoClimaLP/RepoClima/issues/4) | [Tarsila07](https://github.com/Tarsila07) | P1 | Clima e rotas | Grande | [#3](https://github.com/TrabalhoClimaLP/RepoClima/issues/3) |
| [#5 — Comparar rotas alternativas por duração, distância e previsão do tempo](https://github.com/TrabalhoClimaLP/RepoClima/issues/5) | [joaopedroborges2005](https://github.com/joaopedroborges2005) | P2 | Clima e rotas | Grande | [#3](https://github.com/TrabalhoClimaLP/RepoClima/issues/3), [#4](https://github.com/TrabalhoClimaLP/RepoClima/issues/4) |
| [#6 — Criar uma API em Go para compartilhar ocorrências de trânsito](https://github.com/TrabalhoClimaLP/RepoClima/issues/6) | [v8c](https://github.com/v8c) | P2 | Trânsito e API | Grande | [#3](https://github.com/TrabalhoClimaLP/RepoClima/issues/3) |
| [#7 — Integrar relatos compartilhados à consulta de trajeto e à lista de ocorrências](https://github.com/TrabalhoClimaLP/RepoClima/issues/7) | [v8c](https://github.com/v8c) | P2 | Trânsito e API | Médio | [#3](https://github.com/TrabalhoClimaLP/RepoClima/issues/3), [#6](https://github.com/TrabalhoClimaLP/RepoClima/issues/6) |
| [#8 — Melhorar a busca com histórico recente e navegação por teclado](https://github.com/TrabalhoClimaLP/RepoClima/issues/8) | [Debzzan](https://github.com/Debzzan) | P1 | Mapa e UX | Médio | [#3](https://github.com/TrabalhoClimaLP/RepoClima/issues/3) |
| [#9 — Executar CI e validar o MVP online em macOS, Windows e Linux](https://github.com/TrabalhoClimaLP/RepoClima/issues/9) | [DaviDias21](https://github.com/DaviDias21) | P1 | Qualidade | Médio | [#3](https://github.com/TrabalhoClimaLP/RepoClima/issues/3) |
| [#10 — Adicionar “Assumir o volante” com câmera de condução e carrinho no mapa](https://github.com/TrabalhoClimaLP/RepoClima/issues/10) | [Debzzan](https://github.com/Debzzan) | P1 | Condução | Grande | [#3](https://github.com/TrabalhoClimaLP/RepoClima/issues/3), [#2](https://github.com/TrabalhoClimaLP/RepoClima/issues/2), [#11](https://github.com/TrabalhoClimaLP/RepoClima/issues/11) |
| [#11 — Calcular posição, progresso e próximas manobras da navegação](https://github.com/TrabalhoClimaLP/RepoClima/issues/11) | [joaopedroborges2005](https://github.com/joaopedroborges2005) | P1 | Condução | Médio | [#3](https://github.com/TrabalhoClimaLP/RepoClima/issues/3) |
| [#12 — Mostrar avisos de clima e ocorrências à frente no modo de condução](https://github.com/TrabalhoClimaLP/RepoClima/issues/12) | [Tarsila07](https://github.com/Tarsila07) | P1 | Condução | Médio | [#3](https://github.com/TrabalhoClimaLP/RepoClima/issues/3), [#10](https://github.com/TrabalhoClimaLP/RepoClima/issues/10), [#11](https://github.com/TrabalhoClimaLP/RepoClima/issues/11) |

## Funcionalidades planejadas

- **[#2](https://github.com/TrabalhoClimaLP/RepoClima/issues/2) — Paralelismo:** medir CPU, rede e tempo de renderização antes/depois;
  limitar workers, eliminar serialização global quando os dados justificarem,
  deduplicar por chave e cancelar trabalho de câmeras antigas. Verificar corridas,
  cancelamento e ausência de deadlocks. Explicar concorrência de I/O e paralelismo
  de CPU com benchmarks, perfis ou trace; comparar `GOMAXPROCS=1` e múltiplos núcleos
  nos cenários aplicáveis. Já existem goroutines e três workers na base, portanto
  a entrega precisa demonstrar uma melhoria mensurável.
- **[#10](https://github.com/TrabalhoClimaLP/RepoClima/issues/10) — Assumir o volante:** botão para entrar/sair da condução, carrinho
  orientado no trajeto, câmera inclinada (2.5D suficiente), acompanhamento da
  posição, recentralização e interface compacta. Base, rota e clima devem usar a
  mesma transformação. Consumir o estado da #11.
- **[#11](https://github.com/TrabalhoClimaLP/RepoClima/issues/11) — Navegação:** obter manobras do OSRM e criar um estado independente
  da interface com posição, direção, progresso e próxima instrução. A primeira
  entrada no Mac será uma posição escolhida no mapa, identificada como manual.
  GPS automático não faz parte desta entrega.
- **[#12](https://github.com/TrabalhoClimaLP/RepoClima/issues/12) — Avisos à frente:** selecionar clima e ocorrências pelo progresso
  no trajeto, excluir eventos já ultrapassados e mostrar distância, fonte e horário.
  Priorizar e deduplicar avisos em uma faixa compacta, preservando o clima por áreas.
  Usar os dados atuais; a API compartilhada da #7 pode ser integrada depois.

Cada issue contém critérios de aceite, arquivos de referência e validação esperada.

## Ordem de integração

1. Revisar o PR #13 e integrar a base da #3; Tarsila pode organizar os critérios da
   #1 em paralelo.
2. Davi inicia a #2 e João define o contrato de navegação da #11 com Daniel e
   Tarsila. A #10 depende de ambas; a #12 depende da interface da #10 e do estado
   da #11. Evitar que a #11 dependa da interface para não criar um ciclo.
3. Em frentes independentes: Daniel trabalha na #8, Davi na #9, Tarsila na #4 e
   Renato na #6. João pode iniciar a #5 quando a previsão da #4 estiver disponível.
4. Renato integra o cliente da #7 após a API da #6. Combinar contratos e PRs pequenos
   antes de alterar simultaneamente os mesmos arquivos em `internal/ui/`.

O template de CI permanece em `docs/ci/checks.yml`. Sua ativação em
`.github/workflows` e a validação desktop estão na #9; a publicação anterior foi
recusada pelo GitHub porque a credencial não tinha o escopo `workflow`.

## Regras para os PRs

- Partir da base publicada e vincular a issue trabalhada.
- Manter código autoral em Go e operação online.
- Preservar o clima por áreas e símbolos; avisos de condução ficam na faixa própria.
- Usar respostas HTTP locais nos testes, sem criar um modo de simulação no aplicativo.
- Registrar cenário antes/depois, testes e evidências visuais quando houver mudança de interface.
- Atualizar o status no Project ao iniciar ou enviar para revisão. A integração em
  `main` continua pendente de revisão; prioridade não obriga a entregar todo o backlog.
