# Backlog de evolução do RepoClima

Revisado em 09/11/2026 após a conclusão das melhorias do MVP online.

## Ponto de partida

O MVP já foi implementado e verificado localmente no Mac. Inclui busca por nome e
endereço, mapa vetorial em Go, rota OSRM, camada meteorológica por áreas e relatos
locais. A base está organizada na branch de integração
[`feat/mvp-online-issue-3`](https://github.com/TrabalhoClimaLP/RepoClima/tree/feat/mvp-online-issue-3),
acompanhada pela tarefa [#3](https://github.com/TrabalhoClimaLP/RepoClima/issues/3).
Os colegas podem usar essa branch enquanto a revisão e a integração na principal
estiverem pendentes.

As nove issues iniciais foram reescopadas para trabalho ainda necessário. As três
issues mobile foram acrescentadas como evoluções opcionais. Todas permanecem
abertas. A #3 está em andamento; as demais melhorias permanecem no backlog.

## In progress

- **Issue:** [#3 — Publicar a base atual do MVP e preparar o repositório para contribuições](https://github.com/TrabalhoClimaLP/RepoClima/issues/3).
- **Responsável:** [Debzzan](https://github.com/Debzzan).
- **Branch:** `feat/mvp-online-issue-3`.
- **Status:** publicação na branch de integração, com revisão e merge pendentes.
- **Validação:** `go vet`, testes com `-race`, build e janela online verificados em um clone limpo no Mac.
- **Próximo passo:** acompanhar a revisão do PR e a integração na principal.

O estado está registrado no [Project do grupo](https://github.com/orgs/TrabalhoClimaLP/projects/1/views/2)
e também pela etiqueta **In progress** na issue. O Project é a referência para
acompanhar e editar o andamento das tarefas.

## Project do grupo

As 12 issues estão incluídas, junto com o PR #13. Os campos **Prioridade**,
**Frente** e **Esforço** já estão preenchidos; responsáveis existentes foram preservados.

- [Kanban](https://github.com/orgs/TrabalhoClimaLP/projects/1/views/2): Backlog → Ready → In progress → In review → Done.
- [Backlog](https://github.com/orgs/TrabalhoClimaLP/projects/1/views/3): tabela de tarefas planejadas ou prontas para assumir.
- [Prioridades](https://github.com/orgs/TrabalhoClimaLP/projects/1/views/4): issues organizadas de P0 a P3.
- [Por frente](https://github.com/orgs/TrabalhoClimaLP/projects/1/views/5): organização, mapa/UX, clima/rotas, trânsito/API, qualidade e mobile.
- [Mobile](https://github.com/orgs/TrabalhoClimaLP/projects/1/views/6): interface compacta, Android e investigação iOS.
- [Em revisão](https://github.com/orgs/TrabalhoClimaLP/projects/1/views/7): entregas aguardando revisão.

Estado inicial do quadro: #1 em **Ready**, #3 em **In progress**, PR #13 em
**In review** e as demais dez issues em **Backlog**. A tabela abaixo continua
como referência de escopo; as alterações de planejamento devem ser acompanhadas
pelos campos atuais do Project.

A configuração de CI foi preservada em `docs/ci/checks.yml` como template. O
GitHub recusou sua publicação em `.github/workflows` sem o escopo `workflow`;
a ativação é acompanhada na [#9](https://github.com/TrabalhoClimaLP/RepoClima/issues/9).

## Prioridades

- **P0:** organizar a entrega e disponibilizar a base aos colegas.
- **P1:** próxima rodada recomendada de melhorias e validação.
- **P2:** escolher conforme prazo; amplia o produto ou leva ao Android.
- **P3:** investigação futura; não é compromisso da primeira apresentação.

| Issue | Prioridade | Frente | Esforço | Depende de |
| --- | --- | --- | --- | --- |
| [#1 — Confirmar critérios da disciplina e organizar a entrega do MVP](https://github.com/TrabalhoClimaLP/RepoClima/issues/1) | P0 | Organização do grupo | Pequeno | — |
| [#2 — Otimizar o mapa ao arrastar, aplicar zoom e carregar tiles vetoriais](https://github.com/TrabalhoClimaLP/RepoClima/issues/2) | P1 | Mapa e desempenho | Médio | [#3](https://github.com/TrabalhoClimaLP/RepoClima/issues/3) |
| [#3 — Publicar a base atual do MVP e preparar o repositório para contribuições](https://github.com/TrabalhoClimaLP/RepoClima/issues/3) | P0 | Integração e organização | Pequeno | — |
| [#4 — Consultar previsão do tempo no trajeto conforme o horário de saída](https://github.com/TrabalhoClimaLP/RepoClima/issues/4) | P1 | Clima e integrações | Grande | [#3](https://github.com/TrabalhoClimaLP/RepoClima/issues/3) |
| [#5 — Comparar rotas alternativas por duração, distância e previsão do tempo](https://github.com/TrabalhoClimaLP/RepoClima/issues/5) | P2 | Rotas e comparação | Grande | [#3](https://github.com/TrabalhoClimaLP/RepoClima/issues/3), [#4](https://github.com/TrabalhoClimaLP/RepoClima/issues/4) |
| [#6 — Criar uma API em Go para compartilhar ocorrências de trânsito](https://github.com/TrabalhoClimaLP/RepoClima/issues/6) | P2 | Backend e persistência | Grande | [#3](https://github.com/TrabalhoClimaLP/RepoClima/issues/3) |
| [#7 — Integrar relatos compartilhados à consulta de trajeto e à lista de ocorrências](https://github.com/TrabalhoClimaLP/RepoClima/issues/7) | P2 | Cliente e trânsito | Médio | [#3](https://github.com/TrabalhoClimaLP/RepoClima/issues/3), [#6](https://github.com/TrabalhoClimaLP/RepoClima/issues/6) |
| [#8 — Melhorar a busca com histórico recente e navegação por teclado](https://github.com/TrabalhoClimaLP/RepoClima/issues/8) | P1 | Busca e experiência do usuário | Médio | [#3](https://github.com/TrabalhoClimaLP/RepoClima/issues/3) |
| [#9 — Executar CI e validar o MVP online em macOS, Windows e Linux](https://github.com/TrabalhoClimaLP/RepoClima/issues/9) | P1 | Qualidade e portabilidade desktop | Médio | [#3](https://github.com/TrabalhoClimaLP/RepoClima/issues/3) |
| [#10 — Adaptar a interface e o mapa para telas pequenas e toque](https://github.com/TrabalhoClimaLP/RepoClima/issues/10) | P2 | Interface mobile | Grande | [#3](https://github.com/TrabalhoClimaLP/RepoClima/issues/3) |
| [#11 — Gerar um APK Android e validar o MVP em emulador ou aparelho](https://github.com/TrabalhoClimaLP/RepoClima/issues/11) | P2 | Portabilidade Android | Grande | [#3](https://github.com/TrabalhoClimaLP/RepoClima/issues/3), [#10](https://github.com/TrabalhoClimaLP/RepoClima/issues/10) |
| [#12 — Investigar empacotamento iOS e testar uma prova de conceito no simulador](https://github.com/TrabalhoClimaLP/RepoClima/issues/12) | P3 | Investigação iOS | Médio | [#3](https://github.com/TrabalhoClimaLP/RepoClima/issues/3), [#10](https://github.com/TrabalhoClimaLP/RepoClima/issues/10) |

## Divisão sugerida depois de publicar a base

As frentes abaixo podem começar em paralelo; cada integrante assume uma delas
conforme interesse e disponibilidade. A #3 foi atribuída a Debzzan, e a atribuição
anterior da #1 foi preservada. As demais tarefas aguardam a escolha do grupo.

- **Mapa/desempenho:** [#2](https://github.com/TrabalhoClimaLP/RepoClima/issues/2).
- **Clima/previsão:** [#4](https://github.com/TrabalhoClimaLP/RepoClima/issues/4); depois, alternativas em [#5](https://github.com/TrabalhoClimaLP/RepoClima/issues/5).
- **Busca e teclado:** [#8](https://github.com/TrabalhoClimaLP/RepoClima/issues/8).
- **Qualidade/desktop:** [#9](https://github.com/TrabalhoClimaLP/RepoClima/issues/9).
- **Backend/trânsito compartilhado:** [#6](https://github.com/TrabalhoClimaLP/RepoClima/issues/6); integração em [#7](https://github.com/TrabalhoClimaLP/RepoClima/issues/7).
- **Celular:** layout em [#10](https://github.com/TrabalhoClimaLP/RepoClima/issues/10), APK em [#11](https://github.com/TrabalhoClimaLP/RepoClima/issues/11) e investigação opcional de iOS em [#12](https://github.com/TrabalhoClimaLP/RepoClima/issues/12).

Mapa e interface mobile tocam alguns dos mesmos arquivos em `internal/ui/`;
combinar limites do PR e integrar mudanças pequenas para reduzir conflitos.

## Primeira rodada recomendada

1. [#3](https://github.com/TrabalhoClimaLP/RepoClima/issues/3): publicar a base e testar um clone limpo.
2. Em paralelo: [#1](https://github.com/TrabalhoClimaLP/RepoClima/issues/1) para fechar critérios e responsáveis.
3. Depois: [#9](https://github.com/TrabalhoClimaLP/RepoClima/issues/9) para validar outros desktops, [#2](https://github.com/TrabalhoClimaLP/RepoClima/issues/2) para desempenho e [#8](https://github.com/TrabalhoClimaLP/RepoClima/issues/8) para experiência de busca.
4. Se o objetivo for celular, iniciar [#10](https://github.com/TrabalhoClimaLP/RepoClima/issues/10) antes de [#11](https://github.com/TrabalhoClimaLP/RepoClima/issues/11).
5. Escolher previsão ou relatos compartilhados como expansão funcional, conforme o prazo.

## Regras para os PRs

- Partir de um commit da base publicada e vincular a issue trabalhada.
- Manter o código autoral em Go e a operação online.
- Preservar a camada de clima por áreas e símbolos, sem os antigos pontos de aviso.
- Usar respostas HTTP locais nos testes automatizados; isso não cria um modo de simulação no aplicativo.
- Registrar cenário antes/depois, testes e evidências visuais quando houver mudança de interface.
- Confirmar o responsável no GitHub antes de iniciar; prioridades não impõem que todo o backlog seja entregue.
